// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"os"
	"path/filepath"
	"regexp"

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

// talkBytes is TalkBytes for a conversation of up to NeedTokens.
func talkBytes(i GGUFInfo, ctx int) int64 {
	tokens := int64(NeedTokens)
	if ctx > 0 {
		tokens = min(tokens, int64(ctx))
	}
	if i.Context > 0 {
		tokens = min(tokens, i.Context)
	}
	return TalkBytes(i, tokens)
}

// TalkBytes estimates the memory a conversation of this many tokens takes (the KV cache, 16 bits
// per number).
func TalkBytes(i GGUFInfo, tokens int64) int64 {
	if i.Heads <= 0 {
		return 0
	}
	kv := i.KVHeads
	if kv <= 0 {
		kv = i.Heads
	}
	key := i.KeyLength
	if key <= 0 {
		key = i.Embedding / i.Heads
	}
	if tokens > NeedTokens && (i.Sliding > 0 || mixedMemory.MatchString(i.Arch)) {
		// Only some of its layers remember a long conversation in full, about one in four or less.
		tokens = NeedTokens + (tokens-NeedTokens)/4
	}
	return tokens * i.Layers * kv * key * 2 * 2 // keys and values, two bytes each
}

// mixedMemory are the kinds of model where most layers keep a short summary of the conversation
// instead of all of it.
var mixedMemory = regexp.MustCompile(`^(qwen35|qwen3next|nemotron_h|jamba|falcon-h1|granitehybrid|lfm2|mamba|rwkv)`)
