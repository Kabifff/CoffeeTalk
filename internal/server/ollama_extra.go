// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// The rest of Ollama's API that apps such as Open WebUI use: pulling and deleting models,
// embeddings, structured (JSON) replies and unloading with keep_alive.

// ollamaAdmin lets only an admin's API key (or an admin signed in here) change the models.
func (s *Server) ollamaAdmin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil || !u.IsAdmin {
			writeErr(w, http.StatusForbidden, "adding and removing models needs an admin's API key (Account → API keys)")
			return
		}
		h(w, r)
	}
}

// ollamaFormat turns Ollama's "format" ("json" or a JSON schema) into the engine's response_format.
func ollamaFormat(raw json.RawMessage) map[string]any {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" || t == `""` {
		return nil
	}
	if t == `"json"` {
		return map[string]any{"type": "json_object"}
	}
	var schema map[string]any
	if json.Unmarshal(raw, &schema) == nil && len(schema) > 0 {
		return map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "reply", "schema": schema}}
	}
	return nil
}

// keepAliveZero reports whether keep_alive asks to unload the model straight away (0, "0", "0s").
func keepAliveZero(raw json.RawMessage) bool {
	t := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	return t == "0" || t == "0s" || t == "0m"
}

// handleOllamaDelete removes a model, like `ollama rm`.
func (s *Server) handleOllamaDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model string `json:"model"`
		Name  string `json:"name"`
	}
	_ = readJSON(r, &in)
	if in.Model == "" {
		in.Model = in.Name
	}
	// Never fall back to the default model: deleting needs a name.
	if strings.TrimSpace(in.Model) == "" {
		writeErr(w, http.StatusBadRequest, "model is required")
		return
	}
	m := s.resolveModel(in.Model, false)
	if m == nil {
		writeErr(w, http.StatusNotFound, "model '"+in.Model+"' not found")
		return
	}
	s.Eng.Stop(m.ID)
	if err := s.Models.Delete(m.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.St.GetSetting("models.default", "") == m.ID {
		_ = s.St.SetSetting("models.default", "")
	}
	w.WriteHeader(http.StatusOK)
}

// pullRequest works out what to download for an Ollama model name: a catalog model's ID, or a
// Hugging Face GGUF repository written the way Ollama does, hf.co/owner/repo:Q4_K_M.
func (s *Server) pullRequest(r *http.Request, name string) (models.Request, error) {
	name = strings.TrimSpace(name)
	for _, p := range []string{"https://", "http://", "hf.co/", "huggingface.co/"} {
		if strings.HasPrefix(strings.ToLower(name), p) {
			name = name[len(p):]
			if p == "https://" || p == "http://" {
				for _, h := range []string{"hf.co/", "huggingface.co/"} {
					name = strings.TrimPrefix(name, h)
				}
			}
		}
	}
	repo, quant, _ := strings.Cut(name, ":")
	if !strings.Contains(repo, "/") {
		return models.Request{CatalogID: strings.TrimSuffix(name, ":latest")}, nil
	}
	files, err := s.Models.HubFiles(r.Context(), repo)
	if err != nil {
		return models.Request{}, err
	}
	if quant == "" || strings.EqualFold(quant, "latest") {
		quant = "Q4_K_M"
	}
	var pick, proj *models.HubFile
	for i := range files {
		f := &files[i]
		if f.IsMM {
			if proj == nil || strings.Contains(strings.ToUpper(f.Name), "F16") {
				proj = f
			}
			continue
		}
		if strings.EqualFold(f.Quant, quant) || strings.EqualFold(f.Quant, "UD-"+quant) {
			if pick == nil {
				pick = f
			}
		}
	}
	if pick == nil {
		return models.Request{}, errors.New("no " + quant + " file in " + repo)
	}
	req := models.Request{Repo: repo, Files: pick.Parts, Name: strings.TrimSuffix(repo[strings.Index(repo, "/")+1:], "-GGUF") + " " + pick.Quant}
	if proj != nil {
		req.MMProj = proj.Parts[0]
	}
	return req, nil
}

// handleOllamaPull downloads a model, like `ollama pull`, streaming progress as Ollama does.
func (s *Server) handleOllamaPull(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model  string `json:"model"`
		Name   string `json:"name"`
		Stream *bool  `json:"stream"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Model == "" {
		in.Model = in.Name
	}
	if m := s.resolveModel(in.Model, false); m != nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "success"})
		return
	}
	req, err := s.pullRequest(r, in.Model)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	id, err := s.Models.Start(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	stream := in.Stream == nil || *in.Stream
	enc := json.NewEncoder(w)
	f, _ := w.(http.Flusher)
	if stream {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_ = enc.Encode(map[string]string{"status": "pulling manifest"})
	}
	for {
		var job *models.Job
		for _, j := range s.Models.Jobs() {
			if j.ID == id {
				job = &j
				break
			}
		}
		switch {
		case job == nil || job.Status == "done":
			if stream {
				_ = enc.Encode(map[string]string{"status": "success"})
			} else {
				writeJSON(w, http.StatusOK, map[string]string{"status": "success"})
			}
			return
		case job.Status == "failed" || job.Status == "cancelled":
			msg := job.Error
			if msg == "" {
				msg = "the download was " + job.Status
			}
			if stream {
				_ = enc.Encode(map[string]string{"error": msg})
			} else {
				writeErr(w, http.StatusBadGateway, msg)
			}
			return
		}
		if stream {
			_ = enc.Encode(map[string]any{"status": "pulling " + job.File, "digest": job.ID, "total": job.Total, "completed": job.Done})
			if f != nil {
				f.Flush()
			}
		}
		select {
		case <-r.Context().Done():
			return // the download carries on; Models shows it
		case <-time.After(time.Second):
		}
	}
}

// handleOllamaEmbed answers /api/embed (many inputs) and the older /api/embeddings (one prompt)
// using the engine's OpenAI-style embeddings.
func (s *Server) handleOllamaEmbed(legacy bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model     string          `json:"model"`
			Input     json.RawMessage `json:"input"`
			Prompt    string          `json:"prompt"`
			KeepAlive json.RawMessage `json:"keep_alive"`
		}
		if err := readJSON(r, &in); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		mod := s.resolveModel(in.Model, false)
		if mod == nil {
			writeErr(w, http.StatusNotFound, "model '"+in.Model+"' not found")
			return
		}
		var input any = in.Prompt
		if !legacy {
			_ = json.Unmarshal(in.Input, &input)
		}
		embs, err := s.embed(r, mod, input)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		if keepAliveZero(in.KeepAlive) {
			s.Eng.StopUnused(mod.ID)
		}
		if legacy {
			var first []float64
			if len(embs) > 0 {
				first = embs[0]
			}
			writeJSON(w, http.StatusOK, map[string]any{"embedding": first})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"model": mod.ID, "embeddings": embs})
	}
}

func (s *Server) embed(r *http.Request, mod *store.Model, input any) ([][]float64, error) {
	return s.embedCtx(r.Context(), mod, input)
}

func (s *Server) embedCtx(ctx context.Context, mod *store.Model, input any) ([][]float64, error) {
	runner, err := s.Eng.Ensure(ctx, mod)
	if err != nil {
		return nil, err
	}
	defer s.Eng.Use(runner)()
	b, _ := json.Marshal(map[string]any{"model": mod.ID, "input": input})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, runner.Base()+"/v1/embeddings", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("the engine didn't answer")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("the engine's answer was cut short: %w", err)
	}
	var out struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil && resp.StatusCode == http.StatusOK {
		return nil, errors.New("couldn't read the engine's answer")
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(raw))
		if out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
		return nil, errors.New(msg + " (turn on “Embedding model” in this model's settings)")
	}
	embs := make([][]float64, 0, len(out.Data))
	for _, d := range out.Data {
		embs = append(embs, d.Embedding)
	}
	return embs, nil
}
