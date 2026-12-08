// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build !notailscale

package remote

import "testing"

func TestHasCert(t *testing.T) {
	domains := []string{"kaffeprat.tail1234.ts.net."}
	if !hasCert(domains, "kaffeprat.tail1234.ts.net") {
		t.Error("the computer's own name should have a certificate")
	}
	if !hasCert(domains, "Kaffeprat.Tail1234.ts.net") {
		t.Error("names are compared without case")
	}
	if hasCert(domains, "other.tail1234.ts.net") || hasCert(nil, "kaffeprat.tail1234.ts.net") {
		t.Error("no certificate for other names, or with HTTPS off")
	}
}
