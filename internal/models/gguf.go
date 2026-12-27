// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
)

// GGUFInfo is what a GGUF file says about its model, like LM Studio's model inspector and
// `ollama show`: its family, size, how long a conversation it can hold and its chat template.
type GGUFInfo struct {
	Arch         string   `json:"arch"`
	Name         string   `json:"name,omitempty"`
	SizeLabel    string   `json:"sizeLabel,omitempty"` // e.g. "9B" or "30B-A3B"
	Params       int64    `json:"params"`              // number of weights, counted from the tensors
	FileType     string   `json:"fileType,omitempty"`  // e.g. Q4_K_M
	License      string   `json:"license,omitempty"`
	Context      int64    `json:"context,omitempty"` // longest conversation it was trained for, in tokens
	Embedding    int64    `json:"embeddingLength,omitempty"`
	Layers       int64    `json:"layers,omitempty"`
	Heads        int64    `json:"heads,omitempty"`
	KVHeads      int64    `json:"kvHeads,omitempty"`
	KeyLength    int64    `json:"keyLength,omitempty"`     // size of each attention head, when the file says
	Sliding      int64    `json:"slidingWindow,omitempty"` // most layers remember only this many tokens
	Experts      int64    `json:"experts,omitempty"`       // mixture-of-experts models only
	ExpertsUsed  int64    `json:"expertsUsed,omitempty"`   // experts used for each word
	ChatTemplate string   `json:"chatTemplate,omitempty"`
	Tools        bool     `json:"tools"`    // its chat template knows how to call tools
	Thinking     bool     `json:"thinking"` // it can think before answering
	Pooling      bool     `json:"pooling"`  // it's built to make embeddings
	Tensors      int      `json:"tensors"`
	Parts        int      `json:"parts"`
	Bytes        int64    `json:"bytes,omitempty"` // size of the file, all its parts together
	Tokenizer    string   `json:"tokenizer,omitempty"`
	Languages    []string `json:"languages,omitempty"`
}

// fileTypes are llama.cpp's names for general.file_type.
var fileTypes = map[uint64]string{0: "F32", 1: "F16", 2: "Q4_0", 3: "Q4_1", 7: "Q8_0", 8: "Q5_0", 9: "Q5_1", 10: "Q2_K",
	11: "Q3_K_S", 12: "Q3_K_M", 13: "Q3_K_L", 14: "Q4_K_S", 15: "Q4_K_M", 16: "Q5_K_S", 17: "Q5_K_M", 18: "Q6_K",
	19: "IQ2_XXS", 20: "IQ2_XS", 21: "Q2_K_S", 22: "IQ3_XS", 23: "IQ3_XXS", 24: "IQ1_S", 25: "IQ4_NL", 26: "IQ3_S",
	27: "IQ3_M", 28: "IQ2_S", 29: "IQ2_M", 30: "IQ4_XS", 31: "IQ1_M", 32: "BF16", 36: "TQ1_0", 37: "TQ2_0", 38: "MXFP4"}

var splitName = regexp.MustCompile(`-(\d{5})-of-(\d{5})\.gguf$`)

// ReadGGUF reads a model file's header. For a model split into parts, the weights in every part
// are counted.
func ReadGGUF(path string) (GGUFInfo, error) {
	info, err := readGGUF(path, true)
	if err != nil {
		return info, err
	}
	info.Parts = 1
	if m := splitName.FindStringSubmatch(path); m != nil && m[1] == "00001" {
		var n int
		fmt.Sscan(m[2], &n)
		for i := 2; i <= n; i++ {
			part := splitName.ReplaceAllString(path, fmt.Sprintf("-%05d-of-%s.gguf", i, m[2]))
			more, err := readGGUF(part, false)
			if err != nil {
				break
			}
			info.Params += more.Params
			info.Tensors += more.Tensors
			info.Bytes += more.Bytes
			info.Parts++
		}
	}
	return info, nil
}

type ggufReader struct {
	r   *bufio.Reader
	err error
}

func (g *ggufReader) read(v any) {
	if g.err == nil {
		g.err = binary.Read(g.r, binary.LittleEndian, v)
	}
}
func (g *ggufReader) u32() uint32 { var v uint32; g.read(&v); return v }
func (g *ggufReader) u64() uint64 { var v uint64; g.read(&v); return v }
func (g *ggufReader) str() string {
	n := g.u64()
	if g.err != nil {
		return ""
	}
	if n > 64<<20 {
		g.err = errors.New("a text field in the file is impossibly long")
		return ""
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(g.r, b); err != nil {
		g.err = err
	}
	return string(b)
}

// value reads one metadata value. Arrays are skipped (only their length is kept), except short
// ones of strings, which come back joined.
func (g *ggufReader) value(t uint32) any {
	switch t {
	case 0, 1, 7: // uint8, int8, bool
		var v uint8
		g.read(&v)
		return uint64(v)
	case 2, 3:
		var v uint16
		g.read(&v)
		return uint64(v)
	case 4:
		return uint64(g.u32())
	case 5:
		return uint64(int64(int32(g.u32())))
	case 6:
		return float64(math.Float32frombits(g.u32()))
	case 8:
		return g.str()
	case 9:
		et, n := g.u32(), g.u64()
		var list []string
		for i := uint64(0); i < n && g.err == nil; i++ {
			v := g.value(et)
			if s, ok := v.(string); ok && n <= 64 {
				list = append(list, s)
			}
		}
		return list
	case 10, 11:
		return g.u64()
	case 12:
		return math.Float64frombits(g.u64())
	}
	g.err = fmt.Errorf("unknown value type %d in the file", t)
	return nil
}

func readGGUF(path string, meta bool) (GGUFInfo, error) {
	var info GGUFInfo
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		info.Bytes = st.Size()
	}
	g := &ggufReader{r: bufio.NewReaderSize(f, 1<<20)}
	magic := make([]byte, 4)
	if _, err := io.ReadFull(g.r, magic); err != nil || string(magic) != "GGUF" {
		return info, errors.New("not a GGUF model file")
	}
	version := g.u32()
	var tensors, kvs uint64
	if version == 1 {
		tensors, kvs = uint64(g.u32()), uint64(g.u32())
	} else {
		tensors, kvs = g.u64(), g.u64()
	}
	if g.err != nil || tensors > 1<<24 || kvs > 1<<20 {
		return info, errors.New("the file's header is damaged")
	}
	kv := map[string]any{}
	for i := uint64(0); i < kvs && g.err == nil; i++ {
		k := g.str()
		v := g.value(g.u32())
		kv[k] = v
	}
	// Tensor descriptions: counting their sizes gives the exact number of weights.
	for i := uint64(0); i < tensors && g.err == nil; i++ {
		g.str()
		dims := g.u32()
		if dims > 8 {
			g.err = errors.New("a tensor in the file has too many dimensions")
			break
		}
		n := int64(1)
		for d := uint32(0); d < dims; d++ {
			n *= int64(g.u64())
		}
		g.u32() // type
		g.u64() // offset
		info.Params += n
		info.Tensors++
	}
	if g.err != nil {
		return info, fmt.Errorf("couldn't read the model file: %w", g.err)
	}
	if !meta {
		return info, nil
	}
	str := func(k string) string { s, _ := kv[k].(string); return s }
	num := func(k string) int64 { n, _ := kv[k].(uint64); return int64(n) }
	info.Arch = str("general.architecture")
	a := info.Arch
	info.Name = str("general.name")
	info.SizeLabel = str("general.size_label")
	info.License = str("general.license")
	if ft, ok := kv["general.file_type"].(uint64); ok {
		info.FileType = fileTypes[ft]
	}
	info.Context = num(a + ".context_length")
	info.Embedding = num(a + ".embedding_length")
	info.Layers = num(a + ".block_count")
	info.Heads = num(a + ".attention.head_count")
	info.KVHeads = num(a + ".attention.head_count_kv")
	info.KeyLength = num(a + ".attention.key_length")
	info.Sliding = num(a + ".attention.sliding_window")
	info.Experts = num(a + ".expert_count")
	info.ExpertsUsed = num(a + ".expert_used_count")
	info.Tokenizer = str("tokenizer.ggml.model")
	if l, ok := kv["general.languages"].([]string); ok {
		info.Languages = l
	}
	_, info.Pooling = kv[a+".pooling_type"]
	info.ChatTemplate = str("tokenizer.chat_template")
	info.Tools, info.Thinking = TemplateAbilities(info.ChatTemplate, info.Arch)
	return info, nil
}

// TemplateAbilities says whether a chat template can call tools and can think before answering.
func TemplateAbilities(tmpl, arch string) (tools, thinking bool) {
	t := strings.ToLower(tmpl)
	tools = strings.Contains(t, "tools") || strings.Contains(t, "tool_call") || strings.Contains(t, "<|tool")
	thinking = strings.Contains(t, "<think>") || strings.Contains(t, "enable_thinking") || strings.Contains(t, "reasoning_content") ||
		strings.Contains(t, "reasoning_effort") || strings.Contains(t, "thinking") || strings.HasPrefix(arch, "gpt-oss")
	return tools, thinking
}

var (
	infoMu    sync.Mutex
	infoCache = map[string]cachedInfo{}
)

type cachedInfo struct {
	mod  int64
	size int64
	info GGUFInfo
	err  error
}

// CachedInfo is ReadGGUF remembered until the file changes, for lists that show every model.
func CachedInfo(path string) (GGUFInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return GGUFInfo{}, err
	}
	infoMu.Lock()
	c, ok := infoCache[path]
	infoMu.Unlock()
	if ok && c.mod == st.ModTime().UnixNano() && c.size == st.Size() {
		return c.info, c.err
	}
	info, err := ReadGGUF(path)
	infoMu.Lock()
	infoCache[path] = cachedInfo{st.ModTime().UnixNano(), st.Size(), info, err}
	infoMu.Unlock()
	return info, err
}
