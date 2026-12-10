// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Passages are cut at paragraph ends, overlap a little, and know their page.
func TestChunkText(t *testing.T) {
	para := strings.Repeat("Mesh radios pass messages from node to node. ", 12) // ~540 characters
	text := "Cover page\n--- Page 1 ---\n" + para + "\n\n" + para + "\n\n" + para + "\n--- Page 2 ---\nThe water tower node is number 7."
	chunks := chunkText(text)
	if len(chunks) < 3 {
		t.Fatalf("got %d passages", len(chunks))
	}
	if chunks[0].Where != "" || chunks[0].Text != "Cover page" {
		t.Errorf("text before the first page: %+v", chunks[0])
	}
	last := chunks[len(chunks)-1]
	if last.Where != "page 2" || !strings.Contains(last.Text, "water tower") {
		t.Errorf("last passage: %+v", last)
	}
	for _, c := range chunks {
		if len(c.Text) > chunkMax {
			t.Errorf("passage of %d characters", len(c.Text))
		}
		if c.Where == "page 1" && strings.Contains(c.Text, "water tower") {
			t.Error("page 2's text went into page 1")
		}
	}
	// One long line with no breaks is still cut, at spaces, into whole characters.
	long := strings.Repeat("ålesund ", 600)
	for _, c := range splitPassages(long) {
		if !strings.HasPrefix(c, "ålesund") || len(c) > chunkMax {
			t.Fatalf("bad cut: %q…", c[:20])
		}
	}
}

func TestWords(t *testing.T) {
	got := strings.Join(words("The Nodes on Café roofs, and the café's antennas!"), " ")
	if got != "node cafe roof cafe antenna" {
		t.Fatalf("words: %q", got)
	}
}

type kbOut struct {
	Knowledge store.Knowledge      `json:"knowledge"`
	Docs      []store.KnowledgeDoc `json:"docs"`
}

// A chat that uses a knowledge base gets the passages that match each question, numbered, and
// the reply keeps them so the page can show what [1] refers to.
func TestKnowledgeBase(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)

	var kb store.Knowledge
	if st := admin.do("POST", "/api/knowledge", map[string]any{"name": "Radio manuals"}, &kb); st != 200 || kb.ID == "" {
		t.Fatalf("create: %d %+v", st, kb)
	}
	manual := "--- Page 1 ---\nTo pair the radio, hold the button for five seconds.\n--- Page 2 ---\nThe battery lasts three days on the solar panel."
	var doc store.KnowledgeDoc
	if st := admin.do("POST", "/api/knowledge/"+kb.ID+"/docs", map[string]any{"name": "manual.pdf", "text": manual}, &doc); st != 200 || doc.Chunks != 2 {
		t.Fatalf("add doc: %d %+v", st, doc)
	}
	admin.do("POST", "/api/knowledge/"+kb.ID+"/docs", map[string]any{"name": "recipes.txt", "text": "Cast iron cornbread takes twenty minutes."}, nil)

	// Names and passages are encrypted on disk.
	var raw string
	h.st.DB.QueryRow(`SELECT (SELECT group_concat(name) FROM knowledge)||(SELECT group_concat(name) FROM knowledge_docs)||(SELECT group_concat(data) FROM knowledge_chunks)`).Scan(&raw)
	for _, plain := range []string{"Radio manuals", "manual.pdf", "solar panel", "cornbread"} {
		if strings.Contains(raw, plain) {
			t.Errorf("%q is stored as plain text", plain)
		}
	}

	var found struct {
		Results []struct {
			Doc, Where, Text string
		} `json:"results"`
	}
	admin.do("GET", "/api/knowledge/"+kb.ID+"/search?q=how+long+does+the+battery+last", nil, &found)
	if len(found.Results) == 0 || found.Results[0].Where != "page 2" || found.Results[0].Doc != "manual.pdf" {
		t.Fatalf("search: %+v", found.Results)
	}

	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]any{"model": model, "knowledge": []string{kb.ID}}, &chat)
	evs := admin.stream(chat.ID, map[string]any{"content": "How long does the battery last?"}, nil)
	am := evs[len(evs)-1].Message
	if am == nil || len(am.Sources) == 0 {
		t.Fatalf("no sources: %+v", evs[len(evs)-1])
	}
	if s := am.Sources[0]; s.N != 1 || s.Doc != "manual.pdf" || s.Where != "page 2" || s.KB != "Radio manuals" {
		t.Fatalf("source: %+v", s)
	}
	for _, s := range am.Sources {
		if strings.Contains(s.Text, "cornbread") {
			t.Errorf("an unrelated passage was given: %+v", s)
		}
	}
	// The fake engine says back the question it got: the passages came in front of it.
	if !strings.Contains(am.Content, "<sources>") || !strings.Contains(am.Content, "[1] manual.pdf, page 2") || !strings.Contains(am.Content, "How long does the battery last?") {
		t.Fatalf("the model didn't get the passages: %q", am.Content)
	}
	// They're kept with the reply (encrypted) and come back with the chat.
	var got struct {
		Messages  []store.Message `json:"messages"`
		Knowledge []string        `json:"knowledge"`
	}
	admin.do("GET", "/api/chats/"+chat.ID, nil, &got)
	if len(got.Knowledge) != 1 || got.Knowledge[0] != kb.ID || len(got.Messages[1].Sources) == 0 {
		t.Fatalf("chat: %+v", got)
	}
	h.st.DB.QueryRow(`SELECT sources FROM messages WHERE role='assistant'`).Scan(&raw)
	if raw == "" || strings.Contains(raw, "battery") {
		t.Fatalf("sources stored as %q", raw)
	}

	// A question nothing matches gets no passages.
	evs = admin.stream(chat.ID, map[string]any{"content": "Tell me a joke about penguins"}, nil)
	if am := evs[len(evs)-1].Message; len(am.Sources) != 0 || strings.Contains(am.Content, "<sources>") {
		t.Fatalf("unrelated question got sources: %+v", am.Sources)
	}

	// Someone else can't see it or put it in their chat.
	admin.do("POST", "/api/admin/users", map[string]any{"username": "amy", "password": "pancakes-and-jam"}, nil)
	amy := h.client()
	amy.do("POST", "/api/login", map[string]string{"username": "amy", "password": "pancakes-and-jam"}, nil)
	if st := amy.do("GET", "/api/knowledge/"+kb.ID, nil, nil); st != 404 {
		t.Fatalf("someone else opened it: %d", st)
	}
	var amyChat store.Chat
	amy.do("POST", "/api/chats", map[string]any{"model": model, "knowledge": []string{kb.ID}}, &amyChat)
	if ids := h.st.ChatKnowledge(amyChat.ID); len(ids) != 0 {
		t.Fatalf("someone else's chat uses it: %v", ids)
	}

	// Searching by meaning: an embedding model gives every passage a vector.
	p := filepath.Join(h.dir, "embed.gguf")
	os.WriteFile(p, []byte("GGUF fake embedding model"), 0o644)
	h.st.SaveModel(&store.Model{ID: "nomic-embed", Name: "Nomic Embed", Source: "file", Path: p, Settings: `{"embedding":true}`})
	if st := admin.do("PUT", "/api/knowledge/"+kb.ID, map[string]any{"embedModel": model}, nil); st != 400 {
		t.Fatalf("a chat model was taken for embeddings: %d", st)
	}
	admin.do("PUT", "/api/knowledge/"+kb.ID, map[string]any{"embedModel": "nomic-embed"}, nil)
	var prog struct{ Done, Total int }
	if st := admin.do("POST", "/api/knowledge/"+kb.ID+"/embed", nil, &prog); st != 200 || prog.Done != 3 || prog.Total != 3 {
		t.Fatalf("embed: %d %+v", st, prog)
	}
	var full kbOut
	admin.do("GET", "/api/knowledge/"+kb.ID, nil, &full)
	if len(full.Docs) != 2 || full.Docs[1].Vectors != 2 || full.Knowledge.EmbedModel != "nomic-embed" {
		t.Fatalf("after embedding: %+v", full)
	}
	evs = admin.stream(chat.ID, map[string]any{"content": "How do I pair the radio?"}, nil)
	if am := evs[len(evs)-1].Message; len(am.Sources) == 0 || am.Sources[0].Where != "page 1" {
		t.Fatalf("with meaning: %+v", am.Sources)
	}

	// Deleting a document, then the knowledge base.
	if st := admin.do("DELETE", "/api/knowledge/"+kb.ID+"/docs/"+doc.ID, nil, nil); st != 200 {
		t.Fatalf("delete doc: %d", st)
	}
	admin.do("GET", "/api/knowledge/"+kb.ID, nil, &full)
	if len(full.Docs) != 1 {
		t.Fatalf("docs left: %+v", full.Docs)
	}
	if st := admin.do("DELETE", "/api/knowledge/"+kb.ID, nil, nil); st != 200 {
		t.Fatalf("delete: %d", st)
	}
	if ids := h.st.ChatKnowledge(chat.ID); len(ids) != 0 {
		t.Fatalf("the chat still uses it: %v", ids)
	}
}
