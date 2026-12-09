// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package report collects crash reports and sends crash and bug reports to the developer.
//
// Nothing is sent without the person's say-so. Crash reports wait until someone chooses to send
// them (once, always, or never), and bug reports are only ever sent by pressing Send. Reports go
// to a small relay that emails them (tools/report-relay); if that can't be reached, CoffeeTalk
// offers an email draft instead. Reports carry the version, the kind of computer, what went wrong
// and recent log lines, with keys, addresses and names scrubbed out. Never chats.
package report

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
)

// DefaultRelay is where reports are sent; COFFEETALK_REPORT_URL or the "reports.relay" setting can
// point a fork somewhere else.
const DefaultRelay = "https://kaffeprat-reports.kabifff.workers.dev/"

// Email is the developer's address, used for email drafts when the relay can't be reached.
const Email = "kabifff@gmail.com"

// Report is one crash or bug report. The relay expects exactly these fields.
type Report struct {
	App      string `json:"app"`
	Kind     string `json:"kind"` // crash or bug
	ID       string `json:"id"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	OS       string `json:"os"`
	Time     string `json:"time"`
	Summary  string `json:"summary"`
	Details  string `json:"details"`
	Log      string `json:"log,omitempty"`
	Contact  string `json:"contact,omitempty"`
}

// Settings is where the person's choice is kept.
type Settings interface {
	GetSetting(key, def string) string
	SetSetting(key, value string) error
}

// Manager keeps crash reports until someone decides what to do with them.
type Manager struct {
	Dir      string // where reports wait
	Platform string // like windows-installer or android-local
	Log      *Ring  // recent log lines
	st       Settings

	mu     sync.Mutex
	recent map[string]time.Time // crashes already reported this hour, so one bug doesn't fill an inbox
	client *http.Client
}

// New makes a Manager keeping reports in dataDir/reports.
func New(dataDir, platform string, st Settings) *Manager {
	return &Manager{Dir: filepath.Join(dataDir, "reports"), Platform: platform, st: st, Log: NewRing(150),
		recent: map[string]time.Time{}, client: &http.Client{Timeout: 30 * time.Second}}
}

// Mode is ask (default: ask each time), auto (send crash reports by themselves) or off.
func (m *Manager) Mode() string {
	switch v := m.st.GetSetting("reports.mode", "ask"); v {
	case "ask", "auto", "off":
		return v
	}
	return "ask"
}

// SetMode stores the person's choice.
func (m *Manager) SetMode(mode string) error {
	switch mode {
	case "ask", "auto", "off":
		return m.st.SetSetting("reports.mode", mode)
	}
	return errors.New("unknown choice")
}

func (m *Manager) relay() string {
	if v := config.Env("REPORT_URL"); v != "" {
		return v
	}
	return m.st.GetSetting("reports.relay", DefaultRelay)
}

// crashFile is where Go writes a fatal crash's details (see CaptureCrashes).
func (m *Manager) crashFile() string { return filepath.Join(m.Dir, "last-crash.txt") }

// CaptureCrashes turns a crash of this run into a report on the next start: it first collects the
// previous run's crash, then asks Go to write any fatal error of this run to a file.
func (m *Manager) CaptureCrashes() {
	_ = os.MkdirAll(m.Dir, 0o755)
	if b, err := os.ReadFile(m.crashFile()); err == nil && len(bytes.TrimSpace(b)) > 0 {
		text := string(b)
		summary := "CoffeeTalk stopped unexpectedly"
		for _, l := range strings.Split(text, "\n") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "panic:") || strings.HasPrefix(l, "fatal error:") {
				summary = l
				break
			}
		}
		m.Add(Report{Kind: "crash", Summary: summary, Details: tailText(text, 60000)})
	}
	f, err := os.Create(m.crashFile())
	if err != nil {
		return
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	_ = f.Close() // SetCrashOutput keeps its own copy of the file
}

// Crash records a crash that CoffeeTalk survived (a page error, an engine that stopped).
func (m *Manager) Crash(summary, details string) {
	m.Add(Report{Kind: "crash", Summary: summary, Details: details})
}

// Add fills in a report, scrubs it and keeps it. In auto mode it's sent straight away; in off mode
// it's dropped. Repeats of the same crash within an hour are dropped too.
func (m *Manager) Add(r Report) Report {
	mode := m.Mode()
	r = m.complete(r)
	if mode == "off" && r.Kind == "crash" {
		return r
	}
	m.mu.Lock()
	sig := r.Kind + "|" + r.Summary
	if t, ok := m.recent[sig]; ok && time.Since(t) < time.Hour {
		m.mu.Unlock()
		return r
	}
	m.recent[sig] = time.Now()
	m.mu.Unlock()
	if err := m.save(r); err != nil {
		return r
	}
	if mode == "auto" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			_ = m.Send(ctx, r.ID)
		}()
	}
	return r
}

func (m *Manager) complete(r Report) Report {
	r.App = "CoffeeTalk"
	if r.ID == "" {
		b := make([]byte, 5)
		_, _ = rand.Read(b)
		r.ID = hex.EncodeToString(b)
	}
	r.Version, r.Platform, r.OS = config.Version, m.Platform, SystemInfo()
	if r.Time == "" {
		r.Time = time.Now().UTC().Format(time.RFC3339)
	}
	if r.Log == "" && r.Kind == "crash" {
		r.Log = m.Log.String()
	}
	r.Summary = Scrub(oneLine(r.Summary, 200))
	r.Details = Scrub(tailText(r.Details, 80000))
	r.Log = Scrub(tailText(r.Log, 40000))
	r.Contact = strings.TrimSpace(r.Contact)
	return r
}

func (m *Manager) pendingDir() string { return filepath.Join(m.Dir, "pending") }

func (m *Manager) save(r Report) error {
	if err := os.MkdirAll(m.pendingDir(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	return os.WriteFile(filepath.Join(m.pendingDir(), r.ID+".json"), b, 0o600)
}

var idRe = regexp.MustCompile(`^[a-f0-9]{6,40}$`)

// Get returns a waiting report.
func (m *Manager) Get(id string) (Report, bool) {
	var r Report
	if !idRe.MatchString(id) {
		return r, false
	}
	b, err := os.ReadFile(filepath.Join(m.pendingDir(), id+".json"))
	if err != nil || json.Unmarshal(b, &r) != nil {
		return r, false
	}
	return r, true
}

// Pending lists waiting crash reports, newest first.
func (m *Manager) Pending() []Report {
	entries, _ := os.ReadDir(m.pendingDir())
	out := []Report{}
	for _, e := range entries {
		if r, ok := m.Get(strings.TrimSuffix(e.Name(), ".json")); ok {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	if len(out) > 20 { // keep the folder small
		for _, r := range out[20:] {
			m.Discard(r.ID)
		}
		out = out[:20]
	}
	return out
}

// Discard throws a waiting report away.
func (m *Manager) Discard(id string) {
	if idRe.MatchString(id) {
		_ = os.Remove(filepath.Join(m.pendingDir(), id+".json"))
	}
}

// Send sends a waiting report and removes it.
func (m *Manager) Send(ctx context.Context, id string) error {
	r, ok := m.Get(id)
	if !ok {
		return errors.New("that report is gone")
	}
	if err := m.post(ctx, r); err != nil {
		return err
	}
	m.Discard(id)
	return nil
}

// SendBug fills in and sends a bug report the person wrote.
func (m *Manager) SendBug(ctx context.Context, r Report) (Report, error) {
	r.Kind = "bug"
	r = m.complete(r)
	return r, m.post(ctx, r)
}

// Preview fills in a report the way it would be sent, without sending it.
func (m *Manager) Preview(r Report) Report { return m.complete(r) }

func (m *Manager) post(ctx context.Context, r Report) error {
	b, _ := json.Marshal(r)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.relay(), bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach the report service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(msg, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("the report service answered %s", resp.Status)
	}
	return nil
}

// Text is the report as the developer will read it.
func Text(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "CoffeeTalk %s report %s\n\nVersion:  %s\nPlatform: %s\nSystem:   %s\nWhen:     %s\n", r.Kind, r.ID, r.Version, r.Platform, r.OS, r.Time)
	if r.Contact != "" {
		fmt.Fprintf(&b, "Reply to: %s\n", r.Contact)
	}
	fmt.Fprintf(&b, "\nSummary: %s\n\n--- Details ---\n%s\n", r.Summary, r.Details)
	if r.Log != "" {
		fmt.Fprintf(&b, "\n--- Recent log ---\n%s\n", r.Log)
	}
	return b.String()
}

// MailtoURL is an email draft of the report, for when the relay can't be reached. Email apps
// only take so much text in a link, so long reports are cut.
func MailtoURL(r Report) string {
	body := Text(r)
	if len(body) > 6000 {
		body = body[:6000] + "\n[… cut to fit in an email link]"
	}
	subject := fmt.Sprintf("[CoffeeTalk %s] %s %s: %s", r.Kind, r.Version, r.Platform, r.Summary)
	return "mailto:" + Email + "?subject=" + url.PathEscape(subject) + "&body=" + url.PathEscape(body)
}

var scrubbers = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`\bkps?_[A-Za-z0-9_-]{8,}`), "[key]"},
	{regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{8,}`), "Bearer [hidden]"},
	{regexp.MustCompile(`(?i)\b(password|passwd|token|secret|api[_-]?key|authorization|cookie)(["']?\s*[:=]\s*["']?)[^\s"',;]+`), "$1$2[hidden]"},
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), "[email]"},
	{regexp.MustCompile(`(?i)([a-z0-9-]+\.)+ts\.net\b`), "[tailnet-name]"},
	{regexp.MustCompile(`(?i)[a-z0-9-]+\.trycloudflare\.com\b`), "[tunnel-name]"},
	{regexp.MustCompile(`(?i)([A-Z]:\\Users\\)[^\\/\s"']+`), "${1}[you]"},
	{regexp.MustCompile(`(/home/|/Users/)[^/\s"']+`), "${1}[you]"},
}

var ipv4 = regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)\b`)

// Scrub takes out keys, passwords, email and network addresses and people's names in folder paths.
func Scrub(s string) string {
	for _, x := range scrubbers {
		s = x.re.ReplaceAllString(s, x.with)
	}
	return ipv4.ReplaceAllStringFunc(s, func(ip string) string {
		if ip == "127.0.0.1" || ip == "0.0.0.0" { // these say nothing about anyone and help with debugging
			return ip
		}
		return "[ip]"
	})
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n]) + "…"
	}
	return s
}

func tailText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "[…]\n" + s[len(s)-n:]
}

// Ring keeps the last lines written to it (CoffeeTalk's log).
type Ring struct {
	mu    sync.Mutex
	lines []string
	max   int
	part  []byte
}

// NewRing keeps n lines.
func NewRing(n int) *Ring { return &Ring{max: n} }

func (r *Ring) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.part = append(r.part, p...)
	for {
		i := bytes.IndexByte(r.part, '\n')
		if i < 0 {
			break
		}
		r.lines = append(r.lines, string(r.part[:i]))
		r.part = r.part[i+1:]
	}
	if len(r.lines) > r.max {
		r.lines = append([]string(nil), r.lines[len(r.lines)-r.max:]...)
	}
	return len(p), nil
}

func (r *Ring) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.lines, "\n")
}

// goSystem is the part of the system description every platform shares.
func goSystem() string {
	return fmt.Sprintf("%s/%s, %d CPU threads", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
}
