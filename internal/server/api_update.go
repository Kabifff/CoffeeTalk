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
	if s.mover.Busy() || s.replying.Load() > 0 || s.backups.Load() > 0 || time.Since(time.Unix(s.lastChat.Load(), 0)) < 10*time.Minute {
		return true
	}
	if s.Pics != nil && s.Pics.Busy() {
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

// handleUpdateMode saves which update steps happen by themselves: {"autoCheck", "autoDownload",
// "autoInstall"} (each opt-in), or the older {"mode": "auto"|"ask"|"off"}.
func (s *Server) handleUpdateMode(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Mode         string `json:"mode"`
		AutoCheck    *bool  `json:"autoCheck"`
		AutoDownload *bool  `json:"autoDownload"`
		AutoInstall  *bool  `json:"autoInstall"`
	}
	if err := readJSON(r, &in); err != nil || s.Update == nil {
		writeErr(w, http.StatusBadRequest, "which setting?")
		return
	}
	var err error
	if in.AutoCheck != nil || in.AutoDownload != nil || in.AutoInstall != nil {
		c, d, i, _ := s.Update.Auto()
		if in.AutoCheck != nil {
			c = *in.AutoCheck
			if !c { // no checking means nothing else can happen by itself either
				d, i = false, false
			}
		}
		if in.AutoDownload != nil {
			d = *in.AutoDownload
			if !d {
				i = false
			}
		}
		if in.AutoInstall != nil {
			i = *in.AutoInstall
		}
		err = s.Update.SetAuto(c, d, i)
	} else {
		err = s.Update.SetMode(in.Mode)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Update.Status())
}

// handleUpdateDownload downloads the update and checks it, without installing it; Install now
// (or automatic installing) puts it in place later.
func (s *Server) handleUpdateDownload(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Update == nil || !s.Update.Status().CanInstall {
		writeErr(w, http.StatusBadRequest, "this copy of CoffeeTalk can't update itself; download the new version from GitHub")
		return
	}
	st := s.Update.Status()
	if !st.Available {
		writeErr(w, http.StatusBadRequest, "CoffeeTalk is already up to date")
		return
	}
	if st.State != "ready" && st.State != "downloading" {
		go func() { _ = s.Update.Download(context.Background()) }()
	}
	writeJSON(w, http.StatusAccepted, s.Update.Status())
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
