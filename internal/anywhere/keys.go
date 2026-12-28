// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"errors"
	"fmt"
	"strings"
)

// Shortcut is a key with any of Ctrl, Alt, Shift and Win held.
type Shortcut struct {
	Mods uint32 // as RegisterHotKey takes them
	Key  uint32 // Windows' virtual key code
}

const (
	modAlt   = 1
	modCtrl  = 2
	modShift = 4
	modWin   = 8
)

var modNames = []struct {
	name string
	bit  uint32
}{{"Ctrl", modCtrl}, {"Alt", modAlt}, {"Shift", modShift}, {"Win", modWin}}

// Keys other than letters, digits and F1 to F24. app.js knows the same names (SHORTCUT_KEYS).
var keyNames = map[string]uint32{
	"Space": 0x20, "PageUp": 0x21, "PageDown": 0x22, "End": 0x23, "Home": 0x24,
	"Insert": 0x2D, "Pause": 0x13, "ScrollLock": 0x91,
}

// alone are the keys that may be a shortcut by themselves: ones hardly anyone types with.
func alone(vk uint32) bool {
	return vk >= 0x70 && vk <= 0x87 || vk == keyNames["Pause"] || vk == keyNames["ScrollLock"] || vk == keyNames["Insert"]
}

// ParseShortcut reads a shortcut like "Ctrl+Alt+D" or "F8", and says what's wrong with one that
// can't work.
func ParseShortcut(text string) (Shortcut, error) {
	var s Shortcut
	parts := strings.Split(text, "+")
	for _, p := range parts[:len(parts)-1] {
		bit := uint32(0)
		for _, m := range modNames {
			if strings.EqualFold(strings.TrimSpace(p), m.name) {
				bit = m.bit
			}
		}
		if bit == 0 || s.Mods&bit != 0 {
			return s, fmt.Errorf("%q isn't a shortcut", text)
		}
		s.Mods |= bit
	}
	name := strings.TrimSpace(parts[len(parts)-1])
	var f int
	switch {
	case len(name) == 1 && (name[0] >= '0' && name[0] <= '9' || name[0]|0x20 >= 'a' && name[0]|0x20 <= 'z'):
		s.Key = uint32(strings.ToUpper(name)[0])
	case len(name) > 1 && name[0]|0x20 == 'f' && scanF(name[1:], &f):
		s.Key = uint32(0x6F + f)
	default:
		for n, vk := range keyNames {
			if strings.EqualFold(n, name) {
				s.Key = vk
			}
		}
	}
	switch {
	case s.Key == 0:
		return s, fmt.Errorf("%q isn't a shortcut", text)
	case s.Key == 0x7B: // Windows keeps it for debuggers
		return s, errors.New("Windows keeps F12 for itself. Pick another key")
	case s.Mods&^modShift == 0 && !alone(s.Key):
		return s, errors.New("a shortcut needs Ctrl, Alt or Win, or a key like F8, so it doesn't get in the way of typing")
	case s.Mods == modCtrl && strings.ContainsRune("ACVXZY", rune(s.Key)):
		return s, fmt.Errorf("every program needs %s for itself. Pick another shortcut", s)
	}
	return s, nil
}

// scanF reads the number of a function key.
func scanF(digits string, n *int) bool {
	for _, d := range digits {
		if d < '0' || d > '9' || len(digits) > 2 {
			return false
		}
		*n = *n*10 + int(d-'0')
	}
	return *n >= 1 && *n <= 24
}

func (s Shortcut) String() string {
	var b strings.Builder
	for _, m := range modNames {
		if s.Mods&m.bit != 0 {
			b.WriteString(m.name + "+")
		}
	}
	switch {
	case s.Key >= 0x70 && s.Key <= 0x87:
		fmt.Fprintf(&b, "F%d", s.Key-0x6F)
	case s.Key >= '0' && s.Key <= '9' || s.Key >= 'A' && s.Key <= 'Z':
		b.WriteByte(byte(s.Key))
	default:
		for n, vk := range keyNames {
			if vk == s.Key {
				b.WriteString(n)
			}
		}
	}
	return b.String()
}
