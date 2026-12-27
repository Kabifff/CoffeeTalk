// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestOpeningCards(t *testing.T) {
	h, c := newPerson(t, "chris")
	var got *store.Cards
	if code := c.do("GET", "/api/me/cards", nil, &got); code != 200 || got != nil {
		t.Fatalf("before any change: %d %+v", code, got)
	}
	mine := store.Card{ID: "own-1", Title: " Nets ", Text: "Script tonight's net", Color: "river"}
	put := store.Cards{Change: "sometimes", Count: 99, Tap: "box", Own: []store.Card{mine, mine, {ID: "own-2", Text: "  "}},
		Off: []string{"quiz", "quiz"}, Pins: []string{"own-1", "stars"}}
	if code := c.do("PUT", "/api/me/cards", put, nil); code != 200 {
		t.Fatalf("saving answered %d", code)
	}
	c.do("GET", "/api/me/cards", nil, &got)
	if got == nil || got.Change != "open" || got.Count != 12 || got.Tap != "box" || len(got.Own) != 1 || got.Own[0].Title != "Nets" || len(got.Off) != 1 || len(got.Pins) != 2 {
		t.Fatalf("saved as %+v", got)
	}
	var raw string
	h.st.DB.QueryRow(`SELECT data FROM cards`).Scan(&raw)
	if !strings.HasPrefix(raw, "kpe1:") {
		t.Fatalf("saved unencrypted: %q", raw)
	}

	// Someone else has their own.
	c.do("POST", "/api/admin/users", map[string]any{"username": "ann", "password": "radio-and-coffee"}, nil)
	ann := h.client()
	ann.do("POST", "/api/login", map[string]string{"username": "ann", "password": "radio-and-coffee"}, nil)
	var hers *store.Cards
	if ann.do("GET", "/api/me/cards", nil, &hers); hers != nil {
		t.Fatalf("ann sees %+v", hers)
	}

	// A backup brings them all to an account without any, and only the missing ones to one with some.
	file, _ := c.download("")
	if r := ann.imports(file, ""); r.Cards != (imported{Added: 1}) {
		t.Fatalf("brought back %+v", r.Cards)
	}
	if ann.do("GET", "/api/me/cards", nil, &hers); hers == nil || hers.Tap != "box" || len(hers.Pins) != 2 {
		t.Fatalf("ann got %+v", hers)
	}
	c.do("PUT", "/api/me/cards", store.Cards{Tap: "send", Own: []store.Card{{ID: "own-3", Text: "New"}}}, nil)
	if r := c.imports(file, ""); r.Cards != (imported{Added: 1}) {
		t.Fatalf("brought back %+v", r.Cards)
	}
	if r := c.imports(file, ""); r.Cards != (imported{Kept: 1}) {
		t.Fatalf("the second time %+v", r.Cards)
	}
	got = nil
	if c.do("GET", "/api/me/cards", nil, &got); got.Tap != "send" || len(got.Own) != 2 || got.Own[0].ID != "own-3" {
		t.Fatalf("after bringing back: %+v", got)
	}

	if code := c.do("DELETE", "/api/me/cards", nil, nil); code != http.StatusOK {
		t.Fatalf("starting over answered %d", code)
	}
	got = nil
	if c.do("GET", "/api/me/cards", nil, &got); got != nil {
		t.Fatalf("after starting over: %+v", got)
	}
}
