// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package engine

import (
	"context"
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

var (
	devicesSeen   sync.Map // engine path → []Device
	devicesFailed sync.Map // engine path → when it last failed to answer
)

// forgetEngineInfo drops what was learned from the engine program, after it's been replaced.
func forgetEngineInfo() {
	devicesSeen.Clear()
	devicesFailed.Clear()
	loadModeSeen.Clear()
}

func (m *Manager) installing() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.install.Active
}

// Devices lists what the engine can run models on (asked once per engine).
func (m *Manager) Devices() []Device {
	bin := m.Binary()
	if bin == "" || m.FixedBinary != "" {
		return nil
	}
	if v, ok := devicesSeen.Load(bin); ok {
		return v.([]Device)
	}
	if m.installing() {
		return nil // the program may be half replaced; ask once it's done
	}
	if t, ok := devicesFailed.Load(bin); ok && time.Since(t.(time.Time)) < 2*time.Minute {
		return nil
	}
	// A time limit, because this runs on the way to loading a model (and for the Settings
	// screen): a graphics driver that hangs here mustn't hang the load or the screen with it.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--list-devices")
	cmd.Dir = filepath.Dir(bin)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	list := parseDevices(string(out))
	// If the engine couldn't answer (a driver hiccup), ask again in a couple of minutes, not on
	// every load and every refresh of the screen.
	if err == nil {
		devicesSeen.Store(bin, list)
		devicesFailed.Delete(bin)
	} else {
		devicesFailed.Store(bin, time.Now())
	}
	return list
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
