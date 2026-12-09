// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build linux

package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// readingEngine is a stand-in llama-server that reads the model file slowly, then answers /health.
const readingEngine = `#!/usr/bin/env python3
import sys, time, http.server
a = sys.argv
port, path = int(a[a.index("--port")+1]), a[a.index("-m")+1]
with open(path, "rb", buffering=0) as f:
    while f.read(1 << 20):
        time.sleep(0.03)
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *x): pass
    def do_GET(self):
        self.send_response(200); self.end_headers(); self.wfile.write(b"{}")
http.server.ThreadingHTTPServer(("127.0.0.1", port), H).serve_forever()
`

func fakeEngine(t *testing.T, script string, size int) (*Manager, func(id string) *store.Model) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "llama-server")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "model.gguf")
	os.WriteFile(file, make([]byte, size), 0o644)
	m := &Manager{Dir: dir, FixedBinary: bin, MaxLoaded: 1, runners: map[string]*Runner{}, loading: map[string]*loadCall{}}
	t.Cleanup(m.StopAll)
	return m, func(id string) *store.Model { return &store.Model{ID: id, Name: id, Path: file} }
}

// A load says how far it has got, from how much of the model file the engine has read.
func TestLoadShowsProgress(t *testing.T) {
	m, model := fakeEngine(t, readingEngine, 48<<20) // 48 reads of 1 MB, about 1.5 s
	done := make(chan error, 1)
	go func() { _, err := m.Ensure(context.Background(), model("a")); done <- err }()
	seen := map[int]bool{}
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			if len(seen) < 3 {
				t.Fatalf("saw too few steps of progress: %v", seen)
			}
			if _, ok := m.LoadState("a"); ok {
				t.Fatal("still listed as loading once loaded")
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
		if l, ok := m.LoadState("a"); ok && l.Percent >= 0 {
			if l.Percent > 99 {
				t.Fatalf("percent %d", l.Percent)
			}
			seen[l.Percent] = true
		}
	}
}

// A load that does nothing at all (no reading, no output) is given up with an explanation,
// instead of waiting for ever.
func TestStuckLoadGivesUp(t *testing.T) {
	defer func(d time.Duration) { StallTime = d }(StallTime)
	StallTime = time.Second
	m, model := fakeEngine(t, "#!/bin/sh\necho starting\nexec sleep 600\n", 1)
	within(t, 6*time.Second, "noticing the stuck load", func() {
		_, err := m.Ensure(context.Background(), model("a"))
		if err == nil || !strings.Contains(err.Error(), "got stuck") || !strings.Contains(err.Error(), "starting") {
			t.Errorf("got %v", err)
		}
	})
}

// Switching models waits for the old one to close before the new one starts, and says so.
func TestSwitchWaitsForTheOldModel(t *testing.T) {
	m, model := fakeEngine(t, readingEngine, 64<<10)
	if _, err := m.Ensure(context.Background(), model("a")); err != nil {
		t.Fatal(err)
	}
	old := m.runners["a"]
	if _, err := m.Ensure(context.Background(), model("b")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-old.exited:
	default:
		t.Fatal("the new model started before the old one closed")
	}
}
