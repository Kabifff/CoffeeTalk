// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

// Detach lets a program keep running after Kaffeprat quits.
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
