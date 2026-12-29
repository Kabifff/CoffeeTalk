// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !notailscale

package remote

import (
	"context"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

type fakeTS struct{ closed atomic.Bool }

func (f *fakeTS) Close() { f.closed.Store(true) }
func (f *fakeTS) Status(context.Context) (TSStatus, error) {
	return TSStatus{State: "NeedsLogin", LoginURL: "https://login.tailscale.com/a/1"}, nil
}

func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal(what + " is stuck")
	}
}

func tailscaleOn(t *testing.T) *Manager {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SetSetting("remote.tailscale.enabled", "1"); err != nil {
		t.Fatal(err)
	}
	return New(st, t.TempDir(), t.TempDir(), http.NotFoundHandler(), 1)
}

// Settings → Reach this computer from anywhere stayed on "Loading…" while Tailscale was starting,
// which can take forever, and CoffeeTalk couldn't quit.
func TestSettingsAnswerWhileTailscaleWaits(t *testing.T) {
	m := tailscaleOn(t)
	ts, starting, release := &fakeTS{}, make(chan struct{}), make(chan struct{})
	m.startTS = func(string, string, string, http.Handler) (tsRunner, error) {
		close(starting)
		<-release
		return ts, nil
	}
	applied := make(chan struct{})
	go func() { defer close(applied); m.ApplyTailscale() }()
	<-starting
	within(t, "the status", func() {
		if s := m.Status().Tailscale; !s.Enabled || s.State != "Starting" {
			t.Errorf("status: %+v", s)
		}
	})
	within(t, "the home network", m.ApplyLAN)
	within(t, "quitting", m.Stop)
	close(release)
	within(t, "starting", func() { <-applied })
	if !ts.closed.Load() {
		t.Error("Tailscale kept running after CoffeeTalk quit")
	}
}

// The sign-in link has to show, and turning Tailscale off has to work, before anyone signs in.
func TestTailscaleNeedsSignIn(t *testing.T) {
	m := tailscaleOn(t)
	ts := &fakeTS{}
	m.startTS = func(string, string, string, http.Handler) (tsRunner, error) { return ts, nil }
	m.ApplyTailscale()
	if s := m.Status().Tailscale; s.State != "NeedsLogin" || s.LoginURL == "" {
		t.Fatalf("status: %+v", s)
	}
	_ = m.st.SetSetting("remote.tailscale.enabled", "0")
	m.ApplyTailscale()
	if s := m.Status().Tailscale; s.State != "Stopped" || s.LoginURL != "" || !ts.closed.Load() {
		t.Fatalf("after turning it off: %+v, closed %v", s, ts.closed.Load())
	}
}

// The real Tailscale must start without waiting for a sign-in or the internet.
func TestRealTailscaleStartsWithoutSigningIn(t *testing.T) {
	m := tailscaleOn(t)
	within(t, "Tailscale", m.ApplyTailscale)
	within(t, "the status", func() {
		if s := m.Status().Tailscale; !s.Enabled || s.State == "Error" {
			t.Errorf("status: %+v", s)
		}
	})
	within(t, "quitting", m.Stop)
}
