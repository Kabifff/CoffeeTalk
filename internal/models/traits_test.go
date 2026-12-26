// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"slices"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestTraitsOf(t *testing.T) {
	const gb = 1 << 30
	// A model from the free list: its own description, and never less memory than the list says.
	e, _ := FindEntry("qwen3.5-9b")
	got := TraitsOf(store.Model{CatalogID: e.ID, Size: 6 * gb}, GGUFInfo{}, 0)
	if got.About != e.About || !slices.Equal(got.Tags, e.Tags) || got.NeedBytes != int64(e.MinRamGB*gb) {
		t.Errorf("free model: %+v", got)
	}

	// Any other: worked out from its name and file. 32 layers × 8 heads × 128 × 2 × 2 bytes is
	// 128 KB a token, so 8192 tokens take 1 GB.
	info := GGUFInfo{Bytes: 4 * gb, Layers: 32, Heads: 32, KVHeads: 8, Embedding: 4096, Context: 131072}
	m := store.Model{Name: "Some Coder", Repo: "someone/Some-Coder-7B-GGUF", Size: 4 * gb}
	got = TraitsOf(m, info, 0)
	if got.About != "" || !slices.Equal(got.Tags, []string{"coding"}) || got.NeedBytes != 5*gb+gb/2 {
		t.Errorf("other model: %+v", got)
	}
	if short := TraitsOf(m, info, 4096); short.NeedBytes != 5*gb {
		t.Errorf("shorter conversation: %d", short.NeedBytes)
	}
	// Longer conversations aren't guessed at: the menu says what length the number is for.
	if long := TraitsOf(m, info, 65536); long.NeedBytes != got.NeedBytes {
		t.Errorf("longer conversation: %d", long.NeedBytes)
	}
	// Nothing known about the file: nothing claimed.
	if none := TraitsOf(store.Model{Name: "x"}, GGUFInfo{}, 0); none.NeedBytes != 0 {
		t.Errorf("unknown size: %+v", none)
	}
}
