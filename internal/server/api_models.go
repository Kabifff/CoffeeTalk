// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/desktop"
	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

type modelView struct {
	store.Model
	Loaded  bool            `json:"loaded"`
	Loading *engine.Loading `json:"loading,omitempty"` // set while it's being loaded
	Vision  bool            `json:"vision"`
	// What its GGUF file says it can do, like LM Studio's model badges and Ollama's capabilities.
	Tools     bool   `json:"tools"`
	Thinking  bool   `json:"thinking"`
	Params    int64  `json:"params,omitempty"`
	Context   int64  `json:"context,omitempty"`
	CtxSize   int    `json:"ctxSize,omitempty"` // loaded: how many tokens a conversation can hold now
	Arch      string `json:"arch,omitempty"`
	Quant     string `json:"quant,omitempty"`
	SizeLabel string `json:"sizeLabel,omitempty"`
	Experts   int64  `json:"experts,omitempty"`
	models.Traits
}

func (s *Server) installedModels() []modelView {
	list, _ := s.St.ListModels()
	loaded, loading := s.Eng.Snapshot()
	out := []modelView{}
	for _, m := range list {
		v := modelView{Model: m, Loaded: loaded[m.ID], CtxSize: s.Eng.LoadedContext(m.ID), Vision: m.MMProj != ""}
		info, err := models.CachedInfo(m.Path)
		if err == nil {
			v.Tools, v.Thinking, v.Params, v.Context, v.Arch, v.Quant, v.SizeLabel = info.Tools, info.Thinking, info.Params, info.Context, info.Arch, info.FileType, info.SizeLabel
			v.Experts = info.Experts
		} else {
			info = models.GGUFInfo{}
		}
		v.Traits = models.TraitsOf(m, info, engine.ParseSettings(m.Settings).Context)
		if l, ok := loading[m.ID]; ok {
			v.Loading = &l
		}
		out = append(out, v)
	}
	return out
}

// handleModelInfo shows what a model's file says about it, like LM Studio's model inspector and
// `ollama show`: family, size, context length, layers, chat template and what it can do.
func (s *Server) handleModelInfo(w http.ResponseWriter, r *http.Request, u *store.User) {
	m, err := s.St.GetModel(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "no such model")
		return
	}
	info, err := models.ReadGGUF(m.Path)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "couldn't read the model file: "+err.Error())
		return
	}
	out := map[string]any{"info": info, "vision": m.MMProj != "", "size": m.Size, "name": m.Name, "source": m.Source, "repo": m.Repo}
	if u.IsAdmin {
		out["path"], out["mmproj"] = m.Path, m.MMProj
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request, u *store.User) {
	views := s.installedModels()
	if !u.IsAdmin {
		for i := range views {
			views[i].Path, views[i].MMProj = "", "" // file paths are only for admins
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": views, "default": s.St.GetSetting("models.default", "")})
}

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request, u *store.User) {
	installed := map[string]bool{}
	list, _ := s.St.ListModels()
	for _, m := range list {
		if m.CatalogID != "" {
			installed[m.CatalogID] = true
		}
	}
	type entry struct {
		models.Entry
		Installed bool `json:"installed"`
	}
	out := []entry{}
	for _, e := range models.Catalog() {
		out = append(out, entry{e, installed[e.ID]})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request, u *store.User) {
	var req models.Request
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := s.Models.Start(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (s *Server) handleDownloads(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, s.Models.Jobs())
}

func (s *Server) handleCancelDownload(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.Models.Cancel(r.PathValue("id"))
	ok(w)
}

func (s *Server) handleUpdateModel(w http.ResponseWriter, r *http.Request, u *store.User) {
	m, err := s.St.GetModel(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	var in struct {
		Name     *string               `json:"name"`
		Settings *engine.ModelSettings `json:"settings"`
		Default  *bool                 `json:"default"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		m.Name = strings.TrimSpace(*in.Name)
	}
	reload := false
	if in.Settings != nil {
		if g := in.Settings.GPULayers; g != "" && g != "auto" && g != "all" {
			if _, err := strconv.Atoi(g); err != nil {
				writeErr(w, http.StatusBadRequest, "layers on the graphics card must be “all”, “auto” or a number")
				return
			}
		}
		in.Settings.Reply = replyDefaults(in.Settings.Reply)
		reload = !in.Settings.SameLoad(engine.ParseSettings(m.Settings))
		b, _ := json.Marshal(in.Settings)
		m.Settings = string(b)
	}
	if in.Default != nil && *in.Default {
		_ = s.St.SetSetting("models.default", m.ID)
	}
	if err := s.St.SaveModel(m); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if reload {
		s.Eng.Stop(m.ID) // reload with the new settings next time
	}
	writeJSON(w, http.StatusOK, struct {
		*store.Model
		Reload bool `json:"reload"` // the model has to load again to use the new settings
	}{m, reload})
}

func (s *Server) handleDeleteModel(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := r.PathValue("id")
	s.Eng.Stop(id)
	if err := s.Models.Delete(id); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't remove the model: "+err.Error())
		return
	}
	if s.St.GetSetting("models.default", "") == id {
		_ = s.St.SetSetting("models.default", "")
	}
	ok(w)
}

// handleModelFit says whether a model fits in the memory that's free now, for the warning before
// loading one that doesn't. It's only advice: loading works either way.
func (s *Server) handleModelFit(w http.ResponseWriter, r *http.Request, u *store.User) {
	m, err := s.St.GetModel(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	writeJSON(w, http.StatusOK, s.Eng.Fit(m))
}

// handleLoadModel loads a model and answers once it's ready. Like a reply (see jobs.go), the load
// belongs to the computer: it carries on when the page that asked goes away (the phone app
// switching to another app, a window minimized, a dropped connection, a proxy giving up on a long
// wait), and that page catches up when it's back. Only Stop, choosing another model, or CoffeeTalk
// closing ends it early. A reply being written by another model is finished first.
func (s *Server) handleLoadModel(w http.ResponseWriter, r *http.Request, u *store.User) {
	m, err := s.St.GetModel(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "model not found")
		return
	}
	s.learn.interrupt() // looking for things to remember can wait; it isn't a reply
	if _, err := s.Eng.Ensure(context.WithoutCancel(r.Context()), m); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	ok(w)
}

func (s *Server) handleUnloadModel(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.Eng.Stop(r.PathValue("id"))
	ok(w)
}

func (s *Server) handleModelLogs(w http.ResponseWriter, r *http.Request, u *store.User) {
	writeJSON(w, http.StatusOK, map[string]string{"log": s.Eng.Logs(r.PathValue("id"))})
}

func (s *Server) handleImportOllama(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Dir string `json:"dir"`
	}
	_ = readJSON(r, &in)
	added, err := s.Models.ImportOllama(in.Dir)
	if err != nil && len(added) == 0 {
		writeErr(w, http.StatusBadRequest, "couldn't find Ollama models on this computer")
		return
	}
	writeJSON(w, http.StatusOK, added)
}

func (s *Server) handleImportFile(w http.ResponseWriter, r *http.Request, u *store.User) {
	if !IsLocal(r) {
		writeErr(w, http.StatusForbidden, "add files from the computer running CoffeeTalk")
		return
	}
	var in struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.Models.ImportFile(strings.Trim(strings.TrimSpace(in.Path), `"`), in.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleHubSearch(w http.ResponseWriter, r *http.Request, u *store.User) {
	res, err := s.Models.SearchHub(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("sort"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	// Mark repositories a model was already downloaded from, like "Installed" on the free list.
	have := map[string]bool{}
	if list, err := s.St.ListModels(); err == nil {
		for _, m := range list {
			if m.Repo != "" {
				have[strings.ToLower(m.Repo)] = true
			}
		}
	}
	type result struct {
		models.HubModel
		Installed bool `json:"installed"`
	}
	out := make([]result, 0, len(res))
	for _, m := range res {
		out = append(out, result{m, have[strings.ToLower(m.Repo)]})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleHubReadme returns a repository's model card, to read before downloading (like LM Studio).
func (s *Server) handleHubReadme(w http.ResponseWriter, r *http.Request, u *store.User) {
	text, err := s.Models.HubReadme(r.Context(), r.URL.Query().Get("repo"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"readme": text})
}

func (s *Server) handleHubFiles(w http.ResponseWriter, r *http.Request, u *store.User) {
	res, err := s.Models.HubFiles(r.Context(), r.URL.Query().Get("repo"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- engine ---

// handleEngine answers straight away with the graphics cards seen last time; with ?wait=1, once
// the engine has listed them again.
func (s *Server) handleEngine(w http.ResponseWriter, r *http.Request, u *store.User) {
	if r.URL.Query().Get("wait") == "1" {
		s.Eng.WaitDevices(r.Context())
	}
	writeJSON(w, http.StatusOK, s.Eng.Status())
}

func (s *Server) handleEngineInstall(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Variant string `json:"variant"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Eng.Install(in.Variant); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ok(w)
}

func (s *Server) handleEngineLimits(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		MaxLoaded   int  `json:"maxLoaded"`
		IdleMinutes *int `json:"idleMinutes"` // 0: keep models loaded until CoffeeTalk closes
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	idle := -1
	if in.IdleMinutes != nil {
		idle = max(*in.IdleMinutes, 0)
	}
	s.Eng.SetLimits(in.MaxLoaded, idle)
	writeJSON(w, http.StatusOK, s.Eng.Status())
}

// --- settings ---

// Settings an admin may read and change. Secrets are write-only.
var publicSettings = []string{"accounts.signup", "accounts.twoStep", "chat.systemPrompt", "models.default", "api.ollamaLocal", "api.cors"}
var secretSettings = []string{"hf.token"}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, u *store.User) {
	out := map[string]any{}
	for _, k := range publicSettings {
		out[k] = s.St.GetSetting(k, defaultSetting(k))
	}
	for _, k := range secretSettings {
		out[k+".set"] = s.St.GetSetting(k, "") != ""
	}
	out["dataDir"] = s.Opts.DataDir
	out["tempDir"] = s.Opts.TempDir
	out["listen"] = s.Opts.Listen
	out["canStartAtLogin"] = desktop.CanStartAtLogin && !s.Opts.Mobile
	out["startAtLogin"] = desktop.StartAtLogin()
	writeJSON(w, http.StatusOK, out)
}

// handleStartAtLogin turns starting CoffeeTalk (in the tray) when you sign in to Windows on or off.
func (s *Server) handleStartAtLogin(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		On bool `json:"on"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := desktop.SetStartAtLogin(in.On); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"startAtLogin": desktop.StartAtLogin()})
}

func defaultSetting(k string) string {
	switch k {
	case "api.ollamaLocal":
		return "1"
	}
	return ""
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in map[string]string
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	allowed := map[string]bool{}
	for _, k := range append(publicSettings, secretSettings...) {
		allowed[k] = true
	}
	for k, v := range in {
		if allowed[k] {
			_ = s.St.SetSetting(k, strings.TrimSpace(v))
		}
	}
	s.handleGetSettings(w, r, u)
}

// --- remote access ---

func (s *Server) handleRemoteStatus(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Remote == nil {
		writeErr(w, http.StatusNotFound, "remote access isn't available here")
		return
	}
	writeJSON(w, http.StatusOK, s.Remote.Status())
}

func (s *Server) handleRemoteSave(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Remote == nil {
		writeErr(w, http.StatusNotFound, "remote access isn't available here")
		return
	}
	var in struct {
		Tailscale *struct {
			Enabled  bool   `json:"enabled"`
			Hostname string `json:"hostname"`
			AuthKey  string `json:"authKey"`
		} `json:"tailscale"`
		LAN *struct {
			Enabled bool `json:"enabled"`
		} `json:"lan"`
		Cloudflare *struct {
			Enabled bool   `json:"enabled"`
			Mode    string `json:"mode"`
			Token   string `json:"token"`
			URL     string `json:"url"`
		} `json:"cloudflare"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	if t := in.Tailscale; t != nil {
		_ = s.St.SetSetting("remote.tailscale.enabled", b(t.Enabled))
		if h := strings.ToLower(strings.TrimSpace(t.Hostname)); h != "" {
			_ = s.St.SetSetting("remote.tailscale.hostname", h)
		}
		if k := strings.TrimSpace(t.AuthKey); k != "" {
			_ = s.St.SetSetting("remote.tailscale.authkey", k)
		}
	}
	if c := in.Cloudflare; c != nil {
		_ = s.St.SetSetting("remote.cloudflare.enabled", b(c.Enabled))
		if c.Mode == "quick" || c.Mode == "token" {
			_ = s.St.SetSetting("remote.cloudflare.mode", c.Mode)
		}
		if t := strings.TrimSpace(c.Token); t != "" {
			// People often paste the whole install command; keep just the token.
			if f := strings.Fields(t); len(f) > 1 {
				t = f[len(f)-1]
			}
			_ = s.St.SetSetting("remote.cloudflare.token", t)
		}
		if u := strings.TrimSpace(c.URL); u != "" {
			if !strings.HasPrefix(u, "https://") {
				u = "https://" + strings.TrimPrefix(u, "http://")
			}
			_ = s.St.SetSetting("remote.cloudflare.url", strings.TrimRight(u, "/"))
		}
	}
	if in.LAN != nil {
		_ = s.St.SetSetting("remote.lan.enabled", b(in.LAN.Enabled))
		s.Remote.ApplyLAN()
	}
	if in.Tailscale != nil {
		go s.Remote.ApplyTailscale()
	}
	if in.Cloudflare != nil {
		go s.Remote.ApplyCloudflare()
	}
	writeJSON(w, http.StatusOK, s.Remote.Status())
}

func (s *Server) handleTailscaleLogout(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Remote != nil {
		_ = s.Remote.LogoutTailscale()
	}
	ok(w)
}
