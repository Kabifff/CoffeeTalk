// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package pictures makes and changes pictures on this computer, with stable-diffusion.cpp's
// sd-server and the FLUX.2 klein model. An admin downloads both once, from Settings.
package pictures

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // for reading the size of pictures being changed
	_ "image/png"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/storage"
)

// Release is the stable-diffusion.cpp release CoffeeTalk uses. It's one that was tried with this
// code, because its web API still changes; the checksums below belong to it.
const Release = "master-1307-0a45f1e"

// ModelName is what people see as the maker of a picture.
const ModelName = "FLUX.2 klein"

// file is something to download: where it comes from, its size and its SHA-256.
type file struct {
	name, url string
	size      int64
	sha       string
}

// Where the downloads come from (variables so tests can swap them).
var (
	EngineBase = "https://github.com/leejet/stable-diffusion.cpp/releases/download"
	HFBase     = "https://huggingface.co"
)

// engines are the builds with Vulkan. They work on AMD, NVIDIA and Intel graphics cards, and on
// the processor when there's none, so one per system is enough.
var engines = map[string]file{
	"windows/amd64": {name: "sd-master-0a45f1e-bin-win-vulkan-x64.zip", size: 32977078, sha: "c5243240d92027d2b59e835e8e863d83bfad5494b2ba551707189767ef56b8f8"},
	"linux/amd64":   {name: "sd-master-0a45f1e-bin-Linux-Ubuntu-24.04-x86_64-vulkan.zip", size: 48913075, sha: "1ad5020b26750e9002e33926f6bcf2f9b94e9c5c3c0e83c04da697ddec0c31e8"},
}

// The three parts of FLUX.2 klein: the model that draws, the one that reads the words, and the
// one that turns what was drawn into pixels. Each is pinned to one version of its repository.
var modelFiles = []file{
	{"flux-2-klein-4b-Q4_0.gguf", "/leejet/FLUX.2-klein-4B-GGUF/resolve/3b1f5a9dc3abb32238b053aeb3d823c30afdacbd/flux-2-klein-4b-Q4_0.gguf", 2460378560, "d1023499ef3f2f82ff7c50e6778495195c1b6cc34835741778868428111f9ff4"},
	{"Qwen3-4B-Q4_K_M.gguf", "/unsloth/Qwen3-4B-GGUF/resolve/22c9fc8a8c7700b76a1789366280a6a5a1ad1120/Qwen3-4B-Q4_K_M.gguf", 2497281312, "f6f851777709861056efcdad3af01da38b31223a3ba26e61a4f8bf3a2195813a"},
	{"flux2-vae.safetensors", "/Comfy-Org/Flux-2-Klein-4B/resolve/5b3abca5c0dc1ecd4eaf3340868d09063fc1c965/split_files/vae/flux2-vae.safetensors", 336211292, "868fe7b343cc8f3a19dbcfcafbc3d5f888802be3f89bd81b65b3621a066ce8f3"},
}

// steps is how many times klein goes over a picture; it was made for four.
const steps = 4

// MaxRefs is how many pictures a new one can be based on.
const MaxRefs = 4

const (
	idleTime  = 5 * time.Minute // unused for this long, the engine gives its memory back
	startWait = 3 * time.Minute // a slow disk can take a while over the graphics driver
)

// stopWait is how long the engine gets to stop drawing by itself before it's ended (a variable so
// tests can shorten it).
var stopWait = 3 * time.Second

// Progress is a download in progress.
type Progress struct {
	Active bool   `json:"active"`
	What   string `json:"what"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	Error  string `json:"error"`
}

// Status is shown in Settings → Pictures.
type Status struct {
	Supported bool     `json:"supported"` // this kind of computer can do it
	Ready     bool     `json:"ready"`     // everything is downloaded
	Running   bool     `json:"running"`   // the engine is holding memory
	Model     string   `json:"model"`
	Size      int64    `json:"size"` // of everything to download
	Left      int64    `json:"left"` // how much of that isn't here yet
	Dir       string   `json:"dir,omitempty"`
	Progress  Progress `json:"progress"`
}

// Manager owns the picture engine and its model.
type Manager struct {
	Dir        string // data folder
	ArchiveDir string // where downloads wait to be unpacked
	Mobile     bool
	// FixedBinary is an engine to use as it is, with nothing to download (for tests).
	FixedBinary string
	// Free takes the chat models off the graphics card, waiting for answers being written.
	Free func(ctx context.Context) error

	// turn is held while a picture is being drawn: one at a time, and no chat model loads
	// meanwhile (see MakeRoom).
	turn chan struct{}

	drawing atomic.Bool // a picture is being made (or its engine is starting)

	mu       sync.Mutex
	cmd      *exec.Cmd
	exited   chan struct{}
	port     int
	key      string
	logs     *tail
	lastUsed time.Time
	progress Progress
	cancel   context.CancelFunc // ends the download
}

// New makes a picture manager and starts its idle timer.
func New(dir string, mobile bool) *Manager {
	m := &Manager{Dir: dir, Mobile: mobile, turn: make(chan struct{}, 1)}
	go func() {
		for range time.Tick(30 * time.Second) {
			select {
			case m.turn <- struct{}{}:
				m.mu.Lock()
				idle := m.cmd != nil && time.Since(m.lastUsed) > idleTime
				m.mu.Unlock()
				if idle {
					m.Stop()
				}
				<-m.turn
			default: // drawing
			}
		}
	}()
	return m
}

func (m *Manager) modelsDir() string  { return filepath.Join(m.Dir, "picture-models") }
func (m *Manager) engineRoot() string { return filepath.Join(m.Dir, "picture-engine") }
func (m *Manager) engineDir() string  { return filepath.Join(m.engineRoot(), Release) }

func (m *Manager) binary() string {
	if m.FixedBinary != "" {
		return m.FixedBinary
	}
	name := "sd-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(m.engineDir(), name)
}

func (m *Manager) engine() (file, bool) {
	f, ok := engines[runtime.GOOS+"/"+runtime.GOARCH]
	return f, (ok || m.FixedBinary != "") && !m.Mobile
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// have reports whether a part of the model is here. Files only get their name once checked.
func (m *Manager) have(f file) bool {
	st, err := os.Stat(filepath.Join(m.modelsDir(), f.name))
	return err == nil && st.Size() == f.size
}

// left is how many bytes there still are to download.
func (m *Manager) left() int64 {
	if m.FixedBinary != "" {
		return 0
	}
	e, _ := m.engine()
	var n int64
	if !exists(m.binary()) {
		n += e.size
	}
	for _, f := range modelFiles {
		if !m.have(f) {
			n += f.size
		}
	}
	return n
}

// Ready reports whether pictures can be made.
func (m *Manager) Ready() bool {
	_, ok := m.engine()
	return ok && m.left() == 0
}

// Status describes pictures for the screens.
func (m *Manager) Status() Status {
	e, ok := m.engine()
	st := Status{Supported: ok, Model: ModelName, Dir: m.Dir, Left: m.left(), Size: e.size}
	for _, f := range modelFiles {
		st.Size += f.size
	}
	st.Ready = ok && st.Left == 0
	m.mu.Lock()
	defer m.mu.Unlock()
	st.Running, st.Progress = m.cmd != nil, m.progress
	return st
}

// Busy reports whether a download is going on or a picture is being drawn.
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.progress.Active || m.drawing.Load()
}

// Drawing reports whether a picture is being made.
func (m *Manager) Drawing() bool { return m.drawing.Load() }

// --- downloading ---

// Setup downloads the engine and the model in the background. After a stop or a problem, it
// carries on from where it was.
func (m *Manager) Setup() error {
	if _, ok := m.engine(); !ok {
		return errors.New("making pictures needs CoffeeTalk on a Windows or Linux computer with a 64-bit Intel or AMD processor")
	}
	left := m.left()
	if left == 0 {
		return nil
	}
	if err := m.room(left); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.progress.Active {
		return errors.New("the download is already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.progress = Progress{Active: true, Total: left}
	go func() {
		defer proc.StayAwake()()
		defer cancel()
		err := m.download(ctx)
		if ctx.Err() != nil {
			err = nil // stopped on purpose
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.progress = Progress{}
		if err != nil {
			m.progress.Error = download.Reason(err).Error()
		}
	}()
	return nil
}

// CancelSetup stops the download. What's here already is kept.
func (m *Manager) CancelSetup() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
}

// room checks that the disk has space for the download, with a little to spare.
func (m *Manager) room(need int64) error {
	free, err := storage.FreeSpace(m.Dir)
	if err != nil || free >= uint64(need)+1<<30 {
		return nil // or it can't be told
	}
	gb := func(n uint64) string { return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB" }
	return fmt.Errorf("there isn't enough free space in %s: it needs %s and there's %s", m.Dir, gb(uint64(need)+1<<30), gb(free))
}

func (m *Manager) download(ctx context.Context) error {
	var done int64
	step := func(what string) download.Progress {
		return func(d, _ int64) {
			m.mu.Lock()
			m.progress.What, m.progress.Done = what, done+d
			m.mu.Unlock()
		}
	}
	if !exists(m.binary()) {
		e, _ := m.engine()
		step("the picture engine")(0, 0)
		if err := m.installEngine(ctx, e, step("the picture engine")); err != nil {
			return err
		}
		done += e.size
	}
	for _, f := range modelFiles {
		if m.have(f) {
			continue
		}
		step(ModelName)(0, 0)
		// It gets its real name only after its checksum was right.
		dest := filepath.Join(m.modelsDir(), f.name)
		fresh := dest + ".new"
		if err := download.File(ctx, HFBase+f.url, fresh, nil, step(ModelName)); err != nil {
			return err
		}
		if err := download.Verify(fresh, f.sha); err != nil {
			return err
		}
		if err := os.Rename(fresh, dest); err != nil {
			return err
		}
		done += f.size
	}
	return nil
}

func (m *Manager) installEngine(ctx context.Context, e file, progress download.Progress) error {
	tmp := m.ArchiveDir
	if tmp == "" {
		tmp = m.engineRoot()
	}
	archive := filepath.Join(tmp, e.name)
	if err := download.File(ctx, EngineBase+"/"+Release+"/"+e.name, archive, nil, progress); err != nil {
		return err
	}
	if err := download.Verify(archive, e.sha); err != nil {
		return err
	}
	defer os.Remove(archive)
	staged := m.engineDir() + ".new"
	defer os.RemoveAll(staged)
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := download.Extract(archive, staged); err != nil {
		return err
	}
	bin := filepath.Join(staged, filepath.Base(m.binary()))
	if !exists(bin) {
		return errors.New("the download didn't contain the picture engine")
	}
	_ = os.Chmod(bin, 0o755)
	m.Stop()
	// Older versions go; only this one is used.
	if old, err := os.ReadDir(m.engineRoot()); err == nil {
		for _, d := range old {
			if p := filepath.Join(m.engineRoot(), d.Name()); d.IsDir() && p != staged {
				_ = os.RemoveAll(p)
			}
		}
	}
	return os.Rename(staged, m.engineDir())
}

// Remove deletes the engine and the model. Pictures already made stay in their chats.
func (m *Manager) Remove() error {
	m.mu.Lock()
	busy := m.progress.Active
	m.mu.Unlock()
	if busy {
		return errors.New("stop the download first")
	}
	select {
	case m.turn <- struct{}{}:
		defer func() { <-m.turn }()
	default:
		return errors.New("wait until the picture being made is finished")
	}
	m.Stop()
	for _, d := range []string{m.modelsDir(), m.engineRoot()} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	return nil
}

// --- the engine ---

// Stop ends the engine, which frees its memory, and waits a moment for it to be gone.
func (m *Manager) Stop() {
	m.mu.Lock()
	cmd, exited := m.cmd, m.exited
	m.cmd = nil
	m.mu.Unlock()
	if cmd == nil {
		return
	}
	proc.KillTree(cmd)
	select {
	case <-exited:
	case <-time.After(20 * time.Second):
	}
}

// MakeRoom is for a chat model that's about to load: it waits for a picture being drawn, then ends
// the picture engine. admitted is called while no picture can start.
func (m *Manager) MakeRoom(ctx context.Context, admitted func()) error {
	select {
	case m.turn <- struct{}{}:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	defer func() { <-m.turn }()
	m.Stop()
	admitted()
	return nil
}

// ensure starts the engine if it isn't running. Only the holder of turn calls it.
func (m *Manager) ensure(ctx context.Context) error {
	m.mu.Lock()
	if m.cmd != nil {
		select {
		case <-m.exited:
			m.cmd = nil
		default:
			m.mu.Unlock()
			return nil
		}
	}
	m.mu.Unlock()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	// Other programs on this computer can't use the engine: it only answers to this key, which
	// goes in a file so it doesn't show in the list of running programs.
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	key := hex.EncodeToString(secret)
	if err := os.MkdirAll(m.engineRoot(), 0o755); err != nil {
		return err
	}
	keyFile := filepath.Join(m.engineRoot(), "key.txt")
	if err := os.WriteFile(keyFile, []byte(key), 0o600); err != nil {
		return err
	}
	defer os.Remove(keyFile)

	model := func(i int) string { return filepath.Join(m.modelsDir(), modelFiles[i].name) }
	cmd := exec.Command(m.binary(), "--diffusion-model", model(0), "--llm", model(1), "--vae", model(2),
		"--listen-ip", "127.0.0.1", "--listen-port", strconv.Itoa(port), "--api-key-file", keyFile,
		"--no-media-view", "--cfg-scale", "1.0", "--steps", strconv.Itoa(steps))
	cmd.Dir = m.engineRoot()
	cmd.Env = os.Environ()
	if runtime.GOOS != "windows" {
		cmd.Env = append(cmd.Env, "LD_LIBRARY_PATH="+filepath.Dir(m.binary()))
	}
	proc.HideWindow(cmd)
	proc.NewGroup(cmd)
	logs := &tail{}
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't start the picture engine: %w", err)
	}
	proc.NoThrottle(cmd.Process.Pid)
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	m.mu.Lock()
	m.cmd, m.exited, m.port, m.key, m.logs, m.lastUsed = cmd, exited, port, key, logs, time.Now()
	m.mu.Unlock()

	wait := time.After(startWait)
	for {
		select {
		case <-exited:
			err := stopped(cmd, logs)
			m.Stop()
			return err
		case <-wait:
			m.Stop()
			return errors.New("the picture engine took too long to start")
		case <-ctx.Done():
			m.Stop()
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		try, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := m.call(try, http.MethodGet, "/sdcpp/v1/capabilities", nil, nil)
		cancel()
		if err == nil {
			return nil
		}
	}
}

// stopped says why the engine ended by itself.
func stopped(cmd *exec.Cmd, logs *tail) error {
	// Windows' code for a missing DLL (STATUS_DLL_NOT_FOUND).
	if runtime.GOOS == "windows" && cmd.ProcessState != nil && uint32(cmd.ProcessState.ExitCode()) == 0xC0000135 {
		return errors.New("the picture engine needs the Microsoft Visual C++ Redistributable (x64). Install it from https://aka.ms/vs/17/release/vc_redist.x64.exe, then try again")
	}
	why := logs.last(3)
	if why == "" {
		why = "it didn't say why"
	}
	return fmt.Errorf("the picture engine stopped: %s", why)
}

// call asks the engine something and reads its JSON answer into out.
func (m *Manager) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	m.mu.Lock()
	url, key := "http://127.0.0.1:"+strconv.Itoa(m.port)+path, m.key
	m.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := localClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 128<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the picture engine answered %s: %s", resp.Status, clip(string(b), 300))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// localClient never goes through a proxy: the engine is on this computer.
var localClient = &http.Client{Transport: &http.Transport{}}

func clip(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n]) + "…"
	}
	return strings.TrimSpace(s)
}

// --- drawing ---

// Request is a picture to make.
type Request struct {
	Prompt string
	Refs   []string // pictures to change or go by, as data URLs
	Shape  string   // square, wide or tall; "" follows the first of Refs
	Small  bool     // a quarter of the size, for computers that draw on the processor
}

// job is a picture being drawn, as the engine describes it.
type job struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Progress *struct {
		Stage     string `json:"stage"`
		Completed *int   `json:"completed"`
		Total     *int   `json:"total"`
	} `json:"progress"`
	Result *struct {
		Images []struct {
			B64 string `json:"b64_json"`
		} `json:"images"`
	} `json:"result"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Make draws a picture and returns it as a JPEG. say hears how it's going, in words for people.
func (m *Manager) Make(ctx context.Context, r Request, say func(string)) ([]byte, error) {
	if !m.Ready() {
		return nil, errors.New("making pictures isn't set up yet: an admin can do that in Settings → Pictures")
	}
	select {
	case m.turn <- struct{}{}:
	default:
		say("Waiting for another picture to finish…")
		select {
		case m.turn <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	m.drawing.Store(true)
	defer func() { m.drawing.Store(false); <-m.turn }()
	if m.Free != nil {
		say("Making room for the picture…")
		if err := m.Free(ctx); err != nil {
			return nil, err
		}
	}
	say("Getting ready to draw…")
	if err := m.ensure(ctx); err != nil {
		return nil, err
	}
	defer func() {
		m.mu.Lock()
		m.lastUsed = time.Now()
		m.mu.Unlock()
	}()

	w, h := size(r)
	body := map[string]any{"prompt": r.Prompt, "width": w, "height": h, "seed": -1, "batch_count": 1,
		"output_format": "jpeg", "output_compression": 92,
		// Otherwise the prompt is hidden inside the picture, and goes wherever it's shared.
		"embed_image_metadata": false,
		"sample_params":        map[string]any{"sample_steps": steps, "guidance": map[string]any{"txt_cfg": 1.0}}}
	if len(r.Refs) > 0 {
		body["ref_images"] = r.Refs
	}
	var j job
	if err := m.call(ctx, http.MethodPost, "/sdcpp/v1/img_gen", body, &j); err != nil {
		return nil, m.trouble(ctx, err)
	}
	path := "/sdcpp/v1/jobs/" + j.ID
	misses := 0
	for {
		select {
		case <-ctx.Done():
			m.cancelJob(path)
			return nil, ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
		var now job
		if err := m.call(ctx, http.MethodGet, path, nil, &now); err != nil {
			if misses++; misses < 5 && ctx.Err() == nil && m.alive() {
				continue
			}
			if ctx.Err() != nil {
				continue // handled above
			}
			return nil, m.trouble(ctx, err)
		}
		misses = 0
		switch now.Status {
		case "queued", "generating":
			say(howFar(now))
		case "completed":
			if now.Result == nil || len(now.Result.Images) == 0 {
				return nil, errors.New("the picture engine finished without a picture")
			}
			jpg, err := base64.StdEncoding.DecodeString(now.Result.Images[0].B64)
			if err != nil || len(jpg) == 0 {
				return nil, errors.New("the picture engine sent a picture that can't be read")
			}
			return jpg, nil
		default:
			why := now.Status
			if now.Error != nil && now.Error.Message != "" {
				why = clip(now.Error.Message, 300)
			}
			// Most often it's out of memory. Start fresh next time.
			m.Stop()
			return nil, fmt.Errorf("the picture couldn't be made: %s", why)
		}
	}
}

// howFar says how far a picture is.
func howFar(j job) string {
	p := j.Progress
	if p == nil {
		return "Getting ready to draw…"
	}
	switch p.Stage {
	case "sampling":
		if p.Completed != nil && p.Total != nil && *p.Total > 0 {
			return fmt.Sprintf("Drawing… step %d of %d", min(max(*p.Completed, 1), *p.Total), *p.Total)
		}
		return "Drawing…"
	case "vae_decode", "encoding":
		return "Adding the finishing touches…"
	case "preparing", "conditioning", "vae_encode":
		return "Reading what you asked for…"
	}
	return "Loading the picture model…"
}

func (m *Manager) alive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd == nil {
		return false
	}
	select {
	case <-m.exited:
		return false
	default:
		return true
	}
}

// trouble explains a request to the engine that failed: usually because it crashed.
func (m *Manager) trouble(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	m.mu.Lock()
	cmd, exited, logs := m.cmd, m.exited, m.logs
	m.mu.Unlock()
	if cmd != nil {
		select {
		case <-exited:
			err = stopped(cmd, logs)
		case <-time.After(time.Second):
		}
	}
	m.Stop()
	return err
}

// cancelJob stops a drawing. The engine only looks up between steps, which can take minutes on a
// processor, so after a moment it's ended instead.
func (m *Manager) cancelJob(path string) {
	ctx, done := context.WithTimeout(context.Background(), stopWait)
	defer done()
	if m.call(ctx, http.MethodPost, path+"/cancel", nil, nil) == nil {
		for ctx.Err() == nil {
			var j job
			if m.call(ctx, http.MethodGet, path, nil, &j) == nil && j.Status != "queued" && j.Status != "generating" {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	m.Stop()
}

// size works out a picture's width and height: about a megapixel (what klein was made for) in the
// shape that was asked for, in multiples of 16.
func size(r Request) (w, h int) {
	ratio := 1.0
	switch r.Shape {
	case "wide":
		ratio = 16.0 / 9
	case "tall":
		ratio = 9.0 / 16
	case "":
		if len(r.Refs) > 0 {
			ratio = shapeOf(r.Refs[0])
		}
	}
	area := 1024.0 * 1024
	if r.Small {
		area /= 4
	}
	round := func(x float64) int { return int(math.Round(x/16)) * 16 }
	return round(math.Sqrt(area * ratio)), round(math.Sqrt(area / ratio))
}

// shapeOf is a picture's width divided by its height (1 if it can't be read).
func shapeOf(dataURL string) float64 {
	_, b64, ok := strings.Cut(dataURL, ";base64,")
	if !ok {
		return 1
	}
	c, _, err := image.DecodeConfig(base64.NewDecoder(base64.StdEncoding, strings.NewReader(b64)))
	if err != nil || c.Width <= 0 || c.Height <= 0 {
		return 1
	}
	return min(max(float64(c.Width)/float64(c.Height), 0.4), 2.5)
}

// tail keeps the end of what the engine says, for when something goes wrong.
type tail struct {
	mu sync.Mutex
	b  []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 32<<10 {
		t.b = append([]byte(nil), t.b[len(t.b)-16<<10:]...)
	}
	return len(p), nil
}

// last is the last n lines.
func (t *tail) last(n int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return clip(strings.Join(lines, " / "), 600)
}
