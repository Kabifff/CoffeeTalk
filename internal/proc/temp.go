// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

var (
	origMu  sync.Mutex
	origEnv []string
)

// UseTemp points TEMP, TMP and TMPDIR at dir, for CoffeeTalk and every program it starts
// (engines, speech recognition, tool servers), so their scratch files go in CoffeeTalk's
// temporary files folder. The environment from before is kept for OriginalEnv.
func UseTemp(dir string) {
	origMu.Lock()
	if origEnv == nil {
		origEnv = os.Environ()
	}
	origMu.Unlock()
	for _, k := range []string{"TEMP", "TMP", "TMPDIR"} {
		_ = os.Setenv(k, dir)
	}
}

// OriginalEnv is the environment CoffeeTalk started with, for programs that should use the
// computer's usual temporary folder, like the installer (CoffeeTalk may tidy its own while the
// installer is still finishing).
func OriginalEnv() []string {
	origMu.Lock()
	defer origMu.Unlock()
	if origEnv == nil {
		return os.Environ()
	}
	return append([]string(nil), origEnv...)
}

// StartProgram starts another copy of CoffeeTalk (after the portable program moved to a new
// folder), as a separate process that keeps running after this one exits.
func StartProgram(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
