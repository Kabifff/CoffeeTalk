// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import (
	"log"
	"os"

	"github.com/Kabifff/CoffeeTalk/internal/proc"
)

// restartedEnv marks the copy of CoffeeTalk started by leaveRedirectionGuard, so it never tries twice.
const restartedEnv = "COFFEETALK_LEFT_GUARD"

// guardNote is logged once logging is set up, when this copy still has RedirectionGuard on.
var guardNote string

// leaveRedirectionGuard restarts CoffeeTalk the way the Start menu opens it and returns true
// (this copy then exits) when it was started with Windows' RedirectionGuard on.
//
// CoffeeTalk's installer turns RedirectionGuard on for itself, and the programs it starts inherit
// it: CoffeeTalk when "Open CoffeeTalk now" is checked, and after every automatic update. Then
// CoffeeTalk, and the tool servers and engines it starts, can't follow folder links a person made
// without administrator rights. uv makes one for the Python it installs, so web search, reading
// pages and the other uvx tool servers stopped with "OS error 448: The path cannot be traversed
// because it contains an untrusted mount point"; a data, model or Ollama folder that is a link
// would fail the same way. CoffeeTalk only works with the person's own files, which it opens as
// that person anyway, so the guard protects nothing here.
func leaveRedirectionGuard(cmd string) bool {
	restarted := os.Getenv(restartedEnv) != ""
	os.Unsetenv(restartedEnv) // not passed on to tool servers and engines
	if !needsRestart(proc.RedirectionGuarded(), cmd, restarted) {
		if restarted && proc.RedirectionGuarded() {
			guardNote = "CoffeeTalk restarted from the Windows desktop, but RedirectionGuard is still on, so tool servers that use uv may not start. Opening CoffeeTalk from the Start menu should fix that."
		}
		return false
	}
	if err := proc.StartFromDesktop(os.Args[1:], restartedEnv+"=1"); err != nil {
		guardNote = "CoffeeTalk was started with Windows' RedirectionGuard on (by its installer) and couldn't restart without it (" + err.Error() + "). Tool servers that use uv may not start until CoffeeTalk is opened from the Start menu."
		return false
	}
	return true
}

// needsRestart is true for a normal start (the window, the tray or the server; not a command run
// in a terminal, and not the uninstaller's cleanup, which it waits for) with RedirectionGuard on,
// unless this copy is already the restarted one.
func needsRestart(guarded bool, cmd string, restarted bool) bool {
	if !guarded || restarted {
		return false
	}
	switch cmd {
	case "", "serve", "desktop":
		return true
	}
	return false
}

// logGuardNote writes guardNote to the log (and so into problem reports).
func logGuardNote() {
	if guardNote != "" {
		log.Print(guardNote)
	}
}
