// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package auth

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

// The SHA-1 test values from RFC 6238, appendix B (the last 6 of the 8 digits).
func TestTOTPMatchesTheRFC(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for _, c := range []struct {
		at   int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}, {20000000000, "353130"}} {
		got, err := TOTPCode(secret, TOTPStep(time.Unix(c.at, 0)))
		if err != nil || got != c.want {
			t.Errorf("at %d: got %q, %v; want %q", c.at, got, err, c.want)
		}
	}
}

func TestCheckTOTP(t *testing.T) {
	secret := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	code, _ := TOTPCode(secret, TOTPStep(now))
	step, ok := CheckTOTP(secret, code[:3]+" "+code[3:], now, 0)
	if !ok || step != TOTPStep(now) {
		t.Fatal("the current code, typed with a space, was refused")
	}
	if _, ok := CheckTOTP(secret, code, now, step); ok {
		t.Error("the same code worked twice")
	}
	if _, ok := CheckTOTP(secret, code, now.Add(30*time.Second), 0); !ok {
		t.Error("a code from 30 seconds ago (a slow phone clock) was refused")
	}
	if _, ok := CheckTOTP(secret, code, now.Add(2*time.Minute), 0); ok {
		t.Error("a two-minute-old code worked")
	}
	if _, ok := CheckTOTP(secret, "000000", now, 0); ok && code != "000000" {
		t.Error("a wrong code worked")
	}
	if _, ok := CheckTOTP(secret, "12345", now, 0); ok {
		t.Error("a 5-digit code worked")
	}
	uri := TOTPURI("CoffeeTalk", "chris", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/CoffeeTalk:chris?") || !strings.Contains(uri, "secret="+secret) {
		t.Errorf("uri %q", uri)
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes := NewRecoveryCodes(10)
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 9 || c[4] != '-' || strings.ContainsAny(c, "01ilo") {
			t.Errorf("code %q", c)
		}
		if seen[c] {
			t.Errorf("duplicate %q", c)
		}
		seen[c] = true
	}
	if NormalizeRecoveryCode(" K7XM-3QPD ") != "k7xm3qpd" {
		t.Error("normalize")
	}
}
