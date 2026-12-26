// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// listen opens /api/events for a signed-in client and passes each event on a channel.
func (c *client) listen(t *testing.T) <-chan syncEvent {
	t.Helper()
	req, _ := http.NewRequest("GET", c.h.ts.URL+"/api/events", nil)
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	cl := &http.Client{Jar: c.c.Jar} // no timeout: the stream stays open
	resp, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("events answered %d", resp.StatusCode)
	}
	out := make(chan syncEvent, 1000)
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<16), 1<<22)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var ev syncEvent
			json.Unmarshal([]byte(line[6:]), &ev)
			out <- ev
		}
		close(out)
	}()
	t.Cleanup(func() { resp.Body.Close() })
	return out
}

// waitFor reads events until one matches, failing after a while.
func waitFor(t *testing.T, ch <-chan syncEvent, what string, match func(syncEvent) bool) syncEvent {
	t.Helper()
	deadline := time.After(15 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatalf("stream closed while waiting for %s", what)
			}
			if match(ev) {
				return ev
			}
		case <-deadline:
			t.Fatalf("no %s", what)
		}
	}
}

func TestLiveSync(t *testing.T) {
	h := newHarness(t)
	desktop := h.client()
	desktop.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	phone := h.client()
	phone.do("POST", "/api/login", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	other := h.client()
	desktop.do("POST", "/api/admin/users", map[string]any{"username": "amos", "password": "coffee-and-radio"}, nil)
	other.do("POST", "/api/login", map[string]string{"username": "amos", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)

	phoneEvents := phone.listen(t)
	otherEvents := other.listen(t)
	waitFor(t, phoneEvents, "hello", func(e syncEvent) bool { return e.Type == "hello" })
	waitFor(t, otherEvents, "hello", func(e syncEvent) bool { return e.Type == "hello" })

	// A chat started on the desktop shows up in the phone's list.
	var chat store.Chat
	desktop.do("POST", "/api/chats", map[string]string{"model": model}, &chat)
	waitFor(t, phoneEvents, "chat list change", func(e syncEvent) bool { return e.Type == "chats" })

	// The phone sees the question and the reply word by word while the desktop is still waiting.
	var text strings.Builder
	go desktop.stream(chat.ID, map[string]any{"content": "Hei ☕🌞 fra St. Paul"}, nil)
	msg := waitFor(t, phoneEvents, "the question", func(e syncEvent) bool { return e.Type == "message" })
	if msg.ChatID != chat.ID || msg.Message == nil || msg.Message.Content != "Hei ☕🌞 fra St. Paul" {
		t.Fatalf("message event %+v", msg)
	}
	done := waitFor(t, phoneEvents, "the finished reply", func(e syncEvent) bool {
		if e.Type == "reply" && e.Kind == "delta" {
			if want := len(utf16.Encode([]rune(text.String()))); e.Offset != want {
				t.Errorf("delta at %d, expected %d", e.Offset, want)
			}
			text.WriteString(e.Text)
		}
		return e.Type == "reply" && e.Kind == "done"
	})
	if done.Message == nil || done.Message.Content != text.String() || text.Len() == 0 {
		t.Fatalf("live text %q, finished %+v", text.String(), done.Message)
	}

	// A different account sees nothing of it.
	select {
	case ev := <-otherEvents:
		if ev.ChatID == chat.ID || ev.Type == "message" || ev.Type == "reply" {
			t.Fatalf("another account got %+v", ev)
		}
	case <-time.After(300 * time.Millisecond):
	}

	// Until it's shared with them.
	var amos struct {
		ID int64 `json:"id"`
	}
	var people []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	desktop.do("GET", "/api/people", nil, &people)
	for _, p := range people {
		if p.Username == "amos" {
			amos.ID = p.ID
		}
	}
	desktop.do("PUT", "/api/chats/"+chat.ID+"/shares", []map[string]any{{"userId": amos.ID, "canWrite": false}}, nil)
	waitFor(t, otherEvents, "the shared chat", func(e syncEvent) bool { return e.Type == "chats" })

	// Renaming on the phone reaches the desktop's other pages; deleting reaches everyone.
	deskEvents := desktop.listen(t)
	waitFor(t, deskEvents, "hello", func(e syncEvent) bool { return e.Type == "hello" })
	phone.do("PATCH", "/api/chats/"+chat.ID, map[string]string{"title": "Radio questions"}, nil)
	waitFor(t, deskEvents, "the rename", func(e syncEvent) bool { return e.Type == "chat" && e.ChatID == chat.ID && !e.Deleted })
	desktop.do("DELETE", "/api/chats/"+chat.ID, nil, nil)
	waitFor(t, otherEvents, "the deletion", func(e syncEvent) bool { return e.Type == "chat" && e.ChatID == chat.ID && e.Deleted })
}

func TestLinkPhone(t *testing.T) {
	h := newHarness(t)
	desktop := h.client()
	desktop.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio", "displayName": "Chris"}, nil)
	deskEvents := desktop.listen(t)
	waitFor(t, deskEvents, "hello", func(e syncEvent) bool { return e.Type == "hello" })

	var link struct {
		Code      string        `json:"code"`
		Computer  string        `json:"computer"`
		Addresses []linkAddress `json:"addresses"`
	}
	if code := desktop.do("POST", "/api/me/link", nil, &link); code != 200 || len(link.Code) != 11 || link.Computer == "" {
		t.Fatalf("new link %d %+v", code, link)
	}

	// The phone, not signed in, trades the code (typed in lower case, without the dash).
	phone := h.client()
	var got struct {
		Token string     `json:"token"`
		User  store.User `json:"user"`
	}
	typed := strings.ToLower(strings.ReplaceAll(link.Code, "-", " "))
	if code := phone.do("POST", "/api/link", map[string]string{"code": typed, "device": "Pixel 8"}, &got); code != 200 || got.Token == "" || got.User.DisplayName != "Chris" {
		t.Fatalf("redeem %d %+v", code, got)
	}
	ev := waitFor(t, deskEvents, "the linked note", func(e syncEvent) bool { return e.Type == "linked" })
	if ev.Text != "Pixel 8" {
		t.Fatalf("linked event %+v", ev)
	}
	// The token works as a sign-in, on any address.
	phone.key = got.Token
	var me store.User
	if code := phone.do("GET", "/api/link/info", nil, nil); code != 200 {
		t.Fatalf("link info answered %d", code)
	}
	phone.do("GET", "/api/me", nil, &me)
	if me.Username != "chris" {
		t.Fatalf("phone is %+v", me)
	}
	// It's listed with the other devices.
	var sessions []struct {
		Label string `json:"label"`
	}
	desktop.do("GET", "/api/me/sessions", nil, &sessions)
	found := false
	for _, s := range sessions {
		found = found || s.Label == "Phone app: Pixel 8"
	}
	if !found {
		t.Fatalf("sessions %+v", sessions)
	}
	// Codes work once.
	if code := h.client().do("POST", "/api/link", map[string]string{"code": link.Code}, nil); code != 401 {
		t.Fatalf("reused code answered %d", code)
	}
	if code := h.client().do("POST", "/api/link", map[string]string{"code": "AAAAA-BBBBB"}, nil); code != 401 {
		t.Fatalf("made-up code answered %d", code)
	}
}

// A device that opens a chat part-way through a reply sees the reply as it stands.
func TestLiveReplySnapshot(t *testing.T) {
	h := newHarness(t)
	owner := h.client()
	owner.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	var chat store.Chat
	owner.do("POST", "/api/chats", map[string]string{}, &chat)
	c, _ := h.st.GetChat(chat.OwnerID, chat.ID)

	lw := h.srv.startLive(c, "desk")
	lw.add(event{Type: "start", Message: &store.Message{ID: 42, Model: "tiny"}})
	lw.add(event{Type: "delta", Text: "Let me check. "})
	lw.add(event{Type: "tool", Tool: &store.ToolUse{ID: "call_1", Name: "get_time", Status: "running"}})
	lw.add(event{Type: "tool", Tool: &store.ToolUse{ID: "call_1", Name: "get_time", Status: "done", Result: "noon"}})
	lw.add(event{Type: "delta", Text: "It's noon."})

	var got struct {
		Live *liveReply `json:"live"`
	}
	owner.do("GET", "/api/chats/"+chat.ID, nil, &got)
	lr := got.Live
	if lr == nil || lr.MessageID != 42 || lr.Content != "Let me check. It's noon." || len(lr.Tools) != 1 {
		t.Fatalf("snapshot %+v", lr)
	}
	if tl := lr.Tools[0]; tl.At != len("Let me check. ") || tl.Tool.Status != "done" {
		t.Fatalf("tool %+v %+v", tl, tl.Tool)
	}
	if h.srv.hub.liveFor(chat.ID, chat.OwnerID+100) != nil {
		t.Fatal("someone who can't read the chat sees its reply")
	}

	// Words before the next tool call move to the thinking, on every device.
	lw.add(event{Type: "delta", Text: " Now the weather… "})
	lw.add(event{Type: "aside", Text: " Now the weather… "})
	lw.add(event{Type: "reasoning", Text: "Now the weather…"})
	owner.do("GET", "/api/chats/"+chat.ID, nil, &got)
	if lr := got.Live; lr == nil || lr.Content != "Let me check. It's noon." || lr.Reasoning != "Now the weather…" {
		t.Fatalf("after the aside %+v", lr)
	}
	lw.add(event{Type: "delta", Text: " Sunny."})
	owner.do("GET", "/api/chats/"+chat.ID, nil, &got)
	if lr := got.Live; lr == nil || lr.Content != "Let me check. It's noon. Sunny." {
		t.Fatalf("after more words %+v", lr)
	}
	lw.finish(nil)
	got.Live = nil
	owner.do("GET", "/api/chats/"+chat.ID, nil, &got)
	if got.Live != nil {
		t.Fatal("still live after finishing")
	}
}

// startSlow sends a question and hangs up as soon as the first words arrive, like a phone
// switching to another app.
func startSlowThenLeave(t *testing.T, c *client, chatID string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	body, _ := json.Marshal(map[string]any{"content": "tell me slowly about radios"})
	req, _ := http.NewRequestWithContext(ctx, "POST", c.h.ts.URL+"/api/chats/"+chatID+"/messages", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.Contains(sc.Text(), `"type":"delta"`) {
			break
		}
	}
	cancel() // gone
	resp.Body.Close()
}

func TestReplyKeepsGoingWhenTheAskerLeaves(t *testing.T) {
	h := newHarness(t)
	desktop := h.client()
	desktop.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	phone := h.client()
	phone.do("POST", "/api/login", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	var chat store.Chat
	phone.do("POST", "/api/chats", map[string]string{"model": model}, &chat)
	desk := desktop.listen(t)
	waitFor(t, desk, "hello", func(e syncEvent) bool { return e.Type == "hello" })

	// The phone asks, then switches to another app straight away. The computer finishes the answer.
	startSlowThenLeave(t, phone, chat.ID)
	done := waitFor(t, desk, "the finished answer", func(e syncEvent) bool { return e.Type == "reply" && e.Kind == "done" })
	if done.Message == nil || !strings.HasSuffix(done.Message.Content, "THE END") || strings.Contains(done.Message.Content, "stopped") {
		t.Fatalf("answer %+v", done.Message)
	}
	// Coming back, the phone finds it saved.
	var got struct {
		Messages []store.Message `json:"messages"`
	}
	phone.do("GET", "/api/chats/"+chat.ID, nil, &got)
	if n := len(got.Messages); n < 2 || !strings.HasSuffix(got.Messages[n-1].Content, "THE END") {
		t.Fatalf("saved %+v", got.Messages)
	}

	// Stop works from any device: the phone asks and leaves, the computer presses Stop.
	startSlowThenLeave(t, phone, chat.ID)
	var stopped struct {
		Stopped bool `json:"stopped"`
	}
	if code := desktop.do("POST", "/api/chats/"+chat.ID+"/stop", nil, &stopped); code != 200 || !stopped.Stopped {
		t.Fatalf("stop answered %d %+v", code, stopped)
	}
	done = waitFor(t, desk, "the stopped answer", func(e syncEvent) bool { return e.Type == "reply" && e.Kind == "done" })
	if done.Message == nil || !strings.Contains(done.Message.Content, "*(stopped)*") || strings.Contains(done.Message.Content, "THE END") {
		t.Fatalf("stopped answer %+v", done.Message)
	}
}

func TestWatchCollectsAnAnswerAfterADroppedConnection(t *testing.T) {
	h := newHarness(t)
	owner := h.client()
	owner.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var key struct {
		Secret string `json:"secret"`
	}
	owner.do("POST", "/api/me/keys", map[string]string{"name": "Galaxy Watch"}, &key)
	watch := h.client()
	watch.key = key.Secret

	// The watch asks, and its connection drops a moment later.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"text": "tell me slowly about the weather"})
	req, _ := http.NewRequestWithContext(ctx, "POST", h.ts.URL+"/api/voice/ask", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	req.Header.Set("X-Kaffeprat-Ask", "watch-question-1")
	if resp, err := http.DefaultClient.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("the slow answer came back before the connection dropped")
	}
	// It asks again by name and gets the whole answer.
	deadline := time.Now().Add(20 * time.Second)
	for {
		var res struct {
			Answer  string `json:"answer"`
			Pending bool   `json:"pending"`
		}
		code := watch.do("GET", "/api/voice/ask/watch-question-1", nil, &res)
		if code == 200 {
			if !strings.HasSuffix(res.Answer, "THE END") {
				t.Fatalf("answer %q", res.Answer)
			}
			break
		}
		if code != 202 || time.Now().After(deadline) {
			t.Fatalf("collecting answered %d", code)
		}
	}
	// Someone else's key can't collect it.
	if code := owner.do("GET", "/api/voice/ask/no-such-question", nil, nil); code != 404 {
		t.Fatalf("unknown question answered %d", code)
	}
}

// A model loaded or unloaded on one device shows on the others straight away.
func TestModelsSync(t *testing.T) {
	h := newHarness(t)
	desktop := h.client()
	desktop.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	phone := h.client()
	phone.do("POST", "/api/login", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	events := phone.listen(t)
	waitFor(t, events, "hello", func(e syncEvent) bool { return e.Type == "hello" })
	state := func() (loaded bool) {
		var out struct{ Models []modelView }
		phone.do("GET", "/api/models", nil, &out)
		for _, m := range out.Models {
			loaded = loaded || m.ID == model && m.Loaded
		}
		return loaded
	}
	if code := desktop.do("POST", "/api/models/"+model+"/load", nil, nil); code != 200 {
		t.Fatalf("load answered %d", code)
	}
	waitFor(t, events, "word of the loaded model", func(e syncEvent) bool { return e.Type == "models" && state() })
	desktop.do("POST", "/api/models/"+model+"/unload", nil, nil)
	waitFor(t, events, "word of the unloaded model", func(e syncEvent) bool { return e.Type == "models" && !state() })
}
