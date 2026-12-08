// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWatchSeesConversationsInBrief(t *testing.T) {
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

	// A long system prompt and a picture stay on the computer; the watch gets the words.
	var long struct {
		ID string `json:"id"`
	}
	owner.do("POST", "/api/chats", map[string]string{"model": "tiny", "title": "Roast notes", "systemPrompt": strings.Repeat("Be brief. ", 500)}, &long)

	// Typed on the watch: no recording, so it works whether or not voice is set up.
	var first, second map[string]string
	if code := watch.do("POST", "/api/voice/ask", map[string]string{"text": "how long should beans rest"}, &first); code != 200 {
		t.Fatalf("typed ask: %d %v", code, first)
	}
	if code := watch.do("POST", "/api/voice/ask", map[string]string{"text": "and for espresso?", "chatId": first["chatId"]}, &second); code != 200 || second["chatId"] != first["chatId"] {
		t.Fatalf("follow-up: %d %v", code, second)
	}

	// The list: newest first, at most limit, and none of the heavy settings.
	h.st.DB.Exec(`UPDATE chats SET updated_at=updated_at-100 WHERE id=?`, long.ID) // made a while ago
	var raw []map[string]any
	if code := watch.do("GET", "/api/chats?brief=1&limit=1", nil, &raw); code != 200 || len(raw) != 1 {
		t.Fatalf("brief list: %d %v", code, raw)
	}
	if raw[0]["id"] != first["chatId"] {
		t.Fatalf("newest chat should come first: %v", raw[0])
	}
	if _, ok := raw[0]["systemPrompt"]; ok {
		t.Fatalf("brief list carries the system prompt: %v", raw[0])
	}
	var all []briefChat
	watch.do("GET", "/api/chats?brief=1", nil, &all)
	if len(all) != 2 || all[1].Title != "Roast notes" {
		t.Fatalf("brief list %+v", all)
	}

	// One conversation: its turns, text only.
	var conv struct {
		Chat     briefChat      `json:"chat"`
		Messages []briefMessage `json:"messages"`
		More     bool           `json:"more"`
	}
	if code := watch.do("GET", "/api/chats/"+first["chatId"]+"?brief=1", nil, &conv); code != 200 {
		t.Fatalf("brief conversation: %d", code)
	}
	if len(conv.Messages) != 4 || conv.More || conv.Messages[0].Role != "user" || conv.Messages[0].Content != "how long should beans rest" ||
		conv.Messages[3].Role != "assistant" || conv.Messages[3].Content != "You said: and for espresso?" {
		t.Fatalf("conversation %+v", conv)
	}
	conv.Messages = nil
	watch.do("GET", "/api/chats/"+first["chatId"]+"?brief=1&limit=3", nil, &conv)
	if len(conv.Messages) != 3 || !conv.More || conv.Messages[2].Content != "You said: and for espresso?" {
		t.Fatalf("last three turns %+v", conv)
	}

	// The full answer for the phone and computer is unchanged.
	var full map[string]json.RawMessage
	watch.do("GET", "/api/chats/"+first["chatId"], nil, &full)
	if _, ok := full["more"]; ok {
		t.Fatalf("full conversation changed shape: %s", full["more"])
	}

	// Someone else's watch can't read it.
	owner.do("POST", "/api/admin/users", map[string]any{"username": "courtney", "password": "pollinators-2026"}, nil)
	other := h.client()
	other.do("POST", "/api/login", map[string]string{"username": "courtney", "password": "pollinators-2026"}, nil)
	if code := other.do("GET", "/api/chats/"+first["chatId"]+"?brief=1", nil, nil); code != http.StatusNotFound && code != http.StatusForbidden {
		t.Fatalf("another account read the conversation: %d", code)
	}
}

func TestTypedWatchQuestionsWorkWithoutVoice(t *testing.T) {
	h := newHarness(t)
	h.srv.Voice.Stop()
	h.srv.Voice = nil // a computer without speech recognition
	owner := h.client()
	owner.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var out map[string]string
	if code := owner.do("POST", "/api/voice/ask", map[string]string{"text": "hello from the watch"}, &out); code != 200 || out["answer"] != "You said: hello from the watch" {
		t.Fatalf("typed ask without voice: %d %v", code, out)
	}
	if code := owner.do("POST", "/api/voice/transcribe", map[string]string{"text": "x"}, nil); code != http.StatusNotFound {
		t.Fatalf("transcribing without voice answered %d", code)
	}
}

// Models stay loaded until CoffeeTalk closes unless Settings → Engine says otherwise.
func TestKeepModelLoaded(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	var st struct {
		IdleMinutes int `json:"idleMinutes"`
		MaxLoaded   int `json:"maxLoaded"`
	}
	admin.do("GET", "/api/engine", nil, &st)
	if st.IdleMinutes != 0 || h.srv.Eng.IdleTimeout != 0 {
		t.Fatalf("models should stay loaded by default: %+v", st)
	}
	admin.do("PUT", "/api/engine/limits", map[string]int{"maxLoaded": 1, "idleMinutes": 30}, &st)
	if st.IdleMinutes != 30 || h.st.GetSetting("engine.idleMinutes", "") != "30" {
		t.Fatalf("30 minutes: %+v", st)
	}
	admin.do("PUT", "/api/engine/limits", map[string]int{"maxLoaded": 2}, &st)
	if st.IdleMinutes != 30 || st.MaxLoaded != 2 {
		t.Fatalf("leaving the idle time out changed it: %+v", st)
	}
	admin.do("PUT", "/api/engine/limits", map[string]int{"idleMinutes": 0}, &st)
	if st.IdleMinutes != 0 || h.srv.Eng.IdleTimeout != 0 || h.st.GetSetting("engine.idleMinutes", "") != "0" {
		t.Fatalf("back to keeping it loaded: %+v", st)
	}
}
