package models

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kabifff/Kaffeprat/internal/store"
)

func TestUnderModels(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\x\AppData\Local\Kaffeprat\models\unsloth\g-GGUF\g.gguf`: "unsloth/g-GGUF/g.gguf",
		"/home/x/.local/share/kaffeprat/models/org/r/m.gguf":            "org/r/m.gguf",
		`D:\Models\models\org\m.gguf`:                                    "org/m.gguf", // the last "models" counts
		`C:\Downloads\m.gguf`:                                            "",
		`C:\stuff\models`:                                                "",
	} {
		if got := underModels(in); got != want {
			t.Errorf("underModels(%q) = %q, want %q", in, got, want)
		}
	}
}

// A data folder moved by hand: models saved with the old folder's paths find their files again.
func TestRepairPathsAfterMove(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "kp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	modelsDir := filepath.Join(dir, "new", "models")
	write := func(rel string) string {
		p := filepath.Join(modelsDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("gguf"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	main, proj := write("org/repo/m.gguf"), write("org/repo/mmproj-F16.gguf")
	kept := write("org/other/k.gguf")
	old := filepath.Join(dir, "old", "models", "org", "repo")
	for _, m := range []store.Model{
		{ID: "moved", Name: "Moved", Source: "catalog", Path: filepath.Join(old, "m.gguf"), MMProj: filepath.Join(old, "mmproj-F16.gguf")},
		{ID: "fine", Name: "Fine", Source: "catalog", Path: kept},
		{ID: "gone", Name: "Gone", Source: "file", Path: filepath.Join(dir, "elsewhere", "x.gguf")},
	} {
		m := m
		if err := st.SaveModel(&m); err != nil {
			t.Fatal(err)
		}
	}
	mgr := NewManager(modelsDir, st)
	if n := mgr.RepairPaths(); n != 1 {
		t.Fatalf("fixed %d models, want 1", n)
	}
	for id, want := range map[string][2]string{
		"moved": {main, proj},
		"fine":  {kept, ""},
		"gone":  {filepath.Join(dir, "elsewhere", "x.gguf"), ""},
	} {
		m, err := st.GetModel(id)
		if err != nil {
			t.Fatal(err)
		}
		if m.Path != want[0] || m.MMProj != want[1] {
			t.Errorf("%s: path %q mmproj %q, want %q %q", id, m.Path, m.MMProj, want[0], want[1])
		}
	}
	if n := mgr.RepairPaths(); n != 0 {
		t.Errorf("second run fixed %d, want 0", n)
	}
}
