// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"net/http"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Busy reports whether restarting now would interrupt someone: a reply is being written, someone
// chatted in the last ten minutes, or a model is downloading.
func (s *Server) Busy() bool {
	if s.mover.Busy() || s.replying.Load() > 0 || time.Since(time.Unix(s.lastChat.Load(), 0)) < 10*time.Minute {
		return true
	}
	for _, j := range s.Models.Jobs() {
		if j.Status == "downloading" {
			return true
		}
	}
	return false
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Update == nil {
		writeJSON(w, http.StatusOK, map[string]any{"kind": "none"})
		return
	}
	writeJSON(w, http.StatusOK, s.Update.Status())
}

func (s *Server) handleUpdateMode(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &in); err != nil || s.Update == nil {
		writeErr(w, http.StatusBadRequest, "which setting?")
		return
	}
	if err := s.Update.SetMode(in.Mode); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Update.Status())
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Update == nil {
		writeErr(w, http.StatusServiceUnavailable, "updates aren't available here")
		return
	}
	// Not tied to this request: a phone that drops the connection mid-check (the screen going
	// off, switching apps) would otherwise leave "context canceled" as the result for everyone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	st, err := s.Update.Check(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleUpdateInstall downloads the update (if needed) and installs it now. CoffeeTalk restarts,
// so the answer comes back before that happens.
func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Update == nil || !s.Update.Status().CanInstall {
		writeErr(w, http.StatusBadRequest, "this copy of CoffeeTalk can't update itself; download the new version from GitHub")
		return
	}
	if !s.Update.Status().Available {
		writeErr(w, http.StatusBadRequest, "CoffeeTalk is already up to date")
		return
	}
	if s.mover.Busy() {
		writeErr(w, http.StatusConflict, "wait until the data folder has finished moving")
		return
	}
	go func() {
		if s.Update.Status().State != "ready" {
			if err := s.Update.Download(context.Background()); err != nil {
				return
			}
		}
		time.Sleep(time.Second) // let the page hear back first
		_ = s.Update.Install()
	}()
	writeJSON(w, http.StatusAccepted, s.Update.Status())
}
