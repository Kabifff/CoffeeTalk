// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/auth"
)

type loginAnswer struct {
	TwoStep       bool     `json:"twoStep"`
	Setup         bool     `json:"setup"`
	Ticket        string   `json:"ticket"`
	Secret        string   `json:"secret"`
	URI           string   `json:"uri"`
	Token         string   `json:"token"`
	RecoveryCodes []string `json:"recoveryCodes"`
	Error         string   `json:"error"`
}

func code(t *testing.T, secret string, ahead int64) string {
	c, err := auth.TOTPCode(secret, auth.TOTPStep(time.Now())+ahead)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTwoStepSignIn(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	pw := "coffee-and-radio"
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": pw}, nil)

	// Turning it on needs the password, then a code from the app.
	if st := admin.do("POST", "/api/me/two-step/start", map[string]string{"password": "wrong-password"}, nil); st != 403 {
		t.Fatalf("started with a wrong password: %d", st)
	}
	var started loginAnswer
	admin.do("POST", "/api/me/two-step/start", map[string]string{"password": pw}, &started)
	if started.Secret == "" || started.URI == "" {
		t.Fatalf("start: %+v", started)
	}
	if st := admin.do("POST", "/api/me/two-step/confirm", map[string]string{"code": "000000"}, nil); st != 400 && code(t, started.Secret, 0) != "000000" {
		t.Fatalf("a wrong first code switched it on: %d", st)
	}
	var on loginAnswer
	admin.do("POST", "/api/me/two-step/confirm", map[string]string{"code": code(t, started.Secret, 0)}, &on)
	if len(on.RecoveryCodes) != 10 {
		t.Fatalf("recovery codes: %+v", on)
	}

	// Signing in now asks for a code, and gives no session until it's right.
	phone := h.client()
	var first loginAnswer
	phone.do("POST", "/api/login", map[string]string{"username": "chris", "password": pw}, &first)
	if !first.TwoStep || first.Setup || first.Ticket == "" || first.Token != "" {
		t.Fatalf("login: %+v", first)
	}
	if st := phone.do("GET", "/api/me", nil, nil); st != 401 {
		t.Fatalf("signed in before the code: %d", st)
	}
	if st := phone.do("POST", "/api/login/code", map[string]string{"ticket": first.Ticket, "code": "12345"}, nil); st != 401 {
		t.Fatalf("a wrong code: %d", st)
	}
	// The code used to switch it on can't be used again; the next one can.
	if st := phone.do("POST", "/api/login/code", map[string]string{"ticket": first.Ticket, "code": code(t, started.Secret, 0)}, nil); st != 401 {
		t.Fatalf("a used code worked again: %d", st)
	}
	next := code(t, started.Secret, 1)
	var done loginAnswer
	if st := phone.do("POST", "/api/login/code", map[string]string{"ticket": first.Ticket, "code": next}, &done); st != 200 || done.Token == "" {
		t.Fatalf("the right code: %d %+v", st, done)
	}
	if st := phone.do("GET", "/api/me", nil, nil); st != 200 {
		t.Fatalf("not signed in after the code: %d", st)
	}
	// A ticket works once.
	if st := phone.do("POST", "/api/login/code", map[string]string{"ticket": first.Ticket, "code": next}, nil); st != 401 {
		t.Fatalf("a ticket worked twice: %d", st)
	}

	// A recovery code works once, typed any old way.
	laptop := h.client()
	var again loginAnswer
	laptop.do("POST", "/api/login", map[string]string{"username": "chris", "password": pw}, &again)
	rc := on.RecoveryCodes[3]
	if st := laptop.do("POST", "/api/login/code", map[string]string{"ticket": again.Ticket, "code": " " + rc + " "}, nil); st != 200 {
		t.Fatalf("recovery code: %d", st)
	}
	tablet := h.client()
	var third loginAnswer
	tablet.do("POST", "/api/login", map[string]string{"username": "chris", "password": pw}, &third)
	if st := tablet.do("POST", "/api/login/code", map[string]string{"ticket": third.Ticket, "code": rc}, nil); st != 401 {
		t.Fatalf("a used recovery code worked again: %d", st)
	}
	var status struct {
		On           bool `json:"on"`
		RecoveryLeft int  `json:"recoveryLeft"`
	}
	admin.do("GET", "/api/me/two-step", nil, &status)
	if !status.On || status.RecoveryLeft != 9 {
		t.Fatalf("status: %+v", status)
	}

	// Five wrong codes and the ticket is gone, even for the right code.
	var fourth loginAnswer
	tablet.do("POST", "/api/login", map[string]string{"username": "chris", "password": pw}, &fourth)
	for i := 0; i < ticketMaxTries; i++ {
		tablet.do("POST", "/api/login/code", map[string]string{"ticket": fourth.Ticket, "code": "99999"}, nil)
	}
	if st := tablet.do("POST", "/api/login/code", map[string]string{"ticket": fourth.Ticket, "code": code(t, started.Secret, 0)}, nil); st == 200 {
		t.Fatal("the ticket survived five wrong codes")
	}
	// By now this name has had more than 8 wrong tries in 15 minutes: even the right password is
	// turned away for a while.
	if st := h.client().do("POST", "/api/login", map[string]string{"username": "chris", "password": pw}, nil); st != 429 {
		t.Fatalf("not locked out after many wrong codes: %d", st)
	}
	h.srv.limiter.Reset("user:chris", "ip:127.0.0.1")

	// The sign-ins show up for the account and for admins.
	var mine []struct {
		OK   bool   `json:"ok"`
		What string `json:"what"`
	}
	admin.do("GET", "/api/me/sign-ins", nil, &mine)
	var oks, fails int
	for _, e := range mine {
		if e.OK {
			oks++
		} else {
			fails++
		}
	}
	if oks < 2 || fails < 3 {
		t.Fatalf("sign-ins: %+v", mine)
	}
	var all struct {
		FailedToday int `json:"failedToday"`
	}
	admin.do("GET", "/api/admin/sign-ins", nil, &all)
	if all.FailedToday < 3 {
		t.Fatalf("admin view: %+v", all)
	}

	// Turning it off needs the password.
	if st := admin.do("POST", "/api/me/two-step/off", map[string]string{"password": "nope-nope-nope"}, nil); st != 403 {
		t.Fatalf("turned off with a wrong password: %d", st)
	}
	admin.do("POST", "/api/me/two-step/off", map[string]string{"password": pw}, nil)
	var plain loginAnswer
	h.client().do("POST", "/api/login", map[string]string{"username": "chris", "password": pw}, &plain)
	if plain.TwoStep || plain.Token == "" {
		t.Fatalf("still asks for a code after turning it off: %+v", plain)
	}
}

// When the admin requires it, an account without it sets it up while signing in, can't turn it
// off, and an admin can reset it for someone who lost their phone.
func TestTwoStepRequired(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	var amy struct {
		ID int64 `json:"id"`
	}
	admin.do("POST", "/api/admin/users", map[string]any{"username": "amy", "password": "pancakes-and-jam"}, &amy)
	admin.do("PUT", "/api/admin/settings", map[string]string{"accounts.twoStep": "all"}, nil)

	phone := h.client()
	var first loginAnswer
	phone.do("POST", "/api/login", map[string]string{"username": "amy", "password": "pancakes-and-jam"}, &first)
	if !first.TwoStep || !first.Setup || first.Secret == "" || first.Token != "" {
		t.Fatalf("required setup: %+v", first)
	}
	if _, ok := auth.CheckTOTP(first.Secret, "abc-defg", time.Now(), 0); ok {
		t.Fatal("check")
	}
	// A recovery code can't stand in for setting it up.
	if st := phone.do("POST", "/api/login/code", map[string]string{"ticket": first.Ticket, "code": "k7xm-3qpd"}, nil); st != 401 {
		t.Fatalf("setup skipped with a recovery code: %d", st)
	}
	var done loginAnswer
	phone.do("POST", "/api/login/code", map[string]string{"ticket": first.Ticket, "code": code(t, first.Secret, 0)}, &done)
	if done.Token == "" || len(done.RecoveryCodes) != 10 {
		t.Fatalf("setup sign-in: %+v", done)
	}
	if st := phone.do("POST", "/api/me/two-step/off", map[string]string{"password": "pancakes-and-jam"}, nil); st != 400 {
		t.Fatalf("turned off while required: %d", st)
	}

	// Lost phone: the admin turns it off, and the next sign-in sets it up again.
	admin.do("PATCH", "/api/admin/users/"+strconv.FormatInt(amy.ID, 10), map[string]any{"twoStep": false}, nil)
	var again loginAnswer
	h.client().do("POST", "/api/login", map[string]string{"username": "amy", "password": "pancakes-and-jam"}, &again)
	if !again.Setup || again.Secret == first.Secret {
		t.Fatalf("after reset: %+v", again)
	}
}

// The Cloudflare address header only counts when the request comes from this computer, where
// cloudflared runs. Otherwise anyone could change it on every try to dodge the limit.
func TestClientIPIgnoresMadeUpCloudflareHeader(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.RemoteAddr = "192.168.1.50:51000"
	r.Header.Set("Cf-Connecting-Ip", "203.0.113.9")
	if got := clientIP(r); got != "192.168.1.50" {
		t.Errorf("from the network: %q", got)
	}
	r.RemoteAddr = "127.0.0.1:51000"
	if got := clientIP(r); got != "203.0.113.9" {
		t.Errorf("through the tunnel: %q", got)
	}
}
