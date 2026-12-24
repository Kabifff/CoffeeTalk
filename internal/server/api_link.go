// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"crypto/rand"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/auth"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Linking the phone app (and, through it, the watch) to an account on this computer. Signed in
// on the computer, the person asks for a link code: it shows as a QR code and as ten letters to
// type. The phone trades the code for a sign-in of its own (listed under Account → Signed-in
// devices, where it can be signed out), plus this computer's addresses at home and away. The phone
// then uses the same account, chats, models and tools as the computer; nothing is kept on the phone.

const linkTTL = 10 * time.Minute

// The letters in link codes: no 0/O, 1/I/L or U, so they're easy to read and type.
const linkAlphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"

type linkCode struct {
	userID  int64
	expires time.Time
}

type linkCodes struct {
	mu    sync.Mutex
	codes map[string]linkCode
}

func newLinkCode() string {
	b := make([]byte, 10)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(linkAlphabet))))
		b[i] = linkAlphabet[n.Int64()]
	}
	return string(b)
}

// normalizeCode accepts a code as typed: any case, with or without the dash and spaces.
func normalizeCode(c string) string {
	c = strings.ToUpper(c)
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(linkAlphabet, r) {
			return r
		}
		return -1
	}, c)
}

// linkAddress is one way to reach this computer.
type linkAddress struct {
	Kind string `json:"kind"` // wifi, tailscale, cloudflare
	URL  string `json:"url"`
}

// addresses lists the ways phones can reach this computer right now, nearest first: home Wi-Fi
// (fastest), then Tailscale, then Cloudflare.
func (s *Server) addresses() []linkAddress {
	out := []linkAddress{}
	if s.Remote == nil {
		return out
	}
	st := s.Remote.Status()
	if st.LAN.Enabled {
		for _, u := range st.LAN.URLs {
			out = append(out, linkAddress{"wifi", strings.TrimRight(u, "/") + "/"})
		}
	}
	if st.Tailscale.Enabled && st.Tailscale.State == "Running" && st.Tailscale.URL != "" {
		out = append(out, linkAddress{"tailscale", strings.TrimRight(st.Tailscale.URL, "/") + "/"})
		// With https on, the http address comes after it: phones set up with it try https first,
		// and older ones still reach the computer.
		if st.Tailscale.PlainURL != "" {
			out = append(out, linkAddress{"tailscale-http", strings.TrimRight(st.Tailscale.PlainURL, "/") + "/"})
		}
	}
	if st.Cloudflare.Enabled && st.Cloudflare.PublicURL != "" && st.Cloudflare.State == "Running" {
		out = append(out, linkAddress{"cloudflare", strings.TrimRight(st.Cloudflare.PublicURL, "/") + "/"})
	}
	return out
}

func computerName() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "My computer"
}

// handleNewLink makes a link code for the signed-in person.
func (s *Server) handleNewLink(w http.ResponseWriter, r *http.Request, u *store.User) {
	code := newLinkCode()
	exp := time.Now().Add(linkTTL)
	s.links.mu.Lock()
	if s.links.codes == nil {
		s.links.codes = map[string]linkCode{}
	}
	for c, l := range s.links.codes { // tidy expired ones
		if time.Now().After(l.expires) {
			delete(s.links.codes, c)
		}
	}
	s.links.codes[code] = linkCode{userID: u.ID, expires: exp}
	s.links.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"code":      code[:5] + "-" + code[5:],
		"expires":   exp.Unix(),
		"computer":  computerName(),
		"addresses": s.addresses(),
	})
}

// handleRedeemLink trades a link code for a sign-in for the phone. No sign-in needed: the code is
// the proof, and guesses are limited like passwords.
func (s *Server) handleRedeemLink(w http.ResponseWriter, r *http.Request) {
	ip := "ip:" + clientIP(r)
	if s.limiter.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many tries; wait 15 minutes")
		return
	}
	var in struct {
		Code   string `json:"code"`
		Device string `json:"device"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	code := normalizeCode(in.Code)
	s.links.mu.Lock()
	l, found := s.links.codes[code]
	if found {
		delete(s.links.codes, code) // each code works once
	}
	s.links.mu.Unlock()
	if !found || time.Now().After(l.expires) {
		s.limiter.Fail(ip)
		writeErr(w, http.StatusUnauthorized, "that code didn't work: it may have expired (codes last 10 minutes and work once). Make a new one on the computer")
		return
	}
	u, err := s.St.UserByID(l.userID)
	if err != nil || u.Disabled {
		writeErr(w, http.StatusForbidden, "that account is turned off")
		return
	}
	device := strings.TrimSpace(in.Device)
	if device == "" {
		device = "phone"
	}
	if r := []rune(device); len(r) > 50 {
		device = string(r[:50])
	}
	tok := auth.NewToken("kps_")
	if err := s.St.CreateSession(auth.HashToken(tok), u.ID, "Phone app: "+device, sessionTTL); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.St.UnlockWithSession(u.ID, auth.HashToken(tok), tok)
	s.hub.send([]int64{u.ID}, syncEvent{Type: "linked", Text: device})
	writeJSON(w, http.StatusOK, map[string]any{
		"token":     tok,
		"user":      u,
		"computer":  computerName(),
		"addresses": s.addresses(),
	})
}

// handleLinkInfo tells a linked phone who it's signed in as and how to reach this computer now
// (a Cloudflare quick address changes every time CoffeeTalk starts).
func (s *Server) handleLinkInfo(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "computer": computerName(), "addresses": s.addresses()})
}
