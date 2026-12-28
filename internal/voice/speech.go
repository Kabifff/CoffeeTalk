// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package voice

import (
	"bytes"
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
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Natural voices: Piper (the Open Home Foundation's neural text-to-speech, piper-tts on PyPI)
// reads replies aloud on this computer, in voices that sound like people rather than the robot
// voices most devices have. It runs as a small local web server, started with uv the way Python
// tool servers are (uv downloads Python and Piper into CoffeeTalk's folder the first time), and
// stopped after a while unused. The phone and watch apps get the audio from here too.

// PiperPackage is the Piper release CoffeeTalk runs.
const PiperPackage = "piper-tts[http]==1.9.0"

// SpeechVoice is a Piper voice CoffeeTalk offers, from huggingface.co/rhasspy/piper-voices.
// Only voices recorded from free (public domain or Creative Commons attribution) data are listed.
type SpeechVoice struct {
	ID      string `json:"id"`   // Piper's name, like en_US-kristin-medium
	Name    string `json:"name"` // what people see
	Lang    string `json:"lang"` // two letters
	Accent  string `json:"accent"`
	SizeMB  int    `json:"sizeMB"`
	License string `json:"license"`
	Dir     string `json:"-"` // folder in the voices repository
}

// SpeechVoices are the natural voices offered.
var SpeechVoices = []SpeechVoice{
	{"en_US-kristin-medium", "Kristin", "en", "American English", 61, "Public domain", "en/en_US/kristin/medium"},
	{"en_US-john-medium", "John", "en", "American English", 61, "Public domain", "en/en_US/john/medium"},
	{"en_GB-cori-high", "Cori", "en", "British English", 109, "Public domain", "en/en_GB/cori/high"},
	{"es_ES-davefx-medium", "Dave", "es", "Spanish (Spain)", 60, "CC0", "es/es_ES/davefx/medium"},
	{"es_MX-ald-medium", "Ald", "es", "Spanish (Mexico)", 60, "Unlicense", "es/es_MX/ald/medium"},
	{"fr_FR-siwis-medium", "Siwis", "fr", "French", 60, "CC BY 4.0", "fr/fr_FR/siwis/medium"},
	{"no_NO-talesyntese-medium", "Talesyntese", "no", "Norwegian", 60, "CC0", "no/no_NO/talesyntese/medium"},
	{"de_DE-thorsten-medium", "Thorsten", "de", "German", 60, "CC0", "de/de_DE/thorsten/medium"},
	{"de_DE-kerstin-medium", "Kerstin", "de", "German", 60, "CC0", "de/de_DE/kerstin/medium"},
}

// FindSpeechVoice looks up a natural voice by ID.
func FindSpeechVoice(id string) (SpeechVoice, bool) {
	for _, v := range SpeechVoices {
		if v.ID == id {
			return v, true
		}
	}
	return SpeechVoice{}, false
}

// Speech owns the Piper server and its voices.
type Speech struct {
	Dir string // data folder
	// Runtime finds uv (downloading it the first time), as the tool servers do: the program,
	// its arguments and the environment that keeps its caches in CoffeeTalk's folder.
	Runtime func(ctx context.Context, command string, args []string) (string, []string, []string, error)
	st      *store.Store

	mu       sync.Mutex
	cmd      *exec.Cmd
	port     int
	lastUsed time.Time
	exited   chan struct{}
	starting chan struct{} // closed when a start in progress ends
	startErr error
	progress Progress
	prepared bool
	logs     *limited
	busy     chan struct{} // at most two voices speaking at once
}

// NewSpeech makes the natural voice manager and starts its idle timer.
func NewSpeech(dir string, st *store.Store) *Speech {
	s := &Speech{Dir: dir, st: st, busy: make(chan struct{}, 2)}
	go func() {
		for range time.Tick(time.Minute) {
			s.mu.Lock()
			if s.cmd != nil && time.Since(s.lastUsed) > 15*time.Minute {
				s.stopLocked()
			}
			s.mu.Unlock()
		}
	}()
	return s
}

func (s *Speech) voicesDir() string { return filepath.Join(s.Dir, "speech-voices") }

func (s *Speech) voicePath(v SpeechVoice) string { return filepath.Join(s.voicesDir(), v.ID+".onnx") }

// Installed reports whether a voice's files are downloaded.
func (s *Speech) Installed(v SpeechVoice) bool {
	m, err := os.Stat(s.voicePath(v))
	_, cerr := os.Stat(s.voicePath(v) + ".json")
	return err == nil && m.Size() > 1<<20 && cerr == nil
}

// Supported reports whether natural voices can run on this computer: uv and Piper are made for
// Windows, Linux and macOS on 64-bit Intel/AMD and ARM, not for phones.
func Supported() bool {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return false
	}
	return runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64"
}

// SpeechStatus is shown in Settings → Voice.
type SpeechStatus struct {
	Supported bool              `json:"supported"`
	Ready     bool              `json:"ready"` // a voice is installed
	Running   bool              `json:"running"`
	Default   string            `json:"default"`
	Voices    []SpeechVoiceView `json:"voices"`
	Progress  Progress          `json:"progress"`
}

// SpeechVoiceView is a voice plus whether it's downloaded.
type SpeechVoiceView struct {
	SpeechVoice
	Installed bool `json:"installed"`
}

// Status describes natural voices.
func (s *Speech) Status() SpeechStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := SpeechStatus{Supported: Supported() && s.Runtime != nil, Running: s.cmd != nil, Progress: s.progress, Default: s.st.GetSetting("speech.voice", "")}
	for _, v := range SpeechVoices {
		vv := SpeechVoiceView{SpeechVoice: v, Installed: s.Installed(v)}
		if vv.Installed {
			out.Ready = out.Supported
			if out.Default == "" {
				out.Default = v.ID
			}
		}
		out.Voices = append(out.Voices, vv)
	}
	return out
}

// SetDefault chooses the voice for people who haven't picked one.
func (s *Speech) SetDefault(id string) error {
	v, ok := FindSpeechVoice(id)
	if !ok || !s.Installed(v) {
		return errors.New("that voice isn't downloaded")
	}
	return s.st.SetSetting("speech.voice", id)
}

func (s *Speech) setProgress(f func(*Progress)) {
	s.mu.Lock()
	f(&s.progress)
	s.mu.Unlock()
}

// Download fetches a voice in the background, and the first time also gets Piper ready, so the
// first reply read aloud doesn't wait for it.
func (s *Speech) Download(id string) error {
	v, ok := FindSpeechVoice(id)
	if !ok {
		return errors.New("unknown voice")
	}
	if !Supported() || s.Runtime == nil {
		return errors.New("natural voices need CoffeeTalk on a Windows, Linux or Mac computer")
	}
	s.mu.Lock()
	if s.progress.Active {
		s.mu.Unlock()
		return errors.New("a voice download is already running")
	}
	s.progress = Progress{Active: true, What: v.Name + " (" + v.Accent + ")"}
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		err := s.download(ctx, v)
		if err == nil && !s.isPrepared() {
			s.setProgress(func(p *Progress) { p.What, p.Done, p.Total = "Piper, the speech engine (one time only)", 0, 0 })
			err = s.prepare(ctx)
		}
		s.setProgress(func(p *Progress) {
			p.Active = false
			p.Error = ""
			if err != nil {
				p.Error = err.Error()
			}
		})
		if err == nil && s.st.GetSetting("speech.voice", "") == "" {
			_ = s.st.SetSetting("speech.voice", v.ID)
		}
	}()
	return nil
}

func (s *Speech) download(ctx context.Context, v SpeechVoice) error {
	base := HFBase + "/rhasspy/piper-voices/resolve/main/" + v.Dir + "/" + v.ID
	// The small settings file comes last: the voice counts as installed only once both are there.
	if err := download.File(ctx, base+".onnx?download=true", s.voicePath(v), nil, func(d, t int64) {
		s.setProgress(func(p *Progress) { p.Done, p.Total = d, t })
	}); err != nil {
		return err
	}
	return download.File(ctx, base+".onnx.json?download=true", s.voicePath(v)+".json", nil, nil)
}

// Remove deletes a downloaded voice.
func (s *Speech) Remove(id string) error {
	v, ok := FindSpeechVoice(id)
	if !ok {
		return errors.New("unknown voice")
	}
	_ = os.Remove(s.voicePath(v) + ".json")
	if err := os.Remove(s.voicePath(v)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if s.st.GetSetting("speech.voice", "") == id {
		_ = s.st.SetSetting("speech.voice", "")
	}
	return nil
}

func (s *Speech) isPrepared() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prepared
}

// piperArgs runs Python with Piper installed, through uv, which keeps one copy of each in its
// cache in CoffeeTalk's folder.
func piperArgs(rest ...string) []string {
	return append([]string{"run", "--no-project", "--python", "3.12", "--with", PiperPackage, "python"}, rest...)
}

// prepare has uv download Python and Piper, by starting Python once with Piper imported.
func (s *Speech) prepare(ctx context.Context) error {
	bin, args, env, err := s.Runtime(ctx, "uv", piperArgs("-c", "import piper_tts.http_server"))
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), env...)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("couldn't set up Piper: %s", lastLines(string(out), 4))
	}
	s.mu.Lock()
	s.prepared = true
	s.mu.Unlock()
	return nil
}

func (s *Speech) stopLocked() {
	if s.cmd != nil {
		proc.KillTree(s.cmd)
	}
	s.cmd = nil
}

// Stop ends the Piper server.
func (s *Speech) Stop() {
	s.mu.Lock()
	s.stopLocked()
	s.mu.Unlock()
}

// ensure starts the Piper server if it isn't running, and returns its address.
func (s *Speech) ensure(ctx context.Context, first SpeechVoice) (string, error) {
	for {
		s.mu.Lock()
		if s.cmd != nil {
			select {
			case <-s.exited:
				s.cmd = nil
			default:
				s.lastUsed = time.Now()
				base := "http://127.0.0.1:" + strconv.Itoa(s.port)
				s.mu.Unlock()
				return base, nil
			}
		}
		if wait := s.starting; wait != nil {
			s.mu.Unlock()
			select {
			case <-wait:
			case <-ctx.Done():
				return "", ctx.Err()
			}
			s.mu.Lock()
			err := s.startErr
			s.mu.Unlock()
			if err != nil {
				return "", err
			}
			continue
		}
		s.starting = make(chan struct{})
		s.mu.Unlock()
		base, err := s.start(first)
		s.mu.Lock()
		s.startErr = err
		close(s.starting)
		s.starting = nil
		s.mu.Unlock()
		return base, err
	}
}

func (s *Speech) start(first SpeechVoice) (string, error) {
	// Starting Piper is shared by everyone waiting for it, so it doesn't stop when one of them
	// gives up; the first time, uv may still be downloading Python and Piper.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	bin, args, env, err := s.Runtime(ctx, "uv", piperArgs("-m", "piper_tts.http_server",
		"-m", s.voicePath(first), "--data-dir", s.voicesDir(), "--host", "127.0.0.1", "--port", strconv.Itoa(port)))
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = s.voicesDir()
	cmd.Env = append(os.Environ(), env...)
	proc.HideWindow(cmd)
	proc.NewGroup(cmd)
	logs := &limited{b: &bytes.Buffer{}}
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("couldn't start Piper: %w", err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	s.mu.Lock()
	s.cmd, s.port, s.exited, s.lastUsed, s.logs = cmd, port, exited, time.Now(), logs
	s.mu.Unlock()

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		select {
		case <-exited:
			s.Stop()
			return "", fmt.Errorf("Piper stopped while starting: %s", lastLines(logs.String(), 4))
		case <-ctx.Done():
			s.Stop()
			return "", errors.New("Piper took too long to start")
		case <-time.After(250 * time.Millisecond):
		}
		if resp, err := client.Get(base + "/health"); err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 200 {
				s.mu.Lock()
				s.prepared = true
				s.mu.Unlock()
				return base, nil
			}
		}
	}
}

// Pick chooses the voice to read text with: the one asked for when it suits the text's
// language, otherwise an installed voice for that language, otherwise the default.
func (s *Speech) Pick(asked, text string) (SpeechVoice, error) {
	var installed []SpeechVoice
	for _, v := range SpeechVoices {
		if s.Installed(v) {
			installed = append(installed, v)
		}
	}
	if len(installed) == 0 {
		return SpeechVoice{}, errors.New("no natural voice yet: an admin can download one in Settings → Voice")
	}
	find := func(id string) (SpeechVoice, bool) {
		for _, v := range installed {
			if v.ID == id {
				return v, true
			}
		}
		return SpeechVoice{}, false
	}
	pref, ok := find(asked)
	if !ok {
		if pref, ok = find(s.st.GetSetting("speech.voice", "")); !ok {
			pref = installed[0]
		}
	}
	lang := DetectLanguage(text)
	if lang == "" || lang == pref.Lang {
		return pref, nil
	}
	for _, v := range installed {
		if v.Lang == lang {
			return v, nil
		}
	}
	return pref, nil
}

// Speak reads text aloud with a natural voice and returns a WAV file. rate is the speaking speed
// (1 is the voice's own).
func (s *Speech) Speak(ctx context.Context, text, voiceID string, rate float64) ([]byte, string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, "", errors.New("nothing to say")
	}
	if !Supported() || s.Runtime == nil {
		return nil, "", errors.New("natural voices aren't available on this device")
	}
	v, err := s.Pick(voiceID, text)
	if err != nil {
		return nil, "", err
	}
	wav, err := s.say(ctx, v, text, rate)
	return wav, v.ID, err
}

// SpeakAs reads text aloud with exactly the voice asked for, whatever language the text seems to be
// in: in a long document, a sentence with a few foreign words shouldn't change the voice.
func (s *Speech) SpeakAs(ctx context.Context, text, voiceID string) ([]byte, error) {
	if !Supported() || s.Runtime == nil {
		return nil, errors.New("natural voices aren't available on this device")
	}
	v, ok := FindSpeechVoice(voiceID)
	if !ok || !s.Installed(v) {
		return nil, ErrVoiceGone
	}
	return s.say(ctx, v, text, 1)
}

// ErrVoiceGone means the voice asked for isn't downloaded (any more).
var ErrVoiceGone = errors.New("the voice it was being read with isn't downloaded any more")

func (s *Speech) say(ctx context.Context, v SpeechVoice, text string, rate float64) ([]byte, error) {
	base, err := s.ensure(ctx, v)
	if err != nil {
		return nil, err
	}
	select {
	case s.busy <- struct{}{}:
		defer func() { <-s.busy }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if rate < 0.5 || rate > 2 {
		rate = 1
	}
	body, _ := json.Marshal(map[string]any{"text": text, "voice": v.ID, "length_scale": 1 / rate})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/synthesize", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Piper didn't answer: %w", err)
	}
	defer resp.Body.Close()
	s.mu.Lock()
	s.lastUsed = time.Now()
	s.mu.Unlock()
	wav, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode != 200 || len(wav) < 44 || string(wav[:4]) != "RIFF" {
		return nil, fmt.Errorf("Piper answered %s: %s", resp.Status, lastLines(string(wav), 2))
	}
	return wav, nil
}

// DetectLanguage guesses which of CoffeeTalk's languages text is in from its most common little
// words, or returns "" when it can't tell.
func DetectLanguage(text string) string {
	counts := map[string]int{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'à' && r <= 'ÿ' || r == 'å' || r == 'ø' || r == 'æ')
	}) {
		for lang, set := range commonWords {
			if set[w] {
				counts[lang]++
			}
		}
	}
	best, bestN, second := "", 0, 0
	for lang, n := range counts {
		if n > bestN {
			best, bestN, second = lang, n, bestN
		} else if n > second {
			second = n
		}
	}
	if bestN < 2 || bestN == second {
		return ""
	}
	return best
}

var commonWords = func() map[string]map[string]bool {
	m := map[string]map[string]bool{}
	for lang, ws := range map[string]string{
		"en": "the and is are you that this with for have it was not what can will your they there be of to",
		"es": "el la los las que es y en un una por para con no se lo del al como pero más está son",
		"fr": "le la les des est et un une que pour dans qui sur pas ne vous je il elle avec ce sont",
		"no": "og er det som en et på til av for med har jeg du ikke den de seg kan vil hva hvor",
		"de": "der die das und ist ein eine zu den mit von im nicht auf für sich dem es ich du wie",
	} {
		set := map[string]bool{}
		for _, w := range strings.Fields(ws) {
			set[w] = true
		}
		m[lang] = set
	}
	return m
}()
