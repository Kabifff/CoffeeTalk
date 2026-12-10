// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

type projectOut struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Instructions string              `json:"instructions"`
	Model        string              `json:"model"`
	Files        []store.ProjectFile `json:"files"`
	Chats        int                 `json:"chats"`
}

// A project's instructions and files go to the model with every message in its chats; chats
// can move in and out; deleting the project keeps its chats unless asked.
func TestProjects(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)

	var p projectOut
	if st := admin.do("POST", "/api/projects", map[string]any{"name": "Mesh radio", "instructions": "Answer like a ham radio operator.", "model": model,
		"files": []map[string]string{{"name": "nodes.txt", "text": "Node 7 is on the water tower."}}}, &p); st != 200 || p.ID == "" {
		t.Fatalf("create: %d %+v", st, p)
	}
	if len(p.Files) != 1 || p.Files[0].Size != len("Node 7 is on the water tower.") {
		t.Fatalf("files: %+v", p.Files)
	}
	// The name, instructions and files are encrypted on disk.
	var raw string
	h.st.DB.QueryRow(`SELECT name||instructions||files FROM projects WHERE id=?`, p.ID).Scan(&raw)
	for _, plain := range []string{"Mesh radio", "ham radio", "water tower"} {
		if strings.Contains(raw, plain) {
			t.Errorf("%q is stored as plain text", plain)
		}
	}

	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]any{"projectId": p.ID}, &chat)
	if chat.ProjectID != p.ID || chat.Model != model {
		t.Fatalf("chat in project: %+v", chat)
	}
	evs := admin.stream(chat.ID, map[string]any{"content": "show your instructions"}, nil)
	got := evs[len(evs)-1].Message.Content
	if !strings.Contains(got, "Answer like a ham radio operator.") || !strings.Contains(got, "Node 7 is on the water tower.") || !strings.Contains(got, `<document name="nodes.txt">`) {
		t.Fatalf("the model didn't get the project: %q", got)
	}

	var list []projectOut
	admin.do("GET", "/api/projects", nil, &list)
	if len(list) != 1 || list[0].Chats != 1 || list[0].Files[0].Text != "" {
		t.Fatalf("list (file texts left out): %+v", list)
	}

	// Out of the project: the instructions stop.
	admin.do("PATCH", "/api/chats/"+chat.ID, map[string]any{"projectId": ""}, &chat)
	evs = admin.stream(chat.ID, map[string]any{"content": "show your instructions"}, nil)
	if got := evs[len(evs)-1].Message.Content; strings.Contains(got, "ham radio") {
		t.Fatalf("still has the project's instructions: %q", got)
	}
	admin.do("PATCH", "/api/chats/"+chat.ID, map[string]any{"projectId": p.ID}, &chat)

	// Someone else can't use or see it.
	admin.do("POST", "/api/admin/users", map[string]any{"username": "amy", "password": "pancakes-and-jam"}, nil)
	amy := h.client()
	amy.do("POST", "/api/login", map[string]string{"username": "amy", "password": "pancakes-and-jam"}, nil)
	if st := amy.do("GET", "/api/projects/"+p.ID, nil, nil); st != 404 {
		t.Fatalf("someone else opened the project: %d", st)
	}
	if st := amy.do("POST", "/api/chats", map[string]any{"projectId": p.ID}, nil); st != 404 {
		t.Fatalf("someone else started a chat in the project: %d", st)
	}

	// Deleting the project keeps the chat, outside any project.
	admin.do("DELETE", "/api/projects/"+p.ID, nil, nil)
	var after store.Chat
	if st := admin.do("PATCH", "/api/chats/"+chat.ID, map[string]any{}, &after); st != 200 || after.ProjectID != "" {
		t.Fatalf("chat after deleting its project: %d %+v", st, after)
	}
}

// Temporary chats aren't listed or searched, can be kept, and are cleared away when left behind.
func TestTemporaryChats(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	var tmp store.Chat
	admin.do("POST", "/api/chats", map[string]any{"model": model, "temporary": true}, &tmp)
	if !tmp.Temporary {
		t.Fatalf("not temporary: %+v", tmp)
	}
	admin.stream(tmp.ID, map[string]any{"content": "a secret about pancakes"}, nil)
	var list []store.Chat
	admin.do("GET", "/api/chats", nil, &list)
	if len(list) != 0 {
		t.Fatalf("a temporary chat is listed: %+v", list)
	}
	var hits []any
	admin.do("GET", "/api/search?q=pancakes", nil, &hits)
	if len(hits) != 0 {
		t.Fatalf("a temporary chat turned up in search: %+v", hits)
	}
	if st := admin.do("GET", "/api/chats/"+tmp.ID, nil, nil); st != 200 {
		t.Fatalf("can't open it while it's in use: %d", st)
	}

	// "Keep it" makes it an ordinary chat.
	var kept store.Chat
	admin.do("PATCH", "/api/chats/"+tmp.ID, map[string]any{"temporary": false}, &kept)
	admin.do("GET", "/api/chats", nil, &list)
	if kept.Temporary || len(list) != 1 {
		t.Fatalf("keeping it: %+v, list %d", kept, len(list))
	}

	// One left behind is cleared away after a while; one in use isn't.
	var old, fresh store.Chat
	admin.do("POST", "/api/chats", map[string]any{"model": model, "temporary": true}, &old)
	admin.do("POST", "/api/chats", map[string]any{"model": model, "temporary": true}, &fresh)
	h.st.DB.Exec(`UPDATE chats SET updated_at=? WHERE id=?`, time.Now().Add(-7*time.Hour).Unix(), old.ID)
	h.srv.sweepTemporaryChats()
	if st := admin.do("GET", "/api/chats/"+old.ID, nil, nil); st != 404 {
		t.Fatalf("left-behind temporary chat still there: %d", st)
	}
	if st := admin.do("GET", "/api/chats/"+fresh.ID, nil, nil); st != 200 {
		t.Fatalf("temporary chat in use was removed: %d", st)
	}
	if st := admin.do("GET", "/api/chats/"+kept.ID, nil, nil); st != 200 {
		t.Fatalf("a kept chat was removed: %d", st)
	}
}
