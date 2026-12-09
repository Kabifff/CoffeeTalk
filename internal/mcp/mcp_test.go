// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/mcp/mcptest"
)

func TestMain(m *testing.M) {
	if os.Getenv("KP_FAKE_MCP") == "1" {
		mcptest.ServeStdio(os.Stdin, os.Stdout)
		return
	}
	os.Exit(m.Run())
}

type memSettings struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *memSettings) GetSetting(k, d string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.m[k]; ok {
		return v
	}
	return d
}
func (s *memSettings) SetSetting(k, v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = v
	return nil
}

func TestAllTransports(t *testing.T) {
	self, _ := os.Executable()
	jsonSrv := httptest.NewServer(mcptest.HTTPHandler(false))
	defer jsonSrv.Close()
	sseSrv := httptest.NewServer(mcptest.HTTPHandler(true))
	defer sseSrv.Close()
	oldSrv := httptest.NewServer(mcptest.LegacySSEHandler())
	defer oldSrv.Close()

	m := New(t.TempDir(), false, &memSettings{m: map[string]string{}})
	defer m.StopAll()
	cfgs := []Config{
		{Name: "Program", Transport: "stdio", Command: self, Env: map[string]string{"KP_FAKE_MCP": "1"}, Enabled: true},
		{Name: "Web JSON", Transport: "http", URL: jsonSrv.URL, Enabled: true},
		{Name: "Web stream", Transport: "http", URL: sseSrv.URL, Enabled: true, Everyone: true},
		{Name: "Old style", Transport: "http", URL: oldSrv.URL + "/sse", Enabled: true},
	}
	if _, err := m.SaveConfigs(cfgs); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tools := m.Tools(ctx, true, 15*time.Second)
	for _, st := range m.Statuses() {
		if st.State != "ready" {
			t.Fatalf("server %s: %s %s %s", st.ID, st.State, st.Error, st.Log)
		}
		if len(st.Tools) != 3 {
			t.Fatalf("want 3 tools (two pages), got %v", st.Tools)
		}
	}
	if len(tools) != 12 {
		t.Fatalf("want 12 tools from 4 servers, got %d", len(tools))
	}
	names := map[string]bool{}
	for _, tl := range tools {
		if names[tl.Name] {
			t.Fatalf("duplicate tool name %s", tl.Name)
		}
		names[tl.Name] = true
	}
	// Call each server's echo tool.
	for _, tl := range tools {
		if tl.Original != "echo" {
			continue
		}
		text, isErr, err := m.Call(ctx, tl, json.RawMessage(`{"text":"hei fra `+tl.ServerName+`"}`))
		if err != nil || isErr || text != "hei fra "+tl.ServerName {
			t.Fatalf("%s echo: %q %v %v", tl.ServerName, text, isErr, err)
		}
	}
	for _, tl := range tools {
		if tl.Original == "fail" {
			if _, isErr, err := m.Call(ctx, tl, nil); err != nil || !isErr {
				t.Fatalf("fail tool should report an error result: %v %v", isErr, err)
			}
			break
		}
	}
	// Non-admins only see servers marked for everyone.
	if got := m.Tools(ctx, false, 0); len(got) != 3 || got[0].ServerName != "Web stream" {
		t.Fatalf("non-admin tools: %+v", got)
	}
	// Turning a server off stops it.
	cfgs = m.Configs()
	cfgs[0].Enabled = false
	if _, err := m.SaveConfigs(cfgs); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	for _, st := range m.Statuses() {
		if st.ID == cfgs[0].ID && st.State != "off" {
			t.Fatalf("turned-off server is %s", st.State)
		}
	}
}

func TestMissingProgram(t *testing.T) {
	m := New(t.TempDir(), false, &memSettings{m: map[string]string{}})
	defer m.StopAll()
	_, err := m.SaveConfigs([]Config{{Name: "Nope", Command: "coffeetalk-no-such-program", Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if tools := m.Tools(ctx, true, 5*time.Second); len(tools) != 0 {
		t.Fatal("expected no tools")
	}
	st := m.Statuses()[0]
	if st.State != "error" || !strings.Contains(st.Error, "couldn't find") {
		t.Fatalf("want a clear error, got %+v", st)
	}
}

func TestToolsShareOneStartupDeadline(t *testing.T) {
	m := New(t.TempDir(), false, &memSettings{m: map[string]string{
		"mcp.servers": `[{"id":"a","enabled":true},{"id":"b","enabled":true}]`,
	}})
	for _, id := range []string{"a", "b"} {
		m.states[id] = &state{starting: make(chan struct{})}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if tools := m.Tools(ctx, true, 20*time.Millisecond); len(tools) != 0 || ctx.Err() != nil {
		t.Fatalf("chat waited for the outer context instead of the shared startup deadline: %v", ctx.Err())
	}
}

// A tool server that stops by itself is started again in the background, so it's ready for the
// next question without anyone waiting.
func TestStoppedServerComesBack(t *testing.T) {
	self, _ := os.Executable()
	m := New(t.TempDir(), false, &memSettings{m: map[string]string{}})
	defer m.StopAll()
	if _, err := m.SaveConfigs([]Config{{Name: "Program", Transport: "stdio", Command: self, Env: map[string]string{"KP_FAKE_MCP": "1"}, Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if tools := m.Tools(ctx, true, 20*time.Second); len(tools) == 0 {
		t.Fatalf("not ready: %+v", m.Statuses())
	}
	id := m.Configs()[0].ID
	m.mu.Lock()
	cl := m.clients[id]
	m.mu.Unlock()
	cl.close() // as if it crashed

	// Wait for a new connection: right after the crash the old one can still be listed (and show
	// as ready) for a moment, until CoffeeTalk notices it's gone.
	replaced := func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		cur := m.clients[id]
		return cur != nil && cur != cl
	}
	deadline := time.Now().Add(15 * time.Second)
	for !replaced() || m.Statuses()[0].State != "ready" {
		if time.Now().After(deadline) {
			t.Fatalf("didn't come back: %+v", m.Statuses())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if m.Warming(true) {
		t.Fatal("a server that started before isn't warming up")
	}
	start := time.Now()
	if tools := m.Tools(ctx, true, 20*time.Second); len(tools) == 0 || time.Since(start) > time.Second {
		t.Fatalf("tools after the restart: %d in %s", len(tools), time.Since(start))
	}
}

// A server that fails to start doesn't hold up replies; it's tried again later, waiting longer
// each time, until its settings are saved again.
func TestFailingServerDoesNotHoldUpReplies(t *testing.T) {
	m := New(t.TempDir(), false, &memSettings{m: map[string]string{}})
	defer m.StopAll()
	if _, err := m.SaveConfigs([]Config{{Name: "Nope", Command: "coffeetalk-no-such-program", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for m.Statuses()[0].State != "error" {
		if time.Now().After(deadline) {
			t.Fatalf("never failed: %+v", m.Statuses())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st := m.Statuses()[0]; st.RetryIn < 1 || st.RetryIn > 6 {
		t.Fatalf("first retry should be in about 5 seconds: %+v", st)
	}
	start := time.Now()
	if m.Warming(true) || len(m.Tools(context.Background(), true, 20*time.Second)) != 0 || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("a reply waited %s for a broken server", time.Since(start))
	}
	for i, want := range []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second} {
		if got := backoff(i + 1); got != want {
			t.Fatalf("failure %d: wait %s, want %s", i+1, got, want)
		}
	}
	if backoff(50) != 10*time.Minute {
		t.Fatalf("longest wait %s", backoff(50))
	}
}

func TestFriendlyExplainsWindowsError448(t *testing.T) {
	err := errors.New(`couldn't start: error: Failed to inspect Python interpreter from managed installations at C:\CoffeeTalk\data\mcp\runtimes\cache\python\cpython-3.12-windows-x86_64-none\python.exe: The path cannot be traversed because it contains an untrusted mount point. (os error 448)`)
	if got := friendly(err).Error(); got != blockedLink {
		t.Errorf("friendly(448) = %q", got)
	}
	other := errors.New("exit status 1: something else")
	if friendly(other) != other {
		t.Error("other errors should pass through unchanged")
	}
}
