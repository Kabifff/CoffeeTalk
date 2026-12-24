// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package update keeps CoffeeTalk up to date from its GitHub Releases: it checks every few hours,
// downloads the new version for this kind of install, checks the file's SHA-256, and installs it
// when nobody is using CoffeeTalk. The Android app updates itself the same way, from the phone side.
package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/download"
)

// Repo is where releases come from.
const Repo = "Kabifff/CoffeeTalk"

// API is the GitHub address for the newest release (a variable so tests can point it elsewhere).
var API = "https://api.github.com/repos/" + Repo + "/releases/latest"

// Kinds of install.
const (
	KindInstaller = "installer" // Windows, installed with CoffeeTalk-Setup
	KindPortable  = "portable"  // Windows, the portable zip
	KindAndroid   = "android"   // the phone app updates itself
	KindOther     = "other"     // anything else: CoffeeTalk says when there's a new version
)

// Release is a published version.
type Release struct {
	Version   string `json:"version"`
	Tag       string `json:"tag"`
	Notes     string `json:"notes"`
	URL       string `json:"url"`
	Published string `json:"published"`
	Asset     *Asset `json:"asset,omitempty"`
}

// Asset is the file for this kind of install.
type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Status is what the settings page shows.
type Status struct {
	Current    string `json:"current"`
	Kind       string `json:"kind"`
	CanInstall bool   `json:"canInstall"`
	Mode       string `json:"mode"` // auto, ask, off (the older single setting; see Auto)
	// Each automatic step is opt-in: checking GitHub, downloading what it finds, and installing it
	// when nobody is chatting. Later steps need the earlier ones.
	AutoCheck    bool `json:"autoCheck"`
	AutoDownload bool `json:"autoDownload"`
	AutoInstall  bool `json:"autoInstall"`
	// AutoChosen is false until an admin has said whether updates should happen by themselves.
	AutoChosen  bool     `json:"autoChosen"`
	LastCheck   int64    `json:"lastCheck"`
	Latest      *Release `json:"latest,omitempty"`
	Available   bool     `json:"available"`
	State       string   `json:"state"` // idle, checking, downloading, ready, installing, error
	Done        int64    `json:"done"`
	Total       int64    `json:"total"`
	Error       string   `json:"error,omitempty"`
	UpdatedFrom string   `json:"updatedFrom,omitempty"` // set right after an update
}

// working reports whether an update is on its way, which checking again mustn't forget.
func (s *Status) working() bool {
	return s.State == "downloading" || s.State == "ready" || s.State == "installing"
}

// Settings is where the update mode is kept.
type Settings interface {
	GetSetting(key, def string) string
	SetSetting(key, value string) error
}

// Manager checks for and installs updates.
type Manager struct {
	Kind       string
	DataDir    string
	ExeDir     string
	UpdatesDir string // where downloads wait to be installed (in the temporary files folder)
	st         Settings
	// Busy reports whether now is a bad time to restart (a reply is being written, a download is running).
	Busy func() bool
	// Exit is called to quit CoffeeTalk; after runs once everything has stopped.
	Exit func(after func())
	// Relaunch says how to reopen after updating: "window" or "tray".
	Relaunch func() string

	mu     sync.Mutex
	status Status
	file   string // the verified download, ready to install
	kick   chan struct{}
}

// New makes a Manager for this install.
func New(opts config.Options, st Settings) *Manager {
	exe, _ := os.Executable()
	m := &Manager{Kind: DetectKind(opts), DataDir: opts.DataDir, ExeDir: filepath.Dir(exe), UpdatesDir: opts.UpdatesDir(), st: st, kick: make(chan struct{}, 1)}
	if opts.TempDir == "" {
		m.UpdatesDir = filepath.Join(opts.DataDir, "updates")
	}
	m.status = Status{Current: config.Version, Kind: m.Kind, State: "idle"}
	m.status.CanInstall = m.Kind == KindInstaller || m.Kind == KindPortable
	m.status.LastCheck, _ = parseInt(st.GetSetting("update.lastCheck", "0"))
	return m
}

// DetectKind works out how this copy of CoffeeTalk was installed.
func DetectKind(opts config.Options) string {
	if opts.Mobile {
		return KindAndroid
	}
	if runtime.GOOS != "windows" {
		return KindOther
	}
	exe, err := os.Executable()
	if err != nil {
		return KindOther
	}
	dir := filepath.Dir(exe)
	if exists(filepath.Join(dir, "portable.txt")) || exists(filepath.Join(dir, "CoffeeTalk.portable")) || exists(filepath.Join(dir, config.LegacyPortableFile)) {
		return KindPortable
	}
	if exists(filepath.Join(dir, "unins000.exe")) {
		return KindInstaller
	}
	return KindOther
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func parseInt(s string) (int64, error) {
	var n int64
	_, err := fmt.Sscan(s, &n)
	return n, err
}

// Auto says which steps happen by themselves. They're all off until an admin turns them on
// (opt-in). Copies set up before this choice existed keep what they had chosen under the older
// single setting ("auto" installs by itself, "ask" checks and says so, "off" does nothing).
func (m *Manager) Auto() (check, dl, install, chosen bool) {
	get := func(k string) (bool, bool) {
		switch m.st.GetSetting(k, "") {
		case "1":
			return true, true
		case "0":
			return false, true
		}
		return false, false
	}
	c, okC := get("update.autoCheck")
	d, okD := get("update.autoDownload")
	i, okI := get("update.autoInstall")
	if okC || okD || okI {
		d = d && c
		i = i && d
		return c, d, i, true
	}
	switch m.st.GetSetting("update.mode", "") {
	case "auto":
		return true, true, true, true
	case "ask":
		return true, false, false, true
	case "off":
		return false, false, false, true
	}
	return false, false, false, false
}

// SetAuto turns the automatic steps on or off. Downloading needs checking, and installing needs
// downloading, so turning a step on turns on the ones before it.
func (m *Manager) SetAuto(check, dl, install bool) error {
	if install {
		dl = true
	}
	if dl {
		check = true
	}
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	for k, v := range map[string]bool{"update.autoCheck": check, "update.autoDownload": dl, "update.autoInstall": install} {
		if err := m.st.SetSetting(k, b(v)); err != nil {
			return err
		}
	}
	m.Nudge()
	return nil
}

// Mode sums up the automatic steps the way older versions (and the API) described them: auto
// (installs by itself), ask (checks, and downloads if allowed, then waits for a yes) or off.
func (m *Manager) Mode() string {
	c, _, i, _ := m.Auto()
	switch {
	case i:
		return "auto"
	case c:
		return "ask"
	}
	return "off"
}

// SetMode changes the steps using the older single setting.
func (m *Manager) SetMode(mode string) error {
	switch mode {
	case "auto":
		return m.SetAuto(true, true, true)
	case "ask":
		return m.SetAuto(true, true, false)
	case "off":
		return m.SetAuto(false, false, false)
	}
	return errors.New("unknown update setting")
}

// Status reports the current state.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.status
	s.Mode = m.Mode()
	s.AutoCheck, s.AutoDownload, s.AutoInstall, s.AutoChosen = m.Auto()
	s.Kind = m.Kind
	s.CanInstall = m.Kind == KindInstaller || m.Kind == KindPortable
	return s
}

func (m *Manager) set(fn func(*Status)) {
	m.mu.Lock()
	fn(&m.status)
	m.mu.Unlock()
}

// Nudge makes the background loop look again soon.
func (m *Manager) Nudge() {
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

// Start runs the background loop. With automatic checking on, it checks a minute after starting
// and then every six hours; with automatic downloading and installing on, it also downloads
// updates and installs them when CoffeeTalk isn't busy.
func (m *Manager) Start() {
	if m.Kind == KindAndroid {
		return
	}
	m.afterUpdate()
	go func() {
		timer := time.NewTimer(time.Minute)
		for {
			select {
			case <-timer.C:
			case <-m.kick:
			}
			m.tick()
			timer.Reset(15 * time.Minute)
		}
	}()
}

func (m *Manager) tick() {
	check, dl, install, _ := m.Auto()
	if !check {
		return
	}
	last := time.Unix(m.Status().LastCheck, 0)
	if time.Since(last) > 6*time.Hour {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		_, err := m.Check(ctx)
		cancel()
		if err != nil {
			log.Println("update check:", err)
			return
		}
	}
	st := m.Status()
	if !dl || !st.Available || !st.CanInstall {
		return
	}
	if st.State != "ready" {
		if err := m.Download(context.Background()); err != nil {
			log.Println("update download:", err)
			return
		}
	}
	if !install {
		return // downloaded; it waits for someone to press Install now
	}
	if m.Busy != nil && m.Busy() {
		return // try again later
	}
	if err := m.Install(); err != nil {
		log.Println("update install:", err)
	}
}

// Check asks GitHub for the newest release.
func (m *Manager) Check(ctx context.Context) (Status, error) {
	m.set(func(s *Status) {
		if !s.working() {
			s.State, s.Error = "checking", ""
		}
	})
	rel, err := fetchLatest(ctx, m.Kind)
	now := time.Now().Unix()
	_ = m.st.SetSetting("update.lastCheck", fmt.Sprint(now))
	m.set(func(s *Status) {
		s.LastCheck = now
		if s.State == "downloading" || s.State == "installing" {
			return // it's about the version found before; the next check looks again
		}
		if err != nil {
			if s.State != "ready" {
				s.State, s.Error = "error", err.Error()
			}
			return
		}
		if s.State == "ready" && s.Latest != nil && s.Latest.Version == rel.Version {
			return // downloaded already
		}
		s.Latest = rel
		s.Available = Newer(rel.Version, s.Current)
		s.State = "idle"
	})
	return m.Status(), err
}

var (
	setupName    = regexp.MustCompile(`^CoffeeTalk-Setup-.*\.exe$`)
	portableName = regexp.MustCompile(`^CoffeeTalk-Portable-.*-win-x64\.zip$`)
)

func fetchLatest(ctx context.Context, kind string) (*Release, error) {
	return fetchRelease(ctx, API, kind)
}

// tagAPI is the GitHub address for one release, like v0.2.2.
func tagAPI(tag string) string { return strings.TrimSuffix(API, "/latest") + "/tags/" + tag }

func fetchRelease(ctx context.Context, api, kind string) (*Release, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", download.UserAgent)
	resp, err := download.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach GitHub: %w", download.Reason(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		if api != API {
			return nil, errors.New("this version isn't on the Releases page")
		}
		return nil, errors.New("no releases have been published yet")
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r struct {
		Tag       string `json:"tag_name"`
		Body      string `json:"body"`
		URL       string `json:"html_url"`
		Published string `json:"published_at"`
		Assets    []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, err
	}
	rel := &Release{Version: strings.TrimPrefix(r.Tag, "v"), Tag: r.Tag, Notes: r.Body, URL: r.URL, Published: r.Published}
	var sums string
	for _, a := range r.Assets {
		if a.Name == "SHA256SUMS.txt" {
			sums = a.URL
		}
	}
	for _, a := range r.Assets {
		match := (kind == KindInstaller && setupName.MatchString(a.Name)) || (kind == KindPortable && portableName.MatchString(a.Name))
		if !match {
			continue
		}
		rel.Asset = &Asset{Name: a.Name, URL: a.URL, Size: a.Size, SHA256: strings.TrimPrefix(a.Digest, "sha256:")}
		if rel.Asset.SHA256 == "" && sums != "" {
			rel.Asset.SHA256 = lookupSum(ctx, sums, a.Name)
		}
	}
	return rel, nil
}

func lookupSum(ctx context.Context, url, name string) string {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", download.UserAgent)
	resp, err := download.Client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

func (m *Manager) updatesDir() string { return m.UpdatesDir }

// GetInstaller downloads this version's installer from the Releases page and checks it against
// its published checksum, to install CoffeeTalk again into another folder.
func (m *Manager) GetInstaller(ctx context.Context, progress download.Progress) (string, error) {
	if m.Kind != KindInstaller {
		return "", errors.New("only an installed CoffeeTalk is moved with the installer")
	}
	if strings.Contains(config.Version, "-") {
		return "", errors.New("this is a test build of CoffeeTalk, so there's no installer for it on the Releases page; run a released installer and choose the new folder there")
	}
	rel, err := fetchRelease(ctx, tagAPI("v"+config.Version), KindInstaller)
	if err != nil {
		return "", fmt.Errorf("couldn't get the installer for CoffeeTalk %s: %w", config.Version, err)
	}
	a := rel.Asset
	if a == nil {
		return "", errors.New("the Releases page has no installer for this version")
	}
	if len(a.SHA256) != 64 {
		return "", errors.New("the installer for this version has no checksum, so CoffeeTalk won't run it by itself")
	}
	if err := os.MkdirAll(m.updatesDir(), 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(m.updatesDir(), a.Name)
	if sumFile(dest) != a.SHA256 {
		_ = os.Remove(dest)
		if err := download.File(ctx, a.URL, dest, nil, progress); err != nil {
			return "", fmt.Errorf("couldn't download the installer: %w", err)
		}
		if sumFile(dest) != a.SHA256 {
			_ = os.Remove(dest)
			return "", errors.New("the downloaded installer didn't match its checksum, so it was thrown away")
		}
	}
	return dest, nil
}

// ReinstallTo quits CoffeeTalk and runs the installer quietly into dir. The installer moves the
// shortcuts, removes the old program folder and starts CoffeeTalk from the new one. Data stays put.
func (m *Manager) ReinstallTo(file, dir string) error {
	if m.Exit == nil {
		return errors.New("can't restart CoffeeTalk from here")
	}
	relaunch := "tray"
	if m.Relaunch != nil {
		relaunch = m.Relaunch()
	}
	// Same version, so no "updated" note; it just tidies the downloaded installer away afterwards.
	_ = os.WriteFile(filepath.Join(m.DataDir, "updated-from.txt"), []byte(config.Version), 0o644)
	log.Printf("Installing CoffeeTalk again in %s", dir)
	m.Exit(func() {
		if err := runInstaller(file, relaunch, filepath.Join(m.updatesDir(), "install.log"), "/DIR="+dir); err != nil {
			log.Println("moving the program:", err)
		}
	})
	return nil
}

// Download fetches and checks the new version, ready to install.
func (m *Manager) Download(ctx context.Context) error {
	st := m.Status()
	if !st.CanInstall {
		return errors.New("this copy of CoffeeTalk can't update itself; download the new version from GitHub")
	}
	if st.Latest == nil || !st.Available {
		return errors.New("there's no update to download")
	}
	a := st.Latest.Asset
	if a == nil {
		return errors.New("the new release doesn't have a file for this kind of install yet")
	}
	if len(a.SHA256) != 64 {
		return errors.New("the new release has no checksum, so CoffeeTalk won't install it by itself")
	}
	busy := false
	m.set(func(s *Status) {
		if busy = s.State == "downloading" || s.State == "installing"; !busy {
			s.State, s.Error, s.Done, s.Total = "downloading", "", 0, a.Size
		}
	})
	if busy {
		return nil
	}
	dest := filepath.Join(m.updatesDir(), a.Name)
	err := func() error {
		if err := os.MkdirAll(m.updatesDir(), 0o755); err != nil {
			return err
		}
		if sumFile(dest) != a.SHA256 {
			_ = os.Remove(dest)
			if err := download.File(ctx, a.URL, dest, nil, func(done, total int64) {
				m.set(func(s *Status) { s.Done, s.Total = done, total })
			}); err != nil {
				return fmt.Errorf("couldn't download the update: %w", err)
			}
		}
		if got := sumFile(dest); got != a.SHA256 {
			_ = os.Remove(dest)
			return errors.New("the downloaded update didn't match its checksum, so it was thrown away")
		}
		return nil
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.status.State, m.status.Error = "error", err.Error()
		return err
	}
	m.file = dest
	m.status.State = "ready"
	return nil
}

func sumFile(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Install quits CoffeeTalk, puts the new version in place and starts it again.
func (m *Manager) Install() error {
	if m.Kind != KindInstaller && m.Kind != KindPortable {
		return errors.New("this copy of CoffeeTalk can't update itself")
	}
	if m.Exit == nil {
		return errors.New("can't restart CoffeeTalk from here")
	}
	m.mu.Lock()
	file, ver := m.file, ""
	if m.status.Latest != nil {
		ver = m.status.Latest.Version
	}
	if m.status.State != "ready" || file == "" {
		m.mu.Unlock()
		return errors.New("the update isn't downloaded yet")
	}
	m.status.State = "installing"
	m.mu.Unlock()
	relaunch := "tray"
	if m.Relaunch != nil {
		relaunch = m.Relaunch()
	}
	var after func()
	switch m.Kind {
	case KindInstaller:
		after = func() {
			if err := runInstaller(file, relaunch, filepath.Join(m.updatesDir(), "install.log")); err != nil {
				log.Println("update:", err)
			}
		}
	case KindPortable:
		staged := filepath.Join(m.updatesDir(), "portable-"+ver)
		_ = os.RemoveAll(staged)
		if err := download.Extract(file, staged); err != nil {
			m.set(func(s *Status) { s.State, s.Error = "error", "couldn't unpack the update: "+err.Error() })
			return err
		}
		after = func() {
			if err := swapPortable(m.ExeDir, staged, relaunch); err != nil {
				log.Println("update:", err)
			}
		}
	}
	_ = os.WriteFile(filepath.Join(m.DataDir, "updated-from.txt"), []byte(config.Version), 0o644)
	log.Printf("Updating CoffeeTalk %s to %s", config.Version, ver)
	m.Exit(after)
	return nil
}

// afterUpdate notes the version we came from (shown once in the app) and tidies up.
func (m *Manager) afterUpdate() {
	marker := filepath.Join(m.DataDir, "updated-from.txt")
	if b, err := os.ReadFile(marker); err == nil {
		if from := strings.TrimSpace(string(b)); from != "" && from != config.Version {
			m.status.UpdatedFrom = from
		}
		_ = os.Remove(marker)
		_ = os.RemoveAll(m.updatesDir())
		_ = os.RemoveAll(filepath.Join(m.DataDir, "updates")) // where versions before 0.2.2 kept them
	}
	if m.Kind == KindPortable {
		cleanupPortable(m.ExeDir)
	}
}
