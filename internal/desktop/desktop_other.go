// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

// Package desktop gives CoffeeTalk its own window on Windows. Elsewhere, open the address in a browser.
package desktop

// Available is true where CoffeeTalk can open its own window.
const Available = false

// ShowError has nothing to show outside Windows; errors go to the terminal.
func ShowError(title, msg string) {}

// Run isn't used outside Windows.
func Run(url, dataDir string, showWindow bool, shutdown func()) {}

// OpenWindowOnly isn't used outside Windows.
func OpenWindowOnly(url, dataDir string) {}

// Visible is always false outside Windows.
func Visible() bool { return false }

// Quit has nothing to close outside Windows.
func Quit() {}

// AddTrayItem does nothing outside Windows.
func AddTrayItem(title, tip string, click func()) (show func()) { return func() {} }
