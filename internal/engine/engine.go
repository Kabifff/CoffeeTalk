// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package engine installs llama.cpp (the same inference engine Jan uses) and runs one
// llama-server process per loaded model, each listening only on 127.0.0.1.
package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Variant is one llama.cpp build (CPU, Vulkan, CUDA...).
type Variant struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Note    string `json:"note"`
	pattern string // regexp for the release file name
	cudart  string // regexp for the extra CUDA runtime file, if any
}

// Variants returns the builds that fit this computer, best general choice first.
func Variants() []Variant {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return []Variant{
			{ID: "win-vulkan-x64", Label: "Vulkan (AMD, NVIDIA, Intel graphics)", Note: "Works on almost any graphics card. Best first choice for Radeon cards.", pattern: `bin-win-vulkan-x64\.zip$`},
			{ID: "win-rocm-x64", Label: "ROCm (AMD Radeon)", Note: "AMD's own toolkit. Can be faster on newer Radeon cards.", pattern: `bin-win-rocm-[\d.]+-x64\.zip$`},
			{ID: "win-cuda12-x64", Label: "CUDA 12 (NVIDIA)", Note: "For NVIDIA cards with recent drivers.", pattern: `bin-win-cuda-12[\d.]*-x64\.zip$`, cudart: `^cudart-llama-bin-win-cuda-12[\d.]*-x64\.zip$`},
			{ID: "win-cuda13-x64", Label: "CUDA 13 (NVIDIA)", Note: "For the newest NVIDIA cards and drivers.", pattern: `bin-win-cuda-13[\d.]*-x64\.zip$`, cudart: `^cudart-llama-bin-win-cuda-13[\d.]*-x64\.zip$`},
			{ID: "win-cpu-x64", Label: "CPU only", Note: "No graphics card needed. Slowest.", pattern: `bin-win-cpu-x64\.zip$`},
		}
	case "windows/arm64":
		return []Variant{
			{ID: "win-vulkan-arm64", Label: "Vulkan", pattern: `bin-win-vulkan-arm64\.zip$`},
			{ID: "win-cpu-arm64", Label: "CPU only", pattern: `bin-win-cpu-arm64\.zip$`},
		}
	case "linux/amd64":
		return []Variant{
			{ID: "ubuntu-vulkan-x64", Label: "Vulkan", pattern: `bin-ubuntu-vulkan-x64\.tar\.gz$`},
			{ID: "ubuntu-x64", Label: "CPU only", pattern: `bin-ubuntu-x64\.tar\.gz$`},
		}
	case "linux/arm64":
		return []Variant{
			{ID: "ubuntu-arm64", Label: "CPU only", pattern: `bin-ubuntu-arm64\.tar\.gz$`},
			{ID: "ubuntu-vulkan-arm64", Label: "Vulkan", pattern: `bin-ubuntu-vulkan-arm64\.tar\.gz$`},
		}
	case "darwin/arm64":
		return []Variant{{ID: "macos-arm64", Label: "Apple Silicon (Metal)", pattern: `bin-macos-arm64\.tar\.gz$`}}
	case "darwin/amd64":
		return []Variant{{ID: "macos-x64", Label: "Intel Mac", pattern: `bin-macos-x64\.tar\.gz$`}}
	}
	return nil
}

// InstallState reports an engine install in progress.
type InstallState struct {
	Active  bool   `json:"active"`
	Variant string `json:"variant"`
	Stage   string `json:"stage"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Error   string `json:"error"`
}

// Runner is one llama-server process serving one model.
type Runner struct {
	ModelID  string    `json:"modelId"`
	Port     int       `json:"port"`
	Started  time.Time `json:"started"`
	LastUsed time.Time `json:"lastUsed"`
	// An embedding model (for knowledge bases and search) doesn't take a chat model's place:
	// one can stay loaded beside the chat models.
	Embedding bool `json:"embedding,omitempty"`
	cmd       *exec.Cmd
	exited    chan struct{}
	logs      *tail
	idle      time.Duration // this model's own unload time (0: the engine's; negative: never)
	// Context is how many tokens a conversation can hold, as the engine set it up (0: not known).
	Context int
	users   int // requests using it right now (see Use), so it isn't unloaded as idle
	// claimed is when a reply was last given this model, and is about to say so with Use.
	claimed time.Time
}

// Base is the runner's local URL.
func (r *Runner) Base() string { return "http://127.0.0.1:" + strconv.Itoa(r.Port) }

// Manager owns the engine install and running models.
type Manager struct {
	Dir         string        // where builds are unpacked
	ArchiveDir  string        // where downloads wait to be unpacked (in the temporary files folder)
	FixedBinary string        // set on Android, where the engine ships inside the app
	MaxLoaded   int           // how many models may stay loaded at once
	IdleTimeout time.Duration // unload a model after this long unused; 0 keeps it until CoffeeTalk closes
	// OnCrash hears about a loaded model's engine stopping by itself (for crash reports).
	OnCrash func(model string, err error, output string)
	// BeforeLoad gets other programs off the graphics card before a chat model loads (the picture
	// engine). It calls admitted once the model may use the card; until then FreeCard ignores it.
	BeforeLoad func(ctx context.Context, admitted func()) error
	// Drawing reports whether a picture is being made, which a load then waits for.
	Drawing func() bool
	st      *store.Store

	mu      sync.Mutex
	runners map[string]*Runner
	loading map[string]*loadCall
	queued  map[string]*queuedLoad // loads waiting for a reply that another model is writing
	install InstallState
}

// loadCall is a model being loaded. Everyone waiting for the same model shares it; it's
// cancelled when the last of them gives up (Stop), when the model is unloaded, or when another
// model needs its place.
type loadCall struct {
	done    chan struct{}
	r       *Runner
	err     error
	cancel  context.CancelCauseFunc
	waiters int
	replies int  // how many of the waiters are replies (see EnsureReply)
	embed   bool // an embedding model, which has its own place (see Runner.Embedding)
	pid     int  // its engine, once that's started
	// What the load is doing, for the screens (guarded by Manager.mu).
	name        string
	freeing     bool  // waiting for the models it replaces to close
	held        bool  // not on the graphics card yet: BeforeLoad hasn't let it in
	read, total int64 // bytes read so far and the size of the model's files (total 0: not known)
	started     time.Time
}

// queuedLoad is a load that can't start yet: its place is taken by a model that's writing a reply,
// or being loaded for one.
type queuedLoad struct {
	name    string
	since   time.Time
	waiters int
	replies int           // how many of the waiters are replies
	stop    chan struct{} // closed when the load is given up, after err is set
	err     error
}

// Loading describes a model being loaded, for the screens.
type Loading struct {
	ModelID string `json:"modelId"`
	Name    string `json:"name"`
	Freeing bool   `json:"freeing"` // waiting for other models to close first
	Picture bool   `json:"picture"` // waiting for a picture that's being made
	Waiting bool   `json:"waiting"` // waiting for a reply that another model is writing
	Percent int    `json:"percent"` // -1 when it isn't known
	Seconds int    `json:"seconds"`
}

func (m *Manager) infoOf(lc *loadCall, id string) Loading {
	l := lc.info(id)
	l.Picture = lc.held && m.Drawing != nil && m.Drawing()
	return l
}

func (q *queuedLoad) info(id string) Loading {
	return Loading{ModelID: id, Name: q.name, Waiting: true, Percent: -1, Seconds: int(time.Since(q.since).Seconds())}
}

func (lc *loadCall) info(id string) Loading {
	l := Loading{ModelID: id, Name: lc.name, Freeing: lc.freeing, Percent: -1, Seconds: int(time.Since(lc.started).Seconds())}
	if lc.total > 0 && lc.read > 0 && !lc.freeing {
		l.Percent = int(min(99, lc.read*100/lc.total))
	}
	return l
}

// Snapshot lists the loaded models and the loads in progress (cheaper than Status, which also
// looks up the engine and its graphics cards).
func (m *Manager) Snapshot() (loaded map[string]bool, loading map[string]Loading) {
	m.mu.Lock()
	defer m.mu.Unlock()
	loaded, loading = map[string]bool{}, map[string]Loading{}
	for id := range m.runners {
		loaded[id] = true
	}
	for id, lc := range m.loading {
		loading[id] = m.infoOf(lc, id)
	}
	for id, q := range m.queued {
		if _, ok := loading[id]; !ok {
			loading[id] = q.info(id)
		}
	}
	return loaded, loading
}

// LoadState reports whether a model is loading, and how far it has got.
func (m *Manager) LoadState(id string) (Loading, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if lc, ok := m.loading[id]; ok {
		return m.infoOf(lc, id), true
	}
	if q, ok := m.queued[id]; ok {
		return q.info(id), true
	}
	return Loading{}, false
}

// errSwitched and errUnloaded say why a load was given up.
var (
	errSwitched = errors.New("loading was stopped because another model was chosen")
	errUnloaded = errors.New("loading was stopped")
)

// New makes a manager and starts the idle unloader.
func New(dir, fixed string, st *store.Store) *Manager {
	// A model stays loaded until CoffeeTalk closes, so every question is answered straight away
	// (Settings → Engine can unload it after a while instead, to free the graphics card).
	m := &Manager{Dir: dir, FixedBinary: fixed, MaxLoaded: 1, st: st,
		runners: map[string]*Runner{}, loading: map[string]*loadCall{}}
	if n, err := strconv.Atoi(st.GetSetting("engine.maxLoaded", "1")); err == nil && n > 0 {
		m.MaxLoaded = n
	}
	if n, err := strconv.Atoi(st.GetSetting("engine.idleMinutes", "0")); err == nil && n > 0 {
		m.IdleTimeout = time.Duration(n) * time.Minute
	}
	go m.reaper()
	return m
}

// Idle is how long a model stays loaded unused (0: until CoffeeTalk closes).
func (m *Manager) Idle() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.IdleTimeout
}

// Binary returns the llama-server path, or "" if no engine is installed.
// Order: a fixed path (Android), one installed from Settings, then one shipped next to the program
// (the Windows installer and portable zip include the Vulkan build in an "engine" folder).
func (m *Manager) Binary() string {
	if m.FixedBinary != "" {
		return m.FixedBinary
	}
	if p := m.st.GetSetting("engine.path", ""); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, _ := shippedEngine(); p != "" {
		return p
	}
	return ""
}

// shippedEngine finds an engine folder next to the CoffeeTalk program, and its version label.
func shippedEngine() (path, version string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	dir := filepath.Join(filepath.Dir(exe), "engine")
	if _, err := os.Stat(dir); err != nil {
		return "", ""
	}
	p, err := findServer(dir)
	if err != nil {
		return "", ""
	}
	if b, err := os.ReadFile(filepath.Join(dir, "version.txt")); err == nil {
		version = strings.TrimSpace(string(b))
	}
	return p, version
}

// Status describes the engine for the Settings screen.
type Status struct {
	Installed bool         `json:"installed"`
	Bundled   bool         `json:"bundled"`
	Version   string       `json:"version"`
	Variant   string       `json:"variant"`
	Variants  []Variant    `json:"variants"`
	Install   InstallState `json:"install"`
	Running   []Runner     `json:"running"`
	Loading   []Loading    `json:"loading"`
	MaxLoaded int          `json:"maxLoaded"`
	IdleMins  int          `json:"idleMinutes"`
	Devices   []Device     `json:"devices"` // graphics cards the engine can use
	UsesDev   string       `json:"usesDevices"`
	// Checking: the engine is still being asked about graphics cards; Devices is the last answer.
	Checking bool `json:"checkingDevices"`
}

// Status returns the current engine status. It never waits for the engine: the app asks for it
// before it draws anything, and waking the graphics driver can take many seconds.
func (m *Manager) Status() Status {
	devs, _, checking := m.knownDevices() // not while holding the lock
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Status{Installed: m.Binary() != "", Bundled: m.FixedBinary != "", Version: m.st.GetSetting("engine.version", ""),
		Variant: m.st.GetSetting("engine.variant", ""), Variants: Variants(), Install: m.install,
		MaxLoaded: m.MaxLoaded, IdleMins: int(m.IdleTimeout / time.Minute), Devices: devs, UsesDev: pickDevices(devs), Checking: checking != nil}
	if s.Bundled {
		s.Version = "bundled"
	} else if s.Installed && m.st.GetSetting("engine.path", "") == "" {
		// Using the copy that came with the installer.
		_, v := shippedEngine()
		s.Version = strings.TrimSpace(v + " (included)")
		if s.Variant == "" && len(s.Variants) > 0 {
			s.Variant = s.Variants[0].ID
		}
	}
	for _, r := range m.runners {
		s.Running = append(s.Running, *r)
	}
	sort.Slice(s.Running, func(i, j int) bool { return s.Running[i].ModelID < s.Running[j].ModelID })
	for id, lc := range m.loading {
		s.Loading = append(s.Loading, m.infoOf(lc, id))
	}
	sort.Slice(s.Loading, func(i, j int) bool { return s.Loading[i].ModelID < s.Loading[j].ModelID })
	return s
}

// SetLimits changes how many models stay loaded and the idle timeout (0: keep them loaded until
// CoffeeTalk closes; below 0: leave it as it is).
func (m *Manager) SetLimits(maxLoaded, idleMinutes int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if maxLoaded > 0 {
		m.MaxLoaded = maxLoaded
		_ = m.st.SetSetting("engine.maxLoaded", strconv.Itoa(maxLoaded))
	}
	if idleMinutes >= 0 {
		m.IdleTimeout = time.Duration(idleMinutes) * time.Minute
		_ = m.st.SetSetting("engine.idleMinutes", strconv.Itoa(idleMinutes))
	}
}

// --- installing ---

type ghRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
		// Digest is "sha256:…", which GitHub works out for each file.
		Digest string `json:"digest"`
	} `json:"assets"`
}

// ReleaseAPI lists recent llama.cpp releases (a variable so tests can swap it).
// Not every release carries every build, so Install picks the newest one that has the chosen build.
var ReleaseAPI = "https://api.github.com/repos/ggml-org/llama.cpp/releases?per_page=30"

// Install downloads and unpacks the latest llama.cpp build for the chosen variant, in the background.
func (m *Manager) Install(variantID string) error {
	if m.FixedBinary != "" {
		return errors.New("this version of CoffeeTalk comes with its engine built in")
	}
	var v *Variant
	for _, x := range Variants() {
		if x.ID == variantID {
			x := x
			v = &x
		}
	}
	if v == nil {
		return fmt.Errorf("unknown engine type %q for this computer", variantID)
	}
	m.mu.Lock()
	if m.install.Active {
		m.mu.Unlock()
		return errors.New("an engine install is already running")
	}
	m.install = InstallState{Active: true, Variant: variantID, Stage: "Checking for the newest llama.cpp"}
	m.mu.Unlock()
	go func() {
		err := m.doInstall(*v)
		forgetEngineInfo()
		m.mu.Lock()
		m.install.Active = false
		if err != nil {
			m.install.Error = err.Error()
			m.install.Stage = "Failed"
		} else {
			m.install.Stage = "Installed"
		}
		m.mu.Unlock()
	}()
	return nil
}

func (m *Manager) setStage(stage string, done, total int64) {
	m.mu.Lock()
	m.install.Stage, m.install.Done, m.install.Total = stage, done, total
	m.mu.Unlock()
}

func (m *Manager) doInstall(v Variant) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ReleaseAPI, nil)
	req.Header.Set("User-Agent", download.UserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := download.Client.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach GitHub: %w", download.Reason(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("GitHub answered %s; try again in a few minutes", resp.Status)
	}
	var releases []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return err
	}
	var rel ghRelease
	find := func(pattern string) (name, url, sha string) {
		re := regexp.MustCompile(pattern)
		for _, a := range rel.Assets {
			if re.MatchString(a.Name) {
				return a.Name, a.URL, strings.TrimPrefix(a.Digest, "sha256:")
			}
		}
		return "", "", ""
	}
	var name, url, sha string
	for _, r := range releases {
		rel = r
		if name, url, sha = find(v.pattern); url != "" {
			break
		}
	}
	if url == "" {
		return fmt.Errorf("couldn't find a recent llama.cpp release with a %s build", v.Label)
	}
	target := filepath.Join(m.Dir, rel.TagName+"-"+v.ID)
	tmp := m.ArchiveDir
	if tmp == "" {
		tmp = filepath.Join(m.Dir, "downloads")
	}
	archive := filepath.Join(tmp, name)
	m.setStage("Downloading "+name, 0, 0)
	if err := download.File(ctx, url, archive, nil, func(d, t int64) { m.setStage("Downloading "+name, d, t) }); err != nil {
		return err
	}
	if err := download.Verify(archive, sha); err != nil {
		return err
	}
	// Unpacked beside its place first: installing the version that's already there again must not
	// take the working engine apart (on Windows its files are even locked while a model runs).
	staged := target + ".new"
	defer os.RemoveAll(staged)
	m.setStage("Unpacking", 0, 0)
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := download.Extract(archive, staged); err != nil {
		return err
	}
	_ = os.Remove(archive)
	bin, err := findServer(staged)
	if err != nil {
		return err
	}
	if v.cudart != "" {
		if cname, curl, csha := find(v.cudart); curl != "" {
			carch := filepath.Join(tmp, cname)
			m.setStage("Downloading NVIDIA runtime", 0, 0)
			if err := download.File(ctx, curl, carch, nil, func(d, t int64) { m.setStage("Downloading NVIDIA runtime", d, t) }); err != nil {
				return err
			}
			if err := download.Verify(carch, csha); err != nil {
				return err
			}
			if err := download.Extract(carch, filepath.Dir(bin)); err != nil {
				return err
			}
			_ = os.Remove(carch)
		}
	}
	_ = os.Chmod(bin, 0o755)
	inside, err := filepath.Rel(staged, bin)
	if err != nil {
		return err
	}
	m.stopAllAndWait(20 * time.Second) // they hold the old files open on Windows
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("couldn't replace the engine: %w", err)
	}
	if err := os.Rename(staged, target); err != nil {
		return fmt.Errorf("couldn't put the engine in place: %w", err)
	}
	old := m.st.GetSetting("engine.dir", "")
	for _, kv := range [][2]string{{"engine.path", filepath.Join(target, inside)}, {"engine.dir", target},
		{"engine.version", rel.TagName}, {"engine.variant", v.ID}} {
		if err := m.st.SetSetting(kv[0], kv[1]); err != nil {
			return fmt.Errorf("couldn't save the engine's place: %w", err)
		}
	}
	if old != "" && old != target && strings.HasPrefix(old, m.Dir+string(filepath.Separator)) {
		_ = os.RemoveAll(old)
	}
	return nil
}

func findServer(dir string) (string, error) {
	want := "llama-server"
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	var found string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == want && found == "" {
			found = p
		}
		return nil
	})
	if found == "" {
		return "", errors.New("the download didn't contain llama-server")
	}
	return found, nil
}

// --- running models ---

// ModelSettings are per-model engine options.
type ModelSettings struct {
	Context   int    `json:"ctx"`       // 0 = let llama.cpp fit it to memory
	GPULayers string `json:"gpuLayers"` // "", "auto", "all" or a number
	Parallel  int    `json:"parallel"`
	ExtraArgs string `json:"extraArgs"`
	// Like LM Studio's advanced options:
	FlashAttn string `json:"flashAttn"` // "", "on" or "off"
	CacheType string `json:"cacheType"` // "", "q8_0" or "q4_0": smaller conversation memory, so more fits
	KeepInRAM bool   `json:"keepInRam"` // lock the model in memory so Windows never pages it out
	Draft     string `json:"draft"`     // a small model of the same family that drafts words (speculative decoding)
	Embedding bool   `json:"embedding"` // an embedding model, for search and document apps
	// More of LM Studio's load options:
	Threads      int     `json:"threads,omitempty"`      // processor threads (0: the engine decides)
	Batch        int     `json:"batch,omitempty"`        // words read at once while reading a question
	RopeBase     float64 `json:"ropeBase,omitempty"`     // RoPE frequency base (stretches the context)
	RopeScale    float64 `json:"ropeScale,omitempty"`    // RoPE frequency scale
	CPUMoE       int     `json:"cpuMoe,omitempty"`       // mixture-of-experts layers kept on the processor (-1: all)
	NoKVOffload  bool    `json:"noKvOffload,omitempty"`  // keep the conversation memory in computer memory
	NoMmap       bool    `json:"noMmap,omitempty"`       // read the whole file in instead of mapping it
	ContextShift bool    `json:"contextShift,omitempty"` // when the conversation is full, drop the oldest words
	ChatTemplate string  `json:"chatTemplate,omitempty"` // a Jinja template to use instead of the model's own
	// IdleMinutes unloads this model after so long unused: 0 follows Settings → Engine, -1 never.
	IdleMinutes int `json:"idleMinutes,omitempty"`
	// How the model replies in CoffeeTalk's chats when the chat doesn't say otherwise. These go
	// with each question, so changing them doesn't reload the model.
	Prompt string         `json:"prompt,omitempty"` // instructions (system prompt)
	Reply  map[string]any `json:"reply,omitempty"`  // like a chat's options: temperature, thinking...
}

// SameLoad reports whether both settings start the engine the same way, so a loaded model can
// stay loaded when its settings change from one to the other.
func (s ModelSettings) SameLoad(o ModelSettings) bool {
	s.Prompt, s.Reply, o.Prompt, o.Reply = "", nil, "", nil
	return reflect.DeepEqual(s, o)
}

// tuningArgs turns the extra load options into llama-server flags, leaving out any the person
// already gave under "Extra llama.cpp options".
func tuningArgs(set ModelSettings, extra []string, templateFile string) []string {
	var args []string
	add := func(on bool, flags []string, names ...string) {
		if on && !hasFlag(extra, names...) {
			args = append(args, flags...)
		}
	}
	add(set.Threads > 0, []string{"-t", strconv.Itoa(set.Threads)}, "-t", "--threads")
	add(set.Batch > 0, []string{"-b", strconv.Itoa(set.Batch)}, "-b", "--batch-size")
	add(set.RopeBase > 0, []string{"--rope-freq-base", strconv.FormatFloat(set.RopeBase, 'f', -1, 64)}, "--rope-freq-base")
	add(set.RopeScale > 0, []string{"--rope-freq-scale", strconv.FormatFloat(set.RopeScale, 'f', -1, 64)}, "--rope-freq-scale")
	add(set.CPUMoE < 0, []string{"--cpu-moe"}, "--cpu-moe", "-cmoe", "--n-cpu-moe", "-ncmoe")
	add(set.CPUMoE > 0, []string{"--n-cpu-moe", strconv.Itoa(set.CPUMoE)}, "--cpu-moe", "-cmoe", "--n-cpu-moe", "-ncmoe")
	add(set.NoKVOffload, []string{"-nkvo"}, "-nkvo", "--no-kv-offload")
	add(set.ContextShift, []string{"--context-shift"}, "--context-shift", "--no-context-shift")
	add(templateFile != "", []string{"--chat-template-file", templateFile}, "--chat-template", "--chat-template-file")
	return args
}

// ParseSettings reads a model's settings JSON.
func ParseSettings(js string) ModelSettings {
	var s ModelSettings
	_ = json.Unmarshal([]byte(js), &s)
	return s
}

// Ensure returns the running engine for a model, loading it first if needed. It never closes a model
// that's writing a reply, nor stops one being loaded for a reply: it waits for them instead.
func (m *Manager) Ensure(ctx context.Context, model *store.Model) (*Runner, error) {
	return m.ensure(ctx, model, false)
}

// EnsureReply is Ensure for a reply. Choosing another model meanwhile (the Load button, a message in
// another chat) waits for the reply, instead of taking the model away from it. Call Use straight after.
func (m *Manager) EnsureReply(ctx context.Context, model *store.Model) (*Runner, error) {
	return m.ensure(ctx, model, true)
}

func (m *Manager) ensure(ctx context.Context, model *store.Model, reply bool) (*Runner, error) {
	embed := ParseSettings(model.Settings).Embedding
	// Chat models and embedding models each have their own places: looking something up in a
	// knowledge base mustn't push the chat model out (it would reload for every question).
	var q *queuedLoad
	var gone []<-chan struct{}
	m.mu.Lock()
	for {
		if r, ok := m.runners[model.ID]; ok {
			r.LastUsed = time.Now()
			if reply {
				r.claimed = time.Now()
			}
			m.unqueue(model.ID, q, reply)
			m.mu.Unlock()
			return r, nil
		}
		lc, ok := m.loading[model.ID]
		if ok && lc.waiters == 0 {
			// Everyone gave up on this load a moment ago, so it's stopping: start afresh once it has,
			// instead of being told it was stopped.
			gone = append(gone, lc.done)
			delete(m.loading, model.ID)
			ok = false
		}
		if ok || m.canMakeRoom(embed) {
			break
		}
		if q == nil {
			q = m.queue(model, reply)
		}
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			m.mu.Lock()
			m.unqueue(model.ID, q, reply)
			m.mu.Unlock()
			return nil, ctx.Err()
		case <-q.stop:
			return nil, q.err
		case <-time.After(200 * time.Millisecond):
		}
		m.mu.Lock()
		select {
		case <-q.stop: // given up just now
			m.mu.Unlock()
			return nil, q.err
		default:
		}
	}
	m.unqueue(model.ID, q, reply)
	lc, ok := m.loading[model.ID]
	if !ok {
		lctx, cancel := context.WithCancelCause(context.Background())
		lc = &loadCall{done: make(chan struct{}), cancel: cancel, name: model.Name, started: time.Now(), embed: embed}
		lc.held = m.BeforeLoad != nil && !embed // embedding models run on the processor
		m.loading[model.ID] = lc
		// Make room. Models still loading count too: switching models while one is loading
		// used to start a second engine beside the first, and both crawled for want of memory.
		for m.countLoaded(embed) > m.places(embed) {
			if other := m.otherLoad(model.ID, embed); other != nil {
				other.cancel(errSwitched)
				gone = append(gone, other.done)
				delete(m.loading, m.loadingID(other))
				continue
			}
			var oldest *Runner
			for _, r := range m.runners {
				if r.Embedding == embed && !r.busy() && (oldest == nil || r.LastUsed.Before(oldest.LastUsed)) {
					oldest = r
				}
			}
			if oldest == nil {
				break
			}
			gone = append(gone, oldest.exited)
			m.stopLocked(oldest.ModelID)
		}
		lc.freeing = len(gone) > 0
		go m.load(lctx, model, lc, gone)
	}
	lc.waiters++
	if reply {
		lc.replies++
	}
	m.mu.Unlock()

	select {
	case <-lc.done:
		return lc.r, lc.err
	case <-ctx.Done():
		m.mu.Lock()
		lc.waiters--
		if reply {
			lc.replies--
		}
		if lc.waiters == 0 {
			lc.cancel(errUnloaded)
		}
		m.mu.Unlock()
		return nil, ctx.Err()
	}
}

// busy reports whether a model is needed for a reply right now. Call with Manager.mu held.
func (r *Runner) busy() bool { return r.users > 0 || time.Since(r.claimed) < time.Second }

// places is how many chat models (or embedding models) may be loaded at once.
func (m *Manager) places(embed bool) int {
	if embed {
		return 1
	}
	return m.MaxLoaded
}

// canMakeRoom reports whether one more model fits in without disturbing a reply. Call with m.mu held.
func (m *Manager) canMakeRoom(embed bool) bool {
	over := m.countLoaded(embed) + 1 - m.places(embed)
	for _, r := range m.runners {
		if r.Embedding == embed && !r.busy() {
			over--
		}
	}
	for _, lc := range m.loading {
		if lc.embed == embed && lc.replies == 0 {
			over--
		}
	}
	return over <= 0
}

// queue notes that a model waits for its place. Of the models chosen with a Load button, only the
// newest goes on waiting. Call with m.mu held.
func (m *Manager) queue(model *store.Model, reply bool) *queuedLoad {
	if !reply {
		for id, other := range m.queued {
			if id != model.ID && other.replies == 0 {
				m.dropQueued(id, errSwitched)
			}
		}
	}
	q := m.queued[model.ID]
	if q == nil {
		q = &queuedLoad{name: model.Name, since: time.Now(), stop: make(chan struct{})}
		if m.queued == nil {
			m.queued = map[string]*queuedLoad{}
		}
		m.queued[model.ID] = q
	}
	q.waiters++
	if reply {
		q.replies++
	}
	return q
}

// unqueue takes one waiter off a queued load (q nil: it never had to wait). Call with m.mu held.
func (m *Manager) unqueue(id string, q *queuedLoad, reply bool) {
	if q == nil {
		return
	}
	q.waiters--
	if reply {
		q.replies--
	}
	if q.waiters == 0 && m.queued[id] == q {
		delete(m.queued, id)
	}
}

// dropQueued gives up a queued load, for everyone waiting for it. Call with m.mu held.
func (m *Manager) dropQueued(id string, why error) {
	if q := m.queued[id]; q != nil {
		q.err = why
		close(q.stop)
		delete(m.queued, id)
	}
}

// countLoaded is how many chat models (or embedding models) are loaded or loading. Call with
// m.mu held.
func (m *Manager) countLoaded(embed bool) int {
	n := 0
	for _, r := range m.runners {
		if r.Embedding == embed {
			n++
		}
	}
	for _, lc := range m.loading {
		if lc.embed == embed {
			n++
		}
	}
	return n
}

// otherLoad is a load in progress for a model other than id of the same kind (chat or
// embedding), which no reply waits for, or nil. Call with m.mu held.
func (m *Manager) otherLoad(id string, embed bool) *loadCall {
	for oid, lc := range m.loading {
		if oid != id && lc.embed == embed && lc.replies == 0 {
			return lc
		}
	}
	return nil
}

// loadingID is the model a load in progress is for. Call with m.mu held.
func (m *Manager) loadingID(lc *loadCall) string {
	for id, x := range m.loading {
		if x == lc {
			return id
		}
	}
	return ""
}

// load starts the engine for a model once the models it replaces have let go of their memory.
func (m *Manager) load(ctx context.Context, model *store.Model, lc *loadCall, gone []<-chan struct{}) {
	// A big model on a slow disk takes minutes: the computer mustn't go to sleep halfway.
	defer proc.StayAwake()()
	// Wait for the models it replaces to close, so the new one sees the memory they free when it
	// decides how much fits on the graphics card. Starting it while the old one still holds its
	// memory pushed both out to disk, and the switch crawled for many minutes. A big model can
	// take a while to let go of its memory, especially on Windows, so this waits up to a minute.
	wait := time.After(FreeWait)
	for _, ch := range gone {
		select {
		case <-ch:
		case <-wait:
		case <-ctx.Done():
		}
	}
	m.mu.Lock()
	lc.freeing = false
	held := lc.held
	m.mu.Unlock()
	var r *Runner
	err := context.Cause(ctx)
	if err == nil && held {
		err = m.BeforeLoad(ctx, func() {
			m.mu.Lock()
			lc.held = false
			m.mu.Unlock()
		})
	}
	if err == nil {
		r, err = m.start(ctx, model, lc)
	}
	m.mu.Lock()
	if m.loading[model.ID] == lc {
		delete(m.loading, model.ID)
	}
	if err == nil && ctx.Err() != nil { // stopped just as it finished loading
		err = context.Cause(ctx)
		_ = r.cmd.Process.Kill()
		r = nil
	}
	if err == nil {
		r.LastUsed = time.Now()
		if lc.replies > 0 {
			r.claimed = time.Now()
		}
		m.runners[model.ID] = r
	}
	m.mu.Unlock()
	lc.r, lc.err = r, err
	close(lc.done)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// FreeWait is how long a load waits for the models it replaces to close; StallTime is how long
// a load may go without reading anything or writing any output before it counts as stuck.
// (Variables so tests can shorten them.)
var (
	FreeWait  = time.Minute
	StallTime = 5 * time.Minute
)

// fileSize is the size of a file, or 0.
func fileSize(p string) int64 {
	if fi, err := os.Stat(p); err == nil {
		return fi.Size()
	}
	return 0
}

// start runs the engine for a model on the right graphics cards. The cards CoffeeTalk saw last
// time are used without waiting for the engine to list them again; if it turns out meanwhile that
// they changed, the model is started again on the right ones.
func (m *Manager) start(ctx context.Context, model *store.Model, lc *loadCall) (*Runner, error) {
	if m.FixedBinary != "" || hasDevice(SplitArgs(ParseSettings(model.Settings).ExtraArgs)) {
		return m.startOn(ctx, model, lc, "")
	}
	list, known, checking := m.knownDevices()
	if !known && checking != nil {
		checking.wait(ctx)
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		list, _, checking = m.knownDevices()
	}
	dev := pickDevices(list)
	r, err := m.startOn(ctx, model, lc, dev)
	if checking == nil || ctx.Err() != nil {
		return r, err
	}
	if err != nil {
		checking.wait(ctx) // perhaps it failed because a card is gone
	}
	if ctx.Err() != nil || !checking.finished() || checking.err != nil || pickDevices(checking.list) == dev {
		return r, err
	}
	if r != nil {
		_ = r.cmd.Process.Kill()
		select {
		case <-r.exited:
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
	return m.startOn(ctx, model, lc, pickDevices(checking.list))
}

// startOn runs the engine for a model on the given devices ("": the engine decides).
func (m *Manager) startOn(ctx context.Context, model *store.Model, lc *loadCall, dev string) (*Runner, error) {
	bin := m.Binary()
	if bin == "" {
		return nil, errors.New("no engine installed yet: open Settings → Engine and install one")
	}
	if _, err := os.Stat(model.Path); err != nil {
		return nil, fmt.Errorf("the model file is missing: %s", model.Path)
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	set := ParseSettings(model.Settings)
	// --jinja uses each model's own chat template, which is what makes tool calling (MCP) work.
	args := []string{"-m", model.Path, "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--alias", model.ID, "--no-webui", "--jinja"}
	if model.MMProj != "" {
		args = append(args, "--mmproj", model.MMProj)
	}
	if set.Context > 0 {
		args = append(args, "-c", strconv.Itoa(set.Context))
	}
	if set.GPULayers != "" {
		args = append(args, "-ngl", set.GPULayers)
	} else if set.Embedding && m.FixedBinary == "" {
		// Embedding models are small and quick on the processor, and kept off the graphics card
		// they never crowd out the chat model loaded beside them.
		args = append(args, "-ngl", "0")
	}
	if set.Parallel > 0 {
		args = append(args, "-np", strconv.Itoa(set.Parallel))
	}
	if set.FlashAttn == "on" || set.FlashAttn == "off" {
		args = append(args, "-fa", set.FlashAttn)
	}
	args = append(args, cacheArgs(set)...)
	if set.Embedding {
		args = append(args, "--embeddings")
	}
	extra := SplitArgs(set.ExtraArgs)
	if set.Embedding && !hasFlag(extra, "-ub", "--ubatch-size") {
		// A passage has to fit in one batch to be embedded; the usual 512 tokens is too few for
		// a long paragraph in some languages.
		args = append(args, "-b", "2048", "-ub", "2048")
	}
	total := fileSize(model.Path) + fileSize(model.MMProj)
	if set.Draft != "" && set.Draft != model.ID && m.st != nil {
		if d, err := m.st.GetModel(set.Draft); err == nil {
			if _, err := os.Stat(d.Path); err == nil {
				args = append(args, "-md", d.Path, "-ngld", "99")
				total += fileSize(d.Path)
			}
		}
	}
	tmpl := ""
	if strings.TrimSpace(set.ChatTemplate) != "" {
		tmpl = filepath.Join(m.Dir, "templates", model.ID+".jinja")
		if err := os.MkdirAll(filepath.Dir(tmpl), 0o755); err == nil {
			if os.WriteFile(tmpl, []byte(set.ChatTemplate), 0o644) != nil {
				tmpl = ""
			}
		} else {
			tmpl = ""
		}
	}
	args = append(args, tuningArgs(set, extra, tmpl)...)
	args = append(args, extra...)
	if dev != "" {
		args = append(args, "-dev", dev)
		if set.Draft != "" {
			args = append(args, "-devd", dev)
		}
	}
	// The engine built into the Android app is a llama.cpp with -lm (android/native/versions.env).
	bundled := m.FixedBinary != ""
	args = append(args, loadArgs(set, extra, bundled, bundled || m.supportsLoadMode(bin))...)
	cmd := exec.Command(bin, args...)
	cmd.Dir = filepath.Dir(bin)
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Dir(bin))
	proc.HideWindow(cmd)
	logs := newTail(60)
	cmd.Stdout = logs
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("couldn't start the engine: %w", err)
	}
	proc.NoThrottle(cmd.Process.Pid) // full speed even with CoffeeTalk minimized
	if lc != nil {
		m.mu.Lock()
		lc.pid = cmd.Process.Pid
		m.mu.Unlock()
	}
	r := &Runner{ModelID: model.ID, Port: port, Started: time.Now(), LastUsed: time.Now(), Embedding: set.Embedding, cmd: cmd, exited: make(chan struct{}), logs: logs,
		idle: time.Duration(set.IdleMinutes) * time.Minute}
	go func() {
		werr := cmd.Wait()
		close(r.exited)
		m.mu.Lock()
		crashed := false
		if cur, ok := m.runners[model.ID]; ok && cur == r {
			// Still listed as running, so nobody stopped it: it crashed.
			delete(m.runners, model.ID)
			crashed = true
		}
		m.mu.Unlock()
		if crashed && m.OnCrash != nil {
			m.OnCrash(model.Name, werr, logs.String())
		}
	}()
	// Wait until the model is loaded and the server answers /health with 200. A big model on a
	// slow disk can take a long time, so there's no fixed limit as long as the engine keeps
	// reading the file or writing output; when it does neither for StallTime it's stuck.
	client := &http.Client{Timeout: 3 * time.Second}
	var lastRead, lastOut int64 = -1, -1
	lastChange := time.Now()
	for {
		select {
		case <-r.exited:
			return nil, fmt.Errorf("the engine stopped while loading %s. Last output:\n%s", model.Name, logs.String())
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return nil, context.Cause(ctx)
		case <-time.After(400 * time.Millisecond):
		}
		read, _ := proc.ReadBytes(cmd.Process.Pid)
		if out := logs.Written(); read != lastRead || out != lastOut {
			lastRead, lastOut, lastChange = read, out, time.Now()
		} else if time.Since(lastChange) > StallTime {
			_ = cmd.Process.Kill()
			return nil, fmt.Errorf("the engine got stuck loading %s: nothing happened for %d minutes. Last output:\n%s",
				model.Name, int(StallTime/time.Minute), logs.String())
		}
		if lc != nil {
			m.mu.Lock()
			lc.read, lc.total = read, total
			m.mu.Unlock()
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.Base()+"/health", nil)
		resp, err := client.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 200 {
				r.Context = readContext(ctx, client, r.Base())
				return r, nil
			}
		}
	}
}

// Touch marks a model as just used.
func (m *Manager) Touch(id string) {
	m.mu.Lock()
	if r, ok := m.runners[id]; ok {
		r.LastUsed = time.Now()
	}
	m.mu.Unlock()
}

// Use marks a loaded model as busy until the function it returns is called. The idle timer leaves
// the model alone meanwhile: reading a long question can take many minutes before the first word.
func (m *Manager) Use(r *Runner) (done func()) {
	m.mu.Lock()
	r.users++
	r.claimed = time.Time{}
	r.LastUsed = time.Now()
	m.mu.Unlock()
	return sync.OnceFunc(func() {
		m.mu.Lock()
		r.users--
		r.LastUsed = time.Now()
		m.mu.Unlock()
	})
}

// StopUnused unloads a model unless a request is using it (another program's "keep_alive": 0
// mustn't cut off someone's reply).
func (m *Manager) StopUnused(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.runners[id]; ok && r.users == 0 {
		m.stopLocked(id)
	}
}

// Stop unloads one model, or stops loading it.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	m.stopLocked(id)
	m.dropQueued(id, errUnloaded)
	if lc, ok := m.loading[id]; ok {
		lc.cancel(errUnloaded)
		delete(m.loading, id)
	}
	m.mu.Unlock()
}

func (m *Manager) stopLocked(id string) {
	r, ok := m.runners[id]
	if !ok {
		return
	}
	delete(m.runners, id)
	if r.cmd.Process != nil {
		_ = r.cmd.Process.Kill()
	}
}

// StopAll unloads every model (used on exit and engine changes).
func (m *Manager) StopAll() {
	m.mu.Lock()
	for id := range m.runners {
		m.stopLocked(id)
	}
	for id := range m.queued {
		m.dropQueued(id, errUnloaded)
	}
	for id, lc := range m.loading {
		lc.cancel(errUnloaded)
		delete(m.loading, id)
	}
	m.mu.Unlock()
}

// stopAllAndWait is StopAll, waiting (up to limit) for the engines to be gone.
func (m *Manager) stopAllAndWait(limit time.Duration) {
	m.mu.Lock()
	var gone []<-chan struct{}
	for _, r := range m.runners {
		gone = append(gone, r.exited)
	}
	for _, lc := range m.loading {
		gone = append(gone, lc.done)
	}
	m.mu.Unlock()
	m.StopAll()
	wait := time.After(limit)
	for _, ch := range gone {
		select {
		case <-ch:
		case <-wait:
			return
		}
	}
}

// FreeCard unloads the chat models so something else can use the graphics card. It waits for
// answers being written and models being loaded, so nobody's reply is cut off.
func (m *Manager) FreeCard(ctx context.Context) error {
	for {
		m.mu.Lock()
		busy := false
		var gone []<-chan struct{}
		for _, lc := range m.loading {
			busy = busy || !lc.embed && !lc.held
		}
		for _, r := range m.runners {
			// Just loaded or asked for counts as in use: a reply is about to start on it.
			busy = busy || !r.Embedding && (r.busy() || time.Since(r.LastUsed) < time.Second)
		}
		if !busy {
			for id, r := range m.runners {
				if !r.Embedding {
					gone = append(gone, r.exited)
					m.stopLocked(id)
				}
			}
		}
		m.mu.Unlock()
		if !busy {
			wait := time.After(FreeWait)
			for _, ch := range gone {
				select {
				case <-ch:
				case <-wait:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Logs returns recent engine output for a loaded model.
func (m *Manager) Logs(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.runners[id]; ok {
		return r.logs.String()
	}
	return ""
}

func (m *Manager) reaper() {
	for range time.Tick(30 * time.Second) {
		m.unloadIdle()
	}
}

// unloadIdle unloads the models nobody has used for a while.
func (m *Manager) unloadIdle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.runners {
		// A model's own setting wins over Settings → Engine (negative: never unload it).
		limit := m.IdleTimeout
		if r.idle != 0 {
			limit = r.idle
		}
		if limit > 0 && r.users == 0 && time.Since(r.LastUsed) > limit {
			m.stopLocked(id)
		}
	}
}

// SplitArgs splits a command line on spaces, keeping "quoted parts" together.
func SplitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQ := rune(0)
	for _, r := range s {
		switch {
		case inQ != 0 && r == inQ:
			inQ = 0
		case inQ == 0 && (r == '"' || r == '\''):
			inQ = r
		case inQ == 0 && (r == ' ' || r == '\t' || r == '\n'):
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// tail keeps the last n lines of output.
type tail struct {
	mu      sync.Mutex
	lines   []string
	n       int
	part    string
	written int64
}

// Written is how many bytes of output there have been in all.
func (t *tail) Written() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.written
}

func newTail(n int) *tail { return &tail{n: n} }

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.written += int64(len(p))
	sc := bufio.NewScanner(strings.NewReader(t.part + string(p)))
	t.part = ""
	var lines []string
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(p) > 0 && p[len(p)-1] != '\n' && len(lines) > 0 {
		t.part = lines[len(lines)-1]
		lines = lines[:len(lines)-1]
	}
	t.lines = append(t.lines, lines...)
	if len(t.lines) > t.n {
		t.lines = t.lines[len(t.lines)-t.n:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Join(append(append([]string{}, t.lines...), t.part), "\n")
}

// loadArgs says how llama-server reads the model file. lm is whether the engine has -lm
// (--load-mode, in llama.cpp since July 2026; September 2026 removed the older --no-mmap and
// --mlock it replaces). bundled is the engine built into the Android app.
func loadArgs(set ModelSettings, extra []string, bundled, lm bool) []string {
	if hasLoadMode(extra) {
		return nil // options typed under "Extra llama.cpp options" win
	}
	if !lm {
		if set.KeepInRAM {
			return []string{"--mlock"}
		}
		if set.NoMmap {
			return []string{"--no-mmap"}
		}
		return nil
	}
	switch {
	case set.KeepInRAM:
		return []string{"-lm", "mlock"}
	// Read the model file straight through instead of memory-mapping it. Mapping pages it in
	// piece by piece in a scattered order, which on a spinning disk crawls along at a few MB/s:
	// a 15 GB model then takes the best part of an hour to load. Plain reads take minutes.
	// (Not on Android unless asked, where mapping keeps memory use down.)
	case !bundled || set.NoMmap:
		return []string{"-lm", "none"}
	}
	return nil
}

// hasLoadMode reports whether a model's own engine options already say how to load it.
func hasLoadMode(args []string) bool {
	for _, a := range args {
		switch strings.SplitN(a, "=", 2)[0] {
		case "-lm", "--load-mode", "--mmap", "--no-mmap", "--mlock", "-dio", "--direct-io", "--no-direct-io":
			return true
		}
	}
	return false
}

// cacheArgs makes the conversation memory (KV cache) smaller when asked. A quantized V cache
// needs flash attention ("auto" turns it on where it can); with flash attention off, only the
// K cache can be made smaller.
func cacheArgs(set ModelSettings) []string {
	if set.CacheType != "q8_0" && set.CacheType != "q4_0" {
		return nil
	}
	if set.FlashAttn == "off" {
		return []string{"-ctk", set.CacheType}
	}
	return []string{"-ctk", set.CacheType, "-ctv", set.CacheType}
}

var (
	loadModeSeen sync.Map   // engineKey → whether it knows -lm
	loadModeMu   sync.Mutex // one question at a time; whoever comes second finds the answer
)

// supportsLoadMode reports whether the engine has the -lm/--load-mode option (newer builds). It's
// asked once per engine, and the answer kept between runs.
func (m *Manager) supportsLoadMode(bin string) bool {
	loadModeMu.Lock()
	defer loadModeMu.Unlock()
	key := engineKey(bin)
	if v, ok := loadModeSeen.Load(key); ok {
		return v.(bool)
	}
	if v, ok := savedFor[bool](m, savedLoadModeKey, key); ok {
		loadModeSeen.Store(key, v)
		return v
	}
	// A time limit, because this runs on the way to loading a model: an engine that hangs here
	// (a graphics driver stuck after the last model was closed) mustn't hang the load with it.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--help")
	cmd.Dir = filepath.Dir(bin)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	ok := strings.Contains(string(out), "--load-mode")
	loadModeSeen.Store(key, ok)
	if ok || err == nil { // an engine that hung or crashed is asked again next time
		saveFor(m, savedLoadModeKey, key, ok)
	}
	return ok
}

// hasFlag reports whether args set any of the given flags.
func hasFlag(args []string, names ...string) bool {
	for _, a := range args {
		f := strings.SplitN(a, "=", 2)[0]
		for _, n := range names {
			if f == n {
				return true
			}
		}
	}
	return false
}
