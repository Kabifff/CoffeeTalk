package server

import (
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestBranchCopiesTheChatUpToAMessage(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]any{"model": model, "params": map[string]any{"top_k": 20}}, &chat)
	admin.stream(chat.ID, map[string]any{"content": "first"}, nil)
	admin.stream(chat.ID, map[string]any{"content": "second"}, nil)
	var full struct {
		Messages []store.Message `json:"messages"`
	}
	admin.do("GET", "/api/chats/"+chat.ID, nil, &full)
	if len(full.Messages) != 4 {
		t.Fatalf("setup: %d messages", len(full.Messages))
	}
	var branch store.Chat
	if code := admin.do("POST", "/api/chats/"+chat.ID+"/branch", map[string]any{"upToId": full.Messages[1].ID}, &branch); code != 200 || branch.ID == chat.ID {
		t.Fatalf("branch: %d %+v", code, branch)
	}
	var got struct {
		Chat     store.Chat      `json:"chat"`
		Messages []store.Message `json:"messages"`
	}
	admin.do("GET", "/api/chats/"+branch.ID, nil, &got)
	if len(got.Messages) != 2 || got.Messages[0].Content != "first" || got.Messages[1].Content != "You said: first" {
		t.Fatalf("branch messages: %+v", got.Messages)
	}
	if got.Chat.Params != `{"top_k":20}` || got.Chat.Model != model {
		t.Fatalf("branch settings: %+v", got.Chat)
	}
}

func TestOllamaEmbedPullAndDelete(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	ol := h.client() // from this computer, no key: like Ollama itself
	var emb struct {
		Embeddings [][]float64 `json:"embeddings"`
	}
	if code := ol.do("POST", "/api/embed", map[string]any{"model": "tiny", "input": []string{"a", "b"}}, &emb); code != 200 || len(emb.Embeddings) != 2 {
		t.Fatalf("embed: %d %+v", code, emb)
	}
	var one struct {
		Embedding []float64 `json:"embedding"`
	}
	if code := ol.do("POST", "/api/embeddings", map[string]any{"model": "tiny", "prompt": "a"}, &one); code != 200 || len(one.Embedding) != 2 {
		t.Fatalf("embeddings: %d %+v", code, one)
	}
	// Removing or adding models needs an admin's key, even from this computer.
	if code := ol.do("DELETE", "/api/delete", map[string]any{"model": "tiny"}, nil); code != 403 {
		t.Fatalf("delete without a key: %d", code)
	}
	if code := ol.do("POST", "/api/pull", map[string]any{"model": "tiny"}, nil); code != 403 {
		t.Fatalf("pull without a key: %d", code)
	}
	var key struct {
		Secret string `json:"secret"`
	}
	admin.do("POST", "/api/me/keys", map[string]string{"name": "ollama"}, &key)
	ol.key = key.Secret
	var pulled map[string]string
	f := false
	if code := ol.do("POST", "/api/pull", map[string]any{"model": "tiny", "stream": &f}, &pulled); code != 200 || pulled["status"] != "success" {
		t.Fatalf("pulling an installed model: %d %v", code, pulled)
	}
	// keep_alive 0 with nothing to answer unloads, without loading the model first.
	var gen map[string]any
	if code := ol.do("POST", "/api/generate", map[string]any{"model": "tiny", "keep_alive": 0}, &gen); code != 200 || gen["done_reason"] != "unload" {
		t.Fatalf("unload: %d %v", code, gen)
	}
	if n := len(h.srv.Eng.Status().Running); n != 0 {
		t.Fatalf("an unload request loaded the model (%d running)", n)
	}
	// A delete with no name must not fall back to the default model.
	if code := ol.do("DELETE", "/api/delete", map[string]any{}, nil); code != 400 {
		t.Fatalf("delete with no name: %d", code)
	}
	if _, err := h.st.GetModel("tiny"); err != nil {
		t.Fatal("a delete with no name removed the default model")
	}
	if code := ol.do("DELETE", "/api/delete", map[string]any{"model": "tiny"}, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if _, err := h.st.GetModel("tiny"); err == nil {
		t.Fatal("model still there after delete")
	}
}

func TestOllamaFormat(t *testing.T) {
	if f := ollamaFormat([]byte(`"json"`)); f["type"] != "json_object" {
		t.Fatalf("json: %v", f)
	}
	f := ollamaFormat([]byte(`{"type":"object","properties":{"age":{"type":"integer"}}}`))
	if f["type"] != "json_schema" {
		t.Fatalf("schema: %v", f)
	}
	if ollamaFormat(nil) != nil || ollamaFormat([]byte(`""`)) != nil {
		t.Fatal("no format should add nothing")
	}
	if !keepAliveZero([]byte(`0`)) || !keepAliveZero([]byte(`"0s"`)) || keepAliveZero([]byte(`"5m"`)) {
		t.Fatal("keep_alive")
	}
}
