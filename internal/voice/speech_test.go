// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package voice

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// The test binary plays Piper's web server when KP_FAKE_PIPER is set: /health, and /synthesize
// answering with a WAV header followed by the request it got.
func TestMain(m *testing.M) {
	if os.Getenv("KP_FAKE_PIPER") == "1" {
		fakePiper()
		return
	}
	os.Exit(m.Run())
}

func fakePiper() {
	port := ""
	for i, a := range os.Args {
		if a == "--port" && i+1 < len(os.Args) {
			port = os.Args[i+1]
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"status":"healthy"}`)) })
	mux.HandleFunc("POST /synthesize", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(append([]byte("RIFF....WAVEfmt "+strings.Repeat(" ", 28)), b...))
	})
	_ = http.ListenAndServe("127.0.0.1:"+port, mux)
}

func TestDetectLanguage(t *testing.T) {
	for text, want := range map[string]string{
		"The battery lasts three days on the solar panel, and it is easy to pair.":   "en",
		"La batería dura tres días con el panel solar y es fácil de usar.":           "es",
		"La batterie tient trois jours avec le panneau solaire, et elle est simple.": "fr",
		"Batteriet varer i tre dager på solcellepanelet, og det er lett å bruke.":    "no",
		"Der Akku hält drei Tage mit dem Solarpanel, und es ist einfach.":            "de",
		"OK": "",
	} {
		if got := DetectLanguage(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func newSpeech(t *testing.T) *Speech {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "kp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := NewSpeech(dir, st)
	exe, _ := os.Executable()
	s.Runtime = func(ctx context.Context, command string, args []string) (string, []string, []string, error) {
		if command != "uv" || args[0] != "run" || !strings.Contains(strings.Join(args, " "), PiperPackage) {
			t.Errorf("ran %s %v", command, args)
		}
		return exe, args, []string{"KP_FAKE_PIPER=1"}, nil
	}
	t.Cleanup(s.Stop)
	return s
}

func install(t *testing.T, s *Speech, id string) {
	v, _ := FindSpeechVoice(id)
	os.MkdirAll(s.voicesDir(), 0o755)
	os.WriteFile(s.voicePath(v), make([]byte, 2<<20), 0o644)
	os.WriteFile(s.voicePath(v)+".json", []byte("{}"), 0o644)
}

// Natural voices read text with the voice asked for, or one that speaks the text's language.
func TestSpeak(t *testing.T) {
	s := newSpeech(t)
	ctx := context.Background()
	if _, _, err := s.Speak(ctx, "Hello there, how are you?", "", 1); err == nil || !strings.Contains(err.Error(), "no natural voice") {
		t.Fatalf("with no voices: %v", err)
	}
	if st := s.Status(); st.Ready || !st.Supported || len(st.Voices) != len(SpeechVoices) {
		t.Fatalf("status before: %+v", st)
	}
	install(t, s, "en_US-kristin-medium")
	install(t, s, "no_NO-talesyntese-medium")
	if st := s.Status(); !st.Ready || st.Default != "en_US-kristin-medium" {
		t.Fatalf("status: %+v", st)
	}

	say := func(text, asked string, rate float64) (string, map[string]any) {
		t.Helper()
		wav, id, err := s.Speak(ctx, text, asked, rate)
		if err != nil {
			t.Fatal(err)
		}
		var req map[string]any
		if err := json.Unmarshal(wav[44:], &req); err != nil {
			t.Fatalf("fake Piper answered %q", wav)
		}
		return id, req
	}
	id, req := say("The battery lasts three days on the solar panel.", "", 1.25)
	if id != "en_US-kristin-medium" || req["voice"] != id || req["length_scale"].(float64) != 0.8 {
		t.Fatalf("English: %s %v", id, req)
	}
	// Norwegian text gets the Norwegian voice, even when another was asked for.
	if id, _ := say("Batteriet varer i tre dager på solcellepanelet, og det er lett å bruke.", "en_US-kristin-medium", 1); id != "no_NO-talesyntese-medium" {
		t.Fatalf("Norwegian: %s", id)
	}
	// Spanish has no voice here, so the one asked for reads it.
	if id, _ := say("La batería dura tres días con el panel solar.", "no_NO-talesyntese-medium", 1); id != "no_NO-talesyntese-medium" {
		t.Fatalf("Spanish: %s", id)
	}
	if !s.Status().Running {
		t.Fatal("Piper isn't running")
	}
	s.Stop()
	if s.Status().Running {
		t.Fatal("Piper still running")
	}
	// It starts again when needed.
	if id, _ := say("One more time, please.", "", 1); id != "en_US-kristin-medium" {
		t.Fatalf("after stopping: %s", id)
	}

	if err := s.SetDefault("no_NO-talesyntese-medium"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("no_NO-talesyntese-medium"); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Default != "en_US-kristin-medium" || st.Voices[6].Installed {
		t.Fatalf("after removing: %+v", st)
	}
	if err := s.SetDefault("de_DE-thorsten-medium"); err == nil {
		t.Fatal("a voice that isn't downloaded became the default")
	}
}
