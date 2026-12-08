// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package report

import (
	"os"
	"runtime"
	"strings"
)

// SystemInfo describes the computer or phone.
func SystemInfo() string {
	name := runtime.GOOS
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				name = strings.Trim(v, `"`)
			}
		}
	}
	if os.Getenv("ANDROID_ROOT") != "" || runtime.GOOS == "android" {
		name = "Android"
	}
	return name + ", " + goSystem()
}
