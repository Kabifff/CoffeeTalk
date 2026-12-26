// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package proc

import (
	"os"
	"strconv"
	"strings"
)

// Memory is how much memory the computer has, and how much of it programs can still get, in bytes
// (Linux and Android only).
func Memory() (total, free int64, ok bool) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, false
	}
	total, free = kbField(string(b), "MemTotal:"), kbField(string(b), "MemAvailable:")
	return total, free, total > 0 && free > 0
}

// MemoryOf is how much of the computer's memory a process holds, which comes free when it ends.
// Files it has mapped don't count: Memory already sees those as free.
func MemoryOf(pid int) int64 {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	return kbField(string(b), "RssAnon:") + kbField(string(b), "RssShmem:")
}

// kbField reads a line like "MemTotal:  16384 kB", in bytes (0 if it isn't there).
func kbField(text, name string) int64 {
	for _, l := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(l, name); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "kB")), 10, 64)
			return n << 10
		}
	}
	return 0
}
