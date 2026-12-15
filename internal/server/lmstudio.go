// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// LM Studio's REST API (/api/v0), so apps and scripts made for LM Studio work with CoffeeTalk too.
// The chat, completion and embedding calls are the same as the OpenAI-style ones under /v1; the
// model list says more about each model (its kind, family, quantization, whether it's loaded and
// how long a conversation it can hold).

func (s *Server) lmModel(m store.Model, loaded bool) map[string]any {
	info, _ := models.CachedInfo(m.Path)
	kind := "llm"
	switch {
	case engine.ParseSettings(m.Settings).Embedding || info.Pooling:
		kind = "embeddings"
	case m.MMProj != "":
		kind = "vlm"
	}
	publisher := ""
	if m.Repo != "" {
		publisher, _, _ = strings.Cut(m.Repo, "/")
	}
	state := "not-loaded"
	if loaded {
		state = "loaded"
	}
	out := map[string]any{"id": m.ID, "object": "model", "type": kind, "publisher": publisher, "arch": info.Arch,
		"compatibility_type": "gguf", "quantization": info.FileType, "state": state, "max_context_length": info.Context}
	var caps []string
	if info.Tools {
		caps = append(caps, "tool_use")
	}
	if len(caps) > 0 {
		out["capabilities"] = caps
	}
	return out
}

func (s *Server) handleLMModels(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, _ := s.St.ListModels()
	loaded, _ := s.Eng.Snapshot()
	data := []map[string]any{}
	for _, m := range list {
		data = append(data, s.lmModel(m, loaded[m.ID]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func (s *Server) handleLMModel(w http.ResponseWriter, r *http.Request, u *store.User) {
	m := s.resolveModel(r.PathValue("model"), false)
	if m == nil {
		oaiError(w, http.StatusNotFound, "model not found")
		return
	}
	loaded, _ := s.Eng.Snapshot()
	writeJSON(w, http.StatusOK, s.lmModel(*m, loaded[m.ID]))
}

// handleCopyModel makes another entry for a model's file with its own settings (like `ollama cp`).
func (s *Server) handleCopyModel(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Name string `json:"name"`
	}
	_ = readJSON(r, &in)
	m, err := s.Models.Copy(r.PathValue("id"), in.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// handleOllamaCopy is Ollama's /api/copy: {"source": "…", "destination": "…"}.
func (s *Server) handleOllamaCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source      string `json:"source"`
		Destination string `json:"destination"`
	}
	if err := readJSON(r, &in); err != nil || in.Source == "" || in.Destination == "" {
		writeErr(w, http.StatusBadRequest, "give a source and a destination")
		return
	}
	src := s.resolveModel(in.Source, false)
	if src == nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	if _, err := s.Models.Copy(src.ID, strings.TrimSuffix(in.Destination, ":latest")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
}
