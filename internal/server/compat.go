// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// resolveModel finds an installed model by ID or name; with fallback it uses the default model.
func (s *Server) resolveModel(name string, fallback bool) *store.Model {
	name = strings.TrimSpace(name)
	if name != "" {
		if m, err := s.St.GetModel(name); err == nil {
			return m
		}
		list, _ := s.St.ListModels()
		base := strings.TrimSuffix(name, ":latest")
		for i := range list {
			m := &list[i]
			if strings.EqualFold(m.Name, name) || strings.EqualFold(m.CatalogID, base) || strings.EqualFold(m.ID, base) {
				return m
			}
		}
	}
	if !fallback && name != "" {
		return nil
	}
	if id := s.St.GetSetting("models.default", ""); id != "" {
		if m, err := s.St.GetModel(id); err == nil {
			return m
		}
	}
	if list, _ := s.St.ListModels(); len(list) > 0 {
		return &list[0]
	}
	return nil
}

func oaiError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": msg, "type": "invalid_request_error"}})
}

// proxyByModel forwards an OpenAI/Anthropic-style request to the engine running the named model.
// fallback lets tools that ask for their own model names (like Claude Code) use the default model.
func (s *Server) proxyByModel(path string, fallback bool) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u *store.User) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			oaiError(w, http.StatusBadRequest, "couldn't read the request")
			return
		}
		var head struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(body, &head)
		mod := s.resolveModel(head.Model, fallback || head.Model == "")
		if mod == nil {
			oaiError(w, http.StatusNotFound, "no installed model called "+head.Model)
			return
		}
		runner, err := s.Eng.Ensure(r.Context(), mod)
		if err != nil {
			oaiError(w, http.StatusBadGateway, err.Error())
			return
		}
		defer s.Eng.Use(runner)()
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, runner.Base()+path, bytes.NewReader(body))
		for _, h := range []string{"Content-Type", "Accept", "Anthropic-Version", "Anthropic-Beta"} {
			if v := r.Header.Get(h); v != "" {
				req.Header.Set(h, v)
			}
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			oaiError(w, http.StatusBadGateway, "the engine didn't answer")
			return
		}
		defer resp.Body.Close()
		for _, h := range []string{"Content-Type", "Cache-Control"} {
			if v := resp.Header.Get(h); v != "" {
				w.Header().Set(h, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		copyFlush(w, resp.Body, func() { s.Eng.Touch(mod.ID) })
	}
}

func copyFlush(w http.ResponseWriter, r io.Reader, tick func()) {
	f, _ := w.(http.Flusher)
	buf := make([]byte, 16*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if f != nil {
				f.Flush()
			}
			if tick != nil {
				tick()
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *Server) handleOAIModels(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, _ := s.St.ListModels()
	data := []map[string]any{}
	for _, m := range list {
		data = append(data, map[string]any{"id": m.ID, "object": "model", "created": m.AddedAt, "owned_by": "coffeetalk", "name": m.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

// --- Ollama-compatible API ---
// Lets apps made for Ollama (Open WebUI, editor plugins, scripts) use CoffeeTalk's models.
// From this same computer it works without a key (like Ollama itself) unless turned off in Settings;
// from anywhere else it needs an API key.

func (s *Server) ollamaGate(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil && !(IsLocal(r) && fromThisComputersPages(r) && s.St.GetSetting("api.ollamaLocal", "1") == "1") {
			writeErr(w, http.StatusUnauthorized, "add an API key (Account → API keys) as a Bearer token")
			return
		}
		h(w, r)
	}
}

// fromThisComputersPages reports whether a request without a key may be from a program here, not
// from a website open in this computer's browser. Browsers send some requests to other addresses
// without asking first, so any site could have made this computer's models work for it; and a site
// whose name was pointed at 127.0.0.1 could have read the answers too. Ollama checks the same two
// headers: a browser says which page is asking (Origin), and Host is the name it was asked for.
func fromThisComputersPages(r *http.Request) bool {
	if !localName(r.Host) {
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return localName(u.Host)
	case "app", "file", "tauri", "vscode-webview", "vscode-file": // desktop apps, as in Ollama
		return true
	}
	return false
}

// localName reports whether a host (with or without a port) is an address, or a name only this
// computer or home network uses.
func localName(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	if name, err := os.Hostname(); err == nil && strings.EqualFold(host, name) {
		return true
	}
	for _, end := range []string{".localhost", ".local", ".internal"} {
		if strings.HasSuffix(host, end) {
			return true
		}
	}
	return false
}

func (s *Server) handleOllamaVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": "0.20.0"})
}

func ollamaDetails(m store.Model) map[string]any {
	q := ""
	if parts := strings.Split(strings.TrimSuffix(m.Path, ".gguf"), "-"); len(parts) > 1 {
		q = parts[len(parts)-1]
	}
	return map[string]any{"format": "gguf", "family": "", "families": nil, "parameter_size": "", "quantization_level": strings.ToUpper(q)}
}

func (s *Server) handleOllamaTags(w http.ResponseWriter, r *http.Request) {
	list, _ := s.St.ListModels()
	out := []map[string]any{}
	for _, m := range list {
		out = append(out, map[string]any{"name": m.ID, "model": m.ID, "modified_at": time.Unix(m.AddedAt, 0).Format(time.RFC3339),
			"size": m.Size, "digest": m.ID, "details": ollamaDetails(m)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out})
}

func (s *Server) handleOllamaPs(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	idle := s.Eng.Idle()
	for _, run := range s.Eng.Status().Running {
		if m, err := s.St.GetModel(run.ModelID); err == nil {
			expires := run.LastUsed.Add(idle)
			if idle == 0 { // kept loaded until CoffeeTalk closes
				expires = run.LastUsed.AddDate(100, 0, 0)
			}
			out = append(out, map[string]any{"name": m.ID, "model": m.ID, "size": m.Size, "digest": m.ID, "details": ollamaDetails(*m),
				"expires_at": expires.Format(time.RFC3339), "size_vram": 0})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": out})
}

func (s *Server) handleOllamaShow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model string `json:"model"`
		Name  string `json:"name"`
	}
	_ = readJSON(r, &in)
	if in.Model == "" {
		in.Model = in.Name
	}
	m := s.resolveModel(in.Model, false)
	if m == nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	info, err := models.CachedInfo(m.Path)
	set := engine.ParseSettings(m.Settings)
	caps := []string{"completion"}
	if set.Embedding || info.Pooling {
		caps = []string{"embedding"}
	}
	if err != nil || info.Tools {
		caps = append(caps, "tools")
	}
	if info.Thinking {
		caps = append(caps, "thinking")
	}
	if m.MMProj != "" {
		caps = append(caps, "vision")
	}
	details := ollamaDetails(*m)
	mi := map[string]any{}
	var params []string
	if err == nil {
		details["family"], details["families"] = info.Arch, []string{info.Arch}
		if info.FileType != "" {
			details["quantization_level"] = info.FileType
		}
		details["parameter_size"] = info.SizeLabel
		if info.SizeLabel == "" && info.Params > 0 {
			details["parameter_size"] = fmt.Sprintf("%.1fB", float64(info.Params)/1e9)
		}
		mi["general.architecture"], mi["general.parameter_count"] = info.Arch, info.Params
		if info.Context > 0 {
			mi[info.Arch+".context_length"] = info.Context
		}
		if info.Embedding > 0 {
			mi[info.Arch+".embedding_length"] = info.Embedding
		}
		if info.Layers > 0 {
			mi[info.Arch+".block_count"] = info.Layers
		}
		if info.Experts > 0 {
			mi[info.Arch+".expert_count"], mi[info.Arch+".expert_used_count"] = info.Experts, info.ExpertsUsed
		}
	}
	if set.Context > 0 {
		params = append(params, fmt.Sprintf("num_ctx %d", set.Context))
	}
	modelfile := "# Modelfile generated by CoffeeTalk\nFROM " + m.Path + "\n"
	if m.MMProj != "" {
		modelfile += "ADAPTER " + m.MMProj + "\n"
	}
	for _, p := range params {
		modelfile += "PARAMETER " + p + "\n"
	}
	license := ""
	if err == nil {
		license = info.License
	}
	writeJSON(w, http.StatusOK, map[string]any{"modelfile": modelfile, "parameters": strings.Join(params, "\n"), "template": info.ChatTemplate,
		"license": license, "details": details, "model_info": mi, "capabilities": caps, "modified_at": time.Unix(m.AddedAt, 0).Format(time.RFC3339)})
}

type ollamaMsg struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images"`
}

type ollamaChatReq struct {
	Model    string         `json:"model"`
	Messages []ollamaMsg    `json:"messages"`
	Prompt   string         `json:"prompt"`
	System   string         `json:"system"`
	Images   []string       `json:"images"`
	Stream   *bool          `json:"stream"`
	Options  map[string]any `json:"options"`
	// Structured replies: "json", or a JSON schema the reply must follow.
	Format    json.RawMessage `json:"format"`
	Think     *bool           `json:"think"`
	KeepAlive json.RawMessage `json:"keep_alive"`
}

func (s *Server) handleOllamaChat(w http.ResponseWriter, r *http.Request) { s.ollamaRun(w, r, false) }
func (s *Server) handleOllamaGenerate(w http.ResponseWriter, r *http.Request) {
	s.ollamaRun(w, r, true)
}

func (s *Server) ollamaRun(w http.ResponseWriter, r *http.Request, generate bool) {
	var in ollamaChatReq
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	mod := s.resolveModel(in.Model, false)
	if mod == nil {
		writeErr(w, http.StatusNotFound, "model '"+in.Model+"' not found")
		return
	}
	// Nothing to answer and keep_alive 0: just unload, like Ollama (without loading it first).
	if keepAliveZero(in.KeepAlive) && ((generate && in.Prompt == "") || (!generate && len(in.Messages) == 0)) {
		s.Eng.StopUnused(mod.ID)
		out := map[string]any{"model": mod.ID, "created_at": time.Now().Format(time.RFC3339), "done": true, "done_reason": "unload"}
		if generate {
			out["response"] = ""
		} else {
			out["message"] = map[string]string{"role": "assistant", "content": ""}
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if generate {
		in.Messages = nil
		if in.System != "" {
			in.Messages = append(in.Messages, ollamaMsg{Role: "system", Content: in.System})
		}
		in.Messages = append(in.Messages, ollamaMsg{Role: "user", Content: in.Prompt, Images: in.Images})
		if in.Prompt == "" {
			// An empty prompt just loads the model, like Ollama.
			if _, err := s.Eng.Ensure(r.Context(), mod); err != nil {
				writeErr(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"model": mod.ID, "created_at": time.Now().Format(time.RFC3339), "response": "", "done": true})
			return
		}
	}
	var msgs []map[string]any
	for _, m := range in.Messages {
		if len(m.Images) > 0 {
			parts := []map[string]any{}
			for _, img := range m.Images {
				if !strings.HasPrefix(img, "data:") {
					img = "data:image/png;base64," + img
				}
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": img}})
			}
			parts = append(parts, map[string]any{"type": "text", "text": m.Content})
			msgs = append(msgs, map[string]any{"role": m.Role, "content": parts})
		} else {
			msgs = append(msgs, map[string]any{"role": m.Role, "content": m.Content})
		}
	}
	body := map[string]any{"model": mod.ID, "messages": msgs, "stream": true}
	optMap := map[string]string{"temperature": "temperature", "top_p": "top_p", "top_k": "top_k", "min_p": "min_p", "num_predict": "max_tokens", "seed": "seed", "stop": "stop", "repeat_penalty": "repeat_penalty"}
	for k, v := range in.Options {
		if nk, ok := optMap[k]; ok {
			body[nk] = v
		}
	}
	if f := ollamaFormat(in.Format); f != nil {
		body["response_format"] = f
	}
	if in.Think != nil && !*in.Think {
		body["chat_template_kwargs"] = quickThinking
	}
	if keepAliveZero(in.KeepAlive) {
		defer s.Eng.StopUnused(mod.ID)
	}
	runner, err := s.Eng.Ensure(r.Context(), mod)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	defer s.Eng.Use(runner)()
	stream := in.Stream == nil || *in.Stream
	start := time.Now()
	f, _ := w.(http.Flusher)
	if stream {
		w.Header().Set("Content-Type", "application/x-ndjson")
	}
	var full, thinking strings.Builder
	line := func(content, think string, done bool, tokens int) map[string]any {
		o := map[string]any{"model": mod.ID, "created_at": time.Now().UTC().Format(time.RFC3339Nano), "done": done}
		if generate {
			o["response"] = content
			if think != "" {
				o["thinking"] = think
			}
		} else {
			msg := map[string]any{"role": "assistant", "content": content}
			if think != "" {
				msg["thinking"] = think
			}
			o["message"] = msg
		}
		if done {
			o["done_reason"] = "stop"
			o["total_duration"] = time.Since(start).Nanoseconds()
			o["eval_count"] = tokens
		}
		return o
	}
	enc := json.NewEncoder(w)
	res, err := streamChat(r.Context(), runner.Base(), body, func(kind, text string) {
		s.Eng.Touch(mod.ID)
		if kind == "reasoning" {
			thinking.WriteString(text)
			if stream {
				_ = enc.Encode(line("", text, false, 0))
			}
		} else {
			full.WriteString(text)
			if stream {
				_ = enc.Encode(line(text, "", false, 0))
			}
		}
		if stream && f != nil {
			f.Flush()
		}
	})
	if err != nil && !stream {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if err != nil && context.Cause(r.Context()) == nil {
		_ = enc.Encode(map[string]any{"error": err.Error()})
		return
	}
	if stream {
		_ = enc.Encode(line("", "", true, res.tokens))
		return
	}
	writeJSON(w, http.StatusOK, line(full.String(), thinking.String(), true, res.tokens))
}
