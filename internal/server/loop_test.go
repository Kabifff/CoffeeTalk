// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// feed writes text in small pieces, the way a model streams it, and returns where the guard
// stopped it (the length written so far and the cut), or -1s if it never did.
func feed(text string) (at, cut int) {
	var g loopGuard
	for n := 7; n <= len(text); n += 7 {
		if c, ok := g.looping(text[:n]); ok {
			return n, c
		}
	}
	return -1, -1
}

// A real loop from a small model: one passage over and over, picking up a stray "a-" here
// and there each time round.
func TestLoopGuardStopsARepeatingPassage(t *testing.T) {
	intro := "The silence of the city was the first thing that killed the morale of New Aether. Elias Thorne stood by the window, his breath blooming in a white plume of frost against the glass. "
	passage := []string{"In the command center, Commander Elias Thorne watched the monitors.", "The Daedalus was dying, and the Xylos were treating it like a piece of fruit.",
		"\"They're eating the ship,\" he whispered, his voice cracking over the internal comms.", "\"They aren't just stealing the power; they're liquefying the structural integrity of the hull. They're erasing us.\"",
		"The Xylos were a Tier-3 civilization, but they were scavengers.", "They viewed humanity as a biological anomaly, a source of heat and motion to be harvested."}
	var b strings.Builder
	b.WriteString(intro)
	for round := 0; round < 40; round++ {
		for i, s := range passage {
			if round > 2 && (round+i)%7 == 0 { // the mutations creep in
				s = strings.Replace(s, " the ", " the-", 1)
			}
			b.WriteString(s + " ")
		}
	}
	text := b.String()
	round := len(strings.Join(passage, " "))
	at, cut := feed(text)
	if at < 0 {
		t.Fatal("never noticed the loop")
	}
	if at > len(intro)+6*round {
		t.Errorf("noticed only after %d bytes (%.1f rounds)", at, float64(at-len(intro))/float64(round))
	}
	kept := text[:cut]
	if n := strings.Count(kept, "The Daedalus was dying"); n < 1 || n > 2 {
		t.Errorf("kept %d copies of the passage:\n%s", n, kept)
	}
	if !strings.HasSuffix(strings.TrimSpace(kept), ".") && !strings.HasSuffix(strings.TrimSpace(kept), "\"") {
		t.Errorf("cut mid-sentence: %q", kept[len(kept)-40:])
	}
}

func TestLoopGuardLeavesOrdinaryWritingAlone(t *testing.T) {
	// Long writing with no repeats.
	var story strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&story, "Sentence number %d tells a different part of the story about radio %d. ", i, i*7)
	}
	// A song whose chorus comes back three times.
	chorus := "Oh the long cold night over Saint Paul, the needles in the sky can't take it all, we keep the fire low and we keep it small, and we sing until the morning comes to call.\n"
	var song strings.Builder
	for i := 0; i < 3; i++ {
		fmt.Fprintf(&song, "Verse %d: the snow came down on Varick Street, and every window held a different light, number %d.\n", i, i)
		song.WriteString(chorus)
	}
	// Code with many short, similar lines.
	var code strings.Builder
	code.WriteString("```go\nfunc table() []int {\n\treturn []int{\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&code, "\t\t%d,\n", i*i)
	}
	code.WriteString("\t}\n}\n```\n")
	for name, text := range map[string]string{"story": story.String(), "song": strings.Repeat("Intro line that sets the scene for the song. ", 20) + song.String(), "code": code.String()} {
		if at, _ := feed(text); at >= 0 {
			t.Errorf("%s: stopped after %d bytes, though it wasn't looping", name, at)
		}
	}
}

// The whole way through: a model that loops is stopped, its reply cut back to one round and
// ended with a note, and the saved reply matches what was shown.
func TestLoopingReplyIsStopped(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]string{"model": model}, &chat)
	evs := admin.stream(chat.ID, map[string]any{"content": "write a looping story"}, nil)
	var deltas strings.Builder
	for _, e := range evs {
		if e.Type == "delta" {
			deltas.WriteString(e.Text)
		}
	}
	last := evs[len(evs)-1]
	if last.Type != "done" || last.Message == nil {
		t.Fatalf("events: %+v", evs)
	}
	got := last.Message.Content
	if !strings.HasSuffix(got, loopNote) {
		t.Fatalf("no note at the end: %q", got)
	}
	if n := strings.Count(got, "never sent a single word"); n < 1 || n > 2 {
		t.Errorf("kept %d copies:\n%s", n, got)
	}
	if n := strings.Count(deltas.String(), "never sent a single word"); n > 20 {
		t.Errorf("streamed %d copies before stopping", n)
	}
	msgs, err := h.st.Messages(chat.ID)
	if err != nil || len(msgs) != 2 || msgs[1].Content != got {
		t.Fatalf("saved reply differs: %+v %v", msgs, err)
	}
}
