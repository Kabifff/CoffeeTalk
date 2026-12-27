// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/mcp"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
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
		"servers":    s.MCP.Configs(),
		"status":     s.MCP.Statuses(),
		"presets":    mcp.Presets,
		"categories": mcp.Categories,
		"mobile":     s.MCP.Mobile,
		"os":         runtime.GOOS,
	}
}

// handleMCPRegistry searches the official MCP Registry for tool servers to add.
func (s *Server) handleMCPRegistry(w http.ResponseWriter, r *http.Request, u *store.User) {
	page, err := mcp.SearchRegistry(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("cursor"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// handleDiagnoseMCP runs the tool troubleshooter on one server.
func (s *Server) handleDiagnoseMCP(w http.ResponseWriter, r *http.Request, u *store.User) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	writeJSON(w, http.StatusOK, s.MCP.Diagnose(ctx, r.PathValue("id")))
}

// handleDiagnoseAllMCP runs the troubleshooter on everything: the model, and every tool server.
func (s *Server) handleDiagnoseAllMCP(w http.ResponseWriter, r *http.Request, u *store.User) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	general := s.toolGeneralChecks(u)
	cfgs := s.MCP.Configs()
	out := make([]mcp.Diagnosis, len(cfgs))
	var wg sync.WaitGroup
	for i, c := range cfgs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = s.MCP.DiagnoseConfig(ctx, c)
		}()
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{"general": general, "servers": out})
}

// toolGeneralChecks looks at what tools need beyond their servers: some servers to use, and a
// model that knows how to call tools.
func (s *Server) toolGeneralChecks(u *store.User) []mcp.Check {
	var out []mcp.Check
	add := func(status, name, detail, fix string) {
		out = append(out, mcp.Check{Name: name, Status: status, Detail: detail, Fix: fix})
	}
	cfgs := s.MCP.Configs()
	on, shared := 0, 0
	for _, c := range cfgs {
		if c.Enabled {
			on++
			if c.Everyone {
				shared++
			}
		}
	}
	switch {
	case len(cfgs) == 0:
		add("fail", "Tool servers", "There are no tool servers yet.", "Press Add and pick some, like Web search or the Calculator.")
	case on == 0:
		add("fail", "Tool servers", "Every tool server is turned off.", "Turn on the ones you want with the switch on their cards.")
	default:
		add("ok", "Tool servers", fmt.Sprintf("%d of %d tool servers are turned on.", on, len(cfgs)), "")
		if shared == 0 {
			add("info", "Shared with everyone", "None of them are shared, so only admins have tools.", "To let others use one, press Edit on it and tick “Everyone with an account can use it”.")
		}
	}
	mod := s.resolveModel("", true)
	if mod == nil {
		add("warn", "Model", "There's no model to try tools with yet.", "Download one under Models → Free models. Qwen 3.5, gpt-oss, Mistral Small 3.2 and Gemma 4 use tools well.")
		return out
	}
	info, err := models.ReadGGUF(mod.Path)
	switch {
	case err != nil:
		add("info", "Model", "Couldn't read "+mod.Name+" to see whether it can use tools: "+err.Error()+".", "")
	case info.Tools:
		add("ok", "Model", mod.Name+" (the model for new chats) knows how to use tools.", "")
	default:
		var good []string
		if list, err := s.St.ListModels(); err == nil {
			for _, m := range list {
				if m.ID == mod.ID {
					continue
				}
				if i, err := models.ReadGGUF(m.Path); err == nil && i.Tools && !i.Pooling {
					good = append(good, m.Name)
				}
			}
		}
		fix := "Use a model trained for tools, like Qwen 3.5, gpt-oss, Mistral Small 3.2 or Gemma 4 (Models → Free models)."
		if len(good) > 0 {
			fix = "Pick one of your models that can, in the chat's model menu: " + strings.Join(good, ", ") + "."
		}
		add("fail", "Model", mod.Name+" (the model for new chats) wasn't made to use tools, so it answers without them.", fix)
	}
	add("info", "In each chat", "The wrench button next to the message box turns tools on or off for that chat.", "If a chat isn't using tools, check that the wrench is on.")
	return out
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
	s.approvalMu.Lock()
	defer s.approvalMu.Unlock()
	if err := s.St.SetSetting("mcp.allow."+strconv.FormatInt(u.ID, 10), "[]"); err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't forget your choices: "+err.Error())
		return
	}
	ok(w)
}

// toolsFor returns the tools a reply may use. Voice replies and scheduled tasks can't stop to ask, so
// they only get tools that don't need an OK.
func (s *Server) toolsFor(ctx context.Context, o replyOpts, emit func(event)) []mcp.Tool {
	if !o.Tools || o.User == nil || s.MCP == nil {
		return nil
	}
	if len(s.MCP.Configs()) == 0 {
		return nil
	}
	// Tool servers keep running between questions. Only right after CoffeeTalk opens does a
	// question wait (briefly) for them; a slow or broken one never holds a reply up.
	wait := 6 * time.Second
	if o.Unattended {
		wait = time.Minute // nobody is watching, and the computer may only just have started
	}
	if s.MCP.Warming(o.User.IsAdmin) {
		emit(event{Type: "status", Text: "Getting tools ready…"})
	}
	tools := s.MCP.Tools(ctx, o.User.IsAdmin, wait)
	if !o.Voice && !o.Unattended {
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
		if o.Voice || o.Unattended {
			tu.Status, tu.Result = "denied", "This tool needs the person's OK, which can't be asked for now."
			emit(event{Type: "tool", Tool: tu})
			return
		}
		answer := s.askApproval(ctx, c.ID+"/"+tu.ID, approval{userID: o.User.ID, tool: t.ServerID + "/" + t.Original}, func() {
			tu.Status = "asking"
			emit(event{Type: "tool", Tool: tu})
		})
		if answer != "once" && answer != "always" {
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

// --- asking for permission while a reply waits ---

type approvals struct {
	mu      sync.Mutex
	waiting map[string]*approval // by chat ID/call ID
}

// approval is a tool call waiting for an answer from userID, whose tools and "always allow" list
// it uses.
type approval struct {
	userID int64
	tool   string // "serverID/toolName", for the "always allow" list
	answer chan string
}

// askApproval shows the question with ask and waits for the answer. The call is listed as waiting
// before anyone sees the question, so even the quickest answer finds it.
func (s *Server) askApproval(ctx context.Context, key string, a approval, ask func()) string {
	a.answer = make(chan string, 1)
	s.approve.mu.Lock()
	if s.approve.waiting == nil {
		s.approve.waiting = map[string]*approval{}
	}
	s.approve.waiting[key] = &a
	s.approve.mu.Unlock()
	defer func() {
		s.approve.mu.Lock()
		if s.approve.waiting[key] == &a {
			delete(s.approve.waiting, key)
		}
		s.approve.mu.Unlock()
	}()
	ask()
	select {
	case d := <-a.answer:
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
	if in.Decision != "once" && in.Decision != "always" && in.Decision != "deny" {
		writeErr(w, http.StatusBadRequest, "the answer has to be once, always or deny")
		return
	}
	key := c.ID + "/" + r.PathValue("call")
	s.approve.mu.Lock()
	defer s.approve.mu.Unlock()
	call := s.approve.waiting[key]
	if call == nil {
		writeErr(w, http.StatusNotFound, "that tool isn't waiting anymore")
		return
	}
	// Others who can write in a shared chat may stop a tool, but not say yes for the person whose
	// question it is: it runs with that person's tools.
	if in.Decision != "deny" && u.ID != call.userID {
		writeErr(w, http.StatusForbidden, "only the person who asked can allow this tool")
		return
	}
	// The first answer counts. A later one is told so, rather than "OK" when it changes nothing.
	delete(s.approve.waiting, key)
	if in.Decision == "always" {
		s.alwaysAllow(call.userID, call.tool) // before answering: the page looks at the list next
	}
	call.answer <- in.Decision
	ok(w)
}
