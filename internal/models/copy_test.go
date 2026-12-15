// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func TestCopyKeepsTheSharedFile(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "kp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	modelsDir := filepath.Join(dir, "models")
	file := filepath.Join(modelsDir, "qwen", "qwen.gguf")
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, []byte("GGUF"), 0o644)
	_ = st.SaveModel(&store.Model{ID: "qwen", Name: "Qwen", Source: "catalog", Path: file, Settings: `{"ctx":4096}`})
	mgr := NewManager(modelsDir, st)
	c, err := mgr.Copy("qwen", "Qwen long memory")
	if err != nil || c.ID != "qwen-long-memory" || c.Path != file || c.Settings != `{"ctx":4096}` {
		t.Fatalf("copy: %+v %v", c, err)
	}
	if c2, _ := mgr.Copy("qwen", "Qwen long memory"); c2.ID != "qwen-long-memory-2" {
		t.Fatalf("a second copy with the same name needs its own ID: %q", c2.ID)
	}
	// Removing the original keeps the file while copies use it.
	if err := mgr.Delete("qwen"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("the file went while a copy still uses it")
	}
	_ = mgr.Delete("qwen-long-memory")
	_ = mgr.Delete("qwen-long-memory-2")
	if _, err := os.Stat(file); err == nil {
		t.Fatal("the file should go with the last entry using it")
	}
}
