// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/mcp"
	"github.com/Kabifff/CoffeeTalk/internal/mcp/mcptest"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/pictures/picturestest"
	"github.com/Kabifff/CoffeeTalk/internal/report"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
	"github.com/Kabifff/CoffeeTalk/web"
)

// When KP_FAKE_LLAMA is set, the test binary pretends to be llama-server, so the engine
// manager can start it like the real thing.
func TestMain(m *testing.M) {
	if os.Getenv("KP_FAKE_MCP") == "1" {
		mcptest.ServeStdio(os.Stdin, os.Stdout)
		return
	}
	if picturestest.IsEngine() {
		picturestest.Run()
		return
	}
	if os.Getenv("KP_FAKE_PIPER") == "1" {
		fakePiper()
		return
	}
	if os.Getenv("KP_FAKE_LLAMA") == "1" {
		if strings.Contains(strings.Join(os.Args, " "), "-nt") {
			fakeWhisper()
		} else {
			fakeLlama()
		}
		return
	}
	os.Exit(m.Run())
}

func fakeLlama() {
	fs := flag.NewFlagSet("llama", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.String("port", "0", "")
	modelFile := fs.String("m", "", "")
	fs.String("host", "", "")
	fs.String("alias", "", "")
	fs.Bool("no-webui", false, "")
	fs.Bool("jinja", false, "")
	_ = fs.Parse(os.Args[1:])
	started := time.Now()
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		// A model file named "slow…" takes a few seconds to load, like a big model.
		if strings.HasPrefix(filepath.Base(*modelFile), "slow") && time.Since(started) < 3*time.Second {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":{"message":"Loading model"}}`))
			return
		}
		w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/v1/embeddings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input any `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		n := 1
		if list, ok := req.Input.([]any); ok {
			n = len(list)
		}
		data := []any{}
		for i := 0; i < n; i++ {
			data = append(data, map[string]any{"index": i, "embedding": []float64{0.5, float64(i)}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	mux.HandleFunc("/props", func(w http.ResponseWriter, r *http.Request) {
		room := fakeContext
		if strings.HasPrefix(filepath.Base(*modelFile), "roomy") {
			room = 4096
		}
		w.Write([]byte(`{"default_generation_settings":{"n_ctx":` + strconv.Itoa(room) + `}}`))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []map[string]any `json:"messages"`
			Stream   bool             `json:"stream"`
			Max      int              `json:"max_tokens"`
			Tools    []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		lastMsg := req.Messages[len(req.Messages)-1]
		last := fmt.Sprint(lastMsg["content"])
		reply := "You said: " + last
		if strings.HasPrefix(last, "Here is ") { // notes on a recording; see TestRecording
			about, _, _ := strings.Cut(strings.TrimPrefix(last, "Here is "), ".")
			switch {
			case strings.Contains(last, "Make a to-do list"):
				reply = "## To-do\n- **Task** from " + about + "\n- Nothing to do came up"
			case strings.HasPrefix(about, "part "):
				reply = "- Read " + about
			case strings.Contains(last, "Make one to-do list"):
				reply = "- **All the tasks** " + strconv.Itoa(strings.Count(last, "**Task**"))
			}
		}
		// Exercise templates that return thinking or tool calls but no answer.
		var question string
		for _, msg := range req.Messages {
			if msg["role"] == "user" {
				question, _ = msg["content"].(string)
			}
		}
		// "show your instructions": answers with the system message, to check what a chat sends.
		if question == "show your instructions" && req.Messages[0]["role"] == "system" {
			reply = "INSTRUCTIONS: " + fmt.Sprint(req.Messages[0]["content"])
		}
		// Asked what to remember about someone (see memory_test.go).
		if p := req.Messages[0]["content"]; p == learnPrompt || p == comparePrompt {
			fakeLearn(w, r, question)
			return
		}
		if p, _ := req.Messages[0]["content"].(string); strings.HasPrefix(p, "You are a careful translator") {
			reply = fakeTranslate(p, last)
			if strings.Contains(last, "Take your time") {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(20 * time.Second):
				}
			}
			b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": reply}, "finish_reason": "stop"}}})
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
			return
		}
		if p := req.Messages[0]["content"]; p == cardsPrompt || p == checkPrompt {
			fakeStudy(w, r, question)
			return
		}
		if p, _ := req.Messages[0]["content"].(string); p == tidyPrompt || strings.HasPrefix(p, editRules) {
			fakeEdit(w, question)
			return
		}
		if strings.HasPrefix(question, "count") {
			fakeCount(w, r, req.Messages, req.Max)
			return
		}
		if fakeResearch(w, req.Messages, req.Max) {
			return
		}
		final := strings.Contains(fmt.Sprint(req.Messages[0]["content"]), "Write a final answer")
		if question == "always empty" || (question == "only thinking" && !final) ||
			(question == "empty after tool" && lastMsg["role"] == "tool" && !final) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"reasoning_content":"private thought"}}]}`+"\n\ndata: [DONE]\n\n")
			return
		}
		if len(req.Tools) > 0 && (question == "repeat tool" || question == "empty after tool") {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: "+`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call","function":{"name":"get_time","arguments":"{}"}}]}}]}`+"\n\ndata: [DONE]\n\n")
			return
		}
		if lastMsg["role"] == "tool" {
			reply = "The clock says: " + last
		} else if strings.Contains(last, "what time") {
			for _, t := range req.Tools {
				if t.Function.Name == "get_time" {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"content":"Let me check. "}}]}`)
					fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_time","arguments":""}}]}}]}`)
					fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
					fmt.Fprint(w, "data: [DONE]\n\n")
					return
				}
			}
		}
		if !req.Stream {
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": reply}}}})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"reasoning_content":"hmm"}}]}`)
		// "looping": a small model stuck saying the same paragraph until the context runs out.
		if strings.Contains(last, "looping") {
			send := func(s string) {
				for _, word := range strings.SplitAfter(s, " ") {
					b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": word}}}})
					fmt.Fprintf(w, "data: %s\n\n", b)
				}
				w.(http.Flusher).Flush()
			}
			send("Once upon a time on the east side of Saint Paul there was a radio that hummed all winter. ")
			for i := 0; i < 300; i++ {
				select {
				case <-r.Context().Done():
					return
				default:
				}
				send("The operator turned the dial again, listening for the voice that had called the night before. The static rose and fell like breathing. He waited by the window, but the voice never sent a single word. ")
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		// "slowly" in the question: a long answer, a word every 100 ms, like a real model.
		slow := strings.Contains(last, "slowly")
		if slow {
			reply += strings.Repeat(" and more", 20) + " THE END"
		}
		for _, word := range strings.SplitAfter(reply, " ") {
			b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": word}}}})
			fmt.Fprintf(w, "data: %s\n\n", b)
			if slow {
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(100 * time.Millisecond):
				}
			}
		}
		fmt.Fprintf(w, "data: %s\n\n", `{"choices":[],"timings":{"predicted_n":5,"predicted_per_second":42.5}}`)
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	_ = http.ListenAndServe("127.0.0.1:"+*port, mux)
}

// fakeWhisper pretends to be whisper-server.
func fakeWhisper() {
	port := "0"
	for i, a := range os.Args {
		if a == "--port" && i+1 < len(os.Args) {
			port = os.Args[i+1]
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"status":"ok"}`)) })
	mux.HandleFunc("/v1/embeddings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input any `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		n := 1
		if list, ok := req.Input.([]any); ok {
			n = len(list)
		}
		data := []any{}
		for i := 0; i < n; i++ {
			data = append(data, map[string]any{"index": i, "embedding": []float64{0.5, float64(i)}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	})
	mux.HandleFunc("/inference", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil || r.MultipartForm.File["file"] == nil {
			http.Error(w, "no file", 400)
			return
		}
		if r.FormValue("response_format") == "verbose_json" {
			f, _, _ := r.FormFile("file")
			b, _ := io.ReadAll(f)
			// What a recording's piece says is in its sound (see TestRecording).
			_, said, _ := strings.Cut(string(b), "said:")
			json.NewEncoder(w).Encode(map[string]any{"language": "english", "segments": []any{map[string]any{"start": 0.5, "end": 3.0, "text": " " + said}}})
			return
		}
		f, _, _ := r.FormFile("file")
		b, _ := io.ReadAll(f)
		if _, said, ok := strings.Cut(string(b), "said:"); ok {
			json.NewEncoder(w).Encode(map[string]string{"text": said})
			return
		}
		w.Write([]byte(`{"text":" [BLANK_AUDIO] what time is it in Saint Paul"}`))
	})
	_ = http.ListenAndServe("127.0.0.1:"+port, mux)
}

type harness struct {
	t   *testing.T
	ts  *httptest.Server
	st  *store.Store
	dir string
	srv *Server
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "kp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	self, _ := os.Executable()
	t.Setenv("KP_FAKE_LLAMA", "1")
	eng := engine.New(filepath.Join(dir, "engine"), self, st)
	t.Cleanup(eng.StopAll)
	mods := models.NewManager(filepath.Join(dir, "models"), st)
	opts := config.Options{DataDir: dir, TempDir: filepath.Join(dir, "temp"), Listen: "127.0.0.1:0"}
	srv := New(opts, st, eng, mods, web.Static())
	srv.Voice = voice.New(dir, self, false, st)
	t.Cleanup(srv.Voice.Stop)
	srv.MCP = mcp.New(dir, false, st)
	t.Cleanup(srv.MCP.StopAll)
	srv.Reports = report.New(dir, "test", st)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &harness{t: t, ts: ts, st: st, dir: dir, srv: srv}
}

// client is one signed-in person (cookies kept in a jar, like a browser).
type client struct {
	h   *harness
	c   *http.Client
	key string
}

func (h *harness) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{h: h, c: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

// Problems are reported with Error, not Fatal: some tests call this from other goroutines.
func (c *client) do(method, path string, body any, out any) int {
	c.h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.h.ts.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kaffeprat", "1")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Error(err)
		return 0
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			c.h.t.Errorf("%s %s: bad JSON %q", method, path, data)
		}
	}
	return resp.StatusCode
}

// Pressing Load on the phone and then switching to another app (or the connection dropping, or a
// proxy giving up on a long wait): the computer goes on loading the model, so it's ready when the
// phone is back instead of starting over.
func TestLoadCarriesOnWhenThePageGoesAway(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	p := filepath.Join(h.dir, "slow.gguf")
	os.WriteFile(p, []byte("GGUF fake model"), 0o644)
	if err := h.st.SaveModel(&store.Model{ID: "slow", Name: "Slow", Source: "file", Path: p}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", h.ts.URL+"/api/models/slow/load", nil)
	req.Header.Set("X-Kaffeprat", "1")
	gone := make(chan error, 1)
	go func() {
		resp, err := admin.c.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		gone <- err
	}()
	wait := func(d time.Duration, what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(d); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("waited %v for %s", d, what)
			}
		}
	}
	wait(5*time.Second, "the load to start", func() bool { _, loading := h.srv.Eng.Snapshot(); _, ok := loading["slow"]; return ok })
	cancel() // the page goes away while the model is still loading
	if err := <-gone; err == nil {
		t.Fatal("the load answered before the page went away; the fake model should take a few seconds")
	}
	wait(15*time.Second, "the model to finish loading", func() bool { loaded, _ := h.srv.Eng.Snapshot(); return loaded["slow"] })

	// Stop still ends a load nobody is waiting for any more.
	h.srv.Eng.Stop("slow")
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), "POST", h.ts.URL+"/api/models/slow/load", nil)
		req.Header.Set("X-Kaffeprat", "1")
		if resp, err := admin.c.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	wait(5*time.Second, "the second load to start", func() bool { _, loading := h.srv.Eng.Snapshot(); _, ok := loading["slow"]; return ok })
	if code := admin.do("POST", "/api/models/slow/unload", nil, nil); code != http.StatusOK {
		t.Fatalf("unload: %d", code)
	}
	time.Sleep(4 * time.Second) // longer than the fake model takes to load
	if loaded, loading := h.srv.Eng.Snapshot(); loaded["slow"] || loading["slow"] != (engine.Loading{}) {
		t.Fatalf("still loaded or loading after Stop: loaded=%v loading=%v", loaded["slow"], loading["slow"])
	}
}

func (h *harness) addModel(t *testing.T) string {
	p := filepath.Join(h.dir, "tiny.gguf")
	os.WriteFile(p, []byte("GGUF fake model"), 0o644)
	if err := h.st.SaveModel(&store.Model{ID: "tiny", Name: "Tiny", Source: "file", Path: p}); err != nil {
		t.Fatal(err)
	}
	return "tiny"
}

func TestAccountsPrivacyAndSharing(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	if code := admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio", "displayName": "Chris"}, nil); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	if code := admin.do("POST", "/api/setup", map[string]string{"username": "x", "password": "coffee-and-radio"}, nil); code != http.StatusConflict {
		t.Fatalf("second setup should be refused, got %d", code)
	}
	// Admin makes an account for someone else.
	if code := admin.do("POST", "/api/admin/users", map[string]any{"username": "courtney", "password": "pollinators-2026", "displayName": "Courtney"}, nil); code != 200 {
		t.Fatalf("create user: %d", code)
	}
	if code := admin.do("POST", "/api/admin/users", map[string]any{"username": "short", "password": "123"}, nil); code != 400 {
		t.Fatalf("short password should be refused, got %d", code)
	}
	other := h.client()
	if code := other.do("POST", "/api/login", map[string]string{"username": "courtney", "password": "wrong-password!"}, nil); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if code := other.do("POST", "/api/login", map[string]string{"username": "Courtney", "password": "pollinators-2026"}, nil); code != 200 {
		t.Fatalf("login: %d", code)
	}
	// Regular users can't use admin pages.
	if code := other.do("GET", "/api/admin/users", nil, nil); code != 403 {
		t.Fatalf("non-admin got admin page: %d", code)
	}
	// Each person's chats are private.
	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]string{"title": "Antenna plans"}, &chat)
	if code := other.do("GET", "/api/chats/"+chat.ID, nil, nil); code != 404 {
		t.Fatalf("other user could open a private chat: %d", code)
	}
	var list []store.Chat
	other.do("GET", "/api/chats", nil, &list)
	if len(list) != 0 {
		t.Fatalf("other user sees %d chats", len(list))
	}
	var hits []store.SearchHit
	other.do("GET", "/api/search?q=Antenna", nil, &hits)
	if len(hits) != 0 {
		t.Fatal("search leaked a private chat")
	}
	// Share read-only.
	var people []map[string]any
	admin.do("GET", "/api/people", nil, &people)
	if len(people) != 1 {
		t.Fatalf("people: %v", people)
	}
	oid := int64(people[0]["id"].(float64))
	admin.do("PUT", "/api/chats/"+chat.ID+"/shares", []store.Share{{UserID: oid, CanWrite: false}}, nil)
	var got map[string]json.RawMessage
	if code := other.do("GET", "/api/chats/"+chat.ID, nil, &got); code != 200 {
		t.Fatalf("shared chat not readable: %d", code)
	}
	if code := other.do("PATCH", "/api/chats/"+chat.ID, map[string]string{"title": "hacked"}, nil); code != 403 {
		t.Fatalf("read-only share allowed a change: %d", code)
	}
	if code := other.do("DELETE", "/api/chats/"+chat.ID, nil, nil); code != 403 {
		t.Fatalf("non-owner deleted a chat: %d", code)
	}
	// Unshare, then share whole history.
	admin.do("PUT", "/api/chats/"+chat.ID+"/shares", []store.Share{}, nil)
	if code := other.do("GET", "/api/chats/"+chat.ID, nil, nil); code != 404 {
		t.Fatal("unsharing didn't work")
	}
	admin.do("PUT", "/api/me/history-sharing", map[string]any{"viewers": []int64{oid}}, nil)
	if code := other.do("GET", "/api/chats/"+chat.ID, nil, nil); code != 200 {
		t.Fatal("history sharing didn't work")
	}
	// The admin still can't read Courtney's chats.
	var hers store.Chat
	other.do("POST", "/api/chats", map[string]string{"title": "Garden"}, &hers)
	if code := admin.do("GET", "/api/chats/"+hers.ID, nil, nil); code != 404 {
		t.Fatal("admin could read someone else's chat")
	}
	// CSRF guard: a cookie request without our header is refused.
	req, _ := http.NewRequest("POST", h.ts.URL+"/api/chats", strings.NewReader(`{}`))
	resp, _ := admin.c.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("missing header allowed: %d", resp.StatusCode)
	}
	resp.Body.Close()
	// Last admin can't be removed.
	var me store.User
	admin.do("GET", "/api/me", nil, &me)
	if code := admin.do("PATCH", fmt.Sprintf("/api/admin/users/%d", me.ID), map[string]any{"isAdmin": false}, nil); code != 400 {
		t.Fatalf("removed the only admin: %d", code)
	}
}

func TestChatStreamingAndCompatAPIs(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]string{"model": model}, &chat)

	b, _ := json.Marshal(map[string]string{"content": "hello mesh"})
	req, _ := http.NewRequest("POST", h.ts.URL+"/api/chats/"+chat.ID+"/messages", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := admin.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	var text, reasoning string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var ev event
		json.Unmarshal([]byte(line[6:]), &ev)
		types = append(types, ev.Type)
		switch ev.Type {
		case "delta":
			text += ev.Text
		case "reasoning":
			reasoning += ev.Text
		case "error":
			t.Fatalf("stream error: %s", ev.Text)
		}
	}
	resp.Body.Close()
	if text != "You said: hello mesh" || reasoning != "hmm" {
		t.Fatalf("got %q / %q (%v)", text, reasoning, types)
	}
	if types[len(types)-1] != "done" {
		t.Fatalf("no done event: %v", types)
	}
	var full struct {
		Chat     store.Chat      `json:"chat"`
		Messages []store.Message `json:"messages"`
	}
	admin.do("GET", "/api/chats/"+chat.ID, nil, &full)
	if len(full.Messages) != 2 || full.Messages[1].Content != "You said: hello mesh" || full.Messages[1].Tokens != 5 {
		t.Fatalf("saved messages wrong: %+v", full.Messages)
	}
	if full.Chat.Title != "hello mesh" {
		t.Fatalf("title not set from first message: %q", full.Chat.Title)
	}

	// OpenAI-compatible API needs a key.
	api := h.client()
	if code := api.do("GET", "/v1/models", nil, nil); code != 401 {
		t.Fatalf("no-key request allowed: %d", code)
	}
	var key struct {
		Secret string `json:"secret"`
	}
	admin.do("POST", "/api/me/keys", map[string]string{"name": "test"}, &key)
	api.key = key.Secret
	var oai struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if code := api.do("POST", "/v1/chat/completions", map[string]any{"model": "tiny", "messages": []map[string]string{{"role": "user", "content": "ping"}}}, &oai); code != 200 {
		t.Fatalf("openai proxy: %d", code)
	}
	if oai.Choices[0].Message.Content != "You said: ping" {
		t.Fatalf("openai reply: %+v", oai)
	}
	// Ollama-compatible API from this computer works without a key.
	ol := h.client()
	var tags struct {
		Models []map[string]any `json:"models"`
	}
	if code := ol.do("GET", "/api/tags", nil, &tags); code != 200 || len(tags.Models) != 1 {
		t.Fatalf("ollama tags: %d %v", code, tags)
	}
	var och map[string]any
	f := false
	if code := ol.do("POST", "/api/chat", map[string]any{"model": "tiny", "stream": &f, "messages": []map[string]string{{"role": "user", "content": "yo"}}}, &och); code != 200 {
		t.Fatalf("ollama chat: %d", code)
	}
	if och["message"].(map[string]any)["content"] != "You said: yo" {
		t.Fatalf("ollama reply: %v", och)
	}
}

func TestRemoteAddressesAreNotLocal(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	if !IsLocal(r) {
		t.Fatal("loopback should be local")
	}
	r.Header.Set("Cf-Connecting-Ip", "203.0.113.9")
	if IsLocal(r) {
		t.Fatal("tunnel traffic must not count as local")
	}
	r2 := httptest.NewRequest("GET", "/", nil)
	r2.RemoteAddr = "100.101.102.103:4444"
	if IsLocal(r2) {
		t.Fatal("tailscale traffic must not count as local")
	}
}

func TestVoiceAsk(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	h.addModel(t)
	var st voice.Status
	admin.do("GET", "/api/voice", nil, &st)
	if st.Ready {
		t.Fatal("voice shouldn't be ready before a model is downloaded")
	}
	// Pretend the small.en model has been downloaded.
	md, _ := voice.FindModel("small.en")
	os.MkdirAll(filepath.Join(h.dir, "voice-models"), 0o755)
	f, _ := os.Create(filepath.Join(h.dir, "voice-models", md.File))
	f.Truncate(2 << 20)
	f.Close()
	admin.do("GET", "/api/voice", nil, &st)
	if !st.Ready {
		t.Fatalf("voice should be ready: %+v", st)
	}
	var key struct {
		Secret string `json:"secret"`
	}
	admin.do("POST", "/api/me/keys", map[string]string{"name": "watch"}, &key)
	wav := make([]byte, 44+32000)
	copy(wav, "RIFF")
	req, _ := http.NewRequest("POST", h.ts.URL+"/api/voice/ask", bytes.NewReader(wav))
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != 200 || out["question"] != "what time is it in Saint Paul" || out["answer"] != "You said: what time is it in Saint Paul" {
		t.Fatalf("voice ask: %d %v", resp.StatusCode, out)
	}
	// Continue the same conversation with text.
	var out2 map[string]string
	c := h.client()
	c.key = key.Secret
	if code := c.do("POST", "/api/voice/ask", map[string]string{"text": "and tomorrow?", "chatId": out["chatId"]}, &out2); code != 200 || out2["chatId"] != out["chatId"] {
		t.Fatalf("follow-up: %d %v", code, out2)
	}
}

// stream sends a chat message and collects the events, calling onEvent for each.
func (c *client) stream(chatID string, body map[string]any, onEvent func(event)) []event {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", c.h.ts.URL+"/api/chats/"+chatID+"/messages", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kaffeprat", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		c.h.t.Error(err)
		return nil
	}
	defer resp.Body.Close()
	var out []event
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<16), 1<<22)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var ev event
		json.Unmarshal([]byte(line[6:]), &ev)
		out = append(out, ev)
		if onEvent != nil {
			onEvent(ev)
		}
	}
	return out
}

func TestToolsInChat(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	self, _ := os.Executable()

	// Admin adds a tool server (a program) that asks before each use.
	var state struct {
		Servers []mcp.Config `json:"servers"`
		Presets []mcp.Preset `json:"presets"`
	}
	cfg := mcp.Config{Name: "Clock", Transport: "stdio", Command: self, Env: map[string]string{"KP_FAKE_MCP": "1"}, Enabled: true}
	if code := admin.do("PUT", "/api/mcp", map[string]any{"servers": []mcp.Config{cfg}}, &state); code != 200 || len(state.Servers) != 1 || len(state.Presets) == 0 {
		t.Fatalf("save MCP: %d %+v", code, state)
	}
	var mine struct {
		Tools []map[string]any `json:"tools"`
	}
	for i := 0; i < 50 && len(mine.Tools) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
		admin.do("GET", "/api/tools", nil, &mine)
	}
	if len(mine.Tools) != 3 || mine.Tools[0]["asks"] != true {
		t.Fatalf("my tools: %+v", mine.Tools)
	}

	var chat store.Chat
	admin.do("POST", "/api/chats", map[string]string{"model": model}, &chat)
	asked := false
	evs := admin.stream(chat.ID, map[string]any{"content": "what time is it?"}, func(ev event) {
		if ev.Type == "tool" && ev.Tool.Status == "asking" {
			asked = true
			go admin.do("POST", "/api/chats/"+chat.ID+"/tools/"+ev.Tool.ID, map[string]string{"decision": "always"}, nil)
		}
	})
	if !asked {
		t.Fatalf("wasn't asked before the tool ran: %+v", evs)
	}
	last := evs[len(evs)-1]
	if last.Type != "done" {
		t.Fatalf("didn't finish: %+v", evs)
	}
	m := last.Message
	// "Let me check." came before the tool call: it's thinking out loud, not part of the answer.
	if m.Content != "The clock says: It is 9:41 AM in Saint Paul." || !strings.Contains(m.Reasoning, "Let me check.") {
		t.Fatalf("content: %q, thinking: %q", m.Content, m.Reasoning)
	}
	if len(m.Parts) != 2 || m.Parts[0].Tool == nil || m.Parts[0].Tool.Status != "done" || m.Parts[0].Tool.Server != "Clock" {
		t.Fatalf("parts: %+v", m.Parts)
	}
	// What a page shows as it streams (words, then the aside taking them back) is the saved answer.
	var shown string
	for _, e := range evs {
		switch e.Type {
		case "delta":
			shown += e.Text
		case "aside":
			if !strings.HasSuffix(shown, e.Text) {
				t.Fatalf("aside %q doesn't match the end of %q", e.Text, shown)
			}
			shown = strings.TrimSuffix(shown, e.Text)
		}
	}
	if shown != m.Content {
		t.Fatalf("streamed %q, saved %q", shown, m.Content)
	}

	// "Always allow" sticks: the next question runs the tool without asking, and the saved
	// written answer goes back to the model as history.
	evs = admin.stream(chat.ID, map[string]any{"content": "and what time is it now?"}, func(ev event) {
		if ev.Type == "tool" && ev.Tool.Status == "asking" {
			t.Error("asked again after always-allow")
		}
	})
	if last := evs[len(evs)-1]; last.Type != "done" || !strings.Contains(last.Message.Content, "9:41") {
		t.Fatalf("second answer: %+v", evs)
	}

	// With tools turned off for a message, the model gets none.
	evs = admin.stream(chat.ID, map[string]any{"content": "what time is it, no tools", "tools": false}, nil)
	if last := evs[len(evs)-1]; last.Type != "done" || len(last.Message.Parts) != 0 {
		t.Fatalf("tools off: %+v", evs)
	}

	// Saying no is passed on to the model.
	admin.do("DELETE", "/api/tools/approvals", nil, nil)
	evs = admin.stream(chat.ID, map[string]any{"content": "what time is it again?"}, func(ev event) {
		if ev.Type == "tool" && ev.Tool.Status == "asking" {
			go admin.do("POST", "/api/chats/"+chat.ID+"/tools/"+ev.Tool.ID, map[string]string{"decision": "deny"}, nil)
		}
	})
	last = evs[len(evs)-1]
	if last.Type != "done" || last.Message.Parts[0].Tool.Status != "denied" || !strings.Contains(last.Message.Content, "Not run") {
		t.Fatalf("denied: %+v", last.Message)
	}

	// Someone who isn't an admin can't use admin-only tool servers or change them.
	admin.do("POST", "/api/admin/users", map[string]any{"username": "courtney", "password": "pollinators-2026"}, nil)
	other := h.client()
	other.do("POST", "/api/login", map[string]string{"username": "courtney", "password": "pollinators-2026"}, nil)
	other.do("GET", "/api/tools", nil, &mine)
	if len(mine.Tools) != 0 {
		t.Fatalf("non-admin sees admin-only tools: %+v", mine.Tools)
	}
	if code := other.do("PUT", "/api/mcp", map[string]any{"servers": []mcp.Config{}}, nil); code != 403 {
		t.Fatalf("non-admin changed tool servers: %d", code)
	}
}

func TestReports(t *testing.T) {
	var got []report.Report
	var mu sync.Mutex
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rep report.Report
		json.NewDecoder(r.Body).Decode(&rep)
		mu.Lock()
		got = append(got, rep)
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer relay.Close()
	h := newHarness(t)
	h.st.SetSetting("reports.relay", relay.URL)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)

	// A broken request is caught and becomes a waiting crash report.
	boom := h.srv.recoverPanics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	boom.ServeHTTP(rec, httptest.NewRequest("GET", "/api/chats/0123456789abcdef", nil))
	if rec.Code != 500 {
		t.Fatalf("panic answered %d", rec.Code)
	}
	admin.do("POST", "/api/reports/page-error", map[string]string{"summary": "TypeError: x is undefined", "details": "at app.js:1"}, nil)
	var list struct {
		Mode    string `json:"mode"`
		Pending []struct {
			ID      string `json:"id"`
			Summary string `json:"summary"`
		} `json:"pending"`
	}
	admin.do("GET", "/api/reports", nil, &list)
	if list.Mode != "ask" || len(list.Pending) != 2 {
		t.Fatalf("pending: %+v", list)
	}
	for _, p := range list.Pending {
		if strings.Contains(p.Summary, "0123456789abcdef") {
			t.Fatalf("ID leaked into report: %s", p.Summary)
		}
	}
	// Nothing was sent without a yes.
	mu.Lock()
	if len(got) != 0 {
		t.Fatal("a report was sent without asking")
	}
	mu.Unlock()
	var sent struct {
		Sent bool `json:"sent"`
	}
	admin.do("POST", "/api/reports/"+list.Pending[0].ID+"/send", nil, &sent)
	admin.do("DELETE", "/api/reports/"+list.Pending[1].ID, nil, nil)
	admin.do("GET", "/api/reports", nil, &list)
	if !sent.Sent || len(list.Pending) != 0 || len(got) != 1 {
		t.Fatalf("after send/discard: %v %+v %d", sent.Sent, list, len(got))
	}

	// Bug reports: preview, then send.
	var pv struct {
		Text string `json:"text"`
	}
	admin.do("POST", "/api/reports/bug", map[string]any{"what": "Voice button does nothing", "contact": "me@example.com", "includeLog": true, "preview": true}, &pv)
	if !strings.Contains(pv.Text, "Voice button does nothing") || len(got) != 1 {
		t.Fatalf("preview: %q", pv.Text)
	}
	admin.do("POST", "/api/reports/bug", map[string]any{"what": "Voice button does nothing", "contact": "me@example.com"}, &sent)
	mu.Lock()
	if !sent.Sent || len(got) != 2 || got[1].Kind != "bug" || got[1].Contact != "me@example.com" {
		t.Fatalf("bug: %v %+v", sent.Sent, got)
	}
	mu.Unlock()

	// When the relay is down, the answer offers an email draft.
	relay.Close()
	var failed struct {
		Sent   bool   `json:"sent"`
		Mailto string `json:"mailto"`
	}
	admin.do("POST", "/api/reports/bug", map[string]any{"what": "Another thing"}, &failed)
	if failed.Sent || !strings.HasPrefix(failed.Mailto, "mailto:kabifff@gmail.com") {
		t.Fatalf("fallback: %+v", failed)
	}

	// Other accounts can report bugs but not see or change crash reports.
	admin.do("POST", "/api/admin/users", map[string]any{"username": "courtney", "password": "pollinators-2026"}, nil)
	other := h.client()
	other.do("POST", "/api/login", map[string]string{"username": "courtney", "password": "pollinators-2026"}, nil)
	if code := other.do("GET", "/api/reports", nil, nil); code != 403 {
		t.Fatalf("non-admin saw reports: %d", code)
	}
}

func TestMoveData(t *testing.T) {
	config.IsolateFoldersForTest(t)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t)
	restarted := make(chan struct{}, 1)
	h.srv.Restart = func() { restarted <- struct{}{} }
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	os.MkdirAll(filepath.Join(h.dir, "models", "some-repo"), 0o755)
	os.WriteFile(filepath.Join(h.dir, "models", "some-repo", "m.gguf"), []byte("weights"), 0o644)

	var info struct {
		Dir   string `json:"dir"`
		Fixed bool   `json:"fixed"`
		Size  int64  `json:"size"`
		Free  uint64 `json:"free"`
	}
	admin.do("GET", "/api/storage", nil, &info)
	if info.Dir != h.dir || info.Fixed || info.Size == 0 || info.Free == 0 {
		t.Fatalf("storage info: %+v", info)
	}
	// Inside the current folder isn't allowed.
	if code := admin.do("POST", "/api/storage/move", map[string]string{"path": filepath.Join(h.dir, "inner")}, nil); code != 400 {
		t.Fatalf("move inside answered %d", code)
	}
	dest := filepath.Join(t.TempDir(), "Big drive")
	if code := admin.do("POST", "/api/storage/move", map[string]string{"path": dest}, nil); code != 202 {
		t.Fatalf("move answered %d", code)
	}
	select {
	case <-restarted:
	case <-time.After(20 * time.Second):
		t.Fatalf("no restart; status %+v", h.srv.mover.Status())
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "models", "some-repo", "m.gguf")); string(b) != "weights" {
		t.Fatal("model file not copied")
	}
	moved, err := store.Open(filepath.Join(dest, "coffeetalk.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer moved.Close()
	if n := moved.CountUsers(); n != 1 {
		t.Fatalf("moved database has %d users", n)
	}
	if got := moved.GetSetting("storage.oldDir", ""); got != h.dir {
		t.Fatalf("old folder not remembered: %q", got)
	}
	if got := config.SavedDataDir(); got != dest {
		t.Fatalf("saved data folder %q", got)
	}

	// Deleting the old copy removes only CoffeeTalk's own files.
	old := t.TempDir()
	os.WriteFile(filepath.Join(old, "coffeetalk.db"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(old, "models"), 0o755)
	os.WriteFile(filepath.Join(old, "my notes.txt"), []byte("mine"), 0o644)
	h.st.SetSetting("storage.oldDir", old)
	if code := admin.do("DELETE", "/api/storage/old", nil, nil); code != 200 {
		t.Fatalf("delete old answered %d", code)
	}
	if _, err := os.Stat(filepath.Join(old, "coffeetalk.db")); err == nil {
		t.Fatal("old database still there")
	}
	if _, err := os.Stat(filepath.Join(old, "my notes.txt")); err != nil {
		t.Fatal("a file CoffeeTalk didn't make was deleted")
	}

	// A fixed data folder (portable, --data) can't be moved from here.
	h.srv.Opts.DataFixed = true
	if code := admin.do("POST", "/api/storage/move", map[string]string{"path": t.TempDir()}, nil); code != 400 {
		t.Fatalf("fixed move answered %d", code)
	}
}

func TestFolders(t *testing.T) {
	config.IsolateFoldersForTest(t)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	h := newHarness(t)
	restarted := make(chan struct{}, 1)
	h.srv.Restart = func() { restarted <- struct{}{} }
	waitRestart := func() {
		t.Helper()
		select {
		case <-restarted:
		case <-time.After(20 * time.Second):
			t.Fatalf("no restart; status %+v", h.srv.mover.Status())
		}
	}
	person := h.client()

	// Before the first account exists, the person at this computer can see and choose folders
	// (the portable version asks on its first run).
	h.srv.Opts.Portable = true
	var st struct {
		ChooseFolders bool  `json:"chooseFolders"`
		Boot          int64 `json:"boot"`
	}
	person.do("GET", "/api/status", nil, &st)
	if !st.ChooseFolders || st.Boot == 0 {
		t.Fatalf("status %+v", st)
	}
	var info struct {
		Dir  string `json:"dir"`
		Temp struct {
			Dir         string `json:"dir"`
			FollowsData bool   `json:"followsData"`
		} `json:"temp"`
		Program struct {
			Dir     string `json:"dir"`
			CanMove bool   `json:"canMove"`
		} `json:"program"`
	}
	if code := person.do("GET", "/api/storage", nil, &info); code != 200 || info.Dir != h.dir || !info.Temp.FollowsData || info.Program.Dir == "" {
		t.Fatalf("first-run storage %d %+v", code, info)
	}
	// A form on another website can't send these (browsers only add the custom header for
	// CoffeeTalk's own page).
	for _, path := range []string{"/api/storage/paths", "/api/setup"} {
		resp, err := http.Post(h.ts.URL+path, "text/plain", strings.NewReader(`{"data":"/tmp/x","username":"evil","password":"coffee-and-radio"}`))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("cross-site %s answered %d", path, resp.StatusCode)
		}
	}
	// Keeping the folders as they are answers the question without a restart.
	var res struct {
		Restart bool `json:"restart"`
	}
	if code := person.do("POST", "/api/storage/paths", map[string]any{}, &res); code != 200 || res.Restart {
		t.Fatalf("keep folders: %d %+v", code, res)
	}
	person.do("GET", "/api/status", nil, &st)
	if st.ChooseFolders {
		t.Fatal("asked again after answering")
	}
	h.srv.Opts.Portable = false

	// After setup it's admins only.
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	if code := h.client().do("GET", "/api/storage", nil, nil); code != 401 {
		t.Fatalf("signed-out storage answered %d", code)
	}

	// This copy wasn't installed with the installer or the portable zip, so the program can't move.
	if code := admin.do("POST", "/api/storage/paths", map[string]string{"program": t.TempDir()}, nil); code != 400 {
		t.Fatalf("program move answered %d", code)
	}
	// The temporary files folder can't be the data folder itself.
	if code := admin.do("POST", "/api/storage/paths", map[string]string{"temp": h.dir}, nil); code != 400 {
		t.Fatalf("temp = data answered %d", code)
	}

	// A new temporary files folder: remembered, downloads in progress go along, then a restart.
	partial := filepath.Join(h.dir, "temp", config.TempPartial, "x-m.gguf.part")
	os.MkdirAll(filepath.Dir(partial), 0o755)
	os.WriteFile(partial, []byte("half a model"), 0o644)
	os.Chtimes(partial, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)) // a paused download
	newTemp := filepath.Join(t.TempDir(), "CoffeeTalk temp")
	if code := admin.do("POST", "/api/storage/paths", map[string]string{"temp": newTemp}, nil); code != 202 {
		t.Fatalf("temp change answered %d", code)
	}
	waitRestart()
	if got := config.SavedTempDir(); got != newTemp {
		t.Fatalf("saved temp folder %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(newTemp, config.TempPartial, "x-m.gguf.part")); string(b) != "half a model" {
		t.Fatal("download in progress not moved")
	}

	// Next start: the new folder is in use. Clear it, then put it back inside the data folder.
	h2 := newHarness(t)
	h2.srv.Opts.TempDir = newTemp
	restarted2 := make(chan struct{}, 1)
	h2.srv.Restart = func() { restarted2 <- struct{}{} }
	admin2 := h2.client()
	admin2.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	var cleared struct {
		Freed int64 `json:"freed"`
	}
	if code := admin2.do("DELETE", "/api/storage/temp", nil, &cleared); code != 200 || cleared.Freed == 0 {
		t.Fatalf("clear temp: %d %+v", code, cleared)
	}
	if code := admin2.do("POST", "/api/storage/paths", map[string]bool{"tempDefault": true}, nil); code != 202 {
		t.Fatalf("temp reset answered %d", code)
	}
	select {
	case <-restarted2:
	case <-time.After(20 * time.Second):
		t.Fatal("no restart after reset")
	}
	if got := config.SavedTempDir(); got != "" {
		t.Fatalf("temp folder still saved: %q", got)
	}
	if _, err := os.Stat(newTemp); err == nil {
		t.Fatal("the emptied old temporary files folder was left behind")
	}
}

func TestWrittenAnswerRecovery(t *testing.T) {
	h := newHarness(t)
	admin := h.client()
	admin.do("POST", "/api/setup", map[string]string{"username": "chris", "password": "coffee-and-radio"}, nil)
	model := h.addModel(t)
	self, _ := os.Executable()
	cfg := mcp.Config{Name: "Clock", Transport: "stdio", Command: self, Env: map[string]string{"KP_FAKE_MCP": "1"}, Enabled: true, AutoApprove: true}
	if _, err := h.srv.MCP.SaveConfigs([]mcp.Config{cfg}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		question, want string
		uses           int
	}{
		{"repeat tool", "9:41 AM", 1},
		{"empty after tool", "9:41 AM", 1},
		{"only thinking", "You said: only thinking", 0},
		{"always empty", "no written answer", 0},
	} {
		t.Run(tc.question, func(t *testing.T) {
			var chat store.Chat
			admin.do("POST", "/api/chats", map[string]string{"model": model}, &chat)
			evs := admin.stream(chat.ID, map[string]any{"content": tc.question}, nil)
			var deltas strings.Builder
			var calls, retries int
			for _, e := range evs {
				switch {
				case e.Type == "delta":
					deltas.WriteString(e.Text)
				case e.Type == "tool" && e.Tool.Status == "done":
					calls++
				case e.Type == "status" && e.Text == "Writing the answer…":
					retries++
				}
			}
			last := evs[len(evs)-1]
			if last.Type != "done" || calls != tc.uses || retries != 1 || !strings.Contains(deltas.String(), tc.want) || strings.Contains(deltas.String(), "private thought") {
				t.Fatalf("events: %+v", evs)
			}
			msgs, err := h.st.Messages(chat.ID)
			if err != nil || len(msgs) != 2 || msgs[1].Content != deltas.String() || last.Message.Content != msgs[1].Content {
				t.Fatalf("saved answer differs from stream: %+v %v", msgs, err)
			}
			if calls > 0 && (len(msgs[1].Parts) != 2 || msgs[1].Parts[1].Text != msgs[1].Content) {
				t.Fatalf("missing answer after tools: %+v", msgs[1].Parts)
			}
		})
	}
}

func TestQuickRepliesAndHistory(t *testing.T) {
	s := &Server{}
	c := &store.Chat{SystemPrompt: "Be friendly.", Params: `{"max_tokens":123}`}
	history := []store.Message{
		{Role: "user", Content: "when?"},
		{Role: "assistant", Content: "Noon.", Parts: []store.Part{
			{Type: "tool", Tool: &store.ToolUse{Result: strings.Repeat("large search", 5000)}},
			{Type: "text", Text: "Noon."},
		}},
		{Role: "user", Content: "thanks"},
	}
	body := s.buildRequest(c, &store.Model{}, history, false, true)
	kwargs, ok := body["chat_template_kwargs"].(map[string]any)
	if !ok || kwargs["enable_thinking"] != false || kwargs["reasoning_effort"] != "low" || body["max_tokens"] != float64(123) {
		t.Fatalf("quick settings: %+v", body)
	}
	msgs := body["messages"].([]map[string]any)
	if len(msgs) != 4 || msgs[2]["content"] != "Noon." {
		t.Fatalf("expected concise history, got %d messages", len(msgs))
	}
	c.Params = `{"thinking":true}`
	if body := s.buildRequest(c, &store.Model{}, history, false, false); body["chat_template_kwargs"] != nil || body["thinking"] != nil {
		t.Fatalf("model default overridden: %+v", body)
	}
}

func TestDuplicateToolArguments(t *testing.T) {
	seen := make(map[string]bool)
	calls := []toolCall{
		{ID: "one", Name: "lookup", Args: `{"a":1,"b":2}`},
		{ID: "two", Name: "lookup", Args: `{ "b":2, "a":1 }`},
		{ID: "three", Name: "lookup", Args: `{"a":2,"b":2}`},
	}
	if got := newToolCalls(calls, seen); len(got) != 2 || got[1].ID != "three" {
		t.Fatalf("unique calls: %v", got)
	}
}
