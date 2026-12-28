// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/auth"
	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

var userColors = []string{"#3F7350", "#B0602A", "#35708A", "#A4476A", "#7A4F7E", "#2F7470", "#B0442F", "#66742F", "#8A6A1C", "#6F5B8E"}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	out := map[string]any{
		"name":          config.AppName,
		"version":       config.Version,
		"boot":          s.started,
		"setupNeeded":   s.St.CountUsers() == 0,
		"setupAllowed":  IsLocal(r),
		"signupAllowed": s.St.GetSetting("accounts.signup", "") == "1",
		"mobile":        s.Opts.Mobile,
		"portable":      s.Opts.Portable,
		"chooseFolders": s.chooseFolders() && IsLocal(r), // the portable version's first run
		"local":         IsLocal(r),
		"user":          u,
		"otherApps":     s.OtherApps != nil, // the Windows app: dictating in other programs
	}
	writeJSON(w, http.StatusOK, out)
}

type credentials struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
	Device      string `json:"device"`
}

// handleSetup creates the first (admin) account. Only allowed from this computer.
func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.St.CountUsers() > 0 {
		writeErr(w, http.StatusConflict, "CoffeeTalk is already set up")
		return
	}
	if !IsLocal(r) {
		writeErr(w, http.StatusForbidden, "finish setup on the computer running CoffeeTalk")
		return
	}
	if !fromCoffeeTalk(r) {
		writeErr(w, http.StatusForbidden, "this request didn't come from CoffeeTalk's own page")
		return
	}
	var c credentials
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := s.createUser(c, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	go s.forgetFirstRunCopy()
	_ = s.St.UnlockWithPassword(u.ID, c.Password)
	s.startSession(w, r, u, c.Device)
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	if s.St.GetSetting("accounts.signup", "") != "1" || s.St.CountUsers() == 0 {
		writeErr(w, http.StatusForbidden, "ask the admin to make you an account")
		return
	}
	ip := "ip:" + clientIP(r)
	if s.limiter.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many tries; wait 15 minutes")
		return
	}
	var c credentials
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.limiter.Fail(ip) // count sign-ups too, so nobody can mass-create accounts
	u, err := s.createUser(c, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.twoStepRequired(u) {
		s.askForCode(w, u, c.Password, c.Device)
		return
	}
	s.startSession(w, r, u, c.Device)
}

func (s *Server) createUser(c credentials, admin bool) (*store.User, error) {
	c.Username = strings.TrimSpace(c.Username)
	if err := auth.CheckUsername(c.Username); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(c.Password)
	if err != nil {
		return nil, err
	}
	color := userColors[s.St.CountUsers()%len(userColors)]
	u, err := s.St.CreateUser(c.Username, strings.TrimSpace(c.DisplayName), hash, admin, color)
	if err != nil {
		return nil, err
	}
	// The account's encryption keys, locked with its password.
	if err := s.St.SetUpKeys(u.ID, c.Password); err != nil {
		_ = s.St.DeleteUser(u.ID)
		return nil, err
	}
	return u, nil
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip, name := "ip:"+clientIP(r), "user:"+strings.ToLower(strings.TrimSpace(c.Username))
	if s.limiter.Blocked(ip, name) {
		s.St.LogSignIn(store.SignInEvent{Username: strings.TrimSpace(c.Username), IP: clientIP(r), What: "blocked"})
		writeErr(w, http.StatusTooManyRequests, "too many wrong tries; wait 15 minutes and try again")
		return
	}
	u, err := s.St.UserByName(c.Username)
	if err != nil {
		auth.CheckDummy(c.Password)
		s.limiter.Fail(ip, name)
		s.St.LogSignIn(store.SignInEvent{Username: strings.TrimSpace(c.Username), IP: clientIP(r), What: "password"})
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	if !auth.CheckPassword(c.Password, u.PwHash) {
		s.limiter.Fail(ip, name)
		s.St.LogSignIn(store.SignInEvent{UserID: u.ID, Username: u.Username, IP: clientIP(r), What: "password"})
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	if u.Disabled {
		writeErr(w, http.StatusForbidden, "this account is turned off; ask the admin")
		return
	}
	if u.TwoStep || s.twoStepRequired(u) {
		// The password was right; the wrong tries against this name are only forgotten once the
		// code is right too.
		s.askForCode(w, u, c.Password, c.Device)
		return
	}
	s.limiter.Reset(name)
	s.St.LogSignIn(store.SignInEvent{UserID: u.ID, Username: u.Username, IP: clientIP(r), OK: true, What: "password"})
	// Opens the account's keys (and on the first sign-in since encryption arrived, makes them and
	// encrypts the chats saved before).
	if err := s.St.UnlockWithPassword(u.ID, c.Password); err != nil {
		log.Printf("opening %s's keys: %v", u.Username, err)
	}
	s.startSession(w, r, u, c.Device)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *store.User, device string) {
	s.startSessionWith(w, r, u, device, nil)
}

// startSessionWith starts a session, adding extra to the answer (like new recovery codes).
func (s *Server) startSessionWith(w http.ResponseWriter, r *http.Request, u *store.User, device string, extra map[string]any) {
	tok := auth.NewToken("kps_")
	if device == "" {
		device = deviceLabel(r)
	}
	if len(device) > 80 {
		device = device[:80]
	}
	if err := s.St.CreateSession(auth.HashToken(tok), u.ID, device, sessionTTL); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.St.UnlockWithSession(u.ID, auth.HashToken(tok), tok) // the device's own copy of the account key
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true, Secure: isSecure(r),
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds())})
	out := map[string]any{"user": u, "token": tok}
	for k, v := range extra {
		out[k] = v
	}
	writeJSON(w, http.StatusOK, out)
}

func deviceLabel(r *http.Request) string {
	ua := r.UserAgent()
	switch {
	case strings.Contains(ua, "KaffepratAndroid"):
		return "Android app"
	case strings.Contains(ua, "KaffepratDesktop"):
		return "Desktop app"
	case strings.Contains(ua, "Android"):
		return "Android browser"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		return "iPhone/iPad browser"
	case strings.Contains(ua, "Windows"):
		return "Windows browser"
	case strings.Contains(ua, "Mac OS"):
		return "Mac browser"
	}
	return "Browser"
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if h := currentSession(r); h != "" {
		s.St.DeleteSession(h)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: isSecure(r), SameSite: http.SameSiteLaxMode})
	ok(w)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		DisplayName string `json:"displayName"`
		Color       string `json:"color"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if n := strings.TrimSpace(in.DisplayName); n != "" && len(n) <= 60 {
		u.DisplayName = n
	}
	if len(in.Color) == 7 && in.Color[0] == '#' {
		u.Color = in.Color
	}
	if err := s.St.UpdateProfile(u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Old string `json:"old"`
		New string `json:"new"`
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
	if !auth.CheckPassword(in.Old, u.PwHash) {
		s.limiter.Fail(key)
		writeErr(w, http.StatusUnauthorized, "your current password is wrong")
		return
	}
	hash, err := auth.HashPassword(in.New)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.St.UnlockWithPassword(u.ID, in.Old)
	if err := s.St.ChangePassword(u.ID, hash, in.New); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.St.DeleteUserSessions(u.ID, currentSession(r))
	ok(w)
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListSessions(u.ID, currentSession(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.St.DeleteSessionByPrefix(u.ID, r.PathValue("id")); err != nil && !errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusInternalServerError, "couldn't sign that device out: "+err.Error())
		return
	}
	ok(w)
}

func (s *Server) handleKeys(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListAPIKeys(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Name      string `json:"name"`
		Scope     string `json:"scope"`     // models, read or full (full when left out, as before permissions)
		ExpiresAt int64  `json:"expiresAt"` // Unix seconds; 0: never
	}
	_ = readJSON(r, &in)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = "My key"
	}
	if len([]rune(in.Name)) > 80 {
		writeErr(w, http.StatusBadRequest, "that name is too long")
		return
	}
	if in.Scope == "" {
		in.Scope = store.ScopeFull
	}
	if !store.ValidScope(in.Scope) {
		writeErr(w, http.StatusBadRequest, "permission must be models, read or full")
		return
	}
	if in.ExpiresAt != 0 && in.ExpiresAt <= time.Now().Unix() {
		writeErr(w, http.StatusBadRequest, "that expiry date has passed")
		return
	}
	tok := auth.NewToken("kp_")
	k, err := s.St.CreateScopedAPIKey(u.ID, in.Name, tok[:9]+"…", auth.HashToken(tok), in.Scope, in.ExpiresAt)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.St.UnlockWithAPIKey(u.ID, auth.HashToken(tok), tok)
	writeJSON(w, http.StatusOK, map[string]any{"key": k, "secret": tok})
}

// handleUpdateKey renames a key, or changes its permission or expiry date.
func (s *Server) handleUpdateKey(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Name      *string `json:"name"`
		Scope     *string `json:"scope"`
		ExpiresAt *int64  `json:"expiresAt"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	keys, _ := s.St.ListAPIKeys(u.ID)
	var k *store.APIKey
	for i := range keys {
		if keys[i].ID == id {
			k = &keys[i]
		}
	}
	if k == nil {
		writeErr(w, http.StatusNotFound, "key not found")
		return
	}
	if in.Name != nil {
		k.Name = strings.TrimSpace(*in.Name)
	}
	if in.Scope != nil {
		k.Scope = *in.Scope
	}
	if in.ExpiresAt != nil {
		k.ExpiresAt = *in.ExpiresAt
	}
	if k.Name == "" || len([]rune(k.Name)) > 80 {
		writeErr(w, http.StatusBadRequest, "give the key a name of up to 80 characters")
		return
	}
	if err := s.St.UpdateAPIKey(u.ID, id, k.Name, k.Scope, k.ExpiresAt); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, k)
}

func (s *Server) handleDeleteKey(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.St.DeleteAPIKey(u.ID, id); err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't delete that key, so it still works: "+err.Error())
		return
	}
	ok(w)
}

// handlePeople lists other accounts by name, for choosing who to share with.
func (s *Server) handlePeople(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type person struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Color       string `json:"color"`
	}
	out := []person{}
	for _, x := range list {
		if x.ID != u.ID && !x.Disabled {
			out = append(out, person{x.ID, x.Username, x.DisplayName, x.Color})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleHistorySharing(w http.ResponseWriter, r *http.Request, u *store.User) {
	viewers, _ := s.St.HistoryViewers(u.ID)
	owners, _ := s.St.HistoryOwners(u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"sharedWith": viewers, "sharedWithMe": owners})
}

func (s *Server) handleSetHistorySharing(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Viewers []int64 `json:"viewers"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var before []int64
	if old, err := s.St.HistoryViewers(u.ID); err == nil {
		for _, v := range old {
			before = append(before, v.UserID)
		}
	}
	if err := s.St.SetHistoryViewers(u.ID, in.Viewers); err != nil {
		writeErr(w, http.StatusBadRequest, "couldn't save sharing")
		return
	}
	s.syncChats(append(append(before, in.Viewers...), u.ID)...)
	s.handleHistorySharing(w, r, u)
}

// --- admin: accounts ---

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []store.User{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request, admin *store.User) {
	var in struct {
		credentials
		IsAdmin bool `json:"isAdmin"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := s.createUser(in.credentials, in.IsAdmin)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request, admin *store.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.St.UserByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "no such account")
		return
	}
	var in struct {
		DisplayName *string `json:"displayName"`
		IsAdmin     *bool   `json:"isAdmin"`
		Disabled    *bool   `json:"disabled"`
		Password    string  `json:"password"`
		TwoStep     *bool   `json:"twoStep"` // false: turn off two-step sign-in (a lost phone)
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.DisplayName != nil && strings.TrimSpace(*in.DisplayName) != "" {
		u.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	removingAdmin := (in.IsAdmin != nil && !*in.IsAdmin && u.IsAdmin) || (in.Disabled != nil && *in.Disabled && u.IsAdmin)
	if removingAdmin && s.St.CountAdmins() <= 1 {
		writeErr(w, http.StatusBadRequest, "there must always be at least one admin")
		return
	}
	if in.TwoStep != nil && !*in.TwoStep && u.TwoStep {
		if err := s.St.TurnOffTwoStep(u.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		u.TwoStep = false
	}
	if in.IsAdmin != nil {
		u.IsAdmin = *in.IsAdmin
	}
	if in.Disabled != nil {
		u.Disabled = *in.Disabled
	}
	if in.Password != "" {
		hash, err := auth.HashPassword(in.Password)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		removed, err := s.St.ResetPassword(u.ID, hash, in.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if removed > 0 {
			log.Printf("new password for %s: %d chats only they could open were removed", u.Username, removed)
		}
		s.St.DeleteUserSessions(u.ID, "")
	}
	if u.Disabled {
		s.St.DeleteUserSessions(u.ID, "")
	}
	if err := s.St.UpdateUser(u); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request, admin *store.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.St.UserByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "no such account")
		return
	}
	if u.IsAdmin && s.St.CountAdmins() <= 1 {
		writeErr(w, http.StatusBadRequest, "there must always be at least one admin")
		return
	}
	if err := s.St.DeleteUser(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't delete that account: "+err.Error())
		return
	}
	ok(w)
}
