// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package desktop

import "errors"

// CanStartAtLogin is false outside Windows: use the system's own way of starting programs.
const CanStartAtLogin = false

// StartAtLogin is always false outside Windows.
func StartAtLogin() bool { return false }

// SetStartAtLogin isn't available outside Windows.
func SetStartAtLogin(on bool) error {
	return errors.New("starting with the computer is only built in on Windows; use your system's startup settings")
}
