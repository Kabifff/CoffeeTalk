// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/config"
)

// Checking again (by hand, or every few hours) doesn't forget an update that's already
// downloaded or on its way.
func TestCheckKeepsAReadyUpdate(t *testing.T) {
	tag := "v99.0.0"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": []any{}})
	}))
	defer ts.Close()
	old := API
	API = ts.URL + "/latest"
	defer func() { API = old }()
	m := New(config.Options{DataDir: t.TempDir()}, &memSettings{m: map[string]string{}})
	for _, state := range []string{"ready", "downloading", "installing"} {
		m.set(func(s *Status) { s.State = state; s.Latest = &Release{Version: "99.0.0"} })
		if st, err := m.Check(context.Background()); err != nil || st.State != state {
			t.Fatalf("%s became %q (%v)", state, st.State, err)
		}
	}
	// A newer one still than the one downloaded is offered.
	tag = "v99.1.0"
	m.set(func(s *Status) { s.State = "ready"; s.Latest = &Release{Version: "99.0.0"} })
	if st, err := m.Check(context.Background()); err != nil || st.State != "idle" || st.Latest.Version != "99.1.0" {
		t.Fatalf("%+v, %v", st, err)
	}
}
