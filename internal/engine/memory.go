// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package engine

import (
	"sort"
	"strconv"

	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Fit says whether there's room to load a model right now. All the sizes are estimates, in bytes.
type Fit struct {
	Fits bool `json:"fits"` // also true when it can't be told, so nobody is warned for nothing
	// TooBig: it needs more memory than the computer has, however many programs are closed.
	TooBig bool  `json:"tooBig"`
	Card   int64 `json:"card"` // what goes on the graphics cards
	Need   int64 `json:"need"` // what has to go in the computer's own memory
	Free   int64 `json:"free"` // what's free of that, counting the models this one replaces
	Total  int64 `json:"total"`
}

const (
	// cardSpare is left out of each graphics card's memory: the engine keeps 1 GB free when it
	// chooses how much goes there, and Windows and other programs use some for the screen.
	cardSpare = 1536 << 20
	// cardHost is the computer memory the engine uses beside a graphics card (the driver, and
	// passing data back and forth), even when the whole model is on the card.
	cardHost = 512 << 20
	// fitTokens is the shortest conversation the engine makes room for by itself: when nobody
	// chose a length, it shortens it to this before it moves parts of the model off the card.
	fitTokens = 4096
)

// memory is proc.Memory (a variable so tests can swap it).
var memory = proc.Memory

// Fit estimates whether a model fits in the memory that's free now. Loading one that doesn't makes
// the computer swap to disk, which can take many minutes and slows everything else down.
func (m *Manager) Fit(model *store.Model) Fit {
	fine := Fit{Fits: true}
	total, free, ok := memory()
	if !ok {
		return fine
	}
	list, known, _ := m.knownDevices()
	if !known {
		return fine // the graphics cards aren't known yet
	}
	stay, freed, here := m.afterLoading(model)
	if here {
		return fine
	}
	if m.FixedBinary != "" {
		// Android closes apps in the background when something needs their memory, so there's
		// more to be had than it says is free.
		free = max(free, total/2)
	}
	free = min(free+freed, total)
	var room int64
	for _, d := range list {
		if !d.Integrated {
			room += max(0, int64(d.MemoryMB)<<20-cardSpare)
		}
	}
	for _, id := range stay {
		if o, err := m.st.GetModel(id); err == nil {
			card, _ := m.split(o, room)
			room -= card
		}
	}
	card, need := m.split(model, room)
	return Fit{Fits: need <= free, TooBig: need > total, Card: card, Need: need, Free: free, Total: total}
}

// afterLoading works out what Ensure would do to make room: which models would stay loaded beside
// this one, and how much memory the ones it replaces hold. here is whether this model is already
// loaded or loading.
func (m *Manager) afterLoading(model *store.Model) (stay []string, freed int64, here bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runners[model.ID] != nil || m.loading[model.ID] != nil || m.queued[model.ID] != nil {
		return nil, 0, true
	}
	embed := ParseSettings(model.Settings).Embedding
	over := m.countLoaded(embed) + 1 - m.places(embed)
	for id, lc := range m.loading {
		if lc.embed == embed && over > 0 {
			over--
			if lc.pid != 0 {
				freed += proc.MemoryOf(lc.pid)
			}
			continue
		}
		stay = append(stay, id)
	}
	var loaded []*Runner
	for _, r := range m.runners {
		loaded = append(loaded, r)
	}
	// The ones writing a reply go last: Ensure waits for them if it has to.
	sort.Slice(loaded, func(i, j int) bool {
		if a, b := loaded[i].busy(), loaded[j].busy(); a != b {
			return b
		}
		return loaded[i].LastUsed.Before(loaded[j].LastUsed)
	})
	for _, r := range loaded {
		if r.Embedding == embed && over > 0 {
			over--
			freed += proc.MemoryOf(r.cmd.Process.Pid)
			continue
		}
		stay = append(stay, r.ModelID)
	}
	return stay, freed, false
}

// split estimates what a model takes on the graphics cards, which have this much room, and in the
// computer's memory. What doesn't fit on the cards goes in the computer's memory.
func (m *Manager) split(model *store.Model, room int64) (card, ram int64) {
	set := ParseSettings(model.Settings)
	info, err := models.CachedInfo(model.Path)
	if err != nil {
		info = models.GGUFInfo{}
	}
	weights := info.Bytes
	if weights == 0 {
		weights = fileSize(model.Path)
	}
	weights += fileSize(model.MMProj)
	tokens := int64(fitTokens)
	if set.Context > 0 {
		tokens = int64(set.Context)
	} else if info.Context > 0 {
		tokens = min(tokens, info.Context)
	}
	talk := models.TalkBytes(info, tokens)
	switch set.CacheType { // numbers kept in fewer bits (see cacheArgs)
	case "q8_0":
		talk = talk * 17 / 32
	case "q4_0":
		talk = talk * 9 / 32
	}
	work := min(weights/4, 512<<20)
	var draft int64
	if set.Draft != "" && set.Draft != model.ID && m.st != nil {
		if d, err := m.st.GetModel(set.Draft); err == nil {
			draft = fileSize(d.Path)
		}
	}
	all := weights + talk + work + draft
	if room <= 0 {
		return 0, all
	}
	part := layersOnCard(set, info.Layers)
	if part == 0 && draft == 0 {
		return 0, all
	}
	want := int64(float64(weights) * part)
	if set.CPUMoE != 0 && info.Experts > 1 {
		// Nearly all of such a model is its experts.
		off := 1.0
		if set.CPUMoE > 0 && info.Layers > 0 {
			off = min(1, float64(set.CPUMoE)/float64(info.Layers))
		}
		want -= int64(float64(want) * 0.9 * off)
	}
	if !set.NoKVOffload {
		want += int64(float64(talk) * part)
	}
	card = min(want+work+draft, room)
	return card, all - card + cardHost
}

// layersOnCard is how much of a model the settings let go on the graphics cards, from 0 to 1.
func layersOnCard(set ModelSettings, layers int64) float64 {
	if hasFlag(SplitArgs(set.ExtraArgs), "-ngl", "--gpu-layers", "--n-gpu-layers") {
		return 1 // these win; take it that they put as much there as fits
	}
	switch set.GPULayers {
	case "":
		if set.Embedding {
			return 0 // see startOn
		}
		return 1
	case "auto", "all":
		return 1
	}
	n, err := strconv.Atoi(set.GPULayers)
	if err != nil || n < 0 || (n > 0 && layers <= 0) {
		return 1
	}
	return min(1, float64(n)/float64(layers+1)) // the output counts as a layer too
}
