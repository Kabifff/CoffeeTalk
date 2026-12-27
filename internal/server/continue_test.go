// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// fakeContext is how many tokens the pretend engine can hold; one word is one token.
const fakeContext = 100

// fakeCount answers "count…" with n1 to n30, like llama-server: it writes on from an unfinished
// reply at the end of the messages, stops at the reply limit or when its memory is full, and refuses
// messages that don't fit.
func fakeCount(w http.ResponseWriter, _ *http.Request, msgs []map[string]any, limit int) {
	prompt := 0
	for _, m := range msgs {
		prompt += len(strings.Fields(fmt.Sprint(m["content"])))
	}
	if prompt >= fakeContext {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":{"code":400,"message":"too long","type":"exceed_context_size_error","n_prompt_tokens":%d,"n_ctx":%d}}`, prompt, fakeContext)
		return
	}
	next, last := 1, msgs[len(msgs)-1]
	if last["role"] == "assistant" {
		next += strings.Count(fmt.Sprint(last["content"]), "n")
	}
	reason, wrote := "stop", 0
	for ; next <= 30; next++ {
		if limit > 0 && wrote == limit || prompt+wrote >= fakeContext {
			reason = "length"
			break
		}
		word := fmt.Sprintf("n%d", next)
		if next > 1 {
			word = " " + word
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": word}}}})
		fmt.Fprintf(w, "data: %s\n\n", b)
		wrote++
	}
	fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":%q}],\"timings\":{\"cache_n\":%d,\"prompt_n\":1,\"predicted_n\":%d,\"predicted_per_second\":10}}\n\ndata: [DONE]\n\n", reason, prompt-1, wrote)
}

func countTo(n int) string {
	var words []string
	for i := 1; i <= n; i++ {
		words = append(words, fmt.Sprintf("n%d", i))
	}
	return strings.Join(words, " ")
}

func TestContinueCutReply(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	c.do("PUT", "/api/memory", map[string]bool{"on": false}, nil) // what it adds to a request counts too
	h.addModel(t)
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{"params": map[string]any{"max_tokens": 12}}, &chat)
	messages := func() []store.Message {
		t.Helper()
		var out struct {
			Messages []store.Message `json:"messages"`
		}
		c.do("GET", "/api/chats/"+chat.ID, nil, &out)
		return out.Messages
	}
	path := "/api/chats/" + chat.ID + "/messages"

	c.stream(chat.ID, map[string]any{"content": "count", "tools": false}, nil)
	first := messages()[1]
	if first.Content != countTo(12) || first.Cut != store.CutLimit || first.CtxUsed != 13 || first.CtxSize != fakeContext {
		t.Fatalf("cut off at the limit: %+v", first)
	}
	evs := c.stream(chat.ID, map[string]any{"continue": true}, nil)
	if got := messages(); len(got) != 2 || got[1].ID != first.ID || got[1].Content != countTo(24) || got[1].Cut != store.CutLimit || got[1].Tokens != 24 || got[1].CtxUsed != 25 {
		t.Fatalf("continued once: %+v", got)
	}
	// A page builds the whole reply from the events.
	var text string
	for _, e := range evs {
		if e.Type == "delta" {
			text += e.Text
		}
	}
	if text != countTo(24) {
		t.Fatalf("streamed %q", text)
	}
	c.stream(chat.ID, map[string]any{"continue": true}, nil)
	if got := messages()[1]; got.Content != countTo(30) || got.Cut != "" {
		t.Fatalf("finished: %+v", got)
	}
	// Finished replies have nothing to continue.
	if code := c.do("POST", path, map[string]any{"continue": true}, nil); code != 409 {
		t.Fatalf("continued a finished reply: %d", code)
	}
}

func TestFullChat(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	c.do("PUT", "/api/memory", map[string]bool{"on": false}, nil) // what it adds to a request counts too
	id := h.addModel(t)
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{}, &chat)
	messages := func() []store.Message { m, _ := h.st.Messages(chat.ID); return m }

	c.stream(chat.ID, map[string]any{"content": "count" + strings.Repeat(" word", 89), "tools": false}, nil)
	got := messages()[1]
	if got.Content != countTo(10) || got.Cut != store.CutFull || got.CtxUsed != fakeContext {
		t.Fatalf("cut off by a full memory: %+v", got)
	}
	// Continuing can't help until there's room: it says why, and the reply stays as it was.
	evs := c.stream(chat.ID, map[string]any{"continue": true}, nil)
	if last := evs[len(evs)-1]; last.Type != "error" || !strings.Contains(last.Text, "no room to write more") {
		t.Fatalf("no explanation: %+v", last)
	}
	if again := messages()[1]; again.Content != got.Content || again.Cut != store.CutFull {
		t.Fatalf("changed: %+v", again)
	}
	// A new question doesn't fit either.
	c.stream(chat.ID, map[string]any{"content": "count more", "tools": false}, nil)
	if m := messages(); len(m) != 4 || !strings.Contains(m[3].Content, "no longer fits") || m[3].Cut != "" || m[3].CtxUsed <= fakeContext {
		t.Fatalf("too long: %+v", m[len(m)-1])
	}
	var list struct {
		Models []modelView `json:"models"`
	}
	c.do("GET", "/api/models", nil, &list)
	for _, m := range list.Models {
		if m.ID == id && m.CtxSize != fakeContext {
			t.Fatalf("loaded size: %d", m.CtxSize)
		}
	}
}

func TestContinueKeepsToolResults(t *testing.T) {
	parts := []store.Part{{Type: "tool", Tool: &store.ToolUse{ID: "a", Name: "clock", Args: "{}", Result: "noon", Status: "done"}}, {Type: "text", Text: "It is"}}
	if msgs := toolMessages(parts); len(msgs) != 2 || msgs[1]["content"] != "noon" || msgs[1]["tool_call_id"] != "a" {
		t.Fatalf("tool messages: %+v", msgs)
	}
	am := &store.Message{Content: "It is", Parts: parts}
	setReplyText(am, "It is noon.")
	if am.Content != "It is noon." || am.Parts[1].Text != "It is noon." {
		t.Fatalf("text: %+v", am)
	}
}
