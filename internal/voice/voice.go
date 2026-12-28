// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package voice turns speech into text privately, with whisper.cpp running on this machine.
// Like the chat engine, it runs whisper-server listening only on 127.0.0.1, starts it when
// someone talks, and stops it after a while unused.
package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Model is a Whisper speech-recognition model.
type Model struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	File   string `json:"file"`
	SizeMB int    `json:"sizeMB"`
	Multi  bool   `json:"multilingual"`
	About  string `json:"about"`
}

// Models are the Whisper models offered (from huggingface.co/ggerganov/whisper.cpp, MIT license).
var Models = []Model{
	{"tiny.en", "Tiny (English)", "ggml-tiny.en-q8_0.bin", 44, false, "Fastest, least accurate. For older phones."},
	{"base.en", "Base (English)", "ggml-base.en-q8_0.bin", 82, false, "Quick and good. Best choice on phones."},
	{"small.en", "Small (English)", "ggml-small.en-q8_0.bin", 264, false, "More accurate. Best choice on a desktop."},
	{"small", "Small (many languages)", "ggml-small-q8_0.bin", 264, true, "Also understands Norwegian, Spanish and about 95 other languages."},
	{"turbo", "Large v3 Turbo (many languages)", "ggml-large-v3-turbo-q5_0.bin", 574, true, "Most accurate. Slower without a fast processor."},
}

// FindModel looks up a model by ID.
func FindModel(id string) (Model, bool) {
	for _, m := range Models {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// HFBase is where models download from (a variable so tests can swap it).
var HFBase = "https://huggingface.co"

// ReleaseAPI lists whisper.cpp releases, for installing the engine on Windows.
var ReleaseAPI = "https://api.github.com/repos/ggml-org/whisper.cpp/releases?per_page=20"

// Progress is a download or install in progress.
type Progress struct {
	Active bool   `json:"active"`
	What   string `json:"what"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	Error  string `json:"error"`
}

// Manager owns the whisper-server process and voice models.
type Manager struct {
	Dir         string // data folder for voice models and engine
	ArchiveDir  string // where downloads wait to be unpacked (in the temporary files folder)
	FixedBinary string // Android ships whisper-server inside the app
	Mobile      bool
	st          *store.Store

	mu       sync.Mutex
	cmd      *exec.Cmd
	port     int
	running  string // model file being served
	lastUsed time.Time
	exited   chan struct{}
	progress Progress
	busy     sync.Mutex // one transcription at a time keeps the processor free for chat
}

// New makes a voice manager and starts its idle timer.
func New(dir, fixed string, mobile bool, st *store.Store) *Manager {
	m := &Manager{Dir: dir, FixedBinary: fixed, Mobile: mobile, st: st}
	go func() {
		for range time.Tick(time.Minute) {
			m.mu.Lock()
			// Not in the middle of something: a slow phone can take that long over one piece.
			if m.cmd != nil && time.Since(m.lastUsed) > 10*time.Minute && m.busy.TryLock() {
				m.stopLocked()
				m.busy.Unlock()
			}
			m.mu.Unlock()
		}
	}()
	return m
}

func (m *Manager) modelsDir() string { return filepath.Join(m.Dir, "voice-models") }

func exeName() string {
	if runtime.GOOS == "windows" {
		return "whisper-server.exe"
	}
	return "whisper-server"
}

func findIn(dir string) string {
	var found string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == exeName() && found == "" {
			found = p
		}
		return nil
	})
	return found
}

// Binary returns the whisper-server path, or "" if none is available.
func (m *Manager) Binary() string {
	if m.FixedBinary != "" {
		if _, err := os.Stat(m.FixedBinary); err == nil {
			return m.FixedBinary
		}
		return ""
	}
	if p := m.st.GetSetting("voice.enginePath", ""); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if exe, err := os.Executable(); err == nil {
		if p := findIn(filepath.Join(filepath.Dir(exe), "whisper")); p != "" {
			return p
		}
	}
	if p, err := exec.LookPath("whisper-server"); err == nil {
		return p
	}
	return ""
}

// ModelID returns the chosen model, defaulting by device.
func (m *Manager) ModelID() string {
	def := "small.en"
	if m.Mobile {
		def = "base.en"
	}
	return m.st.GetSetting("voice.model", def)
}

// Language returns the spoken-language setting ("en", "no", "es" or "auto").
func (m *Manager) Language() string { return m.st.GetSetting("voice.language", "en") }

func (m *Manager) modelPath(md Model) string { return filepath.Join(m.modelsDir(), md.File) }

func (m *Manager) installed(md Model) bool {
	st, err := os.Stat(m.modelPath(md))
	return err == nil && st.Size() > 1<<20
}

// Status is shown in Settings → Voice.
type Status struct {
	Engine     bool        `json:"engine"`
	Bundled    bool        `json:"bundled"`
	CanInstall bool        `json:"canInstall"`
	Model      string      `json:"model"`
	Language   string      `json:"language"`
	Ready      bool        `json:"ready"`
	Models     []ModelView `json:"models"`
	Progress   Progress    `json:"progress"`
	Running    bool        `json:"running"`
}

// ModelView is a model plus whether it's downloaded.
type ModelView struct {
	Model
	Installed bool `json:"installed"`
}

// Status describes voice support.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Status{Engine: m.Binary() != "", Bundled: m.FixedBinary != "", CanInstall: m.FixedBinary == "" && runtime.GOOS == "windows",
		Model: m.ModelID(), Language: m.Language(), Progress: m.progress, Running: m.cmd != nil}
	for _, md := range Models {
		v := ModelView{Model: md, Installed: m.installed(md)}
		if md.ID == s.Model && v.Installed && s.Engine {
			s.Ready = true
		}
		s.Models = append(s.Models, v)
	}
	return s
}

// SetModel chooses the model and language.
func (m *Manager) SetModel(id, lang string) error {
	if id != "" {
		if _, ok := FindModel(id); !ok {
			return errors.New("unknown voice model")
		}
		if err := m.st.SetSetting("voice.model", id); err != nil {
			return err
		}
	}
	if lang != "" {
		if !regexp.MustCompile(`^(auto|[a-z]{2})$`).MatchString(lang) {
			return errors.New("unknown language")
		}
		if err := m.st.SetSetting("voice.language", lang); err != nil {
			return err
		}
	}
	m.mu.Lock()
	m.stopLocked() // restart with the new choice next time
	m.mu.Unlock()
	return nil
}

func (m *Manager) setProgress(f func(*Progress)) {
	m.mu.Lock()
	f(&m.progress)
	m.mu.Unlock()
}

// Download fetches a voice model in the background and selects it when done.
func (m *Manager) Download(id string) error {
	md, ok := FindModel(id)
	if !ok {
		return errors.New("unknown voice model")
	}
	m.mu.Lock()
	if m.progress.Active {
		m.mu.Unlock()
		return errors.New("a voice download is already running")
	}
	m.progress = Progress{Active: true, What: md.Name}
	m.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		url := HFBase + "/ggerganov/whisper.cpp/resolve/main/" + md.File + "?download=true"
		err := download.File(ctx, url, m.modelPath(md), nil, func(d, t int64) {
			m.setProgress(func(p *Progress) { p.Done, p.Total = d, t })
		})
		m.setProgress(func(p *Progress) {
			p.Active = false
			if err != nil {
				p.Error = err.Error()
			}
		})
		if err == nil {
			_ = m.SetModel(md.ID, "")
		}
	}()
	return nil
}

// InstallEngine downloads whisper.cpp's official Windows build.
func (m *Manager) InstallEngine() error {
	if runtime.GOOS != "windows" || m.FixedBinary != "" {
		return errors.New("install whisper.cpp yourself on this system, or use the Windows or Android app")
	}
	m.mu.Lock()
	if m.progress.Active {
		m.mu.Unlock()
		return errors.New("a voice download is already running")
	}
	m.progress = Progress{Active: true, What: "Speech engine (whisper.cpp)"}
	m.mu.Unlock()
	go func() {
		err := m.installEngine()
		m.setProgress(func(p *Progress) {
			p.Active = false
			if err != nil {
				p.Error = err.Error()
			}
		})
	}()
	return nil
}

func (m *Manager) installEngine() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ReleaseAPI, nil)
	req.Header.Set("User-Agent", download.UserAgent)
	resp, err := download.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var rels []struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rels); err != nil {
		return err
	}
	for _, r := range rels {
		for _, a := range r.Assets {
			if a.Name != "whisper-bin-x64.zip" {
				continue
			}
			archives := m.ArchiveDir
			if archives == "" {
				archives = filepath.Join(m.Dir, "downloads")
			}
			arch := filepath.Join(archives, a.Name)
			if err := download.File(ctx, a.URL, arch, nil, func(d, t int64) {
				m.setProgress(func(p *Progress) { p.Done, p.Total = d, t })
			}); err != nil {
				return err
			}
			dir := filepath.Join(m.Dir, "whisper-engine", r.Tag)
			_ = os.RemoveAll(dir)
			if err := download.Extract(arch, dir); err != nil {
				return err
			}
			_ = os.Remove(arch)
			bin := findIn(dir)
			if bin == "" {
				return errors.New("the download didn't contain whisper-server")
			}
			return m.st.SetSetting("voice.enginePath", bin)
		}
	}
	return errors.New("couldn't find a whisper.cpp Windows build")
}

func (m *Manager) stopLocked() {
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
	}
	m.cmd = nil
	m.running = ""
}

// Stop ends the whisper-server process.
func (m *Manager) Stop() {
	m.mu.Lock()
	m.stopLocked()
	m.mu.Unlock()
}

func (m *Manager) ensure(ctx context.Context) (string, error) {
	md, _ := FindModel(m.ModelID())
	if !m.installed(md) {
		return "", errors.New("no voice model yet: an admin can download one in Settings → Voice")
	}
	bin := m.Binary()
	if bin == "" {
		return "", errors.New("the speech engine isn't installed: an admin can add it in Settings → Voice")
	}
	path := m.modelPath(md)
	m.mu.Lock()
	if m.cmd != nil && m.running == path {
		select {
		case <-m.exited: // it crashed since: start it again below
		default:
			m.lastUsed = time.Now()
			base := "http://127.0.0.1:" + strconv.Itoa(m.port)
			m.mu.Unlock()
			return base, nil
		}
	}
	m.stopLocked()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	threads := runtime.NumCPU() / 2
	if threads < 2 {
		threads = 2
	}
	if threads > 8 {
		threads = 8
	}
	cmd := exec.Command(bin, "-m", path, "--host", "127.0.0.1", "--port", strconv.Itoa(port), "-t", strconv.Itoa(threads), "-nt")
	cmd.Dir = filepath.Dir(bin)
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Dir(bin))
	proc.HideWindow(cmd)
	logs := &limited{b: &bytes.Buffer{}}
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		m.mu.Unlock()
		return "", fmt.Errorf("couldn't start the speech engine: %w", err)
	}
	proc.NoThrottle(cmd.Process.Pid)
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	m.cmd, m.port, m.running, m.lastUsed, m.exited = cmd, port, path, time.Now(), exited
	m.mu.Unlock()

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			m.Stop()
			return "", fmt.Errorf("the speech engine stopped while starting: %s", lastLines(logs.String(), 6))
		case <-ctx.Done():
			m.Stop() // it isn't ready yet, and the next question would take it for ready
			return "", ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		if resp, err := client.Get(base + "/health"); err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return base, nil
			}
		}
	}
	m.Stop()
	return "", errors.New("the speech engine took too long to start")
}

// Warm starts the engine ahead of a recording that's still being made.
func (m *Manager) Warm(ctx context.Context) error {
	m.busy.Lock()
	defer m.busy.Unlock()
	_, err := m.ensure(ctx)
	return err
}

// Transcribe turns audio (WAV, ideally 16 kHz mono) into text.
func (m *Manager) Transcribe(ctx context.Context, audio []byte, lang string) (string, error) {
	out, err := m.infer(ctx, audio, lang, 3*time.Minute, map[string]string{
		"response_format": "json",
		// A hint helps Whisper spell names it wouldn't otherwise know.
		"prompt": "CoffeeTalk, Saint Paul, Meshtastic, MeshCore.",
	})
	if err != nil {
		return "", err
	}
	return CleanText(out.Text), nil
}

// Segment is a few seconds of speech, timed from the start of the audio it's in.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// TranscribeTimed turns a piece of a longer recording into text with times. It also returns the
// language Whisper took it to be in, for the pieces that follow.
func (m *Manager) TranscribeTimed(ctx context.Context, audio []byte, lang string) ([]Segment, string, error) {
	out, err := m.infer(ctx, audio, lang, 15*time.Minute, map[string]string{
		"response_format": "verbose_json",
		"no_timestamps":   "false", // the engine is started with them off
		// Working these out takes a while, and nothing here uses them.
		"token_timestamps":          "false",
		"no_language_probabilities": "true",
	})
	if err != nil {
		return nil, "", err
	}
	if len(out.Segments) == 0 && strings.TrimSpace(out.Text) != "" {
		out.Segments = []Segment{{Text: out.Text}}
	}
	for i := range out.Segments {
		out.Segments[i].Text = CleanText(out.Segments[i].Text)
	}
	return out.Segments, out.Language, nil
}

type inference struct {
	Text     string    `json:"text"`
	Error    string    `json:"error"`
	Language string    `json:"language"`
	Segments []Segment `json:"segments"`
}

func (m *Manager) infer(ctx context.Context, audio []byte, lang string, limit time.Duration, fields map[string]string) (*inference, error) {
	if len(audio) < 1000 {
		return nil, errors.New("that recording was empty")
	}
	m.busy.Lock()
	defer m.busy.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err // given up on while waiting for its turn
	}
	base, err := m.ensure(ctx)
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = m.Language()
	}
	md, _ := FindModel(m.ModelID())
	if !md.Multi {
		lang = "en"
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, _ := w.CreateFormFile("file", "speech.wav")
	_, _ = fw.Write(audio)
	_ = w.WriteField("temperature", "0.0")
	_ = w.WriteField("language", lang)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	_ = w.Close()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/inference", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := (&http.Client{Timeout: limit}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("the speech engine didn't answer: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	m.mu.Lock()
	m.lastUsed = time.Now()
	m.mu.Unlock()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("the speech engine answered %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var out inference
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, errors.New("couldn't read the speech engine's answer")
	}
	if out.Error != "" {
		return nil, errors.New(out.Error)
	}
	return &out, nil
}

var bracketed = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)

// CleanText removes Whisper's sound tags like [BLANK_AUDIO] or (music) and extra spaces.
func CleanText(s string) string {
	s = bracketed.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

type limited struct {
	mu sync.Mutex
	b  *bytes.Buffer
}

func (l *limited) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func (l *limited) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.b.Len() < 64<<10 {
		l.b.Write(p)
	}
	return len(p), nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " / ")
}
