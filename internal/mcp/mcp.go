// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package mcp connects CoffeeTalk to Model Context Protocol (MCP) tool servers, so models can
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

	"github.com/Kabifff/CoffeeTalk/internal/config"
)

// ProtocolVersion is the newest MCP version CoffeeTalk speaks.
const ProtocolVersion = "2025-06-18"

// Config describes one tool server. Admins set these up; Everyone decides whether other
// accounts may use it, and AutoApprove whether its tools run without asking first.
type Config struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Transport   string            `json:"transport"` // "stdio" (a program), "http" (an address) or "builtin" (part of CoffeeTalk)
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
	// RetryIn is how many seconds until a failed server is started again by itself.
	RetryIn int `json:"retryIn,omitempty"`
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
	closed  bool // CoffeeTalk is quitting: nothing starts again

	rtMu   sync.Mutex
	rtNote atomic.Value // string: what's downloading, if anything
}

type state struct {
	state    string
	err      string
	log      string
	starting chan struct{}
	lastTry  time.Time
	ready    time.Time   // when it last started fine
	fails    int         // failed starts or crashes in a row
	nextTry  time.Time   // a failed server waits until then before starting again
	retry    *time.Timer // starts it again in the background
}

// Tool servers start once and keep running until CoffeeTalk closes. One that stops by itself, or
// fails to start, is started again in the background, waiting longer after each failure in a row
// (5 seconds, 10, 20… up to 10 minutes), so a broken server never holds up a reply.
func backoff(fails int) time.Duration {
	d := 5 * time.Second
	for i := 1; i < fails && d < 10*time.Minute; i++ {
		d *= 2
	}
	return min(d, 10*time.Minute)
}

// tryAgainLater starts a server again after d, unless it's been removed, turned off or changed.
// Call with m.mu held.
func (m *Manager) tryAgainLater(st *state, c Config, d time.Duration) {
	if st.retry != nil {
		st.retry.Stop()
	}
	st.nextTry = time.Now().Add(d)
	st.retry = time.AfterFunc(d, func() {
		for _, now := range m.Configs() {
			if now.ID == c.ID && now.Enabled && sameConfig(now, c) {
				m.startAsync(now, true)
			}
		}
	})
}

// runnable says whether a server can run here (a phone can't run programs).
func (m *Manager) runnable(c Config) bool { return c.Enabled && !(m.Mobile && c.Transport == "stdio") }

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
		case "builtin":
			if !IsBuiltin(c.Command) {
				return nil, fmt.Errorf("%q isn't one of CoffeeTalk's built-in tools", c.Name)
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
		if m.runnable(c) {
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
		}
	}
	for id, st := range m.states {
		if _, ok := want[id]; ok && st.state == "error" && st.starting == nil {
			// Saved settings (or CoffeeTalk starting): a failed server gets a fresh try now.
			if st.retry != nil {
				st.retry.Stop()
			}
			st.fails, st.nextTry = 0, time.Time{}
		}
		if _, ok := want[id]; !ok && st.starting == nil {
			// Removed or turned off: forget it, and don't start it again later.
			if st.retry != nil {
				st.retry.Stop()
			}
			delete(m.states, id)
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
	if _, ok := m.clients[c.ID]; ok || m.closed {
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
	if !retry && st.state == "error" && time.Now().Before(st.nextTry) {
		return nil
	}
	if st.retry != nil {
		st.retry.Stop()
		st.retry = nil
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
		// It may have been turned off or changed while it was starting.
		now, wanted := Config{}, false
		for _, x := range m.Configs() {
			if x.ID == c.ID && m.runnable(x) {
				now, wanted = x, true
			}
		}
		if !m.closed && (!wanted || !sameConfig(now, c)) {
			delete(m.states, c.ID)
			m.mu.Unlock()
			if cl != nil {
				cl.close()
			}
			if wanted {
				m.startAsync(now, true)
			}
			close(ch)
			return
		}
		switch {
		case err == nil && m.closed:
			m.mu.Unlock()
			cl.close()
			close(ch)
			return
		case err != nil:
			cur.state, cur.err = "error", err.Error()
			if cl != nil {
				cur.log = cl.logText()
			}
			cur.fails++
			d := backoff(cur.fails)
			log.Printf("mcp: %s: %v (trying again in %s)", c.Name, err, d)
			if !m.closed {
				m.tryAgainLater(cur, c, d)
			}
		default:
			cur.state, cur.err, cur.log, cur.ready, cur.nextTry = "ready", "", "", time.Now(), time.Time{}
			m.clients[c.ID] = cl
			cl.watch(func(err error) { m.lost(c, cl, err) })
		}
		m.mu.Unlock()
		close(ch)
	}()
	return ch
}

// lost is called when a running server stops by itself: it's started again in the background,
// right away the first time, so it's ready for the next question.
func (m *Manager) lost(c Config, cl *client, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.clients[c.ID] != cl {
		return
	}
	delete(m.clients, c.ID)
	st := m.states[c.ID]
	if st == nil || m.closed {
		return
	}
	st.state, st.lastTry = "error", time.Now()
	if err != nil {
		st.err = err.Error()
	}
	st.log = cl.logText()
	if time.Since(st.ready) > time.Minute {
		st.fails = 0 // it had been running fine
	}
	st.fails++
	d := backoff(st.fails)
	if st.fails == 1 {
		d = time.Second
	}
	log.Printf("mcp: %s stopped (%s); starting it again in %s", c.Name, st.err, d)
	m.tryAgainLater(st, c, d)
}

// Restart reconnects one server, straight away.
func (m *Manager) Restart(id string) {
	m.mu.Lock()
	cl := m.clients[id]
	delete(m.clients, id)
	if st := m.states[id]; st != nil {
		st.fails, st.nextTry = 0, time.Time{}
	}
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

// StopAll closes every server (when CoffeeTalk quits).
func (m *Manager) StopAll() {
	m.mu.Lock()
	m.closed = true
	for _, st := range m.states {
		if st.retry != nil {
			st.retry.Stop()
		}
	}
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
			if st.state == "error" && time.Now().Before(st.nextTry) {
				s.RetryIn = int(time.Until(st.nextTry).Seconds()) + 1
			}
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
	cfgs := m.usable(admin)
	if len(cfgs) == 0 {
		return nil
	}
	// Servers starting for the first time since CoffeeTalk opened get a moment to finish. One
	// that failed before, or stopped, carries on starting in the background for the next
	// question instead of holding this one up.
	var starting []chan struct{}
	for _, c := range cfgs {
		first := m.firstStart(c.ID)
		if ch := m.startAsync(c, false); ch != nil && wait > 0 && first {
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

func (m *Manager) usable(admin bool) []Config {
	var out []Config
	for _, c := range m.Configs() {
		if m.runnable(c) && (admin || c.Everyone) {
			out = append(out, c)
		}
	}
	return out
}

// firstStart says whether a server hasn't started yet since CoffeeTalk opened, and hasn't failed.
func (m *Manager) firstStart(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.clients[id]; ok {
		return false
	}
	st := m.states[id]
	return st == nil || (st.ready.IsZero() && st.fails == 0)
}

// Warming says whether a reply would wait for a tool server: one is starting for the first time
// since CoffeeTalk opened.
func (m *Manager) Warming(admin bool) bool {
	for _, c := range m.usable(admin) {
		if !m.firstStart(c.ID) {
			continue
		}
		m.mu.Lock()
		st := m.states[c.ID]
		starting := st == nil || st.starting != nil
		m.mu.Unlock()
		if starting {
			return true
		}
	}
	return false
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
					case <-time.After(20 * time.Second):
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
		return "", false, fmt.Errorf("the tool answered in a way CoffeeTalk doesn't understand: %w", err)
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

// clientInfo is how CoffeeTalk introduces itself to tool servers.
func clientInfo() map[string]any {
	return map[string]any{"name": "CoffeeTalk", "version": config.Version}
}
