// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package proc

// KeepAwake keeps Windows from sleeping while a reply is written. Elsewhere it does nothing: the
// phone app holds its own wake lock while its on-phone server runs.
func KeepAwake(on bool) {}

// NoThrottle stops Windows 11 slowing a process when its windows are hidden. Elsewhere it does nothing.
func NoThrottle(pid int) {}
