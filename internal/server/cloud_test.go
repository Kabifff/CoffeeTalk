// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/cloud"
)

func fakeCloudProviders(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/models"):
			if r.Header.Get("x-api-key") == "bad" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"id": "claude-sonnet-4-5", "display_name": "Claude Sonnet 4.5"}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/messages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"content":     []map[string]any{{"type": "text", "text": "Claude answer here."}},
				"stop_reason": "end_turn",
				"usage":       map[string]any{"input_tokens": 100, "output_tokens": 40},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output": []map[string]any{{"type": "message", "content": []map[string]any{{"type": "output_text", "text": "ChatGPT answer here."}}}},
				"usage":  map[string]any{"input_tokens": 90, "output_tokens": 35},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func (c *client) rawJSON(method, path string, body any) (int, string) {
	c.h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.h.ts.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestCloudConfigPrivateModeAndBudget(t *testing.T) {
	h := newHarness(t)
	mock := fakeCloudProviders(t)
	defer mock.Close()
	c := cloud.NewClient()
	c.BaseURLs = map[string]string{
		cloud.ProviderClaude:  mock.URL,
		cloud.ProviderChatGPT: mock.URL,
	}
	h.srv.Cloud = c

	cl := h.client()
	if code := cl.do("POST", "/api/setup", map[string]string{"username": "admin", "password": "verysecretpass"}, nil); code != 200 {
		t.Fatalf("setup = %d", code)
	}

	// Save Claude API key, model, price, and monthly limit of 1 request.
	code, got := cl.rawJSON("PUT", "/api/cloud", map[string]any{
		"limitRequests": 1,
		"providers": map[string]any{
			"claude": map[string]any{
				"apiKey":   "sk-ant-secret",
				"model":    "claude-sonnet-4-5",
				"priceIn":  3.0,
				"priceOut": 15.0,
			},
		},
	})
	if code != 200 {
		t.Fatalf("PUT /api/cloud = %d: %s", code, got)
	}
	if strings.Contains(got, "sk-ant-secret") {
		t.Fatalf("raw API key must never appear in response: %s", got)
	}

	// Test key discovery endpoint.
	code, got = cl.rawJSON("POST", "/api/cloud/claude/test", map[string]any{})
	if code != 200 || !strings.Contains(got, "claude-sonnet-4-5") {
		t.Fatalf("POST /api/cloud/claude/test = %d: %s", code, got)
	}

	// Chat directly with the cloud model.
	var chat struct {
		ID string `json:"id"`
	}
	if code := cl.do("POST", "/api/chats", map[string]any{"model": "cloud:claude:claude-sonnet-4-5"}, &chat); code != 200 {
		t.Fatalf("create chat = %d", code)
	}
	code, stream := cl.rawJSON("POST", "/api/chats/"+chat.ID+"/messages", map[string]any{"content": "Hello Claude", "voice": true, "whisper": true})
	if code != 200 || !strings.Contains(stream, "Claude answer here.") {
		t.Fatalf("cloud chat failed (%d): %s", code, stream)
	}

	// Second request hits the 1-request monthly limit.
	code, stream = cl.rawJSON("POST", "/api/chats/"+chat.ID+"/messages", map[string]any{"content": "One more"})
	if !strings.Contains(stream, "limit of 1 cloud questions") {
		t.Fatalf("expected monthly limit refusal (%d), got: %s", code, stream)
	}

	// Reset usage, then turn on Private Mode: cloud calls must be blocked.
	if code, _ := cl.rawJSON("POST", "/api/cloud/usage/reset", nil); code != 200 {
		t.Fatalf("reset usage = %d", code)
	}
	if code, _ := cl.rawJSON("PUT", "/api/cloud", map[string]any{"privateMode": true}); code != 200 {
		t.Fatalf("enable private mode = %d", code)
	}
	_, stream = cl.rawJSON("POST", "/api/chats/"+chat.ID+"/messages", map[string]any{"content": "Blocked?"})
	if !strings.Contains(stream, "Private mode is on") {
		t.Fatalf("expected private mode refusal, got: %s", stream)
	}

	// Smart routing respects Private Mode.
	_, got = cl.rawJSON("POST", "/api/cloud/route", map[string]any{"question": "hello"})
	if !strings.Contains(got, `"kind":"nobody"`) {
		t.Fatalf("expected nobody route when private mode on without local model: %s", got)
	}
}

func TestRoundtableCompareAndDebate(t *testing.T) {
	h := newHarness(t)
	mock := fakeCloudProviders(t)
	defer mock.Close()
	c := cloud.NewClient()
	c.BaseURLs = map[string]string{
		cloud.ProviderClaude:  mock.URL,
		cloud.ProviderChatGPT: mock.URL,
	}
	h.srv.Cloud = c

	cl := h.client()
	cl.do("POST", "/api/setup", map[string]string{"username": "admin", "password": "verysecretpass"}, nil)
	cl.do("PUT", "/api/cloud", map[string]any{
		"providers": map[string]any{
			"claude":  map[string]any{"apiKey": "k1", "model": "claude-sonnet-4-5"},
			"chatgpt": map[string]any{"apiKey": "k2", "model": "gpt-4o-mini"},
		},
	}, nil)

	// Roundtable parallel SSE
	code, stream := cl.rawJSON("POST", "/api/roundtable", map[string]any{
		"question":     "What is dark matter?",
		"participants": []string{"cloud:claude", "cloud:chatgpt"},
	})
	if code != 200 {
		t.Fatalf("roundtable = %d: %s", code, stream)
	}
	if n := strings.Count(stream, `"type":"answer"`); n != 2 {
		t.Fatalf("expected 2 roundtable answers, got %d in %s", n, stream)
	}

	// Compare answers
	code, got := cl.rawJSON("POST", "/api/roundtable/compare", map[string]any{
		"question": "What is dark matter?",
		"judge":    "cloud:claude",
		"answers": []map[string]string{
			{"name": "Claude", "text": "Unseen mass."},
			{"name": "ChatGPT", "text": "Non-luminous matter."},
		},
	})
	if code != 200 || !strings.Contains(got, "Claude answer here.") {
		t.Fatalf("compare = %d: %s", code, got)
	}

	// Structured Debate SSE (2 seats, 1 round -> 2 turns + 1 summary)
	code, stream = cl.rawJSON("POST", "/api/debate", map[string]any{
		"topic":        "Remote work",
		"participants": []string{"cloud:claude", "cloud:chatgpt"},
		"rounds":       1,
		"tokenCap":     10000,
	})
	if code != 200 {
		t.Fatalf("debate = %d: %s", code, stream)
	}
	turns := strings.Count(stream, `"type":"turn"`)
	summaries := strings.Count(stream, `"type":"summary"`)
	nexts := strings.Count(stream, `"type":"next"`)
	if turns != 2 || summaries != 1 || nexts != 3 {
		t.Fatalf("expected 2 turns, 1 summary, and 3 next events, got turns=%d summaries=%d nexts=%d in %s", turns, summaries, nexts, stream)
	}
}

func TestRetentionAndBulkMarkdownExport(t *testing.T) {
	h := newHarness(t)
	cl := h.client()
	if code := cl.do("POST", "/api/setup", map[string]string{"username": "admin", "password": "verysecretpass"}, nil); code != 200 {
		t.Fatalf("setup = %d", code)
	}

	// Create two chats: one old unpinned, one old pinned, one recent.
	var cOld, cPin, cNew struct {
		ID string `json:"id"`
	}
	cl.do("POST", "/api/chats", map[string]any{"title": "Ancient topic"}, &cOld)
	cl.do("POST", "/api/chats", map[string]any{"title": "Pinned memory"}, &cPin)
	cl.do("PATCH", "/api/chats/"+cPin.ID, map[string]any{"pinned": true}, nil)
	cl.do("POST", "/api/chats", map[string]any{"title": "Recent solar chat"}, &cNew)

	// Backdate cOld and cPin by 60 days directly in SQLite.
	if _, err := h.srv.St.DB.Exec(`UPDATE chats SET updated_at = updated_at - ? WHERE id IN (?, ?)`, 60*86400, cOld.ID, cPin.ID); err != nil {
		t.Fatalf("backdate: %v", err)
	}

	// Save extended cloud/privacy settings including 30-day retention, local persona, contextTurns, incognitoDefault, aliases.
	code, body := cl.rawJSON("PUT", "/api/cloud", map[string]any{
		"contextTurns":     6,
		"localPersona":     "concise",
		"retentionDays":    30,
		"incognitoDefault": true,
		"aliases":          map[string]string{"claude": "Claire"},
	})
	if code != 200 || !strings.Contains(body, `"prunedChats":1`) || !strings.Contains(body, `"contextTurns":6`) || !strings.Contains(body, `"localPersona":"concise"`) || !strings.Contains(body, `"incognitoDefault":true`) || !strings.Contains(body, `"Claire"`) {
		t.Fatalf("PUT /api/cloud unexpected (%d): %s", code, body)
	}

	// Export all chats as Markdown: Ancient topic was pruned, Pinned memory & Recent solar chat remain.
	code, md := cl.rawJSON("GET", "/api/chats/export", nil)
	if code != 200 || strings.Contains(md, "Ancient topic") || !strings.Contains(md, "Pinned memory") || !strings.Contains(md, "Recent solar chat") {
		t.Fatalf("GET /api/chats/export unexpected (%d): %s", code, md)
	}

	// Filtered Markdown export by search query.
	code, filtered := cl.rawJSON("GET", "/api/chats/export?q=solar", nil)
	if code != 200 || !strings.Contains(filtered, "Recent solar chat") || strings.Contains(filtered, "Pinned memory") {
		t.Fatalf("GET /api/chats/export?q=solar unexpected (%d): %s", code, filtered)
	}
}
