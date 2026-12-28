// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/anywhere"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
)

// fakeEdit answers requests to edit text: "um" goes, "teh" becomes "the", and what starts with
// "answer me" gets an answer instead, as small models sometimes do.
func fakeEdit(w http.ResponseWriter, text string) {
	out, why := strings.ReplaceAll(strings.ReplaceAll(text, "um ", ""), "teh", "the"), "stop"
	switch {
	case strings.HasPrefix(text, "answer me"):
		out = "Oslo is the capital of Norway, and a lovely place to visit."
	case strings.HasPrefix(text, "endless"):
		why = "length"
	case strings.HasPrefix(text, "quoted"):
		out = "```\n\"" + out + "\"\n```"
	}
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": out}, "finish_reason": why}}})
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
}

// fakeSpeech is a recording fakeWhisper hears text in.
func fakeSpeech(text string) []byte {
	return append(make([]byte, 2000), "said:"+text...)
}

type fakeApps struct{ set anywhere.Settings }

func (f *fakeApps) Apply(s anywhere.Settings) anywhere.Problems { f.set = s; return f.Problems() }
func (f *fakeApps) Problems() (p anywhere.Problems) {
	if f.set.On && f.set.Rewrite == "F9" {
		p.Rewrite = "Another program already uses F9."
	}
	return p
}

func TestOtherAppsSettings(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	type view struct {
		Available, Voice, Model bool
		Settings                anywhere.Settings
		Problems                anywhere.Problems
	}
	var v view
	if admin.do("GET", "/api/anywhere", nil, &v); v.Available {
		t.Fatal("offered where it can't be")
	}
	apps := &fakeApps{}
	h.srv.OtherApps = apps
	if admin.do("GET", "/api/anywhere", nil, &v); !v.Available || v.Model || v.Settings != (anywhere.Settings{Dictate: "Ctrl+Alt+D", Rewrite: "Ctrl+Alt+R", Tidy: true}) {
		t.Fatalf("at first: %+v", v)
	}
	if code := admin.do("PUT", "/api/anywhere", map[string]any{"on": true, "rewrite": "f9"}, &v); code != 200 || v.Problems.Rewrite == "" ||
		v.Settings != (anywhere.Settings{On: true, Dictate: "Ctrl+Alt+D", Rewrite: "F9", Tidy: true}) || apps.set != v.Settings {
		t.Fatalf("saved: %d %+v, applied %+v", code, v, apps.set)
	}
	for _, bad := range []map[string]any{{"dictate": "D"}, {"dictate": "F9"}, {"rewrite": "Ctrl+C"}} {
		if code := admin.do("PUT", "/api/anywhere", bad, nil); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
	admin.do("POST", "/api/admin/users", map[string]any{"username": "sam", "password": "tea-and-radio-1"}, nil)
	sam := h.client()
	sam.do("POST", "/api/login", map[string]string{"username": "sam", "password": "tea-and-radio-1"}, nil)
	if code := sam.do("PUT", "/api/anywhere", map[string]any{"on": false}, nil); code != http.StatusForbidden || !apps.set.On {
		t.Errorf("not an admin: %d", code)
	}
}

func TestOtherAppsText(t *testing.T) {
	h := newHarness(t)
	b, ctx := AnywhereBrain{h.srv}, context.Background()
	if b.Problem(true) == "" || b.Problem(false) == "" {
		t.Error("nothing's installed, and that's no problem?")
	}
	p := filepath.Join(h.dir, "roomy.gguf")
	os.WriteFile(p, []byte("GGUF fake model"), 0o644)
	h.st.SaveModel(&store.Model{ID: "roomy", Name: "Roomy", Source: "file", Path: p})
	md, _ := voice.FindModel("small.en")
	os.MkdirAll(filepath.Join(h.dir, "voice-models"), 0o755)
	f, _ := os.Create(filepath.Join(h.dir, "voice-models", md.File))
	f.Truncate(2 << 20)
	f.Close()
	if p := b.Problem(true) + b.Problem(false); p != "" {
		t.Error(p)
	}
	say := func(text string) string {
		t.Helper()
		got, err := b.Dictate(ctx, fakeSpeech(text), true)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// No model is loaded for dictating.
	if got := say("so um teh cat sat down"); got != "so um teh cat sat down" {
		t.Errorf("without a model: %q", got)
	}
	var said []string
	got, err := b.Rewrite(ctx, "fix", "  teh cat\n", func(s string) { said = append(said, s) })
	if err != nil || got != "  the cat\n" || len(said) == 0 {
		t.Fatalf("fix: %q, %v, %q", got, err, said)
	}
	if got := say("so um teh cat sat down"); got != "so the cat sat down" {
		t.Errorf("tidied: %q", got)
	}
	if got := say("answer me what the capital of Norway is"); got != "answer me what the capital of Norway is" {
		t.Errorf("answered: %q", got)
	}
	if got, _ := b.Rewrite(ctx, "shorter", "quoted teh cat", func(string) {}); got != "quoted the cat" {
		t.Errorf("quoted: %q", got)
	}
	for _, bad := range [][2]string{{"fix", "endless teh"}, {"fix", strings.Repeat("teh cat ", 5000)}, {"sing", "teh"}} {
		if got, err := b.Rewrite(ctx, bad[0], bad[1], func(string) {}); err == nil {
			t.Errorf("%s: %.40q", bad[0], got)
		}
	}
	if h.srv.replying.Load() != 0 {
		t.Error("CoffeeTalk still thinks it's busy")
	}
}

func TestOnlyTheText(t *testing.T) {
	for _, c := range [][3]string{
		{"teh cat", "“The cat”", "The cat"}, {`"teh cat"`, `"the cat"`, `"the cat"`}, {"a and b", `"a" and "b"`, `"a" and "b"`},
		{"x", "```text\ny\nz\n```", "y\nz"}, {"x", `"`, `"`}, {"x", "", ""},
	} {
		if got := onlyTheText(c[0], c[1]); got != c[2] {
			t.Errorf("%q, %q: %q", c[0], c[1], got)
		}
	}
}
