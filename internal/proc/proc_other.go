// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build !windows

package proc

import "os/exec"

func HideWindow(cmd *exec.Cmd) {}
