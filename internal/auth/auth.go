// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package auth hashes passwords, makes tokens and slows down password guessing.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id settings (OWASP's recommended minimum: 19 MiB, 2 passes). Light enough for phones.
const (
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
	argonKeyLen  = 32
)

// HashPassword returns an encoded Argon2id hash.
func HashPassword(pw string) (string, error) {
	if err := CheckPasswordRules(pw); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// CheckPassword compares a password with an encoded hash in constant time.
func CheckPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is checked when a username doesn't exist, so timing doesn't reveal which names exist.
var dummyHash, _ = HashPassword("not-a-real-password-coffeetalk")

// CheckDummy burns the same time as a real password check.
func CheckDummy(pw string) { CheckPassword(pw, dummyHash) }

// CheckPasswordRules enforces a sensible minimum: at least 10 characters.
func CheckPasswordRules(pw string) error {
	if utf8.RuneCountInString(pw) < 10 {
		return errors.New("passwords need at least 10 characters (a short phrase works well)")
	}
	if len(pw) > 512 {
		return errors.New("that password is too long")
	}
	return nil
}

// CheckUsername allows letters, numbers, dot, dash and underscore, 2–32 characters.
func CheckUsername(u string) error {
	if len(u) < 2 || len(u) > 32 {
		return errors.New("usernames are 2 to 32 characters")
	}
	for _, r := range u {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return errors.New("usernames can use letters, numbers, dots, dashes and underscores")
		}
	}
	return nil
}

// NewToken returns a random token with a prefix, e.g. "kps_…" for sessions or "kp_…" for API keys.
func NewToken(prefix string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// HashToken returns the SHA-256 of a token; only hashes are stored.
func HashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// Limiter slows down password guessing: after too many failures from one address
// or against one username, further attempts are refused for a while.
type Limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	Max      int
	Window   time.Duration
}

// NewLimiter allows max failures per window per key.
func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{failures: map[string][]time.Time{}, Max: max, Window: window}
}

func (l *Limiter) prune(key string, t time.Time) []time.Time {
	list := l.failures[key]
	keep := list[:0]
	for _, f := range list {
		if t.Sub(f) < l.Window {
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = keep
	return keep
}

// Blocked reports whether any of the keys has too many recent failures.
func (l *Limiter) Blocked(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := time.Now()
	for _, k := range keys {
		if len(l.prune(k, t)) >= l.Max {
			return true
		}
	}
	return false
}

// Fail records a failure for each key.
func (l *Limiter) Fail(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := time.Now()
	for _, k := range keys {
		l.failures[k] = append(l.prune(k, t), t)
	}
}

// Reset clears failures for the keys after a successful sign-in.
func (l *Limiter) Reset(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		delete(l.failures, k)
	}
}
