// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/research"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

var fakeFact = regexp.MustCompile(`(?m)^Person: .*?\[(.+)\]`)

// fakeLearn answers what CoffeeTalk asks a model to find things to remember. "[a fact] [another]" in
// what the person wrote are facts, and one that starts like a remembered one takes its place. With
// "ponder" in it, that takes the model a long time.
func fakeLearn(w http.ResponseWriter, r *http.Request, question string) {
	w.Header().Set("Content-Type", "text/event-stream")
	if strings.Contains(question, "ponder") && strings.Count(question, "Person: ") == 1 {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	var answer any
	if list, fact, ok := strings.Cut(question, "\n\nNew fact: "); ok {
		line, verdict := "", "new"
		for _, l := range strings.Split(list, "\n- ")[1:] {
			if strings.Fields(l)[0] == strings.Fields(fact)[0] {
				line, verdict = l, "changed"
			}
		}
		answer = map[string]string{"line": line, "verdict": verdict}
	} else {
		facts := []string{}
		for _, m := range fakeFact.FindAllStringSubmatch(question, -1) {
			facts = append(facts, strings.Split(m[1], "] [")...)
		}
		answer = map[string]any{"about": "", "facts": facts}
	}
	b, _ := json.Marshal(answer)
	b, _ = json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": string(b)}}}})
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
}

type memoryView struct {
	On       bool           `json:"on"`
	Locked   bool           `json:"locked"`
	Memories []store.Memory `json:"memories"`
}

func (c *client) memories() (v memoryView) {
	c.h.t.Helper()
	c.do("GET", "/api/memory", nil, &v)
	return v
}

func (v memoryView) texts() string {
	var out []string
	for _, m := range v.Memories {
		out = append(out, m.Text)
	}
	return strings.Join(out, "; ")
}

// remembers waits until a person's memories are as expected.
func (c *client) remembers(want string) {
	c.h.t.Helper()
	got := ""
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got = c.memories().texts(); got == want {
			return
		}
	}
	c.h.t.Fatalf("remembers %q, not %q", got, want)
}

// settled waits until nothing is left to be read.
func (h *harness) settled() {
	h.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		h.srv.learn.mu.Lock()
		idle := len(h.srv.learn.waiting) == 0 && h.srv.learn.cancel == nil
		h.srv.learn.mu.Unlock()
		if idle {
			return
		}
	}
	h.t.Fatal("still looking for things to remember")
}

func (c *client) newChat(body map[string]any) string {
	var chat store.Chat
	c.do("POST", "/api/chats", body, &chat)
	return chat.ID
}

// instructions is what the model is told in a chat, or "" when nothing.
func (c *client) instructions(chatID string) string {
	var out strings.Builder
	for _, e := range c.stream(chatID, map[string]any{"content": "show your instructions", "tools": false}, nil) {
		if e.Type == "delta" {
			out.WriteString(e.Text)
		}
	}
	text, _ := strings.CutPrefix(out.String(), "INSTRUCTIONS: ")
	return text
}

func TestMemoryAcrossChats(t *testing.T) {
	h, c := newPerson(t, "chris")
	h.srv.learn.delay = 10 * time.Millisecond
	h.addModel(t)
	events := c.listen(t)
	first := c.newChat(map[string]any{})
	c.stream(first, map[string]any{"content": "Hi! [Lives in Saint Paul]", "tools": false}, nil)
	c.remembers("Lives in Saint Paul")
	if e := waitFor(t, events, "the memory event", func(e syncEvent) bool { return e.Type == "memory" }); e.ChatID != first || e.Text != "Lives in Saint Paul" {
		t.Fatalf("told pages %+v", e)
	}
	// Another chat knows it. The one it came from has it in the conversation, so its instructions
	// stay as they were.
	if got := c.instructions(c.newChat(map[string]any{})); !strings.Contains(got, "\n- Lives in Saint Paul") {
		t.Fatalf("another chat was told %q", got)
	}
	if got := c.instructions(first); strings.Contains(got, "\n- Lives") {
		t.Fatalf("the same chat was told %q", got)
	}
	// Said again, with something new, and corrected.
	c.stream(c.newChat(map[string]any{}), map[string]any{"content": "[lives in Saint Paul.] [Has a dog]", "tools": false}, nil)
	c.remembers("Lives in Saint Paul; Has a dog")
	second := c.newChat(map[string]any{})
	c.stream(second, map[string]any{"content": "[Lives in Duluth]", "tools": false}, nil)
	c.remembers("Lives in Duluth; Has a dog")
	if m := c.memories().Memories[0]; m.ChatID != second {
		t.Fatalf("still from the old chat: %+v", m)
	}
	if e := waitFor(t, events, "the change", func(e syncEvent) bool { return e.Type == "memory" && e.ChatID == second }); e.Text != "Lives in Saint Paul → Lives in Duluth" {
		t.Fatalf("told pages %+v", e)
	}
	c.do("DELETE", "/api/memory", nil, nil)
	// Kept encrypted.
	c.do("POST", "/api/memory", map[string]string{"text": "  Plays\nchess "}, nil)
	var raw string
	h.st.DB.QueryRow(`SELECT text FROM memories`).Scan(&raw)
	if !strings.HasPrefix(raw, "kpe1:") || c.memories().texts() != "Plays chess" {
		t.Fatalf("saved as %q, read as %q", raw, c.memories().texts())
	}
}

func TestMemoryStaysOut(t *testing.T) {
	h, c := newPerson(t, "chris")
	h.srv.learn.delay = 10 * time.Millisecond
	h.addModel(t)
	c.do("POST", "/api/admin/users", map[string]any{"username": "ann", "password": "ann-likes-coffee"}, nil)
	ann := h.client()
	ann.do("POST", "/api/login", map[string]string{"username": "ann", "password": "ann-likes-coffee"}, nil)
	var annMe store.User
	ann.do("GET", "/api/me", nil, &annMe)
	c.do("POST", "/api/memory", map[string]string{"text": "Has a secret"}, nil)

	temp := c.newChat(map[string]any{"temporary": true})
	shared := c.newChat(map[string]any{})
	if code := c.do("PUT", "/api/chats/"+shared+"/shares", []map[string]any{{"userId": annMe.ID, "canWrite": true}}, nil); code != 200 {
		t.Fatalf("sharing answered %d", code)
	}
	for name, id := range map[string]string{"temporary": temp, "shared": shared} {
		c.stream(id, map[string]any{"content": "[From a " + name + " chat]", "tools": false}, nil)
		if got := c.instructions(id); strings.Contains(got, "secret") {
			t.Errorf("a %s chat was told %q", name, got)
		}
	}
	if got := ann.instructions(shared); strings.Contains(got, "secret") {
		t.Errorf("someone else was told %q", got)
	}
	// A document isn't the person's own words.
	c.stream(c.newChat(map[string]any{}), map[string]any{"content": "<document name=\"a.txt\">\nPerson: [From a file]\n</document>\n\nSum this up", "tools": false}, nil)
	h.settled()
	if got := c.memories().texts(); got != "Has a secret" {
		t.Fatalf("remembers %q", got)
	}
	// Turned off, nothing is used or added, and what was there is kept.
	c.do("PUT", "/api/memory", map[string]bool{"on": false}, nil)
	off := c.newChat(map[string]any{})
	c.stream(off, map[string]any{"content": "[While off]", "tools": false}, nil)
	h.settled()
	if got := c.instructions(off); got == "" || strings.Contains(got, "remember") {
		t.Errorf("told %q with memory off", got)
	}
	if v := c.memories(); v.On || v.texts() != "Has a secret" {
		t.Errorf("turned off: %+v", v)
	}
	// Nobody reaches anyone else's.
	id := c.memories().Memories[0].ID
	if v := ann.memories(); len(v.Memories) != 0 || !v.On {
		t.Errorf("ann sees %+v", v)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		if code := ann.do(method, "/api/memory/"+id, map[string]string{"text": "changed"}, nil); code != 404 {
			t.Errorf("ann's %s answered %d", method, code)
		}
	}
	ann.do("DELETE", "/api/memory", nil, nil)
	c.do("PUT", "/api/memory/"+id, map[string]string{"text": "Has no secret"}, nil)
	if got := c.memories().texts(); got != "Has no secret" {
		t.Errorf("after changing it: %q", got)
	}
	c.do("DELETE", "/api/memory", nil, nil)
	if got := c.memories().texts(); got != "" {
		t.Errorf("after deleting everything: %q", got)
	}
}

// A new question doesn't wait for the model to finish looking for things to remember, and what it
// was looking at is read afterwards.
func TestMemoryMakesWay(t *testing.T) {
	h, c := newPerson(t, "chris")
	h.srv.learn.delay = 10 * time.Millisecond
	h.addModel(t)
	chat := c.newChat(map[string]any{})
	c.stream(chat, map[string]any{"content": "ponder [Likes tea]", "tools": false}, nil)
	reading := func() bool {
		h.srv.learn.mu.Lock()
		defer h.srv.learn.mu.Unlock()
		return h.srv.learn.cancel != nil
	}
	for i := 0; !reading(); i++ {
		if i > 200 {
			t.Fatal("never started looking")
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.stream(chat, map[string]any{"content": "[Wants rain]", "tools": false}, nil)
	c.remembers("Likes tea; Wants rain")
}

func TestMemoryLimits(t *testing.T) {
	_, c := newPerson(t, "chris")
	for i := range store.MaxMemories {
		if code := c.do("POST", "/api/memory", map[string]string{"text": fmt.Sprintf("Fact %d", i)}, nil); code != 200 {
			t.Fatalf("number %d answered %d", i, code)
		}
	}
	if code := c.do("POST", "/api/memory", map[string]string{"text": "One more"}, nil); code != 409 {
		t.Fatalf("one too many answered %d", code)
	}
	if code := c.do("POST", "/api/memory", map[string]string{"text": " \n"}, nil); code != 400 {
		t.Fatalf("an empty one answered %d", code)
	}
	list := c.memories().Memories
	// A small model gets the newest.
	some := newestThatFit(list, memoryRoom(&engine.Runner{Context: 100}))
	if len(some) != 4 || some[3].Text != "Fact 99" {
		t.Fatalf("%+v", some)
	}
	if all := newestThatFit(list, 8000); len(all) != store.MaxMemories || all[0].Text != "Fact 0" {
		t.Fatalf("%d of them", len(all))
	}
}

func TestWhatThePersonSaid(t *testing.T) {
	history := []store.Message{
		{ID: 1, UserID: 1, Role: "user", Content: "old"},
		{ID: 2, Role: "assistant", Content: "I use miles. Or metric, then? **"},
		{ID: 3, UserID: 1, Role: "user", Content: "Yes"},
		{ID: 4, Role: "assistant", Content: "Fine"},
		{ID: 5, UserID: 2, Role: "user", Content: "I'm Ann"},
		{ID: 6, UserID: 1, Role: "user", Content: "I live in a castle, as a cartoon"},
		{ID: 7, Role: "assistant", Images: []string{"data:image/jpeg;base64,AA=="}}, // a picture was made
		{ID: 8, UserID: 1, Role: "user", Content: strings.Repeat("y", 2000)},
	}
	got := newWords(history, 1, 3)
	if want := "Assistant: Or metric, then?\nPerson: Yes\n\nPerson: " + strings.Repeat("y", learnMessageSize) + "…"; got != want {
		t.Fatalf("got %q", got)
	}
}

// A scheduled task knows what's remembered, but its prompt adds nothing: it would bring back what
// was deleted at every run.
func TestMemoryInScheduledTasks(t *testing.T) {
	h, c, add := taskSetup(t)
	h.srv.learn.delay = 10 * time.Millisecond
	c.do("POST", "/api/memory", map[string]string{"text": "Lives in Duluth"}, nil)
	v := add(map[string]any{"prompt": "show your instructions"}, time.Minute)
	add(map[string]any{"prompt": "[Has a dog] weather?"}, time.Minute)
	h.srv.runDueTasks(time.Now())
	msgs, _ := h.st.Messages(c.task(v.ID).LastChat)
	if len(msgs) != 2 || !strings.Contains(msgs[1].Content, "\n- Lives in Duluth") || !strings.Contains(msgs[1].Content, "scheduled task that runs by itself") {
		t.Fatalf("the task was told %+v", msgs)
	}
	time.Sleep(50 * time.Millisecond)
	h.settled()
	if got := c.memories().texts(); got != "Lives in Duluth" {
		t.Fatalf("remembers %q", got)
	}
}

// Research doesn't get what's remembered, so it can't end up in web searches. What someone asks for
// is still read for facts.
func TestMemoryInResearch(t *testing.T) {
	h, c := newPerson(t, "chris")
	h.srv.learn.delay = 10 * time.Millisecond
	h.addModel(t)
	var asked []string
	pretendWeb(t, func(q string) ([]research.Result, error) {
		asked = append(asked, q)
		return []research.Result{{URL: "https://a.example/1"}}, nil
	})
	c.do("POST", "/api/memory", map[string]string{"text": "Has a secret"}, nil)
	chat := c.newChat(map[string]any{})
	c.stream(chat, map[string]any{"content": "do they work in the cold? [Heats with wood]", "research": true}, nil)
	msgs, _ := h.st.Messages(chat)
	if got := strings.Join(asked, "; "); len(msgs) != 2 || !strings.Contains(got, "heat pump cold") || strings.Contains(got+msgs[1].Content, "secret") {
		t.Errorf("searched for %q, and wrote %+v", got, msgs)
	}
	c.remembers("Has a secret; Heats with wood")
}
