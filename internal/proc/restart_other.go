// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package proc

import (
	"os"
	"syscall"
)

// StartAgain replaces this process with a fresh copy of the program, so a
// service manager (systemd and the like) keeps seeing the same process.
func StartAgain(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, append([]string{exe}, args...), os.Environ())
}
