// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/mcp"
	"github.com/Kabifff/Kaffeprat/internal/store"
)

// --- MCP tool servers (admins set them up; people use them in chats) ---

func (s *Server) mcpOn(next func(http.ResponseWriter, *http.Request, *store.User)) func(http.ResponseWriter, *http.Request, *store.User) {
	return func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if s.MCP == nil {
			writeErr(w, http.StatusServiceUnavailable, "tools aren't available here")
			return
		}
		next(w, r, u)
	}
}

func (s *Server) mcpState() map[string]any {
	return map[string]any{
		"servers": s.MCP.Configs(),
		"status":  s.MCP.Statuses(),
		"presets": mcp.Presets,
		"mobile":  s.MCP.Mobile,
	}
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, s.mcpState())
}

func (s *Server) handleSaveMCP(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Servers []mcp.Config `json:"servers"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Servers == nil {
		in.Servers = []mcp.Config{}
	}
	if _, err := s.MCP.SaveConfigs(in.Servers); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.mcpState())
}

func (s *Server) handleRestartMCP(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.MCP.Restart(r.PathValue("id"))
	ok(w)
}

// handleMyTools lists the tools this person can use, for the chat box's tools button.
func (s *Server) handleMyTools(w http.ResponseWriter, r *http.Request, u *store.User) {
	type info struct {
		Name        string `json:"name"`
		Title       string `json:"title,omitempty"`
		Description string `json:"description"`
		Server      string `json:"server"`
		Asks        bool   `json:"asks"` // needs an OK before each use
	}
	out := []info{}
	starting := 0
	if s.MCP != nil {
		allow := s.allowedTools(u.ID)
		for _, t := range s.MCP.Tools(r.Context(), u.IsAdmin, 0) {
			out = append(out, info{Name: t.Name, Title: t.Title, Description: firstLineOf(t.Description), Server: t.ServerName,
				Asks: !t.AutoApprove && !allow[t.ServerID+"/"+t.Original]})
		}
		for _, st := range s.MCP.Statuses() {
			if st.State == "starting" {
				starting++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": out, "starting": starting})
}

func firstLineOf(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 140 {
		s = string(r[:140]) + "…"
	}
	return s
}

// allowedTools is the person's "always allow" list: "serverID/toolName" entries.
func (s *Server) allowedTools(uid int64) map[string]bool {
	var list []string
	_ = json.Unmarshal([]byte(s.St.GetSetting("mcp.allow."+strconv.FormatInt(uid, 10), "[]")), &list)
	out := map[string]bool{}
	for _, k := range list {
		out[k] = true
	}
	return out
}

func (s *Server) alwaysAllow(uid int64, key string) {
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	m := s.allowedTools(uid)
	if m[key] {
		return
	}
	list := []string{key}
	for k := range m {
		list = append(list, k)
	}
	b, _ := json.Marshal(list)
	_ = s.St.SetSetting("mcp.allow."+strconv.FormatInt(uid, 10), string(b))
}

func (s *Server) handleForgetToolApprovals(w http.ResponseWriter, r *http.Request, u *store.User) {
	_ = s.St.SetSetting("mcp.allow."+strconv.FormatInt(u.ID, 10), "[]")
	ok(w)
}

// toolsFor returns the tools a reply may use. Voice replies can't stop to ask, so they only get
// tools that don't need an OK.
func (s *Server) toolsFor(ctx context.Context, o replyOpts, emit func(event)) []mcp.Tool {
	if !o.Tools || o.User == nil || s.MCP == nil {
		return nil
	}
	if len(s.MCP.Configs()) == 0 {
		return nil
	}
	wait := 20 * time.Second
	for _, st := range s.MCP.Statuses() {
		if st.State == "starting" {
			emit(event{Type: "status", Text: "Getting tools ready…"})
			break
		}
	}
	tools := s.MCP.Tools(ctx, o.User.IsAdmin, wait)
	if !o.Voice {
		return tools
	}
	allow := s.allowedTools(o.User.ID)
	var out []mcp.Tool
	for _, t := range tools {
		if t.AutoApprove || allow[t.ServerID+"/"+t.Original] {
			out = append(out, t)
		}
	}
	return out
}

func toolDefs(tools []mcp.Tool) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		desc := t.Description
		if desc == "" {
			desc = t.Title
		}
		out = append(out, map[string]any{"type": "function", "function": map[string]any{
			"name": t.Name, "description": desc, "parameters": t.Schema}})
	}
	return out
}

// runTool asks for permission if needed, runs the tool, and reports each step.
func (s *Server) runTool(ctx context.Context, c *store.Chat, o replyOpts, tools []mcp.Tool, tu *store.ToolUse, emit func(event)) {
	var t *mcp.Tool
	for i := range tools {
		if tools[i].Name == tu.Name {
			t = &tools[i]
		}
	}
	if t == nil {
		tu.Status, tu.Result = "error", "There's no tool called "+tu.Name+"."
		emit(event{Type: "tool", Tool: tu})
		return
	}
	tu.Tool, tu.Server, tu.ServerID = t.Original, t.ServerName, t.ServerID
	var args json.RawMessage
	if json.Unmarshal([]byte(tu.Args), &args) != nil {
		tu.Status, tu.Result = "error", "The tool's settings weren't valid JSON, so it didn't run."
		emit(event{Type: "tool", Tool: tu})
		return
	}
	if !t.AutoApprove && !s.allowedTools(o.User.ID)[t.ServerID+"/"+t.Original] {
		if o.Voice {
			tu.Status, tu.Result = "denied", "This tool needs the person's OK, which can't be asked for in a voice chat."
			emit(event{Type: "tool", Tool: tu})
			return
		}
		tu.Status = "asking"
		emit(event{Type: "tool", Tool: tu})
		switch s.waitForApproval(ctx, c.ID, tu.ID) {
		case "always":
			s.alwaysAllow(o.User.ID, t.ServerID+"/"+t.Original)
		case "once":
		default:
			tu.Status, tu.Result = "denied", "The person didn't allow this."
			emit(event{Type: "tool", Tool: tu})
			return
		}
	}
	tu.Status = "running"
	emit(event{Type: "tool", Tool: tu})
	cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	text, isErr, err := s.MCP.Call(cctx, *t, args)
	switch {
	case err != nil:
		tu.Status, tu.Result = "error", err.Error()
	case isErr:
		tu.Status, tu.Result = "error", text
	default:
		tu.Status, tu.Result = "done", text
	}
	emit(event{Type: "tool", Tool: tu})
}

// toolResultForModel is what the model is told about a tool call.
func toolResultForModel(tu *store.ToolUse) string {
	switch tu.Status {
	case "done":
		if strings.TrimSpace(tu.Result) == "" {
			return "(the tool finished with no output)"
		}
		return tu.Result
	case "denied":
		return "Not run: " + tu.Result
	default:
		return "Error: " + tu.Result
	}
}

func hasToolParts(parts []store.Part) bool {
	for _, p := range parts {
		if p.Type == "tool" && p.Tool != nil {
			return true
		}
	}
	return false
}

// expandToolParts turns a saved reply that used tools back into the messages a model expects:
// its words, its tool calls, and what the tools said.
func expandToolParts(parts []store.Part) []map[string]any {
	var out []map[string]any
	var text strings.Builder
	var calls, results []map[string]any
	flush := func() {
		if len(calls) == 0 {
			return
		}
		out = append(out, map[string]any{"role": "assistant", "content": text.String(), "tool_calls": calls})
		out = append(out, results...)
		text.Reset()
		calls, results = nil, nil
	}
	for _, p := range parts {
		switch {
		case p.Type == "text":
			flush()
			text.WriteString(p.Text)
		case p.Tool != nil:
			args := p.Tool.Args
			if strings.TrimSpace(args) == "" {
				args = "{}"
			}
			calls = append(calls, map[string]any{"id": p.Tool.ID, "type": "function", "function": map[string]any{"name": p.Tool.Name, "arguments": args}})
			results = append(results, map[string]any{"role": "tool", "tool_call_id": p.Tool.ID, "content": toolResultForModel(p.Tool)})
		}
	}
	flush()
	if strings.TrimSpace(text.String()) != "" {
		out = append(out, map[string]any{"role": "assistant", "content": text.String()})
	}
	return out
}

// --- asking for permission while a reply waits ---

type approvals struct {
	mu      sync.Mutex
	waiting map[string]chan string
}

func (s *Server) waitForApproval(ctx context.Context, chatID, callID string) string {
	key := chatID + "/" + callID
	ch := make(chan string, 1)
	s.approve.mu.Lock()
	if s.approve.waiting == nil {
		s.approve.waiting = map[string]chan string{}
	}
	s.approve.waiting[key] = ch
	s.approve.mu.Unlock()
	defer func() {
		s.approve.mu.Lock()
		delete(s.approve.waiting, key)
		s.approve.mu.Unlock()
	}()
	select {
	case d := <-ch:
		return d
	case <-ctx.Done():
		return "deny"
	case <-time.After(10 * time.Minute):
		return "deny"
	}
}

func (s *Server) handleToolDecision(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	var in struct {
		Decision string `json:"decision"` // once, always, deny
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.approve.mu.Lock()
	ch := s.approve.waiting[c.ID+"/"+r.PathValue("call")]
	s.approve.mu.Unlock()
	if ch == nil {
		writeErr(w, http.StatusNotFound, "that tool isn't waiting anymore")
		return
	}
	select {
	case ch <- in.Decision:
	default:
	}
	ok(w)
}
