package models

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// RepairPaths finds models whose saved file paths no longer exist and, when the same file is in
// this models folder, saves its new place. The database keeps full paths, so moving the data
// folder (by hand, or with Settings > Move data and then deleting the old copy) used to leave
// every model pointing at the old folder. Imported files and Ollama models outside the models
// folder are left alone. It returns how many models it fixed.
func (m *Manager) RepairPaths() int {
	list, err := m.st.ListModels()
	if err != nil {
		log.Println("checking model files:", err)
		return 0
	}
	fixed := 0
	for i := range list {
		mod := &list[i]
		path, okPath := m.relocate(mod.Path)
		mmproj, okProj := m.relocate(mod.MMProj)
		if !okPath && !okProj {
			continue
		}
		mod.Path, mod.MMProj = path, mmproj
		if err := m.st.SaveModel(mod); err != nil {
			log.Printf("couldn't save the new place of %s: %v", mod.Name, err)
			continue
		}
		log.Printf("Model %s moved; now using %s", mod.Name, mod.Path)
		fixed++
	}
	return fixed
}

// relocate returns where a missing file is now, and true when that differs from path.
func (m *Manager) relocate(path string) (string, bool) {
	if path == "" || exists(path) {
		return path, false
	}
	rel := underModels(path)
	if rel == "" {
		return path, false
	}
	moved := filepath.Join(m.Dir, filepath.FromSlash(rel))
	if !exists(moved) {
		return path, false
	}
	return moved, true
}

// underModels is the part of path after its last "models" folder, with forward slashes, or ""
// when it has none. The saved path may come from another system, so both slashes count.
func underModels(path string) string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	for i := len(parts) - 2; i >= 0; i-- {
		if strings.EqualFold(parts[i], "models") {
			return strings.Join(parts[i+1:], "/")
		}
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
