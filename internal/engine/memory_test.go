// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

const gb = 1 << 30

// sizedModel saves a model whose file has this size (and no space taken on the disk).
func sizedModel(t *testing.T, st *store.Store, id string, size int64, settings string) *store.Model {
	t.Helper()
	p := filepath.Join(t.TempDir(), id+".gguf")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, size); err != nil {
		t.Fatal(err)
	}
	m := &store.Model{ID: id, Name: id, Path: p, Size: size, Source: "file", Settings: settings}
	if err := st.SaveModel(m); err != nil {
		t.Fatal(err)
	}
	return m
}

func fakeMemory(t *testing.T, total, free int64) {
	t.Helper()
	memory = func() (int64, int64, bool) { return total, free, true }
	t.Cleanup(func() { memory = realMemory })
}

var realMemory = memory

func TestFit(t *testing.T) {
	f := newStandInEngine(t)
	f.devices("  Vulkan0: AMD Radeon RX 9060 XT (16384 MiB, 15419 MiB free)\n  Vulkan1: AMD Radeon(TM) Graphics (16208 MiB, 15397 MiB free)\n")
	m := f.restart()
	small, big := sizedModel(t, f.st, "small", 8*gb, ""), sizedModel(t, f.st, "big", 24*gb, "")
	onCPU := sizedModel(t, f.st, "cpu", 8*gb, `{"gpuLayers":"0"}`)

	// Until the cards are known nobody is warned.
	fakeMemory(t, 32*gb, gb/4)
	if got := m.Fit(big); !got.Fits {
		t.Fatalf("cards not known yet: %+v", got)
	}
	m.WaitDevices(context.Background())

	for _, c := range []struct {
		name        string
		model       *store.Model
		total, free int64
		fits, big   bool
		card, need  int64
	}{
		// 16 GB card less 1.5 GB: 14.5 GB of room. The processor's own graphics don't count.
		{"on the card", small, 32 * gb, 4 * gb, true, false, 8*gb + gb/2, gb / 2},
		{"on the card, memory full", small, 32 * gb, gb / 4, false, false, 8*gb + gb/2, gb / 2},
		{"partly on the card", big, 32 * gb, 12 * gb, true, false, 14*gb + gb/2, 10*gb + gb/2},
		{"partly, too little free", big, 32 * gb, 8 * gb, false, false, 14*gb + gb/2, 10*gb + gb/2},
		{"more than there is", big, 8 * gb, 8 * gb, false, true, 14*gb + gb/2, 10*gb + gb/2},
		{"kept off the card", onCPU, 32 * gb, 4 * gb, false, false, 0, 8*gb + gb/2},
	} {
		fakeMemory(t, c.total, c.free)
		got := m.Fit(c.model)
		if got.Fits != c.fits || got.TooBig != c.big || got.Card != c.card || got.Need != c.need {
			t.Errorf("%s: %+v", c.name, got)
		}
	}

	// A model that stays loaded keeps its place on the card; one that's replaced gives it back.
	fakeMemory(t, 32*gb, 2*gb)
	r := &Runner{ModelID: "small", cmd: &exec.Cmd{Process: &os.Process{Pid: -1}}, exited: make(chan struct{}), LastUsed: time.Now()}
	m.runners["small"] = r
	other := sizedModel(t, f.st, "other", 8*gb, "")
	if got := m.Fit(other); !got.Fits || got.Card != 8*gb+gb/2 {
		t.Errorf("replacing a model: %+v", got)
	}
	m.MaxLoaded = 2
	if got := m.Fit(other); got.Fits || got.Card != 6*gb {
		t.Errorf("beside a model: %+v", got)
	}
	if got := m.Fit(small); !got.Fits {
		t.Errorf("already loaded: %+v", got)
	}
	// What the replaced one holds counts as free.
	m.MaxLoaded = 1
	r.cmd.Process.Pid = os.Getpid()
	if got := m.Fit(other); got.Free <= 2*gb {
		t.Errorf("nothing freed: %+v", got)
	}
}

func TestLayersOnCard(t *testing.T) {
	for _, c := range []struct {
		set  ModelSettings
		want float64
	}{
		{ModelSettings{}, 1}, {ModelSettings{GPULayers: "all"}, 1}, {ModelSettings{GPULayers: "auto"}, 1},
		{ModelSettings{GPULayers: "0"}, 0}, {ModelSettings{GPULayers: "16"}, 0.5}, {ModelSettings{GPULayers: "99"}, 1},
		{ModelSettings{Embedding: true}, 0}, {ModelSettings{GPULayers: "0", ExtraArgs: "-ngl 99"}, 1},
	} {
		if got := layersOnCard(c.set, 31); got != c.want {
			t.Errorf("%+v: %v", c.set, got)
		}
	}
}

func TestTalkBytes(t *testing.T) {
	// 128 KB a token.
	i := models.GGUFInfo{Layers: 32, Heads: 32, KVHeads: 8, Embedding: 4096}
	if n := models.TalkBytes(i, 32768); n != 4*gb {
		t.Errorf("full memory: %d", n)
	}
	i.Sliding = 1024
	if n := models.TalkBytes(i, 32768); n >= 2*gb || n <= gb {
		t.Errorf("sliding window: %d", n)
	}
}
