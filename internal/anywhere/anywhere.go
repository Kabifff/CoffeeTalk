// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package anywhere brings CoffeeTalk into other Windows programs: hold a shortcut and talk, and the
// words are written where the cursor is; or select text, press another shortcut, and have it
// corrected or reworded in place.
//
// Windows itself watches for the two shortcuts (RegisterHotKey), so CoffeeTalk never sees anything
// else that's typed. The microphone is open only while someone dictates.
package anywhere

import (
	"context"
	"encoding/binary"
	"math"
	"time"
)

// Brain does the thinking: speech to text, and rewriting with a chat model.
type Brain interface {
	// Problem says why something can't work right now, or "".
	Problem(dictating bool) string
	// Warm gets speech recognition going while the person is still talking.
	Warm()
	// Dictate turns a WAV recording into the text to write.
	Dictate(ctx context.Context, wav []byte, tidy bool) (string, error)
	// Rewrite changes text in one of the Styles. status hears how loading a model is going.
	Rewrite(ctx context.Context, style, text string, status func(string)) (string, error)
}

// Style is one way to change selected text.
type Style struct{ ID, Label string }

// Styles are the choices in the menu, in order. The letter after & picks one from the keyboard.
var Styles = []Style{
	{"fix", "&Fix spelling and grammar"},
	{"friendlier", "F&riendlier"},
	{"formal", "&More formal"},
	{"shorter", "&Shorter"},
}

// Settings are what an admin chooses in Settings → Other apps.
type Settings struct {
	On      bool   `json:"on"`
	Dictate string `json:"dictate"` // shortcut, like "Ctrl+Alt+D"
	Rewrite string `json:"rewrite"`
	Tidy    bool   `json:"tidy"` // leave out "um" and false starts
}

// The shortcuts until someone picks others.
const (
	DefaultDictate = "Ctrl+Alt+D"
	DefaultRewrite = "Ctrl+Alt+R"
)

// Problems are shortcuts that can't be used, usually because another program has them.
type Problems struct {
	Dictate string `json:"dictate,omitempty"`
	Rewrite string `json:"rewrite,omitempty"`
}

const (
	tapTime     = 350 * time.Millisecond // let go sooner than this, and it goes on listening until the next press
	longestTalk = 5 * time.Minute
	sampleRate  = 16000
	quietest    = 0.003 // sound level below which nobody said anything
)

// wavFile wraps 16-bit mono sound in a WAV header.
func wavFile(pcm []byte) []byte {
	h := make([]byte, 44, 44+len(pcm))
	le := binary.LittleEndian
	copy(h, "RIFF")
	le.PutUint32(h[4:], uint32(36+len(pcm)))
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 16)
	le.PutUint16(h[20:], 1) // plain samples
	le.PutUint16(h[22:], 1)
	le.PutUint32(h[24:], sampleRate)
	le.PutUint32(h[28:], sampleRate*2)
	le.PutUint16(h[32:], 2)
	le.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	le.PutUint32(h[40:], uint32(len(pcm)))
	return append(h, pcm...)
}

// level is how loud 16-bit sound is, from 0 to 1.
func level(pcm []byte) float64 {
	n := len(pcm) / 2
	if n == 0 {
		return 0
	}
	sum := 0.0
	for i := range n {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) / 32768
		sum += v * v
	}
	return math.Sqrt(sum / float64(n))
}
