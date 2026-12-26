// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"os"
	"path/filepath"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Traits is what the model menu says about a downloaded model: what it's good at and roughly what
// the computer needs to run it.
type Traits struct {
	About     string   `json:"about,omitempty"`     // from the free models list, when it came from there
	Tags      []string `json:"tags,omitempty"`      // coding, reasoning, writing, fast...
	NeedBytes int64    `json:"needBytes,omitempty"` // memory to run it, graphics card and computer together (estimate)
}

// NeedTokens is the length of conversation NeedBytes leaves room for. Longer ones need more.
const NeedTokens = 8192

// TraitsOf describes a downloaded model. info is what its file says (empty if it can't be read),
// ctx the conversation length chosen in its settings (0: not chosen).
func TraitsOf(m store.Model, info GGUFInfo, ctx int) Traits {
	var t Traits
	var least int64
	if e, ok := FindEntry(m.CatalogID); ok && m.CatalogID != "" {
		t.About, t.Tags, least = e.About, e.Tags, int64(e.MinRamGB*(1<<30))
	} else {
		name := m.Repo
		if name == "" {
			name = m.Name + " " + filepath.Base(m.Path)
		}
		t.Tags = hubTags(name, "", nil)
	}
	size := info.Bytes
	if size == 0 {
		size = m.Size
	} else if m.MMProj != "" {
		if st, err := os.Stat(m.MMProj); err == nil {
			size += st.Size()
		}
	}
	if size > 0 {
		// The engine's working space comes on top of the model and the conversation.
		t.NeedBytes = max(size+talkBytes(info, ctx)+min(size/4, 512<<20), least)
	}
	return t
}

// talkBytes estimates the memory a conversation takes (the KV cache, 16 bits per number). Models
// that keep less than this, like those with a sliding window, need a little less.
func talkBytes(i GGUFInfo, ctx int) int64 {
	if i.Heads <= 0 {
		return 0
	}
	tokens := int64(NeedTokens)
	if ctx > 0 {
		tokens = min(tokens, int64(ctx))
	}
	if i.Context > 0 {
		tokens = min(tokens, i.Context)
	}
	kv := i.KVHeads
	if kv <= 0 {
		kv = i.Heads
	}
	key := i.KeyLength
	if key <= 0 {
		key = i.Embedding / i.Heads
	}
	return tokens * i.Layers * kv * key * 2 * 2 // keys and values, two bytes each
}
