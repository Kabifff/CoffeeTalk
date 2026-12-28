// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableFolders(t *testing.T) {
	exe := t.TempDir()
	// The file as shipped: no folders written, so the usual ones are used.
	os.WriteFile(filepath.Join(exe, "portable.txt"), []byte("This file tells CoffeeTalk to keep all its data in the data folder beside it.\r\n"), 0o644)
	if d, tmp := ReadPortable(exe); d != "" || tmp != "" {
		t.Fatalf("nothing written yet, got %q %q", d, tmp)
	}

	// A data folder inside the program folder is written as a relative path, so a USB stick
	// can change drive letters; one elsewhere is written in full.
	other := t.TempDir()
	if err := WritePortable(exe, filepath.Join(exe, "my data"), filepath.Join(other, "scratch")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(exe, "portable.txt"))
	text := string(b)
	if !strings.Contains(text, "This file tells CoffeeTalk") || !strings.Contains(text, "data=my data") ||
		!strings.Contains(text, "temp="+filepath.Join(other, "scratch")) {
		t.Fatalf("portable.txt:\n%s", text)
	}
	if d, tmp := ReadPortable(exe); d != filepath.Join(exe, "my data") || tmp != filepath.Join(other, "scratch") {
		t.Fatalf("read back %q %q", d, tmp)
	}

	// Writing again replaces the lines instead of adding more; temp inside the data folder isn't written.
	if err := WritePortable(exe, filepath.Join(other, "data"), filepath.Join(other, "data", "temp")); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(exe, "portable.txt"))
	if n := strings.Count(string(b), "data="); n != 1 {
		t.Fatalf("%d data lines:\n%s", n, b)
	}
	if d, tmp := ReadPortable(exe); d != filepath.Join(other, "data") || tmp != "" {
		t.Fatalf("read back %q %q", d, tmp)
	}
}

func TestFolderChecks(t *testing.T) {
	root := t.TempDir()
	if !Inside(filepath.Join(root, "a", "b"), root) || Inside(root, root) || Inside(filepath.Join(root+"x", "a"), root) {
		t.Fatal("Inside is wrong")
	}
	if !SameFolder(root, root+string(filepath.Separator)) || SameFolder(root, "") {
		t.Fatal("SameFolder is wrong")
	}
	if got := StandardTempDir(root); got != filepath.Join(root, "temp") {
		t.Fatalf("standard temp %q", got)
	}
}

func TestRememberFolders(t *testing.T) {
	IsolateFoldersForTest(t)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	data, temp := t.TempDir(), t.TempDir()
	if err := RememberFolders(false, "", data, temp); err != nil {
		t.Fatal(err)
	}
	if SavedDataDir() != data || SavedTempDir() != temp {
		t.Fatalf("saved %q %q", SavedDataDir(), SavedTempDir())
	}
	if got := DefaultTempDir(data, false, true); got != temp {
		t.Fatalf("temp folder %q", got)
	}
	if got := DefaultTempDir(data, false, false); got != StandardTempDir(data) {
		t.Fatalf("a --data run used the saved temp folder: %q", got)
	}
	// Back to the usual places: nothing saved.
	if err := RememberFolders(false, "", StandardDataDir(), ""); err != nil {
		t.Fatal(err)
	}
	if SavedDataDir() != "" || SavedTempDir() != "" {
		t.Fatalf("still saved %q %q", SavedDataDir(), SavedTempDir())
	}
}
