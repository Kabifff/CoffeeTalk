// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package listen

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf16"

	"github.com/Kabifff/CoffeeTalk/internal/shine"
)

// Sound is plain sound: one channel of 16-bit samples.
type Sound struct {
	Rate    int
	Samples []int16
}

// Seconds is how long it lasts.
func (s *Sound) Seconds() float64 {
	if s.Rate == 0 {
		return 0
	}
	return float64(len(s.Samples)) / float64(s.Rate)
}

// Add puts more sound at the end, followed by a pause of so many seconds.
func (s *Sound) Add(more Sound, pause float64) error {
	if s.Rate == 0 {
		s.Rate = more.Rate
	}
	if s.Rate != more.Rate {
		return fmt.Errorf("the voice changed from %d to %d samples a second", s.Rate, more.Rate)
	}
	s.Samples = append(s.Samples, more.Samples...)
	s.Samples = append(s.Samples, make([]int16, int(pause*float64(s.Rate)))...)
	return nil
}

// ReadWAV reads what Piper answers with: a WAV file with one channel of 16-bit samples.
func ReadWAV(b []byte) (Sound, error) {
	bad := errors.New("the voice didn't send sound that can be read")
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return Sound{}, bad
	}
	var s Sound
	for b = b[12:]; len(b) >= 8; {
		id, size := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:8]))
		b = b[8:]
		if size > len(b) { // a stream doesn't know its length when it starts
			size = len(b)
		}
		switch id {
		case "fmt ":
			if size < 16 || binary.LittleEndian.Uint16(b) != 1 || binary.LittleEndian.Uint16(b[2:]) != 1 || binary.LittleEndian.Uint16(b[14:]) != 16 {
				return Sound{}, bad
			}
			s.Rate = int(binary.LittleEndian.Uint32(b[4:]))
		case "data":
			if s.Rate == 0 {
				return Sound{}, bad
			}
			s.Samples = make([]int16, size/2)
			for i := range s.Samples {
				s.Samples[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
			}
			return s, nil
		}
		b = b[min(size+size&1, len(b)):]
	}
	return Sound{}, bad
}

const (
	bitrate   = 64  // thousand bits a second: plenty for one voice, about 29 MB an hour
	perFrame  = 576 // samples in each frame, at the rates below
	bitrateAt = 8   // 64 in the format's list of bitrates, at the rates below
)

// MP3 packs sound as an MP3 file. Files made with the same voice can be put one after another to
// make a longer one: each is whole frames that don't depend on others.
func MP3(s Sound) ([]byte, error) {
	switch s.Rate {
	case 16000, 22050, 24000: // the format's lower rates, which all voices offered use
	default:
		return nil, fmt.Errorf("a voice with %d samples a second can't be saved", s.Rate)
	}
	enc := shine.NewEncoder(s.Rate, 1)
	slots := perFrame * bitrate * 1000 / 8 / float64(s.Rate)
	enc.Mpeg.Bitrate, enc.Mpeg.BitrateIndex = bitrate, bitrateAt
	enc.Mpeg.WholeSlotsPerFrame = int64(slots)
	enc.Mpeg.FracSlotsPerFrame = slots - float64(int64(slots))
	enc.Mpeg.SlotLag, enc.Mpeg.Padding = -enc.Mpeg.FracSlotsPerFrame, 0
	// The encoder keeps the last few bytes to itself, so a frame of silence goes after the sound and
	// isn't kept. The sound also has to fill its last frame.
	frames := (len(s.Samples) + perFrame - 1) / perFrame
	var out bytes.Buffer
	buf := make([]int16, perFrame)
	for i := range frames + 1 {
		n := 0
		if i < frames {
			n = copy(buf, s.Samples[i*perFrame:])
		}
		clear(buf[n:])
		data, size := enc.EncodeBufferInterleaved(buf)
		out.Write(data[:size])
	}
	b := out.Bytes()
	end := 0
	for range frames {
		n := frameSize(b[end:], s.Rate)
		if n == 0 || end+n > len(b) {
			return nil, errors.New("the sound couldn't be packed")
		}
		end += n
	}
	return b[:end], nil
}

// frameSize is the length of the frame b starts with, or 0 when it doesn't start with one.
func frameSize(b []byte, rate int) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0
	}
	return perFrame/8*bitrate*1000/rate + int(b[2]>>1&1)
}

// Tag is what goes in front of an MP3 file so players show its name (ID3v2.3).
func Tag(title, album string) []byte {
	var frames bytes.Buffer
	for _, f := range [][2]string{{"TIT2", title}, {"TALB", album}, {"TCON", "Speech"}} {
		text := []byte{1, 0xff, 0xfe} // UTF-16, with its byte order first
		for _, u := range utf16.Encode([]rune(f[1])) {
			text = binary.LittleEndian.AppendUint16(text, u)
		}
		frames.WriteString(f[0])
		frames.Write(binary.BigEndian.AppendUint32(nil, uint32(len(text))))
		frames.Write([]byte{0, 0})
		frames.Write(text)
	}
	n := frames.Len()
	head := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
	return append(head, frames.Bytes()...)
}
