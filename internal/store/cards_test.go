// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"errors"
	"testing"
)

// Cards saved before an account has keys get locked at the next sign-in, and locked cards can't be
// read or overwritten.
func TestCardsAreLocked(t *testing.T) {
	st, _ := vaultStore(t)
	ann, err := st.CreateUser("ann", "", "hash", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCards(ann.ID, &Cards{Own: []Card{{ID: "own-1", Text: "private idea"}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UnlockWithPassword(ann.ID, "ann-password"); err != nil {
		t.Fatal(err)
	}
	var raw string
	_ = st.DB.QueryRow(`SELECT data FROM cards`).Scan(&raw)
	if !isEncrypted(raw) {
		t.Fatalf("still plain: %q", raw)
	}
	if c, err := st.GetCards(ann.ID); err != nil || c.Own[0].Text != "private idea" {
		t.Fatalf("%+v %v", c, err)
	}
	st.keys.forget(ann.ID)
	if _, err := st.GetCards(ann.ID); !errors.Is(err, ErrCardsLocked) {
		t.Fatalf("reading locked cards: %v", err)
	}
	if err := st.SaveCards(ann.ID, &Cards{}); !errors.Is(err, ErrCardsLocked) {
		t.Fatalf("overwriting locked cards: %v", err)
	}
	// After a reset nobody can open them, so they go.
	if _, err := st.ResetPassword(ann.ID, "newhash", "new-password"); err != nil {
		t.Fatal(err)
	}
	if err := st.UnlockWithPassword(ann.ID, "new-password"); err != nil {
		t.Fatal(err)
	}
	if c, err := st.GetCards(ann.ID); c != nil || err != nil {
		t.Fatalf("after a reset: %+v %v", c, err)
	}
}
