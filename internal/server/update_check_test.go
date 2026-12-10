// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/update"
)

// "Check now" from a phone that goes quiet mid-check (screen off, another app) still finishes
// the check, instead of leaving "context canceled" for everyone to see.
func TestUpdateCheckOutlivesTheRequest(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond) // GitHub taking a moment
		fmt.Fprint(w, `{"tag_name":"v9.9.9","html_url":"https://example.com/r","body":"New things","assets":[
			{"name":"CoffeeTalk-Portable-9.9.9-win-x64.zip","browser_download_url":"https://example.com/zip","size":10,"digest":"sha256:00"}]}`)
	}))
	defer gh.Close()
	old := update.API
	update.API = gh.URL + "/latest"
	defer func() { update.API = old }()

	h := newHarness(t)
	h.srv.Update = update.New(config.Options{DataDir: h.dir}, h.st)
	h.srv.Update.Kind = update.KindPortable
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", h.ts.URL+"/api/update/check", nil)
	req.Header.Set("X-Kaffeprat", "1")
	if _, err := admin.c.Do(req); err == nil {
		t.Fatal("the phone was meant to give up before GitHub answered")
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.srv.Update.Status().State == "checking" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	st := h.srv.Update.Status()
	if st.State == "error" || st.Latest == nil || st.Latest.Version != "9.9.9" {
		t.Fatalf("check didn't finish: state %q, error %q, latest %+v", st.State, st.Error, st.Latest)
	}
}
