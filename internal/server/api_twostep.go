// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/auth"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Two-step sign-in: after the right password, an account with it switched on is asked for the
// code its authenticator app shows (or a recovery code). Admins can require it for everyone, or
// for admins; an account that hasn't set it up yet then sets it up as part of signing in.

const (
	ticketTTL      = 5 * time.Minute
	ticketMaxTries = 5
	recoveryCount  = 10
)

// loginTicket is a sign-in waiting for its code. It lives in memory only.
type loginTicket struct {
	userID   int64
	username string
	password string // opens the account's keys once the code is right
	device   string
	setup    bool // setting up two-step sign-in as part of this sign-in
	tries    int
	expires  time.Time
}

type loginTickets struct {
	mu sync.Mutex
	m  map[string]*loginTicket
}

func (t *loginTickets) add(tk *loginTicket) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]*loginTicket{}
	}
	now := time.Now()
	for k, v := range t.m {
		if now.After(v.expires) {
			delete(t.m, k)
		}
	}
	id := auth.NewToken("kpt_")
	tk.expires = now.Add(ticketTTL)
	t.m[id] = tk
	return id
}

func (t *loginTickets) get(id string) *loginTicket {
	t.mu.Lock()
	defer t.mu.Unlock()
	tk := t.m[id]
	if tk == nil || time.Now().After(tk.expires) {
		delete(t.m, id)
		return nil
	}
	return tk
}

// wrong counts a wrong code against a sign-in, and forgets the sign-in after too many.
func (t *loginTickets) wrong(id string) (tooMany bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tk := t.m[id]
	if tk == nil {
		return true
	}
	tk.tries++
	if tk.tries >= ticketMaxTries {
		delete(t.m, id)
		return true
	}
	return false
}

func (t *loginTickets) drop(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.m, id)
}

// twoStepRequired says whether the admin requires two-step sign-in for this account.
func (s *Server) twoStepRequired(u *store.User) bool {
	switch s.St.GetSetting("accounts.twoStep", "") {
	case "all":
		return true
	case "admins":
		return u.IsAdmin
	}
	return false
}

// totpAccount is how the account is labelled in the authenticator app: the username and this
// computer's name, so two CoffeeTalk computers don't look the same there.
func totpAccount(username string) string {
	host, _ := os.Hostname()
	if host = strings.TrimSpace(host); host != "" {
		return username + "@" + host
	}
	return username
}

// askForCode answers a right password for an account that needs a code too, instead of starting
// a session.
func (s *Server) askForCode(w http.ResponseWriter, u *store.User, password, device string) {
	tk := &loginTicket{userID: u.ID, username: u.Username, password: password, device: device, setup: !u.TwoStep}
	out := map[string]any{"twoStep": true, "setup": tk.setup}
	if tk.setup {
		secret := auth.NewTOTPSecret()
		if err := s.St.StartTwoStep(u.ID, secret); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out["secret"], out["uri"] = secret, auth.TOTPURI("CoffeeTalk", totpAccount(u.Username), secret)
	}
	out["ticket"] = s.tickets.add(tk)
	writeJSON(w, http.StatusOK, out)
}

// looksLikeRecovery tells a recovery code ("k7xm-3qpd") from an authenticator code ("123 456").
func looksLikeRecovery(code string) bool {
	return strings.ContainsAny(strings.ToLower(code), "abcdefghjkmnpqrstuvwxyz")
}

// handleLoginCode finishes a sign-in with the authenticator code or a recovery code.
func (s *Server) handleLoginCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ticket string `json:"ticket"`
		Code   string `json:"code"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	tk := s.tickets.get(in.Ticket)
	if tk == nil {
		writeErr(w, http.StatusUnauthorized, "that sign-in took too long; start again with your password")
		return
	}
	ip, name := "ip:"+clientIP(r), "user:"+strings.ToLower(tk.username)
	if s.limiter.Blocked(ip, name) {
		s.tickets.drop(in.Ticket)
		s.St.LogSignIn(store.SignInEvent{UserID: tk.userID, Username: tk.username, IP: clientIP(r), What: "blocked"})
		writeErr(w, http.StatusTooManyRequests, "too many wrong tries; wait 15 minutes and try again")
		return
	}
	ts, err := s.St.GetTwoStep(tk.userID)
	if err != nil || ts.Secret == "" {
		s.tickets.drop(in.Ticket)
		writeErr(w, http.StatusUnauthorized, "start again with your password")
		return
	}
	what, good := "code", false
	if looksLikeRecovery(in.Code) {
		what = "recovery"
		good = !tk.setup && s.St.UseRecoveryCode(tk.userID, auth.NormalizeRecoveryCode(in.Code))
	} else if step, ok := auth.CheckTOTP(ts.Secret, in.Code, time.Now(), ts.LastStep); ok {
		good = s.St.UseTOTPStep(tk.userID, step)
	}
	if !good {
		s.limiter.Fail(ip, name)
		s.St.LogSignIn(store.SignInEvent{UserID: tk.userID, Username: tk.username, IP: clientIP(r), What: what})
		if s.tickets.wrong(in.Ticket) {
			writeErr(w, http.StatusUnauthorized, "that code isn't right; start again with your password")
			return
		}
		msg := "that code isn't right; check the time on your phone and try the newest code"
		if what == "recovery" {
			msg = "that recovery code isn't right, or it's been used already"
		}
		writeErr(w, http.StatusUnauthorized, msg)
		return
	}
	s.tickets.drop(in.Ticket)
	u, err := s.St.UserByID(tk.userID)
	if err != nil || u.Disabled {
		writeErr(w, http.StatusForbidden, "this account is turned off; ask the admin")
		return
	}
	var codes []string
	if tk.setup {
		codes = auth.NewRecoveryCodes(recoveryCount)
		if err := s.St.TurnOnTwoStep(u.ID, codes); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		u.TwoStep = true
	}
	s.limiter.Reset(name)
	if err := s.St.UnlockWithPassword(u.ID, tk.password); err != nil {
		Logf("opening %s's keys: %v", u.Username, err)
	}
	s.St.LogSignIn(store.SignInEvent{UserID: u.ID, Username: u.Username, IP: clientIP(r), OK: true, What: what})
	var extra map[string]any
	if codes != nil {
		extra = map[string]any{"recoveryCodes": codes}
	}
	s.startSessionWith(w, r, u, tk.device, extra)
}

// --- the account's own settings ---

func (s *Server) handleTwoStepStatus(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, map[string]any{
		"on": u.TwoStep, "required": s.twoStepRequired(u), "recoveryLeft": s.St.RecoveryCodesLeft(u.ID),
	})
}

// checkOwnPassword guards the two-step settings: changing them needs the password.
func (s *Server) checkOwnPassword(w http.ResponseWriter, u *store.User, pw string) bool {
	key := "user:" + strings.ToLower(u.Username)
	if s.limiter.Blocked(key) {
		writeErr(w, http.StatusTooManyRequests, "too many wrong tries; wait 15 minutes")
		return false
	}
	if !auth.CheckPassword(pw, u.PwHash) {
		s.limiter.Fail(key)
		// 403, not 401: the page treats 401 as "signed out".
		writeErr(w, http.StatusForbidden, "your password is wrong")
		return false
	}
	return true
}

// handleTwoStepStart makes a new secret to scan; it's switched on once a code from it is typed.
func (s *Server) handleTwoStepStart(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if u.TwoStep {
		writeErr(w, http.StatusConflict, "two-step sign-in is already on")
		return
	}
	if !s.checkOwnPassword(w, u, in.Password) {
		return
	}
	secret := auth.NewTOTPSecret()
	if err := s.St.StartTwoStep(u.ID, secret); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "uri": auth.TOTPURI("CoffeeTalk", totpAccount(u.Username), secret)})
}

// handleTwoStepConfirm switches two-step sign-in on with the first code, and hands back the
// recovery codes (shown once).
func (s *Server) handleTwoStepConfirm(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Code string `json:"code"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := "user:" + strings.ToLower(u.Username)
	if s.limiter.Blocked(key) {
		writeErr(w, http.StatusTooManyRequests, "too many wrong tries; wait 15 minutes")
		return
	}
	ts, err := s.St.GetTwoStep(u.ID)
	if err != nil || ts.Secret == "" || ts.On {
		writeErr(w, http.StatusConflict, "start setting up two-step sign-in again")
		return
	}
	step, good := auth.CheckTOTP(ts.Secret, in.Code, time.Now(), ts.LastStep)
	if !good || !s.St.UseTOTPStep(u.ID, step) {
		s.limiter.Fail(key)
		writeErr(w, http.StatusBadRequest, "that code isn't right; check the time on your phone and try the newest code")
		return
	}
	codes := auth.NewRecoveryCodes(recoveryCount)
	if err := s.St.TurnOnTwoStep(u.ID, codes); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

func (s *Server) handleTwoStepOff(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.twoStepRequired(u) {
		writeErr(w, http.StatusBadRequest, "the admin requires two-step sign-in for your account")
		return
	}
	if !s.checkOwnPassword(w, u, in.Password) {
		return
	}
	if err := s.St.TurnOffTwoStep(u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w)
}

func (s *Server) handleNewRecoveryCodes(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !u.TwoStep {
		writeErr(w, http.StatusBadRequest, "two-step sign-in isn't on")
		return
	}
	if !s.checkOwnPassword(w, u, in.Password) {
		return
	}
	codes := auth.NewRecoveryCodes(recoveryCount)
	if err := s.St.ReplaceRecoveryCodes(u.ID, codes); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

// handleMySignIns lists the account's own recent sign-in attempts.
func (s *Server) handleMySignIns(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.SignInEvents(u.ID, 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleSignIns lists everyone's recent sign-in attempts, for admins, with the failures in the
// last day.
func (s *Server) handleSignIns(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.SignInEvents(0, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": list, "failedToday": s.St.FailedSignIns(time.Now().Add(-24 * time.Hour).Unix())})
}
