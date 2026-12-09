// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import "strings"

// Small local models sometimes fall into a loop: the same passage again and again, often with a
// word changing here and there, until the reply fills the whole context many minutes later.
// loopGuard notices that early, so the reply stops after a few rounds instead of dozens.
//
// It takes the last loopWindow bytes of the text and counts how often that exact stretch
// already appeared. Ordinary writing, code and lists don't repeat a quarter of a kilobyte word
// for word loopRepeats more times; a loop does.
const (
	loopWindow  = 256
	loopRepeats = 3    // earlier copies: the 4th time round is the one that stops it
	loopMinText = 1500 // shorter replies are left alone
	loopEvery   = 128  // bytes written between checks
)

// loopNote ends a reply that was stopped for going round in circles.
const loopNote = "\n\n*(stopped: the model kept repeating itself. Try again, or set “Repeated passages” to about 0.8 under More sampling settings in Chat options.)*"

type loopGuard struct{ checked int }

// looping reports whether text has started going round in circles and, if so, where to cut it
// so that one round of the passage is kept, ending at a sentence or line break.
func (g *loopGuard) looping(text string) (cut int, ok bool) {
	n := len(text)
	if n < g.checked { // the text got shorter (words moved to the thinking before a tool call)
		g.checked = 0
	}
	if n < loopMinText || n-g.checked < loopEvery {
		return 0, false
	}
	g.checked = n
	tail, earlier := text[n-loopWindow:], text[:n-loopWindow]
	if strings.Count(earlier, tail) < loopRepeats {
		return 0, false
	}
	first := strings.Index(earlier, tail)
	second := first + 1 + strings.Index(earlier[first+1:], tail)
	// text[:second] holds everything before the loop plus one full round of it.
	for i := second - 1; i > first; i-- {
		switch c := text[i]; {
		case c == '\n':
			return i, true
		case c == '.' || c == '!' || c == '?':
			next := text[i+1:]
			if strings.HasPrefix(next, "\"") || strings.HasPrefix(next, "”") || strings.HasPrefix(next, "’") || strings.HasPrefix(next, "*") {
				_, size := firstRune(next)
				return i + 1 + size, true
			}
			if next == "" || next[0] == ' ' || next[0] == '\n' {
				return i + 1, true
			}
		}
	}
	return second, true
}

func firstRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}

// cutTo shortens b to its first n bytes.
func cutTo(b *strings.Builder, n int) {
	s := b.String()
	if n < 0 {
		n = 0
	}
	if n >= len(s) {
		return
	}
	b.Reset()
	b.WriteString(strings.TrimRight(s[:n], " \t\n"))
}
