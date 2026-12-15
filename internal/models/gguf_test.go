// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// writeGGUF makes a small GGUF file with the given metadata and tensor shapes.
func writeGGUF(t *testing.T, path string, kv [][2]any, shapes [][]uint64) {
	t.Helper()
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	s := func(x string) { w(uint64(len(x))); b.WriteString(x) }
	b.WriteString("GGUF")
	w(uint32(3))
	w(uint64(len(shapes)))
	w(uint64(len(kv) + 1))
	for _, p := range kv {
		s(p[0].(string))
		switch v := p[1].(type) {
		case string:
			w(uint32(8))
			s(v)
		case uint32:
			w(uint32(4))
			w(v)
		}
	}
	// An array of 3 strings, like the tokenizer's word list, which should be skipped.
	s("tokenizer.ggml.tokens")
	w(uint32(9))
	w(uint32(8))
	w(uint64(3))
	s("a")
	s("b")
	s("c")
	for i, dims := range shapes {
		s("blk." + string(rune('0'+i)) + ".weight")
		w(uint32(len(dims)))
		for _, d := range dims {
			w(d)
		}
		w(uint32(12))
		w(uint64(0))
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadGGUF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tiny-00001-of-00002.gguf")
	writeGGUF(t, p, [][2]any{
		{"general.architecture", "qwen3"},
		{"general.name", "Tiny"},
		{"general.size_label", "1B"},
		{"general.file_type", uint32(15)},
		{"qwen3.context_length", uint32(32768)},
		{"qwen3.block_count", uint32(4)},
		{"tokenizer.chat_template", "{% if tools %}<tool_call>{% endif %}<think>"},
	}, [][]uint64{{10, 20}, {5}})
	writeGGUF(t, filepath.Join(dir, "tiny-00002-of-00002.gguf"), nil, [][]uint64{{100}})
	info, err := ReadGGUF(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Arch != "qwen3" || info.Name != "Tiny" || info.SizeLabel != "1B" || info.FileType != "Q4_K_M" {
		t.Fatalf("metadata: %+v", info)
	}
	if info.Context != 32768 || info.Layers != 4 {
		t.Fatalf("context %d, layers %d", info.Context, info.Layers)
	}
	if info.Params != 200+5+100 || info.Parts != 2 {
		t.Fatalf("params %d over %d parts, want 305 over 2", info.Params, info.Parts)
	}
	if !info.Tools || !info.Thinking {
		t.Fatalf("abilities: tools %v thinking %v", info.Tools, info.Thinking)
	}
	if _, err := ReadGGUF(filepath.Join(dir, "missing.gguf")); err == nil {
		t.Fatal("a missing file should be an error")
	}
	bad := filepath.Join(dir, "bad.gguf")
	_ = os.WriteFile(bad, []byte("nope"), 0o644)
	if _, err := ReadGGUF(bad); err == nil {
		t.Fatal("a file that isn't GGUF should be an error")
	}
}

func TestHubParams(t *testing.T) {
	for repo, want := range map[string]int64{
		"unsloth/Qwen4-35B-A3B-GGUF":         35e9,
		"bartowski/Mixtral-8x7B-Instruct":    56e9,
		"ggml-org/embeddinggemma-300M-GGUF":  300e6,
		"unsloth/gemma-4-E2B-it-GGUF":        5e9, // no size in the name: Hugging Face's count
		"someone/odd-model-GGUF":             0,
		"unsloth/Qwen3.5-0.6B-Instruct-GGUF": 600e6,
	} {
		total := int64(0)
		if repo == "unsloth/gemma-4-E2B-it-GGUF" {
			total = 5e9
		}
		if repo == "someone/odd-model-GGUF" {
			total = 26e6 // a picture reader's count
		}
		if got := hubParams(repo, total); got != want {
			t.Errorf("hubParams(%q) = %d, want %d", repo, got, want)
		}
	}
}
