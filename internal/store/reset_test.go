// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Some letters change length when they change case; the preview must neither crash nor cut a
// letter in half.
func TestSnippetWithUnusualLetters(t *testing.T) {
	text := strings.Repeat("İ", 200) + " Kaffe på fjellet ☕ " + strings.Repeat("ø", 300)
	got := snippet(text, "kaffe PÅ")
	if !strings.Contains(got, "Kaffe på fjellet") || !utf8.ValidString(got) {
		t.Fatalf("got %q", got)
	}
	if got := snippet("kort", "ikke der"); got != "kort" {
		t.Fatalf("got %q", got)
	}
}

// A reset that can't be finished changes nothing: the old password and chats still work.
func TestResetIsAllOrNothing(t *testing.T) {
	st, _ := vaultStore(t)
	ann := mustUser(t, st, "ann")
	if err := st.UnlockWithPassword(ann.ID, "ann-password"); err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateChat(ann.ID, "Secret plans", "m", "", "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	st.keys.forget(ann.ID)
	if _, err := st.DB.Exec(`CREATE TRIGGER broken BEFORE UPDATE OF pw_hash ON users BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ResetPassword(ann.ID, "newhash", "new-password"); err == nil {
		t.Fatal("the failure wasn't reported")
	}
	if _, err := st.DB.Exec(`DROP TRIGGER broken`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM chats WHERE id=?`, c.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the chat is gone after a failed reset (%d, %v)", n, err)
	}
	if err := st.UnlockWithPassword(ann.ID, "ann-password"); err != nil {
		t.Fatalf("the old password stopped working: %v", err)
	}
	st.keys.forget(ann.ID)
	if removed, err := st.ResetPassword(ann.ID, "newhash", "new-password"); err != nil || removed != 1 {
		t.Fatalf("reset: %d, %v", removed, err)
	}
	if err := st.UnlockWithPassword(ann.ID, "new-password"); err != nil {
		t.Fatal(err)
	}
}

// With the database unreadable, CoffeeTalk mustn't look like a new install that anyone may set up.
func TestCountUsersWhenTheDatabaseFails(t *testing.T) {
	st, _ := vaultStore(t)
	st.DB.Close()
	if st.CountUsers() == 0 {
		t.Fatal("a broken database looks like a new install")
	}
}
