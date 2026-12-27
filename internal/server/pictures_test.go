// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/pictures"
	"github.com/Kabifff/CoffeeTalk/internal/pictures/picturestest"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func pictureChat(t *testing.T) (*harness, *client, string) {
	h := newHarness(t)
	t.Setenv(picturestest.Env, "1")
	p := pictures.New(h.dir, false)
	p.FixedBinary, _ = os.Executable()
	h.srv.UsePictures(p)
	t.Cleanup(p.Stop)
	c := h.client()
	c.do("POST", "/api/setup", map[string]string{"username": "sam", "password": "coffee-and-radio"}, nil)
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{}, &chat)
	return h, c, chat.ID
}

func ofType(evs []event, kind string) *event {
	for i := range evs {
		if evs[i].Type == kind {
			return &evs[i]
		}
	}
	return nil
}

func TestPictureInAChat(t *testing.T) {
	h, c, id := pictureChat(t)
	// No chat model is needed.
	done := ofType(c.stream(id, map[string]any{"content": "a red boat at sea", "picture": map[string]any{"shape": "wide"}}, nil), "done")
	if done == nil || done.Message == nil || len(done.Message.Images) != 1 || done.Message.Content != "" {
		t.Fatalf("no picture: %+v", done)
	}
	if done.Text != "a red boat at sea" {
		t.Errorf("the chat is called %q", done.Text)
	}
	made := done.Message.Images[0]

	// Saving it as a file, only for people who can read the chat.
	path := "/api/chats/" + id + "/pictures/" + strconv.FormatInt(done.Message.ID, 10) + "/"
	get := func(c *client, path string) *http.Response {
		resp, err := c.c.Get(h.ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	if r := get(c, path+"0"); r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(r.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("saving: %s %v", r.Status, r.Header)
	}
	if r := get(c, path+"1"); r.StatusCode != 404 {
		t.Errorf("a picture that isn't there: %s", r.Status)
	}
	c.do("POST", "/api/admin/users", map[string]any{"username": "alex", "password": "tea-and-television"}, nil)
	other := h.client()
	other.do("POST", "/api/login", map[string]string{"username": "alex", "password": "tea-and-television"}, nil)
	if r := get(other, path+"0"); r.StatusCode == 200 {
		t.Error("someone else could save it")
	}
	if code := other.do("DELETE", "/api/pictures", nil, nil); code != 403 {
		t.Errorf("only admins may remove the picture model: %d", code)
	}

	// Changing it, then talking about it with a chat model: that gets words where the pictures were.
	if ofType(c.stream(id, map[string]any{"content": "make it blue", "images": []string{made}, "picture": map[string]any{}}, nil), "done") == nil {
		t.Error("no changed picture")
	}
	h.addModel(t)
	msgs, _ := h.st.Messages(id)
	chat, _ := h.st.GetChat(1, id)
	msgs = append(msgs, store.Message{Role: "user", Content: "what is in it?"})
	body := h.srv.buildRequest(chat, &store.Model{ID: "m", MMProj: "eyes"}, msgs, false, false)
	sent, _ := body["messages"].([]map[string]any)
	last := sent[len(sent)-1]
	if parts, _ := last["content"].([]map[string]any); len(parts) != 2 || last["role"] != "user" {
		t.Errorf("the model can't see the picture it's asked about: %d parts", len(parts))
	}
	for i := 1; i < len(sent); i++ {
		if sent[i]["role"] == sent[i-1]["role"] {
			t.Errorf("two %v messages in a row", sent[i]["role"])
		}
	}

	for name, bad := range map[string]map[string]any{
		"no words":       {"content": " ", "images": []string{made}, "picture": map[string]any{}},
		"too many":       {"content": "x", "images": []string{made, made, made, made, made}, "picture": map[string]any{}},
		"unknown shape":  {"content": "x", "picture": map[string]any{"shape": "round"}},
		"not a picture":  {"content": "x", "images": []string{"https://example.com/a.png"}, "picture": map[string]any{}},
		"to be continue": {"continue": true, "picture": map[string]any{}},
	} {
		if code := c.do("POST", "/api/chats/"+id+"/messages", bad, nil); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
}

// The chat model and the picture model take turns on the graphics card.
func TestPicturesAndChatsTakeTurns(t *testing.T) {
	h, c, id := pictureChat(t)
	h.addModel(t)
	loaded := func() bool { l, _ := h.srv.Eng.Snapshot(); return l["tiny"] }
	if ofType(c.stream(id, map[string]any{"content": "hello", "model": "tiny"}, nil), "done") == nil || !loaded() {
		t.Fatal("the chat model didn't answer")
	}
	stopped := make(chan bool)
	drawing := make(chan bool, 1)
	go func() {
		evs := c.stream(id, map[string]any{"content": "a slow boat", "picture": map[string]any{}}, func(e event) {
			if strings.HasPrefix(e.Text, "Drawing") {
				select {
				case drawing <- true:
				default:
				}
			}
		})
		stopped <- ofType(evs, "done") == nil && ofType(evs, "error") != nil
	}()
	select {
	case <-drawing:
	case <-time.After(20 * time.Second):
		t.Fatal("it never started drawing")
	}
	if loaded() {
		t.Error("the chat model is still on the graphics card")
	}
	if !h.srv.Busy() || h.srv.movingBlocked() == "" {
		t.Error("CoffeeTalk could update or move in the middle of a picture")
	}

	// A question meanwhile waits for the picture, and says so.
	var chat store.Chat
	c.do("POST", "/api/chats", map[string]any{"model": "tiny"}, &chat)
	answered := make(chan bool)
	waiting := make(chan bool, 1)
	go func() {
		evs := c.stream(chat.ID, map[string]any{"content": "hi"}, func(e event) {
			if e.Text == LoadingText(engine.Loading{Picture: true}) {
				waiting <- true
			}
		})
		answered <- ofType(evs, "done") != nil
	}()
	select {
	case <-waiting:
	case <-time.After(20 * time.Second):
		t.Fatal("nothing said what it's waiting for")
	}
	if loaded() {
		t.Error("the chat model loaded while a picture was being made")
	}
	c.do("POST", "/api/chats/"+id+"/stop", nil, nil)
	if !<-stopped {
		t.Error("Stop didn't stop the picture")
	}
	if !<-answered || !loaded() || h.srv.Pics.Status().Running {
		t.Error("the chat didn't get the graphics card back")
	}
}
