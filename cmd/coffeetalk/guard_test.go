// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import "testing"

func TestNeedsRestartOnlyForAGuardedNormalStart(t *testing.T) {
	for _, c := range []struct {
		guarded   bool
		cmd       string
		restarted bool
		want      bool
	}{
		{true, "", false, true},        // opened by the installer, or restarted after an update
		{true, "serve", false, true},   // server only
		{true, "desktop", false, true}, // window
		{false, "", false, false},      // opened from the Start menu: nothing to do
		{true, "", true, false},        // already restarted once: never again
		{true, "uninstall-cleanup", false, false},
		{true, "pull", false, false},
		{true, "version", false, false},
	} {
		if got := needsRestart(c.guarded, c.cmd, c.restarted); got != c.want {
			t.Errorf("needsRestart(%v, %q, %v) = %v, want %v", c.guarded, c.cmd, c.restarted, got, c.want)
		}
	}
}
