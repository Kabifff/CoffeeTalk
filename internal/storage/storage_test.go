// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTarget(t *testing.T) {
	from := t.TempDir()
	empty := t.TempDir()
	if to, err := Target(from, empty); err != nil || to != empty {
		t.Fatalf("empty folder: %q %v", to, err)
	}
	busy := t.TempDir()
	os.WriteFile(filepath.Join(busy, "photo.jpg"), []byte("x"), 0o644)
	if to, err := Target(from, busy); err != nil || to != filepath.Join(busy, "Kaffeprat") {
		t.Fatalf("folder with other things: %q %v", to, err)
	}
	has := t.TempDir()
	os.WriteFile(filepath.Join(has, "kaffeprat.db"), []byte("x"), 0o644)
	if _, err := Target(from, has); err == nil {
		t.Fatal("moved onto existing Kaffeprat data")
	}
	if _, err := Target(from, "relative/path"); err == nil {
		t.Fatal("relative path allowed")
	}
	if _, err := Target(from, filepath.Join(from, "inside")); err == nil {
		t.Fatal("folder inside the data folder allowed")
	}
	if _, err := Target(filepath.Join(empty, "data"), empty); err == nil {
		t.Fatal("folder holding the data folder allowed")
	}
}

func TestSkip(t *testing.T) {
	for _, p := range []string{"kaffeprat.db", "kaffeprat.db-wal", "updates", "updates/x.zip", "reports/last-crash.txt"} {
		if !skip(p) {
			t.Errorf("%s should be skipped", p)
		}
	}
	for _, p := range []string{"models/a.gguf", "reports/pending/1.json", "webview/Default/Local Storage"} {
		if skip(p) {
			t.Errorf("%s should be copied", p)
		}
	}
}
