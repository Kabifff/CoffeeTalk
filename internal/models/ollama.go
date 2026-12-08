// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// OllamaDir finds the folder where Ollama keeps its models.
func OllamaDir() string {
	if v := os.Getenv("OLLAMA_MODELS"); v != "" {
		return v
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ollama", "models")
	}
	return ""
}

// ImportOllama registers models you already downloaded with Ollama, without copying them.
// Ollama keeps each model as a plain GGUF "blob"; llama.cpp can read those directly.
// Models that Ollama runs on its own newer engine may not load in llama.cpp; those are skipped when loading fails.
func (m *Manager) ImportOllama(dir string) ([]store.Model, error) {
	if dir == "" {
		dir = OllamaDir()
	}
	manifests := filepath.Join(dir, "manifests")
	var added []store.Model
	err := filepath.WalkDir(manifests, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(manifests, p)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 3 {
			return nil
		}
		// registry/namespace/model/tag → show as model:tag (namespace only if it isn't "library")
		tag := parts[len(parts)-1]
		model := parts[len(parts)-2]
		ns := parts[len(parts)-3]
		label := model + ":" + tag
		if ns != "library" {
			label = ns + "/" + label
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		var man struct {
			Layers []struct {
				MediaType string `json:"mediaType"`
				Digest    string `json:"digest"`
				Size      int64  `json:"size"`
			} `json:"layers"`
		}
		if json.Unmarshal(data, &man) != nil {
			return nil
		}
		var modelBlob, projBlob string
		var size int64
		for _, l := range man.Layers {
			blob := filepath.Join(dir, "blobs", strings.Replace(l.Digest, ":", "-", 1))
			switch l.MediaType {
			case "application/vnd.ollama.image.model":
				if modelBlob == "" {
					modelBlob, size = blob, l.Size
				}
			case "application/vnd.ollama.image.projector":
				projBlob = blob
			}
		}
		if modelBlob == "" || strings.HasSuffix(tag, "cloud") || !isGGUF(modelBlob) {
			return nil
		}
		id := "ollama--" + regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(strings.ToLower(label), "-")
		mod := store.Model{ID: id, Name: label + " (from Ollama)", Source: "ollama", Path: modelBlob, MMProj: projBlob, Size: size}
		if old, err := m.st.GetModel(id); err == nil {
			mod.Settings = old.Settings
		}
		if m.st.SaveModel(&mod) == nil {
			added = append(added, mod)
		}
		return nil
	})
	if added == nil {
		added = []store.Model{}
	}
	return added, err
}
