// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package proc

import "errors"

// RedirectionGuarded is a Windows setting; it's never on elsewhere.
func RedirectionGuarded() bool { return false }

// StartFromDesktop is only needed on Windows.
func StartFromDesktop(args []string, env ...string) error {
	return errors.New("only on Windows")
}
