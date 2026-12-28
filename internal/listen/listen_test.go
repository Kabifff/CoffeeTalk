// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package listen

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func texts(ps []Piece) []string {
	var out []string
	for _, p := range ps {
		t := p.Text
		if p.Heading {
			t = "# " + t
		}
		out = append(out, t)
	}
	return out
}

func same(t *testing.T, got []Piece, want ...string) {
	t.Helper()
	if !slices.Equal(texts(got), want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(texts(got), "\n"), strings.Join(want, "\n"))
	}
}

// A PDF's lines go back together, without what's printed on every page.
func TestPDF(t *testing.T) {
	var b strings.Builder
	for i, body := range []string{
		"Chapter One\nThe river runs through the middle of the city, and the people who\nlive beside it have learned to watch the water in the spring, when the ice\nbreaks.\nSome years it only rises a little. In other years the park is under wa-\nter for a month, and the boats are moved up the hill to wait for the sum-",
		"mer. Nobody minds very much, because the flood brings the whole town to\nthe bridge to look, and somebody always sells coffee there.\nWhat the numbers say\nThe highest water was in 1965, when it reached twenty-six feet at the\ngauge downtown and stayed there for two days.",
		"The well-\nknown photographs were taken from the roof of the depot, which has since\nbeen turned into offices.",
	} {
		fmt.Fprintf(&b, "--- Page %d ---\nA HISTORY OF THE RIVER\n%s\n%d\n\n", i+1, body, i+1)
	}
	got := Script(b.String())
	same(t, got,
		"# Chapter One",
		"The river runs through the middle of the city, and the people who live beside it have learned to watch the water in the spring, when the ice breaks.",
		"Some years it only rises a little. In other years the park is under water for a month, and the boats are moved up the hill to wait for the summer. Nobody minds very much, because the flood brings the whole town to the bridge to look, and somebody always sells coffee there.",
		"# What the numbers say",
		"The highest water was in 1965, when it reached twenty-six feet at the gauge downtown and stayed there for two days.",
		"The well-known photographs were taken from the roof of the depot, which has since been turned into offices.")
	if got[2].Page != 1 || got[3].Page != 2 || got[5].Page != 3 {
		t.Errorf("pages: %+v", got)
	}
}

// A reply or a report: no Markdown marks, code, addresses, citations or list of sources.
func TestMarkdown(t *testing.T) {
	same(t, Script("## The **best** kettles 🎉\n\nIt boils in *three* minutes [1][2], see [the test](https://example.com/a) or https://www.example.org/x?y=1.\n\n"+
		"- First: `quiet`\n- Second\n\n1. Fill it\n2. Wait\n\n```go\nfunc main() {}\n```\n\n| Name | Price |\n| --- | --- |\n| Bee | $20 |\n\n---\n\nSnake_case_words stay &amp; so does 5 * 3 * 2.\n\n### Sources\n\n- [1] [A page](<https://example.com>)\n- [2] [B](<https://example.com/b>)\n"),
		"# The best kettles",
		"It boils in three minutes, see the test or example.org.",
		"First: quiet", "Second", "1. Fill it", "2. Wait",
		"Name, Price.", "Bee, $20.",
		"Snake_case_words stay & so does 5 * 3 * 2.")
	// A heading called Sources in an ordinary text stays, with what's under it.
	same(t, Script("# Sources\n\nThe spring is the source of the river."), "# Sources", "The spring is the source of the river.")
}

// Text whose lines are paragraphs isn't glued together.
func TestPlainLines(t *testing.T) {
	long := strings.Repeat("Every line of this one is a paragraph that goes on for quite a while. ", 4)
	same(t, Script(long+"\nShort one\n"+long), strings.TrimSpace(long), "Short one", strings.TrimSpace(long))
	if got := Script(" \n--- Page 1 ---\n12\n***\n🎉"); len(got) != 0 {
		t.Errorf("nothing to read, got %q", texts(got))
	}
}

func TestSplit(t *testing.T) {
	sentence := "Dr. Olson measured the water at 4.5 feet and wrote it down in the book by the door. "
	got := Script(strings.Repeat(sentence, 20))
	all := ""
	for i, p := range got {
		if n := utf8.RuneCountInString(p.Text); n > maxPiece || !strings.HasPrefix(p.Text, "Dr.") || p.More != (i < len(got)-1) {
			t.Errorf("piece of %d: %+v", n, p)
		}
		all += p.Text + " "
	}
	if all != strings.Repeat(sentence, 20) {
		t.Error("words were lost")
	}
	// No place to cut at all, and other alphabets.
	for _, s := range []string{strings.Repeat("x", 2000), strings.Repeat("川の水位は春に上がる。", 200)} {
		if got := strings.Join(split(s), ""); got != s {
			t.Errorf("lost some of %.20s", s)
		}
	}
}

func tone(rate int, seconds float64) Sound {
	s := Sound{Rate: rate, Samples: make([]int16, int(seconds*float64(rate)))}
	for i := range s.Samples {
		s.Samples[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
	}
	return s
}

// The files are whole frames, so they can follow each other in one file.
func TestMP3(t *testing.T) {
	for _, rate := range []int{16000, 22050, 24000} {
		s := tone(rate, 2.5)
		b, err := MP3(s)
		if err != nil {
			t.Fatal(err)
		}
		both := append(slices.Clone(b), b...)
		frames, at := 0, 0
		for at < len(both) {
			n := frameSize(both[at:], rate)
			if n == 0 {
				t.Fatalf("%d: no frame at %d of %d", rate, at, len(both))
			}
			at += n
			frames++
		}
		if want := 2 * ((len(s.Samples) + perFrame - 1) / perFrame); at != len(both) || frames != want {
			t.Errorf("%d: %d frames, want %d; %d of %d bytes", rate, frames, want, at, len(both))
		}
	}
	// A silent frame has no sound in it: its spare room isn't counted as sound, which stops Chrome
	// (see internal/shine/doc.go).
	b, err := MP3(Sound{Rate: 22050, Samples: make([]int16, perFrame)})
	if err != nil {
		t.Fatal(err)
	}
	if bits := (int(b[5])<<16 | int(b[6])<<8 | int(b[7])) >> 11 & 0xfff; bits != 0 {
		t.Errorf("silence takes %d bits", bits)
	}
	if _, err := MP3(tone(11111, 1)); err == nil {
		t.Error("a rate MP3 doesn't have was taken")
	}
}

func TestReadWAV(t *testing.T) {
	wav := func(channels uint16, extra string) []byte {
		b := []byte("RIFF\xff\xff\xff\xffWAVE" + extra + "fmt \x10\x00\x00\x00")
		b = binary.LittleEndian.AppendUint16(b, 1)
		b = binary.LittleEndian.AppendUint16(b, channels)
		b = binary.LittleEndian.AppendUint32(b, 22050)
		b = append(b, 0, 0, 0, 0, 2, 0, 16, 0)
		return append(b, "data\xff\xff\xff\xff\x01\x00\xff\xff"...)
	}
	for _, extra := range []string{"", "LIST\x03\x00\x00\x00abc\x00"} {
		if s, err := ReadWAV(wav(1, extra)); err != nil || s.Rate != 22050 || !slices.Equal(s.Samples, []int16{1, -1}) {
			t.Errorf("%+v %v", s, err)
		}
	}
	for _, b := range [][]byte{nil, []byte("RIFF....WAVE"), []byte("RIFF....WAVEdata\x02\x00\x00\x00ab"), wav(2, ""), []byte("RIFF....WAVEfmt \x02\x00\x00\x00ab")} {
		if _, err := ReadWAV(b); err == nil {
			t.Errorf("took %q", b)
		}
	}
}
