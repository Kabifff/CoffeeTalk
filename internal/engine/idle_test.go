// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package engine

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

// A long reply keeps its model loaded, however long ago the reply began.
func TestModelInUseIsNotUnloaded(t *testing.T) {
	r := &Runner{ModelID: "a", cmd: &exec.Cmd{}, exited: make(chan struct{})}
	m := &Manager{IdleTimeout: time.Millisecond, runners: map[string]*Runner{"a": r}, loading: map[string]*loadCall{}}
	done := m.Use(r)
	time.Sleep(10 * time.Millisecond)
	m.unloadIdle()
	m.StopUnused("a")
	if m.runners["a"] == nil {
		t.Fatal("unloaded in the middle of a reply")
	}
	done()
	done() // twice does no harm
	if r.users != 0 {
		t.Fatalf("%d users left", r.users)
	}
	time.Sleep(10 * time.Millisecond)
	m.unloadIdle()
	if m.runners["a"] != nil {
		t.Fatal("still loaded after it was left alone")
	}
}

// Pressing Stop and asking again straight away starts a new load, instead of answering that the
// load was stopped.
func TestAskAgainAfterStopping(t *testing.T) {
	m, model := slowEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	if _, err := m.Ensure(ctx, model("a")); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if _, err := m.Ensure(ctx2, model("a")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the second try didn't get a load of its own: %v", err)
	}
}
