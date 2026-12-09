// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// The test program doubles as the helpers these tests start.
func TestMain(m *testing.M) {
	if out := os.Getenv("COFFEETALK_TEST_GUARD_REPORT"); out != "" {
		_ = os.WriteFile(out, []byte(strconv.FormatBool(RedirectionGuarded())), 0o644)
		os.Exit(0)
	}
	if os.Getenv("COFFEETALK_TEST_WAIT") != "" {
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// childGuarded waits for a helper started by start to say whether RedirectionGuard is on for it.
func childGuarded(t *testing.T, start func(env string) error) bool {
	t.Helper()
	out := filepath.Join(t.TempDir(), "guard.txt")
	if err := start("COFFEETALK_TEST_GUARD_REPORT=" + out); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if b, err := os.ReadFile(out); err == nil && len(b) > 0 {
			return string(b) == "true"
		}
	}
	t.Fatal("the helper never answered")
	return false
}

func TestStartingFromAnotherParentDropsRedirectionGuard(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if RedirectionGuarded() {
		t.Skip("the tests were started with RedirectionGuard already on")
	}
	// Started before the guard is on, this stands in for the Windows desktop.
	desk := exec.Command(exe, "-test.run=^$")
	desk.Env = append(os.Environ(), "COFFEETALK_TEST_WAIT=1")
	if err := desk.Start(); err != nil {
		t.Fatal(err)
	}
	defer desk.Process.Kill()

	// Turn it on the way an installer does.
	if err := enableRedirectionGuard(); err != nil || !RedirectionGuarded() {
		t.Skipf("this Windows has no RedirectionGuard (%v)", err)
	}

	// What used to happen: started by the installer, CoffeeTalk inherited it.
	inherited := childGuarded(t, func(env string) error {
		c := exec.Command(exe, "-test.run=^$")
		c.Env = append(os.Environ(), env)
		return c.Run()
	})
	t.Logf("an ordinary child inherits RedirectionGuard: %v", inherited)

	// The fix: started as a child of another process, it gets that process's settings.
	if childGuarded(t, func(env string) error {
		return startWithParent(uint32(desk.Process.Pid), exe, []string{"-test.run=^$"}, []string{env})
	}) {
		t.Fatal("started from another parent, the program still had RedirectionGuard on")
	}

	// And from the real Windows desktop, when there is one.
	if hwnd, _, _ := procGetShellWindow.Call(); hwnd == 0 {
		t.Log("no Windows desktop here; skipped starting from it")
		return
	}
	if childGuarded(t, func(env string) error { return StartFromDesktop([]string{"-test.run=^$"}, env) }) {
		t.Fatal("started from the desktop, the program still had RedirectionGuard on")
	}
}
