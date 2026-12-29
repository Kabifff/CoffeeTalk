// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package remote lets the phone app reach the desktop from anywhere, two ways:
//
//   - Tailscale: CoffeeTalk joins your private Tailscale network by itself. Nothing is opened to
//     the public internet; your phone needs the free Tailscale app.
//   - Cloudflare Tunnel: cloudflared gives CoffeeTalk a public https address (yours, like
//     ai.stpaulmesh.com, or a temporary trycloudflare.com one). Works on any phone with no VPN,
//     but the sign-in page is on the internet, so it relies on CoffeeTalk's passwords.
package remote

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Status is shown on the Remote access screen.
type Status struct {
	Tailscale          TSStatus  `json:"tailscale"`
	Cloudflare         CFStatus  `json:"cloudflare"`
	TailscaleAvailable bool      `json:"tailscaleAvailable"`
	LocalPort          int       `json:"localPort"`
	LAN                LANStatus `json:"lan"`
}

// LANStatus describes access from other devices on the same home network (Wi-Fi).
type LANStatus struct {
	Enabled bool     `json:"enabled"`
	URLs    []string `json:"urls"`
	Error   string   `json:"error"`
}

// TSStatus describes the Tailscale connection.
type TSStatus struct {
	Enabled  bool   `json:"enabled"`
	Hostname string `json:"hostname"`
	State    string `json:"state"` // Starting, NeedsLogin, Running, Stopped, Error
	LoginURL string `json:"loginUrl"`
	URL      string `json:"url"` // https://coffeetalk.your-tailnet.ts.net (http:// until HTTPS is on)
	IP       string `json:"ip"`
	Error    string `json:"error"`

	// HTTPS is true when the tailnet gives this computer a certificate. PlainURL is then the
	// http address, which keeps working for devices set up with it.
	HTTPS     bool   `json:"https"`
	PlainURL  string `json:"plainUrl,omitempty"`
	HTTPSHint string `json:"httpsHint,omitempty"`
}

// CFStatus describes the Cloudflare tunnel.
type CFStatus struct {
	Enabled   bool   `json:"enabled"`
	Mode      string `json:"mode"` // quick or token
	HasToken  bool   `json:"hasToken"`
	PublicURL string `json:"publicUrl"`
	State     string `json:"state"`
	Installed bool   `json:"installed"`
	Error     string `json:"error"`
	Log       string `json:"log"`
}

// Manager starts and stops both methods according to saved settings.
type Manager struct {
	st        *store.Store
	dataDir   string
	toolsDir  string
	handler   http.Handler
	localPort int

	tsApply sync.Mutex // held while Tailscale starts or stops; taken before mu
	startTS func(dir, hostname, authKey string, handler http.Handler) (tsRunner, error)

	mu       sync.Mutex // never held while waiting for the network
	ts       tsRunner
	tsStatus TSStatus
	cf       *exec.Cmd
	cfRun    int // goes up each time the tunnel is started or stopped, so an older start can tell
	cfStatus CFStatus
	cfLog    []string
	lan      []*lanListener
	lanErr   string
	lanWatch chan struct{} // closed by Stop; nil until Apply starts the watcher
	stopped  bool

	addrs func() []lanAddr // this computer's private addresses; tests replace it
}

type lanListener struct {
	ip  string
	srv *http.Server
}

// New makes a remote-access manager. handler is the CoffeeTalk web app.
func New(st *store.Store, dataDir, toolsDir string, handler http.Handler, localPort int) *Manager {
	return &Manager{st: st, dataDir: dataDir, toolsDir: toolsDir, handler: handler, localPort: localPort, addrs: lanAddrs, startTS: startTailscale}
}

// Apply starts or stops each method to match the settings.
func (m *Manager) Apply() {
	m.ApplyLAN()
	m.watchLAN(15 * time.Second)
	m.ApplyTailscale()
	m.ApplyCloudflare()
}

// Stop shuts everything down.
func (m *Manager) Stop() {
	m.mu.Lock()
	if m.lanWatch != nil && !m.stopped {
		close(m.lanWatch)
	}
	m.stopped = true
	r := m.ts
	m.ts = nil
	m.stopCFLocked()
	m.stopLANLocked()
	m.mu.Unlock()
	if r != nil {
		r.Close()
	}
}

// Status reports both methods.
func (m *Manager) Status() Status {
	m.applyTSStatus()
	m.refreshLAN()
	lan := phoneAddrs(m.addrs())
	m.mu.Lock()
	defer m.mu.Unlock()
	s0 := LANStatus{Enabled: m.st.GetSetting("remote.lan.enabled", "") == "1", Error: m.lanErr, URLs: []string{}}
	for _, a := range lan {
		if slices.ContainsFunc(m.lan, func(l *lanListener) bool { return l.ip == a.ip }) {
			s0.URLs = append(s0.URLs, "http://"+net.JoinHostPort(a.ip, strconv.Itoa(m.localPort)))
		}
	}
	s := Status{Tailscale: m.tsStatus, Cloudflare: m.cfStatus, TailscaleAvailable: tailscaleAvailable, LocalPort: m.localPort, LAN: s0}
	s.Tailscale.Enabled = m.st.GetSetting("remote.tailscale.enabled", "") == "1"
	s.Tailscale.Hostname = m.hostname()
	s.Cloudflare.Enabled = m.st.GetSetting("remote.cloudflare.enabled", "") == "1"
	s.Cloudflare.Mode = m.st.GetSetting("remote.cloudflare.mode", "quick")
	s.Cloudflare.HasToken = m.st.GetSetting("remote.cloudflare.token", "") != ""
	if s.Cloudflare.Mode == "token" {
		s.Cloudflare.PublicURL = m.st.GetSetting("remote.cloudflare.url", "")
	}
	s.Cloudflare.Installed = m.cloudflaredPath() != ""
	if n := len(m.cfLog); n > 0 {
		start := n - 8
		if start < 0 {
			start = 0
		}
		for _, l := range m.cfLog[start:] {
			s.Cloudflare.Log += l + "\n"
		}
	}
	return s
}

func (m *Manager) hostname() string {
	h := m.st.GetSetting("remote.tailscale.hostname", "")
	if h == "" {
		h = "coffeetalk"
		// A computer that joined Tailscale before the rename is known there as "kaffeprat", and
		// the phone and watch have that address saved. It keeps the name, so they still find it.
		if entries, err := os.ReadDir(filepath.Join(m.dataDir, "tailscale")); err == nil && len(entries) > 0 {
			h = "kaffeprat"
			_ = m.st.SetSetting("remote.tailscale.hostname", h)
		}
	}
	return h
}

// --- Tailscale ---

// tsRunner is implemented in tailscale.go (or a stub when built without Tailscale).
type tsRunner interface {
	Close()
	Status(ctx context.Context) (TSStatus, error)
}

// ApplyTailscale starts or stops Tailscale to match the settings. Both can take long, so m.mu isn't
// held meanwhile: the settings page, the home network and quitting need it.
func (m *Manager) ApplyTailscale() {
	m.tsApply.Lock()
	defer m.tsApply.Unlock()
	if m.st.GetSetting("remote.tailscale.enabled", "") != "1" {
		m.closeTailscale()
		return
	}
	m.mu.Lock()
	if m.ts != nil || m.stopped {
		m.mu.Unlock()
		return
	}
	if !tailscaleAvailable {
		m.tsStatus = TSStatus{State: "Error", Error: "this build doesn't include Tailscale"}
		m.mu.Unlock()
		return
	}
	m.tsStatus = TSStatus{State: "Starting"}
	m.mu.Unlock()
	r, err := m.startTS(filepath.Join(m.dataDir, "tailscale"), m.hostname(), m.st.GetSetting("remote.tailscale.authkey", ""), m.handler)
	m.mu.Lock()
	if err != nil {
		m.tsStatus = TSStatus{State: "Error", Error: err.Error()}
		m.mu.Unlock()
		return
	}
	if m.stopped { // CoffeeTalk is closing
		m.mu.Unlock()
		r.Close()
		return
	}
	m.ts = r
	m.mu.Unlock()
	// An auth key is only needed once; don't keep it around.
	_ = m.st.SetSetting("remote.tailscale.authkey", "")
}

// closeTailscale stops Tailscale. The caller holds m.tsApply.
func (m *Manager) closeTailscale() {
	m.mu.Lock()
	r := m.ts
	m.ts = nil
	m.tsStatus = TSStatus{State: "Stopped"}
	m.mu.Unlock()
	if r != nil {
		r.Close()
	}
}

func (m *Manager) applyTSStatus() {
	m.mu.Lock()
	r := m.ts
	m.mu.Unlock()
	if r == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := r.Status(ctx)
	m.mu.Lock()
	if m.ts != r {
		// Turned off while it was answering.
	} else if err != nil {
		m.tsStatus.Error = err.Error()
	} else {
		m.tsStatus = s
	}
	m.mu.Unlock()
}

// LogoutTailscale forgets this computer's Tailscale identity.
func (m *Manager) LogoutTailscale() error {
	_ = m.st.SetSetting("remote.tailscale.enabled", "0")
	m.tsApply.Lock()
	defer m.tsApply.Unlock()
	m.closeTailscale()
	return os.RemoveAll(filepath.Join(m.dataDir, "tailscale"))
}

// --- Cloudflare ---

func (m *Manager) cloudflaredName() string {
	if runtime.GOOS == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
}

func (m *Manager) cloudflaredPath() string {
	// A copy shipped next to CoffeeTalk wins (the Windows build bundles one).
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), m.cloudflaredName())
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	p := filepath.Join(m.toolsDir, m.cloudflaredName())
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p
	}
	return ""
}

// cloudflaredURL is the official download for this computer.
func cloudflaredURL() (string, error) {
	base := "https://github.com/cloudflare/cloudflared/releases/latest/download/"
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return base + "cloudflared-windows-amd64.exe", nil
	case "windows/arm64":
		return base + "cloudflared-windows-arm64.exe", nil
	case "linux/amd64":
		return base + "cloudflared-linux-amd64", nil
	case "linux/arm64":
		return base + "cloudflared-linux-arm64", nil
	}
	return "", errors.New("download cloudflared yourself for this system and put it next to CoffeeTalk")
}

func (m *Manager) ensureCloudflared(ctx context.Context, set func(func(*CFStatus))) (string, error) {
	if p := m.cloudflaredPath(); p != "" {
		return p, nil
	}
	u, err := cloudflaredURL()
	if err != nil {
		return "", err
	}
	dest := filepath.Join(m.toolsDir, m.cloudflaredName())
	set(func(s *CFStatus) { s.State = "Downloading cloudflared" })
	if err := download.File(ctx, u, dest, nil, nil); err != nil {
		return "", fmt.Errorf("couldn't download cloudflared: %w", err)
	}
	_ = os.Chmod(dest, 0o755)
	return dest, nil
}

func (m *Manager) stopCFLocked() {
	if m.cf != nil && m.cf.Process != nil {
		_ = m.cf.Process.Kill()
	}
	m.cf = nil
	m.cfRun++
	m.cfStatus.State = "Stopped"
	m.cfStatus.PublicURL = ""
}

var (
	quickURL   = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)
	registered = regexp.MustCompile(`(?i)registered tunnel connection`)
)

// ApplyCloudflare (re)starts or stops the Cloudflare tunnel to match the settings.
func (m *Manager) ApplyCloudflare() {
	want := m.st.GetSetting("remote.cloudflare.enabled", "") == "1"
	mode := m.st.GetSetting("remote.cloudflare.mode", "quick")
	token := m.st.GetSetting("remote.cloudflare.token", "")
	m.mu.Lock()
	m.stopCFLocked()
	m.cfLog = nil
	if !want {
		m.mu.Unlock()
		return
	}
	if mode == "token" && token == "" {
		m.cfStatus = CFStatus{State: "Error", Error: "paste your tunnel token first"}
		m.mu.Unlock()
		return
	}
	m.cfStatus = CFStatus{State: "Starting"}
	run := m.cfRun
	m.mu.Unlock()
	// Everything below may finish long after the tunnel was turned off or set up differently.
	set := func(f func(*CFStatus)) {
		m.mu.Lock()
		if m.cfRun == run {
			f(&m.cfStatus)
		}
		m.mu.Unlock()
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		bin, err := m.ensureCloudflared(ctx, set)
		cancel()
		if err != nil {
			set(func(s *CFStatus) { s.State, s.Error = "Error", err.Error() })
			return
		}
		args := []string{"tunnel", "--no-autoupdate"}
		if mode == "token" {
			args = append(args, "run", "--token", token)
		} else {
			args = append(args, "--url", "http://127.0.0.1:"+strconv.Itoa(m.localPort))
		}
		cmd := exec.Command(bin, args...)
		proc.HideWindow(cmd)
		pr, pw, err := os.Pipe()
		if err != nil {
			set(func(s *CFStatus) { s.State, s.Error = "Error", err.Error() })
			return
		}
		cmd.Stdout, cmd.Stderr = pw, pw
		m.mu.Lock()
		if m.cfRun != run {
			// Turned off (or set up differently) while cloudflared was downloading: this one must
			// not open the computer to the internet.
			m.mu.Unlock()
			pw.Close()
			pr.Close()
			return
		}
		if err := cmd.Start(); err != nil {
			m.cfStatus.State, m.cfStatus.Error = "Error", err.Error()
			m.mu.Unlock()
			pw.Close()
			pr.Close()
			return
		}
		pw.Close()
		m.cf = cmd
		m.cfStatus.State = "Connecting"
		m.mu.Unlock()
		go func() {
			defer pr.Close()
			sc := bufio.NewScanner(pr)
			for sc.Scan() {
				line := sc.Text()
				m.mu.Lock()
				if m.cf == cmd {
					m.cfLog = append(m.cfLog, redact(line, token))
					if len(m.cfLog) > 200 {
						m.cfLog = m.cfLog[100:]
					}
					if u := quickURL.FindString(line); u != "" && mode == "quick" {
						m.cfStatus.PublicURL = u
					}
					if registered.MatchString(line) {
						m.cfStatus.State = "Running"
					}
				}
				m.mu.Unlock()
			}
		}()
		_ = cmd.Wait()
		m.mu.Lock()
		if m.cf == cmd {
			m.cf = nil
			m.cfStatus.State = "Stopped"
			m.cfStatus.Error = "cloudflared stopped; check the log below"
		}
		m.mu.Unlock()
	}()
}

func redact(line, token string) string {
	if token != "" && len(token) > 8 {
		return strings.ReplaceAll(line, token, "[token]")
	}
	return line
}

// --- home network ---

func (m *Manager) stopLANLocked() {
	for _, l := range m.lan {
		_ = l.srv.Close()
	}
	m.lan = nil
}

// ApplyLAN listens on the home-network addresses when that's turned on.
// It listens on each address separately so the local-only address keeps working as it is.
func (m *Manager) ApplyLAN() {
	want := m.st.GetSetting("remote.lan.enabled", "") == "1"
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lanErr = ""
	if m.stopped {
		return
	}
	if !want {
		m.stopLANLocked()
		return
	}
	addrs := m.addrs()
	ips, phone := addrIPs(addrs), addrIPs(phoneAddrs(addrs))
	// Addresses already listened on stay as they are, so nobody using them is cut off.
	keep := []*lanListener{}
	have := map[string]bool{}
	for _, l := range m.lan {
		if slices.Contains(ips, l.ip) {
			keep, have[l.ip] = append(keep, l), true
		} else {
			_ = l.srv.Close()
		}
	}
	m.lan = keep
	if len(ips) == 0 {
		m.lanErr = "this computer doesn't seem to be on a home network"
		return
	}
	for _, ip := range ips {
		if have[ip] {
			continue
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(m.localPort)))
		if err != nil {
			if slices.Contains(phone, ip) { // a virtual network's trouble isn't the phone's
				m.lanErr = err.Error()
			}
			continue
		}
		srv := &http.Server{Handler: m.handler, ReadHeaderTimeout: 20 * time.Second}
		go func() { _ = srv.Serve(ln) }()
		m.lan = append(m.lan, &lanListener{ip: ip, srv: srv})
	}
}

// watchLAN keeps checking the network, so CoffeeTalk listens there even when it started before the
// Wi-Fi was connected, or the address changed, and nobody has the settings open.
func (m *Manager) watchLAN(every time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || m.lanWatch != nil {
		return
	}
	stop := make(chan struct{})
	m.lanWatch = stop
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				m.refreshLAN()
			}
		}
	}()
}

// refreshLAN listens again if the computer's home-network address changed.
func (m *Manager) refreshLAN() {
	if m.st.GetSetting("remote.lan.enabled", "") != "1" {
		return
	}
	m.mu.Lock()
	var have []string
	for _, l := range m.lan {
		have = append(have, l.ip)
	}
	m.mu.Unlock()
	want := addrIPs(m.addrs())
	sort.Strings(have)
	sort.Strings(want)
	if !slices.Equal(have, want) {
		m.ApplyLAN()
	}
}
