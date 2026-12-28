// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestShortcuts(t *testing.T) {
	for in, want := range map[string]string{
		"Ctrl+Alt+D": "Ctrl+Alt+D", "alt+ctrl+r": "Ctrl+Alt+R", "F8": "F8", "Shift+F24": "Shift+F24", "Win+Space": "Win+Space",
		"Pause": "Pause", "Ctrl+Shift+5": "Ctrl+Shift+5", "Ctrl+scrolllock": "Ctrl+ScrollLock",
	} {
		s, err := ParseShortcut(in)
		if err != nil || s.String() != want {
			t.Errorf("%q: %q, %v", in, s, err)
		}
	}
	for _, in := range []string{"", "+", "D", "Shift+D", "Space", "Ctrl", "Ctrl+", "Ctrl+Ctrl+D", "F12", "Ctrl+F12", "F0", "F25", "F008", "Ctrl+C", "Ctrl+Å", "Hyper+D"} {
		if s, err := ParseShortcut(in); err == nil {
			t.Errorf("%q was taken as %q", in, s)
		}
	}
	for _, in := range []string{DefaultDictate, DefaultRewrite} {
		if _, err := ParseShortcut(in); err != nil {
			t.Error(err)
		}
	}
}

func TestSound(t *testing.T) {
	loud := make([]byte, 3200)
	for i := range 1600 {
		v := int16(8192)
		if i%2 == 1 {
			v = -v
		}
		binary.LittleEndian.PutUint16(loud[2*i:], uint16(v))
	}
	if l := level(loud); l < 0.249 || l > 0.251 {
		t.Errorf("level: %v", l)
	}
	if level(make([]byte, 3200)) >= quietest || level(nil) != 0 {
		t.Error("silence isn't quiet")
	}
	wav := wavFile(loud)
	if len(wav) != 3244 || !bytes.HasPrefix(wav, []byte("RIFF")) || binary.LittleEndian.Uint32(wav[40:]) != 3200 || !bytes.Equal(wav[44:], loud) {
		t.Error("bad WAV file")
	}
}
