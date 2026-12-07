// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

// Package mcp connects Kaffeprat to Model Context Protocol (MCP) tool servers, so models can
// search the web, read files, check the time and more. It speaks the protocol over a program's
// input and output (stdio) and over the network (Streamable HTTP, and the older HTTP+SSE).
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/config"
)

// ProtocolVersion is the newest MCP version Kaffeprat speaks.
const ProtocolVersion = "2025-06-18"

// Config describes one tool server. Admins set these up; Everyone decides whether other
// accounts may use it, and AutoApprove whether its tools run without asking first.
type Config struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Transport   string            `json:"transport"` // "stdio" (a program) or "http" (an address)
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Enabled     bool              `json:"enabled"`
	Everyone    bool              `json:"everyone"`
	AutoApprove bool              `json:"autoApprove"`
	Preset      string            `json:"preset,omitempty"`
}

// Tool is one tool a model may call.
type Tool struct {
	Name        string          `json:"name"`     // the name the model sees (unique)
	Original    string          `json:"original"` // the name on its server
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"inputSchema"`
	ServerID    string          `json:"serverId"`
	ServerName  string          `json:"serverName"`
	AutoApprove bool            `json:"autoApprove"`
	ReadOnly    bool            `json:"readOnly"`
}

// Status is how a server is doing, for the settings page.
type Status struct {
	ID     string     `json:"id"`
	State  string     `json:"state"` // off, starting, ready, error
	Error  string     `json:"error,omitempty"`
	Server string     `json:"server,omitempty"` // the server's own name and version
	Tools  []ToolInfo `json:"tools"`
	Log    string     `json:"log,omitempty"`
}

// ToolInfo is a short description of a tool.
type ToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Settings is where the server list is saved.
type Settings interface {
	GetSetting(key, def string) string
	SetSetting(key, value string) error
}

// Manager keeps the enabled tool servers running.
type Manager struct {
	Dir string // data folder (runtimes and tool data live under it)
	// ArchiveDir is where runtime downloads wait to be unpacked (in the temporary files folder).
	ArchiveDir string
	Mobile     bool // on a phone only network servers work
	st         Settings

	mu      sync.Mutex
	clients map[string]*client
	states  map[string]*state

	rtMu   sync.Mutex
	rtNote atomic.Value // string: what's downloading, if anything
}

type state struct {
	state    string
	err      string
	log      string
	starting chan struct{}
	lastTry  time.Time
}

// New makes a Manager. Call Start to bring up enabled servers.
func New(dataDir string, mobile bool, st Settings) *Manager {
	return &Manager{Dir: dataDir, Mobile: mobile, st: st, clients: map[string]*client{}, states: map[string]*state{}}
}

// NewID makes an ID for a new server.
func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Configs returns the saved servers.
func (m *Manager) Configs() []Config {
	var list []Config
	_ = json.Unmarshal([]byte(m.st.GetSetting("mcp.servers", "[]")), &list)
	return list
}

// SaveConfigs stores the server list and starts or stops servers to match.
func (m *Manager) SaveConfigs(list []Config) ([]Config, error) {
	seen := map[string]bool{}
	for i := range list {
		c := &list[i]
		c.Name = strings.TrimSpace(c.Name)
		c.Command = strings.TrimSpace(c.Command)
		c.URL = strings.TrimSpace(c.URL)
		if c.ID == "" || seen[c.ID] {
			c.ID = NewID()
		}
		seen[c.ID] = true
		switch c.Transport {
		case "http":
			if !strings.HasPrefix(c.URL, "http://") && !strings.HasPrefix(c.URL, "https://") {
				return nil, fmt.Errorf("%q needs an address starting with http:// or https://", c.Name)
			}
		case "stdio", "":
			c.Transport = "stdio"
			if c.Command == "" {
				return nil, fmt.Errorf("%q needs a command to run", c.Name)
			}
		default:
			return nil, fmt.Errorf("%q has an unknown connection type", c.Name)
		}
		if c.Name == "" {
			c.Name = "Tools " + c.ID[:4]
		}
	}
	b, _ := json.Marshal(list)
	if err := m.st.SetSetting("mcp.servers", string(b)); err != nil {
		return nil, err
	}
	go m.Reconcile()
	return list, nil
}

// Start brings up every enabled server in the background.
func (m *Manager) Start() { go m.Reconcile() }

// Reconcile stops servers that were removed, turned off or changed, and starts enabled ones.
func (m *Manager) Reconcile() {
	want := map[string]Config{}
	for _, c := range m.Configs() {
		if c.Enabled {
			want[c.ID] = c
		}
	}
	m.mu.Lock()
	var stop []*client
	for id, cl := range m.clients {
		c, ok := want[id]
		if !ok || !sameConfig(c, cl.cfg) {
			stop = append(stop, cl)
			delete(m.clients, id)
			if !ok {
				delete(m.states, id)
			}
		}
	}
	m.mu.Unlock()
	for _, cl := range stop {
		cl.close()
	}
	for _, c := range want {
		m.startAsync(c, false)
	}
}

func sameConfig(a, b Config) bool {
	a.Everyone, b.Everyone, a.AutoApprove, b.AutoApprove, a.Name, b.Name = false, false, false, false, "", ""
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// startAsync connects to a server unless it's running or already starting. With retry false,
// a server that failed less than 30 seconds ago is left alone.
func (m *Manager) startAsync(c Config, retry bool) chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.clients[c.ID]; ok {
		return nil
	}
	st := m.states[c.ID]
	if st == nil {
		st = &state{}
		m.states[c.ID] = st
	}
	if st.starting != nil {
		return st.starting
	}
	if !retry && st.state == "error" && time.Since(st.lastTry) < 30*time.Second {
		return nil
	}
	ch := make(chan struct{})
	st.starting, st.state, st.err, st.lastTry = ch, "starting", "", time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		cl, err := m.connect(ctx, c)
		m.mu.Lock()
		cur := m.states[c.ID]
		if cur == nil { // removed while starting
			m.mu.Unlock()
			if cl != nil {
				cl.close()
			}
			close(ch)
			return
		}
		cur.starting = nil
		if err != nil {
			cur.state, cur.err = "error", err.Error()
			if cl != nil {
				cur.log = cl.logText()
			}
			log.Printf("mcp: %s: %v", c.Name, err)
		} else {
			cur.state, cur.err, cur.log = "ready", "", ""
			m.clients[c.ID] = cl
			cl.onExit = func(err error) { m.lost(c.ID, cl, err) }
		}
		m.mu.Unlock()
		close(ch)
	}()
	return ch
}

// lost is called when a running server stops by itself.
func (m *Manager) lost(id string, cl *client, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.clients[id] != cl {
		return
	}
	delete(m.clients, id)
	if st := m.states[id]; st != nil {
		st.state, st.lastTry = "error", time.Now()
		if err != nil {
			st.err = err.Error()
		}
		st.log = cl.logText()
	}
}

// Restart reconnects one server.
func (m *Manager) Restart(id string) {
	m.mu.Lock()
	cl := m.clients[id]
	delete(m.clients, id)
	m.mu.Unlock()
	if cl != nil {
		cl.close()
	}
	for _, c := range m.Configs() {
		if c.ID == id && c.Enabled {
			m.startAsync(c, true)
		}
	}
}

// StopAll closes every server (when Kaffeprat quits).
func (m *Manager) StopAll() {
	m.mu.Lock()
	list := make([]*client, 0, len(m.clients))
	for id, cl := range m.clients {
		list = append(list, cl)
		delete(m.clients, id)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, cl := range list {
		wg.Add(1)
		go func(cl *client) { defer wg.Done(); cl.close() }(cl)
	}
	wg.Wait()
}

// Statuses reports every saved server.
func (m *Manager) Statuses() []Status {
	cfgs := m.Configs()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(cfgs))
	for _, c := range cfgs {
		s := Status{ID: c.ID, State: "off", Tools: []ToolInfo{}}
		if st := m.states[c.ID]; st != nil && c.Enabled {
			s.State, s.Error, s.Log = st.state, st.err, st.log
		}
		if cl := m.clients[c.ID]; cl != nil {
			s.State, s.Server = "ready", cl.info
			for _, t := range cl.toolList() {
				s.Tools = append(s.Tools, ToolInfo{Name: t.Name, Description: firstLine(t.Description)})
			}
		}
		if note, _ := m.rtNote.Load().(string); s.State == "starting" && note != "" {
			s.Error = note
		}
		out = append(out, s)
	}
	return out
}

// Tools lists the tools a person may use. Servers that are still starting get up to wait to finish.
func (m *Manager) Tools(ctx context.Context, admin bool, wait time.Duration) []Tool {
	var cfgs []Config
	for _, c := range m.Configs() {
		if c.Enabled && (admin || c.Everyone) && !(m.Mobile && c.Transport == "stdio") {
			cfgs = append(cfgs, c)
		}
	}
	if len(cfgs) == 0 {
		return nil
	}
	// Start all eligible servers together. A single time.After value can only
	// be received once, so previously a second slow server could block forever.
	var starting []chan struct{}
	for _, c := range cfgs {
		if ch := m.startAsync(c, false); ch != nil && wait > 0 {
			starting = append(starting, ch)
		}
	}
	if len(starting) > 0 {
		waitCtx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
	waitForTools:
		for _, ch := range starting {
			select {
			case <-ch:
			case <-waitCtx.Done():
				break waitForTools
			}
		}
	}
	sort.Slice(cfgs, func(i, j int) bool { return cfgs[i].Name < cfgs[j].Name })
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Tool
	used := map[string]bool{}
	for _, c := range cfgs {
		cl := m.clients[c.ID]
		if cl == nil {
			continue
		}
		for _, t := range cl.toolList() {
			name := toolName(t.Name)
			if used[name] {
				name = toolName(slug(c.Name) + "_" + t.Name)
			}
			for i := 2; used[name]; i++ {
				name = toolName(fmt.Sprintf("%s_%d", t.Name, i))
			}
			used[name] = true
			out = append(out, Tool{Name: name, Original: t.Name, Title: t.Title, Description: t.Description,
				Schema: t.InputSchema, ServerID: c.ID, ServerName: c.Name, AutoApprove: c.AutoApprove,
				ReadOnly: t.Annotations.ReadOnlyHint})
		}
	}
	return out
}

// ErrTool marks a problem the model should be told about (rather than the person).
var ErrTool = errors.New("tool error")

// Call runs a tool and returns its result as text. isError is true when the tool itself
// reported a problem, which the model gets to see and react to.
func (m *Manager) Call(ctx context.Context, t Tool, args json.RawMessage) (text string, isError bool, err error) {
	m.mu.Lock()
	cl := m.clients[t.ServerID]
	m.mu.Unlock()
	if cl == nil {
		for _, c := range m.Configs() {
			if c.ID == t.ServerID && c.Enabled {
				if ch := m.startAsync(c, true); ch != nil {
					select {
					case <-ch:
					case <-ctx.Done():
						return "", false, ctx.Err()
					}
				}
			}
		}
		m.mu.Lock()
		cl = m.clients[t.ServerID]
		m.mu.Unlock()
		if cl == nil {
			return "", false, fmt.Errorf("%s isn't running", t.ServerName)
		}
	}
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	res, err := cl.r.call(ctx, "tools/call", map[string]any{"name": t.Original, "arguments": args})
	if err != nil {
		return "", false, err
	}
	return resultText(res)
}

var badName = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// toolName makes a name every model API accepts.
func toolName(s string) string {
	s = badName.ReplaceAllString(s, "_")
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" {
		s = "tool"
	}
	return s
}

func slug(s string) string {
	s = strings.ToLower(badName.ReplaceAllString(s, "_"))
	s = strings.Trim(s, "_")
	if len(s) > 20 {
		s = s[:20]
	}
	return s
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\n"); i >= 0 {
		s = s[:i]
	}
	if len([]rune(s)) > 160 {
		s = string([]rune(s)[:160]) + "…"
	}
	return s
}

// MaxResult is the most text from one tool call that's passed to the model.
const MaxResult = 12000

func resultText(raw json.RawMessage) (string, bool, error) {
	var res struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			MimeType string `json:"mimeType"`
			URI      string `json:"uri"`
			Name     string `json:"name"`
			Resource *struct {
				URI      string `json:"uri"`
				Text     string `json:"text"`
				MimeType string `json:"mimeType"`
			} `json:"resource"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", false, fmt.Errorf("the tool answered in a way Kaffeprat doesn't understand: %w", err)
	}
	var parts []string
	for _, c := range res.Content {
		switch c.Type {
		case "text":
			parts = append(parts, c.Text)
		case "image":
			parts = append(parts, "[a picture ("+c.MimeType+") that can't be shown to the model]")
		case "audio":
			parts = append(parts, "[a sound clip that can't be played to the model]")
		case "resource":
			if c.Resource != nil && c.Resource.Text != "" {
				parts = append(parts, c.Resource.Text)
			} else if c.Resource != nil {
				parts = append(parts, "[file: "+c.Resource.URI+"]")
			}
		case "resource_link":
			parts = append(parts, "[link: "+c.URI+"]")
		}
	}
	text := strings.Join(parts, "\n")
	if strings.TrimSpace(text) == "" && len(res.Structured) > 0 {
		text = string(res.Structured)
	}
	if r := []rune(text); len(r) > MaxResult {
		text = string(r[:MaxResult]) + "\n\n[… the rest was cut off because it was very long]"
	}
	return text, res.IsError, nil
}

// clientInfo is how Kaffeprat introduces itself to tool servers.
func clientInfo() map[string]any {
	return map[string]any{"name": "Kaffeprat", "version": config.Version}
}
