// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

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

const (
	twoCards = "  Vulkan0: AMD Radeon RX 9060 XT (16304 MiB, 15419 MiB free)\n  Vulkan1: AMD Radeon(TM) Graphics (16208 MiB, 15397 MiB free)\n"
	swapped  = "  Vulkan0: AMD Radeon(TM) Graphics (16208 MiB, 15397 MiB free)\n  Vulkan1: AMD Radeon RX 9060 XT (16304 MiB, 15419 MiB free)\n"
)

// standInEngine is a stand-in llama-server found through the settings, like an installed one. It
// takes a second to list devices, notes every run in "calls", and exits when told to load a model
// (so loads fail, which is enough to see how they were started).
type standInEngine struct {
	t   *testing.T
	dir string // its notes, outside the engine's folder so they don't make it look replaced
	bin string
	st  *store.Store
}

func newStandInEngine(t *testing.T) *standInEngine {
	t.Helper()
	f := &standInEngine{t: t, dir: t.TempDir()}
	f.bin = filepath.Join(t.TempDir(), "llama-server")
	script := "#!/bin/sh\necho \"$*\" >> '" + f.dir + "/calls'\ncase \"$1\" in\n" +
		"--list-devices) sleep 1; cat '" + f.dir + "/devices';;\n--help) echo --load-mode;;\n*) exit 1;;\nesac\n"
	if err := os.WriteFile(f.bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	f.devices(twoCards)
	st, err := store.Open(filepath.Join(f.dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f.st = st
	if err := st.SetSetting("engine.path", f.bin); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(forgetEngineInfo)
	return f
}

func (f *standInEngine) devices(out string) {
	if err := os.WriteFile(filepath.Join(f.dir, "devices"), []byte(out), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// restart is CoffeeTalk starting again: only what's in the store is remembered.
func (f *standInEngine) restart() *Manager {
	forgetEngineInfo()
	os.Remove(filepath.Join(f.dir, "calls"))
	return &Manager{Dir: f.dir, MaxLoaded: 1, st: f.st, runners: map[string]*Runner{}, loading: map[string]*loadCall{}}
}

func (f *standInEngine) calls(containing string) (list []string) {
	b, _ := os.ReadFile(filepath.Join(f.dir, "calls"))
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, containing) {
			list = append(list, l)
		}
	}
	return list
}

func (f *standInEngine) load(m *Manager) {
	file := filepath.Join(f.dir, "model.gguf")
	os.WriteFile(file, []byte("x"), 0o644)
	if _, err := m.Ensure(context.Background(), &store.Model{ID: "a", Name: "a", Path: file}); err == nil {
		f.t.Error("the stand-in engine shouldn't load anything")
	}
}

func TestStatusDoesNotWaitForDevices(t *testing.T) {
	f := newStandInEngine(t)
	m := f.restart()
	within(t, 700*time.Millisecond, "the first status", func() {
		if s := m.Status(); !s.Checking || len(s.Devices) != 0 {
			t.Errorf("first status: %+v", s)
		}
	})
	m.Status()
	m.WaitDevices(context.Background())
	if s := m.Status(); s.Checking || len(s.Devices) != 2 || s.UsesDev != "Vulkan0" {
		t.Errorf("after the check: %+v", s)
	}
	if n := len(f.calls("--list-devices")); n != 1 {
		t.Errorf("asked %d times, want once", n)
	}
	// Next time, last time's answer is there at once while it's checked again.
	m = f.restart()
	if s := m.Status(); !s.Checking || len(s.Devices) != 2 || s.UsesDev != "Vulkan0" {
		t.Errorf("after a restart: %+v", s)
	}
	m.WaitDevices(context.Background())
}

// The first load ever waits for the check already going on, instead of starting its own.
func TestFirstLoadSharesTheCheck(t *testing.T) {
	f := newStandInEngine(t)
	m := f.restart()
	m.WarmUp()
	m.Status()
	f.load(m)
	if n := len(f.calls("--list-devices")); n != 1 {
		t.Errorf("listed devices %d times, want once", n)
	}
	if n := len(f.calls("--help")); n != 1 {
		t.Errorf("asked for help %d times, want once", n)
	}
	if c := f.calls("-dev Vulkan0"); len(c) != 1 || !strings.Contains(c[0], "-lm none") {
		t.Errorf("load: %q", c)
	}
	// After a restart the load starts from the saved answers.
	m = f.restart()
	f.load(m)
	if n := len(f.calls("--help")); n != 0 {
		t.Errorf("asked for help again after a restart")
	}
	if n := len(f.calls("-dev Vulkan0")); n != 1 {
		t.Errorf("started %d times, want once", n)
	}
}

// The graphics cards changed since last time: a load that went to the wrong one starts again.
func TestLoadFollowsChangedCards(t *testing.T) {
	f := newStandInEngine(t)
	m := f.restart()
	m.WaitDevices(context.Background())
	f.devices(swapped)
	m = f.restart()
	f.load(m)
	if len(f.calls("-dev Vulkan0")) != 1 || len(f.calls("-dev Vulkan1")) != 1 {
		t.Errorf("calls: %q", f.calls("-m "))
	}
}

// A replaced engine is asked afresh.
func TestSavedAnswersEndWithTheEngine(t *testing.T) {
	f := newStandInEngine(t)
	m := f.restart()
	m.WaitDevices(context.Background())
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.bin), "ggml-vulkan.so"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = f.restart()
	if s := m.Status(); !s.Checking || len(s.Devices) != 0 {
		t.Errorf("status: %+v", s)
	}
	m.WaitDevices(context.Background())
}
