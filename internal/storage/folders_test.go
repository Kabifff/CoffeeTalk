// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/config"
)

func portableCopy(t *testing.T) string {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Kaffeprat.exe"), []byte("program"), 0o755)
	os.MkdirAll(filepath.Join(dir, "engine"), 0o755)
	os.WriteFile(filepath.Join(dir, "engine", "llama-server.exe"), []byte("engine"), 0o755)
	os.WriteFile(filepath.Join(dir, "portable.txt"), []byte("portable\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	os.WriteFile(filepath.Join(dir, "data", "kaffeprat.db"), []byte("db"), 0o644)
	return dir
}

func TestProgramTarget(t *testing.T) {
	cur := portableCopy(t)
	data := filepath.Join(cur, "data")
	empty := t.TempDir()
	if to, err := ProgramTarget(cur, empty, data); err != nil || to != empty {
		t.Fatalf("empty folder: %q %v", to, err)
	}
	busy := t.TempDir()
	os.WriteFile(filepath.Join(busy, "other.txt"), []byte("x"), 0o644)
	if to, err := ProgramTarget(cur, busy, data); err != nil || to != filepath.Join(busy, "Kaffeprat") {
		t.Fatalf("folder with other things: %q %v", to, err)
	}
	for name, chosen := range map[string]string{
		"same folder":    cur,
		"inside it":      filepath.Join(cur, "sub"),
		"relative":       "Programs/Kaffeprat",
		"another copy":   portableCopy(t),
		"in data folder": filepath.Join(t.TempDir(), "x"),
	} {
		d := data
		if name == "in data folder" {
			d = filepath.Dir(chosen)
		}
		if _, err := ProgramTarget(cur, chosen, d); err == nil {
			t.Errorf("%s: allowed", name)
		}
	}
}

func TestTempTarget(t *testing.T) {
	exe, data := t.TempDir(), filepath.Join(t.TempDir(), "Kaffeprat")
	os.MkdirAll(data, 0o755)
	if to, err := TempTarget(filepath.Join(data, "temp"), data, exe, true); err != nil || to != filepath.Join(data, "temp") {
		t.Fatalf("temp inside data: %q %v", to, err)
	}
	// A folder other programs use too gets a Kaffeprat folder of its own inside it.
	shared := t.TempDir()
	os.WriteFile(filepath.Join(shared, "someone else's file"), []byte("x"), 0o644)
	if to, err := TempTarget(shared, data, exe, true); err != nil || to != filepath.Join(shared, "Kaffeprat") {
		t.Fatalf("a folder other programs use too: %q %v", to, err)
	}
	// One that already holds Kaffeprat's temporary files is used as it is.
	again := t.TempDir()
	os.MkdirAll(filepath.Join(again, "partial"), 0o755)
	if to, err := TempTarget(again, data, exe, true); err != nil || to != again {
		t.Fatalf("an old temporary files folder: %q %v", to, err)
	}
	for name, c := range map[string]struct {
		chosen    string
		installed bool
	}{
		"the data folder":        {data, false},
		"holding the data":       {filepath.Dir(data), false}, // its Kaffeprat folder would be the data folder
		"program folder":         {exe, false},
		"in installed program":   {filepath.Join(exe, "tmp"), true},
		"in the portable engine": {filepath.Join(exe, "engine", "x"), false},
		"relative":               {"temp", false},
	} {
		if _, err := TempTarget(c.chosen, data, exe, c.installed); err == nil {
			t.Errorf("%s: allowed", name)
		}
	}
	if _, err := TempTarget(filepath.Join(exe, "temp"), data, exe, false); err != nil {
		t.Fatalf("a portable copy may keep temporary files in its folder: %v", err)
	}
}

func TestMoveProgramAndTidy(t *testing.T) {
	from := portableCopy(t)
	to := filepath.Join(t.TempDir(), "Kaffeprat")
	var m Mover
	m.Begin()
	if err := m.CopyProgram(from, to); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Kaffeprat.exe", "engine/llama-server.exe", "portable.txt"} {
		if _, err := os.Stat(filepath.Join(to, p)); err != nil {
			t.Fatalf("%s not copied", p)
		}
	}
	if _, err := os.Stat(filepath.Join(to, "data")); err == nil {
		t.Fatal("data copied with the program files")
	}
	if st := m.Status(); st.Step != "Copying the program" || st.Done != st.Total || st.Total == 0 {
		t.Fatalf("progress %+v", st)
	}
	// The new copy tidies the old program files away, but not the data.
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, MovedFromFile), []byte(from), 0o644)
	FinishProgramMove(data, to)
	if _, err := os.Stat(filepath.Join(from, "Kaffeprat.exe")); err == nil {
		t.Fatal("old program still there")
	}
	if _, err := os.Stat(filepath.Join(from, "data", "kaffeprat.db")); err != nil {
		t.Fatal("old data deleted with the program")
	}
	if _, err := os.Stat(filepath.Join(data, MovedFromFile)); err == nil {
		t.Fatal("note left behind")
	}
}

func TestTempFolderHousekeeping(t *testing.T) {
	temp := t.TempDir()
	mine := filepath.Join(temp, config.TempPartial, "abc-m.gguf.part")
	os.MkdirAll(filepath.Dir(mine), 0o755)
	os.WriteFile(mine, make([]byte, 4096), 0o644)
	os.Chtimes(mine, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)) // a paused download
	os.MkdirAll(filepath.Join(temp, config.TempScratch), 0o755)
	stale := filepath.Join(temp, config.TempScratch, "old.tmp")
	fresh := filepath.Join(temp, config.TempScratch, "new.tmp")
	os.WriteFile(stale, []byte("x"), 0o644)
	os.WriteFile(fresh, []byte("x"), 0o644)
	os.Chtimes(stale, time.Now().Add(-48*time.Hour), time.Now().Add(-48*time.Hour))
	theirs := filepath.Join(temp, "another program's file.txt")
	os.WriteFile(theirs, []byte("x"), 0o644)

	TidyTemp(temp, t.TempDir())
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("old scratch file kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("new scratch file deleted")
	}
	if TempSize(temp) == 0 {
		t.Fatal("size is 0")
	}

	// Moving to a new folder takes the download in progress along and leaves other files alone.
	newTemp := filepath.Join(t.TempDir(), "new temp")
	LeaveTemp(temp, newTemp)
	if _, err := os.Stat(filepath.Join(newTemp, config.TempPartial, "abc-m.gguf.part")); err != nil {
		t.Fatal("download in progress not moved")
	}
	if _, err := os.Stat(theirs); err != nil {
		t.Fatal("another program's file deleted")
	}
	if freed := ClearTemp(newTemp); freed < 4096 || TempSize(newTemp) != 0 {
		t.Fatalf("cleared %d, %d left", freed, TempSize(newTemp))
	}
}
