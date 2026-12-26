// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/mcp"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// The Ollama API works without a key for programs on this computer, but not for a website open in
// the browser here, nor through a name someone else pointed at this computer.
func TestKeylessAPIIsOnlyForThisComputer(t *testing.T) {
	for _, c := range []struct {
		host, origin string
		ok           bool
	}{
		{"127.0.0.1:11500", "", true},
		{"localhost:11500", "http://localhost:3000", true},
		{"[::1]:11500", "", true},
		{"127.0.0.1:11500", "app://obsidian.md", true},
		{"127.0.0.1:11500", "https://evil.example", false},
		{"127.0.0.1:11500", "null", false},
		{"evil.example:11500", "", false},
		{"localhost.evil.example", "", false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/tags", nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if got := fromThisComputersPages(r); got != c.ok {
			t.Errorf("host %q, origin %q: %v, want %v", c.host, c.origin, got, c.ok)
		}
	}
}

// In a shared chat, only the person who asked may let a tool run; anyone in it may say no.
func TestOnlyTheAskerAllowsATool(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	self, _ := os.Executable()
	cfg := mcp.Config{Name: "Clock", Transport: "stdio", Command: self, Env: map[string]string{"KP_FAKE_MCP": "1"}, Enabled: true}
	if code := admin.do("PUT", "/api/mcp", map[string]any{"servers": []mcp.Config{cfg}}, nil); code != 200 {
		t.Fatalf("save MCP: %d", code)
	}
	var mine struct {
		Tools []map[string]any `json:"tools"`
	}
	for i := 0; i < 50 && len(mine.Tools) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
		admin.do("GET", "/api/tools", nil, &mine)
	}
	var friend store.User
	admin.do("POST", "/api/admin/users", map[string]any{"username": "courtney", "password": "pollinators-2026"}, &friend)
	other := h.client()
	other.do("POST", "/api/login", map[string]string{"username": "courtney", "password": "pollinators-2026"}, nil)
	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]string{"model": model}, &chat)
	if code := admin.do("PUT", "/api/chats/"+chat.ID+"/shares", []store.Share{{UserID: friend.ID, CanWrite: true}}, nil); code != 200 {
		t.Fatalf("share: %d", code)
	}
	tries := 0
	evs := admin.stream(chat.ID, map[string]any{"content": "what time is it?"}, func(ev event) {
		if ev.Type == "tool" && ev.Tool.Status == "asking" && tries == 0 {
			tries++
			path := "/api/chats/" + chat.ID + "/tools/" + ev.Tool.ID
			for _, d := range []string{"once", "always"} {
				if code := other.do("POST", path, map[string]string{"decision": d}, nil); code != http.StatusForbidden {
					t.Errorf("someone else could answer %q: %d", d, code)
				}
			}
			if code := other.do("POST", path, map[string]string{"decision": "deny"}, nil); code != 200 {
				t.Errorf("deny: %d", code)
			}
		}
	})
	if tries != 1 || len(evs) == 0 || evs[len(evs)-1].Type != "done" || evs[len(evs)-1].Message.Parts[0].Tool.Status != "denied" {
		t.Fatalf("events: %+v", evs)
	}
}

// The question can be answered the moment it's shown, the first answer counts, and "always allow"
// is saved by the time the answer is accepted.
func TestToolAnswerStraightAway(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	me, err := h.st.UserByName("chris")
	if err != nil {
		t.Fatal(err)
	}
	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]string{"model": h.addModel(t)}, &chat)
	tools := []mcp.Tool{{Name: "clock", Original: "clock", ServerID: "s1", ServerName: "Clock"}}
	run := func(id string, answers map[string]int, order ...string) *store.ToolUse {
		tu := &store.ToolUse{ID: id, Name: "clock", Args: "{}"}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second) // a lost answer would wait minutes
		defer cancel()
		h.srv.runTool(ctx, &chat, replyOpts{User: me}, tools, tu, func(ev event) {
			if ev.Tool.Status != "asking" {
				return
			}
			// Still showing the question: nothing has started waiting for the answer yet.
			for _, d := range order {
				if code := admin.do("POST", "/api/chats/"+chat.ID+"/tools/"+id, map[string]string{"decision": d}, nil); code != answers[d] {
					t.Errorf("%s: %q answered %d, want %d", id, d, code, answers[d])
				}
				if d == "always" && !h.srv.allowedTools(me.ID)["s1/clock"] {
					t.Error("always allow wasn't saved when it was accepted")
				}
			}
		})
		return tu
	}
	if tu := run("call_1", map[string]int{"maybe": 400, "deny": 200, "once": 404}, "maybe", "deny", "once"); tu.Status != "denied" {
		t.Errorf("denied first: %+v", tu)
	}
	// Allowed, so it goes on to the tool (which isn't really there).
	if tu := run("call_2", map[string]int{"always": 200, "deny": 404}, "always", "deny"); tu.Status == "denied" {
		t.Errorf("allowed first: %+v", tu)
	}
}
