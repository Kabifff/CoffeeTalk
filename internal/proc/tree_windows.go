// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package proc

import (
	"os/exec"
	"strconv"
)

// NewGroup is a no-op on Windows; KillTree finds the children itself.
func NewGroup(cmd *exec.Cmd) {}

// KillTree stops a program and everything it started (npx, for example, starts node).
func KillTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	HideWindow(k)
	if k.Run() != nil {
		_ = cmd.Process.Kill()
	}
}
