// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/research"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// fakeResearch is the pretend engine's part in a report. It says whether the request was one.
func fakeResearch(w http.ResponseWriter, msgs []map[string]any, limit int) bool {
	system, user := fmt.Sprint(msgs[0]["content"]), fmt.Sprint(msgs[len(msgs)-1]["content"])
	var reply, reason string
	switch {
	case strings.Contains(system, "You plan web research"):
		reply = `{"task":"How well do heat pumps work in the cold?","searches":["heat pump cold","heat pump cost"]}`
	case strings.Contains(system, "You check whether notes"):
		reply = `{"missing":"noise","searches":["heat pump noise","heat pump cold"]}`
	case strings.Contains(system, "You take notes"):
		reply = "- noted: " + user[strings.Index(user, "Address: ")+9:strings.Index(user, "\n\n<page>")] + " says something that helps"
		if strings.Contains(user, "about cats") {
			reply = "NOTHING"
		}
	case strings.Contains(system, "Write a research report"):
		if limit > 0 {
			reply = "the chat's reply limit was used"
			break
		}
		reply, reason = "They work well [1, 3].", "stop"
		if strings.Contains(user, "cut short") {
			reason = "length"
		}
	default:
		return false
	}
	if strings.Contains(fmt.Sprint(msgs), "Has a secret") { // see TestMemoryInResearch
		reply = `{"task":"secret","missing":"secret","searches":["secret"]}`
	}
	w.Header().Set("Content-Type", "text/event-stream")
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": reply}, "finish_reason": reason}}})
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
	return true
}

// pretendWeb answers searches and page reads without the internet.
func pretendWeb(t *testing.T, search func(string) ([]research.Result, error)) {
	oldSearch, oldRead := searchWeb, readPage
	t.Cleanup(func() { searchWeb, readPage = oldSearch, oldRead })
	searchWeb = func(_ context.Context, q string) ([]research.Result, error) { return search(q) }
	readPage = func(_ context.Context, u string) (*research.Page, error) {
		if strings.Contains(u, "gone") {
			return nil, errors.New("the site answered 404")
		}
		text := "about pumps"
		if strings.Contains(u, "cats") {
			text = "about cats"
		}
		return &research.Page{Title: "Page [x] " + u[len("https://"):], URL: u, Date: "2026-01-02", Text: text}, nil
	}
}

func TestResearch(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var asked []string
	pretendWeb(t, func(q string) ([]research.Result, error) {
		asked = append(asked, q)
		switch q {
		case "heat pump cold":
			return []research.Result{{URL: "https://a.example/1"}, {URL: "https://gone.example/"}, {URL: "https://a.example/2"}, {URL: "https://a.example/3"}, {URL: "https://a.example/4"}}, nil
		case "heat pump cost":
			return []research.Result{{URL: "https://www.a.example/1/"}, {URL: "https://cats.example/"}, {URL: "https://b.example/"}}, nil
		}
		return []research.Result{{URL: "https://c.example/"}, {URL: "https://b.example/"}}, nil
	})
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{"params": map[string]any{"max_tokens": 12}}, &chat)
	evs := c.stream(chat.ID, map[string]any{"content": "do they work in the cold?", "research": true}, nil)
	last := evs[len(evs)-1]
	if last.Type != "done" {
		t.Fatalf("ended with %+v", last)
	}
	msgs, _ := h.st.Messages(chat.ID)
	if len(msgs) != 2 {
		t.Fatalf("%d messages", len(msgs))
	}
	m := msgs[1]
	var urls []string
	for i, s := range m.Sources {
		if s.N != i+1 || !strings.Contains(s.Text, "noted: "+s.URL) || s.Where != "2026-01-02" {
			t.Errorf("source %+v", s)
		}
		urls = append(urls, s.URL)
	}
	// Each page once, three at most from one site, and the second round adds what was missing.
	if got := strings.Join(urls, " "); got != "https://a.example/1 https://a.example/2 https://b.example/ https://a.example/3 https://c.example/" {
		t.Errorf("pages: %s", got)
	}
	if got := strings.Join(asked, "; "); got != "heat pump cold; heat pump cost; heat pump noise" {
		t.Errorf("searches: %s", got)
	}
	want := "They work well [1, 3].\n\n### Sources\n\n- [1] [Page \\[x\\] a.example/1](<https://a.example/1>), 2026-01-02\n- [3] [Page \\[x\\] b.example/](<https://b.example/>), 2026-01-02"
	if m.Content != want {
		t.Errorf("report:\n%s", m.Content)
	}
	if !strings.Contains(m.Reasoning, "🔎 heat pump noise") || !strings.Contains(m.Reasoning, "cats.example: nothing") || m.Cut != "" || m.CtxUsed != 0 {
		t.Errorf("saved: %+v", m)
	}
	if last.Text != "do they work in the cold" {
		t.Errorf("title %q", last.Text)
	}

	// A report that's cut off gets its list of pages when it's finished.
	c.stream(chat.ID, map[string]any{"content": "cut short", "research": true}, nil)
	msgs, _ = h.st.Messages(chat.ID)
	if m := msgs[3]; m.Cut != store.CutFull || strings.Contains(m.Content, "### Sources") {
		t.Fatalf("cut off: %+v", m)
	}
	c.stream(chat.ID, map[string]any{"continue": true}, nil)
	msgs, _ = h.st.Messages(chat.ID)
	if m := msgs[3]; m.Cut != "" || strings.Count(m.Content, "### Sources") != 1 {
		t.Fatalf("continued: %+v", m)
	}
}

func TestResearchWithoutTheWeb(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var fail error = research.ErrBusy
	pretendWeb(t, func(string) ([]research.Result, error) {
		return []research.Result{{URL: "https://cats.example/"}}, fail
	})
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{}, &chat)
	evs := c.stream(chat.ID, map[string]any{"content": "heat pumps", "research": true}, nil)
	if m := evs[len(evs)-1].Message; m == nil || !strings.Contains(m.Content, "couldn’t search the web") || !strings.Contains(m.Content, "turning away") {
		t.Fatalf("no explanation: %+v", m)
	}
	fail = nil
	evs = c.stream(chat.ID, map[string]any{"content": "heat pumps", "research": true}, nil)
	if m := evs[len(evs)-1].Message; m == nil || !strings.Contains(m.Content, "none of the pages") {
		t.Fatalf("no explanation: %+v", m)
	}
}

func TestStopResearch(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{}, &chat)
	pretendWeb(t, func(string) ([]research.Result, error) {
		return []research.Result{{URL: "https://a.example/"}, {URL: "https://slow.example/"}}, nil
	})
	quick := readPage
	readPage = func(ctx context.Context, u string) (*research.Page, error) {
		if strings.Contains(u, "slow") {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return quick(ctx, u)
	}
	c.stream(chat.ID, map[string]any{"content": "heat pumps", "research": true}, func(e event) {
		if e.Type == "status" && strings.Contains(e.Text, "slow.example") {
			c.do("POST", "/api/chats/"+chat.ID+"/stop", nil, nil)
		}
	})
	msgs, _ := h.st.Messages(chat.ID)
	if m := msgs[1]; m.Content != "*(stopped)*" || len(m.Sources) != 1 || !strings.Contains(m.Reasoning, "a.example") {
		t.Fatalf("stopped: %+v", m)
	}
}

func TestSourceListWithoutCitations(t *testing.T) {
	list := sourceList("Nothing cited, not even [7].", []store.Source{{N: 1, Doc: "A | b", URL: "https://a.example/<x>"}, {N: 2, Doc: "B", URL: "https://b.example/"}})
	if !strings.Contains(list, "doesn’t say which page") || !strings.Contains(list, `- [1] [A \| b](<https://a.example/%3Cx%3E>)`) || !strings.Contains(list, "- [2] ") {
		t.Fatal(list)
	}
}

func TestBestPassages(t *testing.T) {
	text := "The beginning of the page. " + strings.Repeat("Filler words about nothing much. ", 300) + "\n\nThe defrost cycle takes nine minutes.\n\n" + strings.Repeat("More filler to finish with. ", 300)
	got := bestPassages("how long is the defrost cycle", text, 4000)
	if len(got) > 4003 || !strings.HasPrefix(got, "The beginning") || !strings.Contains(got, "nine minutes") {
		t.Fatalf("%d: %s", len(got), got)
	}
}
