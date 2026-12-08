// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package update

import (
	"strconv"
	"strings"
)

// Newer reports whether version a is newer than b. Versions look like 0.2.0, v0.2.0 or
// 0.2.0-dev.7 (a test build, which comes before 0.2.0).
func Newer(a, b string) bool { return compare(a, b) > 0 }

func compare(a, b string) int {
	an, ap := split(a)
	bn, bp := split(b)
	for i := 0; i < 3; i++ {
		if an[i] != bn[i] {
			if an[i] > bn[i] {
				return 1
			}
			return -1
		}
	}
	switch {
	case ap == "" && bp == "":
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	}
	ai, bi := strings.Split(ap, "."), strings.Split(bp, ".")
	for i := 0; i < len(ai) && i < len(bi); i++ {
		x, xerr := strconv.Atoi(ai[i])
		y, yerr := strconv.Atoi(bi[i])
		switch {
		case xerr == nil && yerr == nil:
			if x != y {
				if x > y {
					return 1
				}
				return -1
			}
		case ai[i] != bi[i]:
			if ai[i] > bi[i] {
				return 1
			}
			return -1
		}
	}
	switch {
	case len(ai) > len(bi):
		return 1
	case len(ai) < len(bi):
		return -1
	}
	return 0
}

func split(v string) ([3]int, string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	v, _, _ = strings.Cut(v, "+")
	core, pre, _ := strings.Cut(v, "-")
	var n [3]int
	for i, p := range strings.SplitN(core, ".", 3) {
		n[i], _ = strconv.Atoi(p)
	}
	return n, pre
}
