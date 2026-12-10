// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"strconv"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Each API key may do only what its permission allows, never manages the account's security,
// stops working when it expires, and records where it was last used.
func TestAPIKeyPermissions(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)

	newKey := func(scope string, expires int64) *client {
		var r struct {
			Key    store.APIKey `json:"key"`
			Secret string       `json:"secret"`
		}
		if st := admin.do("POST", "/api/me/keys", map[string]any{"name": scope + " key", "scope": scope, "expiresAt": expires}, &r); st != 200 || r.Key.Scope != scope {
			t.Fatalf("create %s: %d %+v", scope, st, r.Key)
		}
		c := h.client()
		c.key = r.Secret
		return c
	}
	models, read, full := newKey("models", 0), newKey("read", 0), newKey("full", 0)
	chat := map[string]any{"model": "tiny", "messages": []map[string]string{{"role": "user", "content": "ping"}}}

	for name, c := range map[string]*client{"models": models, "read": read, "full": full} {
		if st := c.do("POST", "/v1/chat/completions", chat, nil); st != 200 {
			t.Errorf("%s key, model API: %d", name, st)
		}
		// No key may manage keys, passwords or two-step sign-in.
		if st := c.do("GET", "/api/me/keys", nil, nil); st != 403 {
			t.Errorf("%s key listed keys: %d", name, st)
		}
		if st := c.do("POST", "/api/me/keys", map[string]string{"name": "sneaky"}, nil); st != 403 {
			t.Errorf("%s key made a key: %d", name, st)
		}
		if st := c.do("POST", "/api/me/password", map[string]string{"old": "coffee-and-radio", "new": "something-else-1"}, nil); st != 403 {
			t.Errorf("%s key changed the password: %d", name, st)
		}
	}
	if st := models.do("GET", "/api/chats", nil, nil); st != 403 {
		t.Errorf("models key read chats: %d", st)
	}
	if st := read.do("GET", "/api/chats", nil, nil); st != 200 {
		t.Errorf("read key couldn't read chats: %d", st)
	}
	if st := read.do("GET", "/api/mcp", nil, nil); st != 403 {
		t.Errorf("read key saw tool server tokens: %d", st)
	}
	if st := read.do("POST", "/api/chats", map[string]any{"model": "tiny"}, nil); st != 403 {
		t.Errorf("read key made a chat: %d", st)
	}
	var c store.Chat
	if st := full.do("POST", "/api/chats", map[string]any{"model": "tiny"}, &c); st != 200 || c.ID == "" {
		t.Errorf("full key couldn't make a chat: %d", st)
	}

	// Rename and change permission; see where it was used.
	var keys []store.APIKey
	admin.do("GET", "/api/me/keys", nil, &keys)
	var readKey store.APIKey
	for _, k := range keys {
		if k.Scope == "read" {
			readKey = k
		}
	}
	if readKey.Uses == 0 || readKey.LastIP == "" || readKey.LastClient == "" {
		t.Fatalf("use not recorded: %+v", readKey)
	}
	if st := admin.do("PATCH", "/api/me/keys/"+strconv.FormatInt(readKey.ID, 10), map[string]any{"name": "Home Assistant", "scope": "full"}, nil); st != 200 {
		t.Fatalf("update: %d", st)
	}
	if st := read.do("POST", "/api/chats", map[string]any{"model": "tiny"}, nil); st != 200 {
		t.Errorf("after giving full permission: %d", st)
	}
	if st := admin.do("PATCH", "/api/me/keys/"+strconv.FormatInt(readKey.ID, 10), map[string]any{"scope": "everything"}, nil); st != 400 {
		t.Errorf("unknown permission accepted: %d", st)
	}

	// Expired keys stop working.
	if st := admin.do("POST", "/api/me/keys", map[string]any{"name": "old", "expiresAt": time.Now().Unix() - 5}, nil); st != 400 {
		t.Errorf("key that has already expired was made: %d", st)
	}
	soon := newKey("full", time.Now().Unix()+1)
	if st := soon.do("GET", "/api/chats", nil, nil); st != 200 {
		t.Fatalf("before expiry: %d", st)
	}
	time.Sleep(2100 * time.Millisecond)
	if st := soon.do("GET", "/api/chats", nil, nil); st != 401 {
		t.Errorf("expired key still works: %d", st)
	}
	// Keys made the old way (the phone making the watch's key) can do everything, as before.
	var old struct {
		Key store.APIKey `json:"key"`
	}
	admin.do("POST", "/api/me/keys", map[string]string{"name": "Galaxy Watch"}, &old)
	if old.Key.Scope != "full" {
		t.Errorf("default permission: %q", old.Key.Scope)
	}
}
