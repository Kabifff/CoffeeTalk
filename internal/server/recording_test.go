// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
)

// piece sends one piece of a recording, in which the fake speech engine hears some words.
func (c *client) piece(rec string, n int, start float64, said string) int {
	c.h.t.Helper()
	wav := append([]byte("RIFF"), make([]byte, 2000)...)
	req, _ := http.NewRequest("PUT", fmt.Sprintf("%s/api/recordings/%s/%d?start=%g", c.h.ts.URL, rec, n, start), bytes.NewReader(append(wav, "said:"+said...)))
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Error(err)
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestRecording(t *testing.T) {
	h := newHarness(t)
	chris := h.client()
	chris.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	file := filepath.Join(h.dir, "roomy.gguf")
	os.WriteFile(file, []byte("GGUF fake model"), 0o644)
	if err := h.st.SaveModel(&store.Model{ID: "roomy", Name: "Roomy", Source: "file", Path: file}); err != nil {
		t.Fatal(err)
	}
	chat := func() string {
		var c store.Chat
		if code := chris.do("POST", "/api/chats", map[string]string{}, &c); code != 200 {
			t.Fatalf("new chat: %d", code)
		}
		return c.ID
	}
	begin := func(id string, notes bool) string {
		t.Helper()
		var out struct{ ID, Title string }
		if code := chris.do("POST", "/api/chats/"+id+"/recording", map[string]any{"name": `Garden <"meeting">.m4a`, "seconds": 240, "notes": notes}, &out); code != 200 || out.ID == "" || !strings.HasPrefix(out.Title, "Garden") {
			t.Fatalf("start: %d %+v", code, out)
		}
		return out.ID
	}
	// The chat once nothing is being written in it.
	finished := func(id string) []store.Message {
		t.Helper()
		for i := 0; i < 400; i++ {
			if !h.srv.jobs.running(id) {
				msgs, err := h.st.Messages(id)
				if err != nil {
					t.Fatal(err)
				}
				return msgs
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("still being written")
		return nil
	}

	one := chat()
	if code := chris.do("POST", "/api/chats/"+one+"/recording", map[string]any{"name": "a.mp3", "seconds": 5}, nil); code != http.StatusConflict {
		t.Fatalf("without a speech model: %d", code)
	}
	md, _ := voice.FindModel("small.en")
	os.MkdirAll(filepath.Join(h.dir, "voice-models"), 0o755)
	f, _ := os.Create(filepath.Join(h.dir, "voice-models", md.File))
	f.Truncate(2 << 20)
	f.Close()

	rec := begin(one, true)
	if code := chris.do("POST", "/api/chats/"+one+"/recording", map[string]any{"name": "b.mp3", "seconds": 5}, nil); code != http.StatusConflict {
		t.Fatalf("two at once: %d", code)
	}
	// Only the person who started it can add to it.
	chris.do("POST", "/api/admin/users", map[string]any{"username": "sam", "password": "tea-and-radio-1"}, nil)
	sam := h.client()
	sam.do("POST", "/api/login", map[string]string{"username": "sam", "password": "tea-and-radio-1"}, nil)
	if code := sam.piece(rec, 0, 0, "Something else."); code != http.StatusGone {
		t.Fatalf("someone else's piece: %d", code)
	}
	// Out of order, and one of them twice.
	for _, p := range []struct {
		n    int
		said string
	}{{1, "Ryan orders the lumber by Friday."}, {0, "Let's build eight beds."}, {1, "Ryan orders the lumber by Friday."}} {
		if code := chris.piece(rec, p.n, float64(p.n)*120, p.said); code != 200 {
			t.Fatalf("piece %d: %d", p.n, code)
		}
	}
	if code := chris.do("POST", "/api/recordings/"+rec+"/end", map[string]any{"pieces": 2}, nil); code != 200 {
		t.Fatalf("end: %d", code)
	}
	msgs := finished(one)
	want := "<document name=\"Garden 'meeting' .m4a\" type=\"recording\">\n[0:00] Let's build eight beds.\n[2:00] Ryan orders the lumber by Friday.\n</document>\n\n" + notesRequest
	if len(msgs) != 2 || msgs[0].Content != want {
		t.Fatalf("transcript: %d messages, %q", len(msgs), msgs[0].Content)
	}
	if a := msgs[1].Content; msgs[1].Role != "assistant" || !strings.Contains(a, "[2:00] Ryan orders the lumber by Friday.") || !strings.HasSuffix(a, "\n\n## To-do\n- **Task** from the transcript of a recording, with the time each paragraph starts") {
		t.Fatalf("notes: %q", a)
	}
	if code := chris.piece(rec, 2, 240, "Too late."); code != http.StatusGone {
		t.Fatalf("a piece after the end: %d", code)
	}
	if left, _ := filepath.Glob(filepath.Join(h.srv.Opts.ScratchDir(), "recording-*")); len(left) > 0 {
		t.Fatalf("sound left behind: %v", left)
	}

	// A long one is read a part at a time.
	long := chat()
	rec = begin(long, true)
	for i := 0; i < 6; i++ {
		chris.piece(rec, i, float64(i)*120, fmt.Sprintf("%d. ", i)+strings.Repeat("And so on about the garden. ", 100))
	}
	chris.do("POST", "/api/recordings/"+rec+"/end", map[string]any{"pieces": 6}, nil)
	msgs = finished(long)
	if a := msgs[len(msgs)-1].Content; !strings.Contains(a, "notes on each part of a long recording") || !strings.Contains(a, "Part 2:\n- Read part 2 of ") || strings.Contains(a, "And so on") || !strings.Contains(a, "\n\n## To-do\n- **All the tasks** ") || strings.HasSuffix(a, " 0") {
		t.Fatalf("notes on a long one: %q", a)
	}

	// Only the transcript, of a file the page couldn't read to its end.
	two := chat()
	rec = begin(two, false)
	chris.piece(rec, 0, 0, "Good morning.")
	chris.do("POST", "/api/recordings/"+rec+"/end", map[string]any{"pieces": 1, "problem": "the file is damaged"}, nil)
	msgs = finished(two)
	if len(msgs) != 2 || strings.Contains(msgs[0].Content, notesRequest) || !strings.Contains(msgs[1].Content, "up to 0:03") || !strings.Contains(msgs[1].Content, "the file is damaged") {
		t.Fatalf("a damaged file: %+v", msgs)
	}

	// Nobody speaking.
	three := chat()
	rec = begin(three, true)
	chris.piece(rec, 0, 0, "")
	chris.do("POST", "/api/recordings/"+rec+"/end", map[string]any{"pieces": 1}, nil)
	if msgs = finished(three); len(msgs) != 2 || !strings.Contains(msgs[1].Content, "didn’t hear anyone") {
		t.Fatalf("silence: %+v", msgs)
	}

	// Stop keeps what was written down so far.
	four := chat()
	rec = begin(four, true)
	chris.piece(rec, 0, 0, "Before the break.")
	for i := 0; i < 200; i++ {
		if msgs, _ := h.st.Messages(four); strings.Contains(msgs[0].Content, "Before the break.") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	h.srv.jobs.stop(four)
	msgs = finished(four)
	if len(msgs) != 2 || !strings.Contains(msgs[0].Content, "Before the break.") || msgs[1].Content != "*(stopped)*" {
		t.Fatalf("stopped: %+v", msgs)
	}
}

func TestTranscriptText(t *testing.T) {
	var tr transcript
	tr.add(0, []voice.Segment{{Start: 0, End: 2, Text: " Hello."}, {Start: 2, End: 4, Text: " How are you?"}, {Start: 9, End: 10, Text: "Fine."}})
	tr.add(3600, []voice.Segment{{Start: 1, End: 2, Text: "Thanks."}, {Start: 2, End: 3, Text: "Thanks."}, {Start: 3, End: 4, Text: "Thanks."}, {Start: 4, End: 5, Text: "Thanks."}, {Start: 5, End: 6, Text: " "}})
	if got, want := tr.String(), "[0:00] Hello. How are you?\n[0:09] Fine.\n[1:00:01] Thanks. Thanks."; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := progressText(60, 240, 30*time.Second); got != "Writing down what was said… 25% · about 2 min left" {
		t.Fatal(got)
	}
	if got := progressText(300, 240, time.Second); got != "Writing down what was said… 100%" {
		t.Fatal(got)
	}
}

func TestTidyTodo(t *testing.T) {
	for in, want := range map[string]string{
		"Here's the list:\n\n- **Order lumber** (Ryan)\n  - at the yard\n- Nothing to do came up.\n\nLet me know!": "- **Order lumber** (Ryan)\n  - at the yard",
		"## To-do\n1. Call\n2. Write": "1. Call\n2. Write",
		"Call the director":           "Call the director",
		"Nothing to do came up.":      nothingToDo,
		"":                            nothingToDo,
	} {
		if got := tidyTodo(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestSplitLines(t *testing.T) {
	text := strings.Repeat("A line of words.\n", 40) + strings.Repeat("øl og kaffe ", 100)
	parts := splitLines(text, 200)
	for _, p := range parts {
		if len(p) > 220 || strings.ContainsRune(p, '�') {
			t.Fatalf("part of %d: %q", len(p), p)
		}
	}
	if got, want := strings.Join(strings.Fields(strings.Join(parts, " ")), " "), strings.Join(strings.Fields(text), " "); got != want {
		t.Fatal("words went missing")
	}
}

// A question about a recording too long for the model gets the passages that match it, and the chat
// itself stays as it was.
func TestLongTranscriptQuestions(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "[%s] They went on about parking and the weather for a while.\n", clock(float64(i*20)))
		if i == 300 {
			b.WriteString("[1:40:05] The lumber costs nineteen hundred dollars.\n")
		}
	}
	doc := `<document name="long.mp3" type="recording">` + "\n" + strings.TrimSpace(b.String()) + "\n</document>\n\n" + notesRequest
	history := []store.Message{{Role: "user", Content: doc}, {Role: "assistant", Content: "Notes."}, {Role: "user", Content: "How much does the lumber cost?"}}
	if notesWanted(history) != "" || notesWanted(history[:1]) == "" {
		t.Fatal("notes are for the recording's own message")
	}
	// What was said in it isn't about the person who added it.
	if got := newWords([]store.Message{{ID: 1, UserID: 1, Role: "user", Content: doc}}, 1, 0); got != "Person: "+notesRequest {
		t.Fatalf("read for memory: %.200q", got)
	}
	r := &engine.Runner{Context: 4096} // no engine to ask, so sizes are guessed
	out := fitTranscripts(context.Background(), r, history)
	if got := out[0].Content; len(got) > 4096*3 || !strings.Contains(got, "nineteen hundred dollars") || !strings.Contains(got, "only the passages") {
		t.Fatalf("%d characters: %.300q", len(got), got)
	}
	if history[0].Content != doc {
		t.Fatal("the chat was changed")
	}
	r.Context = 100000
	if out = fitTranscripts(context.Background(), r, history); out[0].Content != doc {
		t.Fatal("a transcript that fits should be sent whole")
	}
}
