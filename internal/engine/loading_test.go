// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// slowEngine is a stand-in llama-server that never finishes loading, so every test below is
// about giving up on a load.
func slowEngine(t *testing.T) (*Manager, func(id string) *store.Model) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "llama-server")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "model.gguf")
	os.WriteFile(file, []byte("x"), 0o644)
	m := &Manager{Dir: dir, FixedBinary: bin, MaxLoaded: 1, runners: map[string]*Runner{}, loading: map[string]*loadCall{}}
	t.Cleanup(m.StopAll)
	return m, func(id string) *store.Model { return &store.Model{ID: id, Name: id, Path: file} }
}

func within(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s took longer than %v", what, d)
	}
}

func (m *Manager) loadingCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.loading)
}

// Stop while a model is loading: the reply gives up straight away and the engine is ended,
// instead of waiting up to 15 minutes for the model to finish loading.
func TestStopWhileLoading(t *testing.T) {
	m, model := slowEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	within(t, 3*time.Second, "giving up on the load", func() {
		if _, err := m.Ensure(ctx, model("a")); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
	deadline := time.Now().Add(3 * time.Second)
	for m.loadingCount() != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := m.loadingCount(); n != 0 {
		t.Fatalf("%d loads still going", n)
	}
}

// Choosing another model while one is loading stops the first load instead of running both.
func TestSwitchWhileLoading(t *testing.T) {
	m, model := slowEngine(t)
	errA := make(chan error, 1)
	go func() { _, err := m.Ensure(context.Background(), model("a")); errA <- err }()
	time.Sleep(300 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Ensure(ctx, model("b"))
	select {
	case err := <-errA:
		if !errors.Is(err, errSwitched) {
			t.Fatalf("model a: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("model a kept loading after switching to b")
	}
	time.Sleep(100 * time.Millisecond)
	m.mu.Lock()
	_, a := m.loading["a"]
	_, b := m.loading["b"]
	m.mu.Unlock()
	if a || !b {
		t.Fatalf("loading a=%v b=%v", a, b)
	}
}

// Unloading a model (Settings, or a model's settings changing) also stops it loading.
func TestUnloadWhileLoading(t *testing.T) {
	m, model := slowEngine(t)
	errA := make(chan error, 1)
	go func() { _, err := m.Ensure(context.Background(), model("a")); errA <- err }()
	time.Sleep(300 * time.Millisecond)
	m.Stop("a")
	select {
	case err := <-errA:
		if !errors.Is(err, errUnloaded) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still loading after Stop")
	}
}

// Two replies waiting for the same model: one pressing Stop doesn't end the other's load.
func TestOtherWaiterKeepsLoad(t *testing.T) {
	m, model := slowEngine(t)
	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go m.Ensure(ctx2, model("a"))
	time.Sleep(100 * time.Millisecond)
	time.AfterFunc(200*time.Millisecond, cancel1)
	m.Ensure(ctx1, model("a"))
	time.Sleep(200 * time.Millisecond)
	if m.loadingCount() != 1 {
		t.Fatal("the load stopped although another reply still waits for it")
	}
}

// An embedding model (for a knowledge base) loads beside the chat model instead of replacing it,
// so looking something up doesn't make the chat model load again for every question.
func TestEmbeddingModelLoadsBeside(t *testing.T) {
	m, model := slowEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Ensure(ctx, model("chat"))
	time.Sleep(200 * time.Millisecond)
	emb := model("embed")
	emb.Settings = `{"embedding":true}`
	go m.Ensure(ctx, emb)
	time.Sleep(300 * time.Millisecond)
	m.mu.Lock()
	_, chat := m.loading["chat"]
	_, e := m.loading["embed"]
	m.mu.Unlock()
	if !chat || !e {
		t.Fatalf("loading chat=%v embed=%v: want both", chat, e)
	}
	// Another chat model still takes the first one's place.
	go m.Ensure(ctx, model("chat2"))
	time.Sleep(300 * time.Millisecond)
	m.mu.Lock()
	_, chat = m.loading["chat"]
	_, c2 := m.loading["chat2"]
	_, e = m.loading["embed"]
	m.mu.Unlock()
	if chat || !c2 || !e {
		t.Fatalf("loading chat=%v chat2=%v embed=%v", chat, c2, e)
	}
}

// A model being loaded for a reply isn't given up when another one is chosen, and Stop ends the wait.
func TestLoadForAReplyIsKept(t *testing.T) {
	m, model := slowEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.EnsureReply(ctx, model("a"))
	soon(t, "a to load", func() bool { l, ok := m.LoadState("a"); return ok && !l.Waiting })
	chosen := make(chan error, 1)
	go func() { _, err := m.Ensure(context.Background(), model("b")); chosen <- err }()
	soon(t, "b to wait", func() bool { l, ok := m.LoadState("b"); return ok && l.Waiting })
	if l, ok := m.LoadState("a"); !ok || l.Waiting {
		t.Fatal("the load a reply waits for was given up")
	}
	m.Stop("b")
	if err := <-chosen; !errors.Is(err, errUnloaded) {
		t.Fatalf("b: %v", err)
	}
}

func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited too long for %s", what)
		}
	}
}
