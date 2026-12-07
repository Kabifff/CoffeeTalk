// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package mcp

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/mcp/mcptest"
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
	_, err := m.SaveConfigs([]Config{{Name: "Nope", Command: "kaffeprat-no-such-program", Enabled: true}})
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
