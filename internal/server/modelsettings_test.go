// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestModelReplyDefaults(t *testing.T) {
	s := &Server{}
	mod := &store.Model{Settings: `{"prompt":"Be brief.","reply":{"temperature":0.2,"max_tokens":50,"thinking":true,"effort":"high"}}`}
	history := []store.Message{{Role: "user", Content: "hi"}}
	system := func(body map[string]any) any { return body["messages"].([]map[string]any)[0]["content"] }

	// A chat that says nothing gets the model's own settings.
	body := s.buildRequest(&store.Chat{}, mod, history, false, true)
	kw, _ := body["chat_template_kwargs"].(map[string]any)
	if body["temperature"] != 0.2 || body["max_tokens"] != 50.0 || kw["enable_thinking"] != true || kw["reasoning_effort"] != "high" {
		t.Fatalf("model settings not used: %+v", body)
	}
	if got := system(body).(string); got[:9] != "Be brief." {
		t.Fatalf("model instructions not used: %q", got)
	}

	// The chat's own options win, one by one.
	body = s.buildRequest(&store.Chat{SystemPrompt: "Be long.", Params: `{"temperature":1,"thinking":false}`}, mod, history, false, false)
	kw, _ = body["chat_template_kwargs"].(map[string]any)
	if body["temperature"] != 1.0 || body["max_tokens"] != 50.0 || kw["enable_thinking"] != false || system(body) != "Be long." {
		t.Fatalf("chat options don't win: %+v", body)
	}
}

func TestModelSettingsReload(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	id := h.addModel(t)
	if code := c.do("POST", "/api/models/"+id+"/load", nil, nil); code != 200 {
		t.Fatalf("load: %d", code)
	}
	loaded := func() bool { l, _ := h.srv.Eng.Snapshot(); return l[id] }
	save := func(set map[string]any) (int, bool) {
		var out struct {
			Reload bool `json:"reload"`
		}
		code := c.do("PATCH", "/api/models/"+id, map[string]any{"settings": set}, &out)
		return code, out.Reload
	}

	// How it replies goes with each question: the model stays loaded.
	if code, reload := save(map[string]any{"prompt": "Be brief.", "reply": map[string]any{"temperature": 0.2, "format": "json"}}); code != 200 || reload || !loaded() {
		t.Fatalf("reply settings: %d, reload %v, loaded %v", code, reload, loaded())
	}
	m, _ := h.st.GetModel(id)
	set := engine.ParseSettings(m.Settings)
	if set.Prompt != "Be brief." || set.Reply["temperature"] != 0.2 || set.Reply["format"] != nil {
		t.Fatalf("saved %s", m.Settings)
	}
	// Nonsense is refused before it stops the model from loading.
	if code, _ := save(map[string]any{"gpuLayers": "lots"}); code != 400 || !loaded() {
		t.Fatalf("bad layers: %d", code)
	}
	// How it runs needs a fresh start.
	if code, reload := save(map[string]any{"ctx": 8192}); code != 200 || !reload || loaded() {
		t.Fatalf("context: %d, reload %v, loaded %v", code, reload, loaded())
	}

	// Only an admin changes them.
	c.do("POST", "/api/admin/users", map[string]any{"username": "amos", "password": "coffee-and-radio"}, nil)
	amos := h.client()
	amos.do("POST", "/api/login", map[string]string{"username": "amos", "password": "coffee-and-radio"}, nil)
	if code := amos.do("PATCH", "/api/models/"+id, map[string]any{"settings": map[string]any{}}, nil); code != 403 {
		t.Fatalf("not an admin: %d", code)
	}
}

func TestModelFit(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	id := h.addModel(t)
	var fit engine.Fit
	if code := c.do("GET", "/api/models/"+id+"/fit", nil, &fit); code != 200 || !fit.Fits {
		t.Fatalf("a tiny model: %d, %+v", code, fit)
	}
	if code := c.do("GET", "/api/models/nope/fit", nil, nil); code != 404 {
		t.Fatalf("no such model: %d", code)
	}
	if code := h.client().do("GET", "/api/models/"+id+"/fit", nil, nil); code != 401 {
		t.Fatalf("not signed in: %d", code)
	}
}
