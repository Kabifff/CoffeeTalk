// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/proc"
)

// Device is one graphics card (or other accelerator) the engine can run models on.
type Device struct {
	ID         string `json:"id"`   // as the engine names it, e.g. Vulkan0
	Name       string `json:"name"` // e.g. AMD Radeon RX 9060 XT
	MemoryMB   int    `json:"memoryMB"`
	FreeMB     int    `json:"freeMB"`
	Integrated bool   `json:"integrated"` // built into the processor, sharing the computer's memory
}

var deviceLine = regexp.MustCompile(`^\s*([A-Za-z]+[0-9]+):\s*(.+?)\s*\((\d+) MiB,\s*(\d+) MiB free\)`)

// parseDevices reads the engine's --list-devices output.
func parseDevices(out string) []Device {
	var list []Device
	for _, line := range strings.Split(out, "\n") {
		m := deviceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		total, _ := strconv.Atoi(m[3])
		free, _ := strconv.Atoi(m[4])
		list = append(list, Device{ID: m[1], Name: m[2], MemoryMB: total, FreeMB: free, Integrated: integratedGPU(m[2])})
	}
	return list
}

// Graphics built into the processor. With Vulkan these report a share of the computer's memory,
// often as much as a real graphics card has, so they're told apart by name.
var integratedNames = regexp.MustCompile(`(?i)(Radeon\(TM\) Graphics$|Radeon Graphics$|Radeon\(TM\) [0-9]{3,4}M\b|Radeon [0-9]{3,4}M\b|Radeon\(TM\) Vega|Radeon Vega|Intel.*(UHD|Iris|HD Graphics)|Intel\(R\) Arc\(TM\) Graphics$|Intel\(R\) Graphics$|Adreno|Mali|Apple)`)

func integratedGPU(name string) bool { return integratedNames.MatchString(strings.TrimSpace(name)) }

// probe is one run of the engine's --list-devices, shared by everyone who wants the answer.
// The fields are set before done closes.
type probe struct {
	done chan struct{}
	list []Device
	err  error
	at   time.Time // when it finished
}

func (p *probe) finished() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

var (
	probeMu sync.Mutex
	probes  = map[string]*probe{} // engineKey → the latest probe
)

// forgetEngineInfo drops what was learned from the engine program, after it's been replaced.
func forgetEngineInfo() {
	probeMu.Lock()
	clear(probes)
	probeMu.Unlock()
	loadModeSeen.Clear()
}

func (m *Manager) installing() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.install.Active
}

// engineKey changes whenever the engine's files do (the libraries beside llama-server too), and on
// another computer (the portable version on a USB stick). Answers saved from the engine count only
// while it stays the same.
func engineKey(bin string) string {
	sum := sha256.New()
	host, _ := os.Hostname()
	fmt.Fprintln(sum, host, bin)
	files, _ := os.ReadDir(filepath.Dir(bin)) // sorted by name
	for _, f := range files {
		// Stat, not Info, so a link counts as the file it leads to.
		if fi, err := os.Stat(filepath.Join(filepath.Dir(bin), f.Name())); err == nil && !fi.IsDir() {
			fmt.Fprintln(sum, f.Name(), fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return hex.EncodeToString(sum.Sum(nil)[:16])
}

// Settings that keep the engine's answers between runs, so starting CoffeeTalk and loading the
// first model don't wait for them again.
const (
	savedDevicesKey  = "engine.savedDevices"
	savedLoadModeKey = "engine.savedLoadMode"
)

type savedAnswer[T any] struct {
	Engine string `json:"engine"` // engineKey
	Answer T      `json:"answer"`
}

func savedFor[T any](m *Manager, setting, key string) (answer T, ok bool) {
	if m.st == nil {
		return answer, false
	}
	var s savedAnswer[T]
	if json.Unmarshal([]byte(m.st.GetSetting(setting, "")), &s) != nil || s.Engine != key {
		return answer, false
	}
	return s.Answer, true
}

func saveFor[T any](m *Manager, setting, key string, answer T) {
	if m.st == nil {
		return
	}
	if b, err := json.Marshal(savedAnswer[T]{key, answer}); err == nil {
		_ = m.st.SetSetting(setting, string(b)) // not saved: asked again next time
	}
}

// probeDevices asks the engine for its devices in the background, once per run of CoffeeTalk. It
// returns nil when there's nothing to ask.
func (m *Manager) probeDevices(bin, key string) *probe {
	if bin == "" || m.FixedBinary != "" {
		return nil
	}
	busy := m.installing() // the program may be half replaced; ask once it's done
	probeMu.Lock()
	defer probeMu.Unlock()
	// If the engine couldn't answer (a driver hiccup), ask again in a couple of minutes, not on
	// every load and every refresh of the screen.
	if p := probes[key]; p != nil && (!p.finished() || p.err == nil || time.Since(p.at) < 2*time.Minute) {
		return p
	}
	if busy {
		return nil
	}
	p := &probe{done: make(chan struct{})}
	probes[key] = p
	go func() {
		p.list, p.err = listDevices(bin)
		p.at = time.Now()
		if p.err == nil {
			saveFor(m, savedDevicesKey, key, p.list)
		}
		close(p.done)
	}()
	return p
}

func listDevices(bin string) ([]Device, error) {
	// A time limit, because a first load may be waiting for this: a graphics driver that hangs
	// here mustn't hang the load with it.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--list-devices")
	cmd.Dir = filepath.Dir(bin)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return parseDevices(string(out)), err
}

// knownDevices is what's known about the devices without waiting: this run's answer, or the last
// run's while the engine is being asked again. checking is that question, until it's answered.
func (m *Manager) knownDevices() (list []Device, known bool, checking *probe) {
	bin := m.Binary()
	if bin == "" || m.FixedBinary != "" {
		return nil, true, nil
	}
	key := engineKey(bin)
	p := m.probeDevices(bin, key)
	if p != nil && p.finished() {
		if p.err == nil {
			return p.list, true, nil
		}
		p = nil
	}
	list, known = savedFor[[]Device](m, savedDevicesKey, key)
	return list, known, p
}

// WaitDevices waits until the engine has said what it can run models on, or ctx ends.
func (m *Manager) WaitDevices(ctx context.Context) {
	if _, _, p := m.knownDevices(); p != nil {
		p.wait(ctx)
	}
}

func (p *probe) wait(ctx context.Context) {
	select {
	case <-p.done:
	case <-ctx.Done():
	}
}

// WarmUp asks the engine, in the background, what a model load needs to know, so the first load
// doesn't have to wait for it.
func (m *Manager) WarmUp() {
	go func() {
		bin := m.Binary()
		if bin == "" || m.FixedBinary != "" || m.installing() {
			return
		}
		m.knownDevices()
		m.supportsLoadMode(bin)
	}()
}

// pickDevices chooses where models run when nobody said: every real graphics card, leaving out
// graphics built into the processor. Splitting a model onto those makes it load and answer far
// more slowly, because they share the computer's (much slower) memory. Returns "" to let the
// engine decide (only one device, or nothing but built-in graphics).
func pickDevices(list []Device) string {
	var cards []string
	for _, d := range list {
		if !d.Integrated {
			cards = append(cards, d.ID)
		}
	}
	if len(list) < 2 || len(cards) == 0 || len(cards) == len(list) {
		return ""
	}
	return strings.Join(cards, ",")
}

// hasDevice reports whether a model's own engine options already pick the devices.
func hasDevice(args []string) bool {
	for _, a := range args {
		switch strings.SplitN(a, "=", 2)[0] {
		case "-dev", "--device":
			return true
		}
	}
	return false
}
