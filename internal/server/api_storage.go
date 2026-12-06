// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package server

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/config"
	"github.com/Kabifff/Kaffeprat/internal/storage"
	"github.com/Kabifff/Kaffeprat/internal/store"
)

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request, u *store.User) {
	dir := s.Opts.DataDir
	out := map[string]any{
		"dir":      dir,
		"fixed":    s.Opts.DataFixed,
		"portable": s.Opts.Portable,
		"standard": config.StandardDataDir(),
		"size":     storage.Size(dir),
		"move":     s.mover.Status(),
	}
	if free, err := storage.FreeSpace(dir); err == nil {
		out["free"] = free
	}
	if old := s.St.GetSetting("storage.oldDir", ""); old != "" && !strings.EqualFold(filepath.Clean(old), filepath.Clean(dir)) {
		if _, err := os.Stat(filepath.Join(old, "kaffeprat.db")); err == nil {
			out["oldDir"], out["oldSize"] = old, storage.Size(old)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleMoveData copies the data folder to a new place and restarts Kaffeprat there.
func (s *Server) handleMoveData(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Opts.DataFixed {
		writeErr(w, http.StatusBadRequest, "this copy of Kaffeprat keeps its data in a fixed folder (portable, or set when it was started), so it can't be moved here")
		return
	}
	if s.mover.Busy() {
		writeErr(w, http.StatusConflict, "the data folder is already being moved")
		return
	}
	if s.replying.Load() > 0 {
		writeErr(w, http.StatusConflict, "wait until the reply being written is finished")
		return
	}
	for _, j := range s.Models.Jobs() {
		if j.Status == "downloading" {
			writeErr(w, http.StatusConflict, "wait until model downloads finish")
			return
		}
	}
	to, err := storage.Target(s.Opts.DataDir, in.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	from := s.Opts.DataDir
	// Stop everything that writes into the data folder; they start again on demand.
	s.Eng.StopAll()
	if s.Voice != nil {
		s.Voice.Stop()
	}
	if s.MCP != nil {
		s.MCP.StopAll()
	}
	_ = s.St.SetSetting("storage.oldDir", from) // so the new copy can offer to delete the old one
	go func() {
		if err := s.mover.Copy(s.St.DB, from, to); err != nil {
			log.Println("moving data:", err)
			_ = s.St.SetSetting("storage.oldDir", "")
			emptyFolder(to) // it was empty before we started
			if s.MCP != nil {
				s.MCP.Start()
			}
			return
		}
		if err := config.SaveDataDir(to); err != nil {
			log.Println("moving data: couldn't save the new place:", err)
			return
		}
		log.Printf("Data folder copied to %s; restarting", to)
		time.Sleep(1500 * time.Millisecond) // let the page see "done"
		if s.Restart != nil {
			s.Restart()
		}
	}()
	writeJSON(w, http.StatusAccepted, s.mover.Status())
}

// handleDeleteOldData removes the old copy left behind by a move.
func (s *Server) handleDeleteOldData(w http.ResponseWriter, r *http.Request, u *store.User) {
	old := s.St.GetSetting("storage.oldDir", "")
	if old == "" || strings.EqualFold(filepath.Clean(old), filepath.Clean(s.Opts.DataDir)) {
		writeErr(w, http.StatusNotFound, "there's no old copy to delete")
		return
	}
	if _, err := os.Stat(filepath.Join(old, "kaffeprat.db")); err != nil {
		_ = s.St.SetSetting("storage.oldDir", "")
		writeErr(w, http.StatusNotFound, "the old copy is already gone")
		return
	}
	if err := removeOldData(old); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.St.SetSetting("storage.oldDir", "")
	ok(w)
}

// removeOldData deletes an old data folder, but only things Kaffeprat puts in one.
func removeOldData(dir string) error {
	known := map[string]bool{"kaffeprat.db": true, "kaffeprat.db-wal": true, "kaffeprat.db-shm": true, "kaffeprat.db-journal": true,
		"models": true, "engine": true, "tools": true, "voice-models": true, "whisper-engine": true, "runtimes": true,
		"reports": true, "updates": true, "tailscale": true, "downloads": true, "webview": true, "mcp-memory.jsonl": true, "updated-from.txt": true}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var firstErr error
	for _, e := range entries {
		if !known[e.Name()] {
			continue // something the person put there themselves: leave it
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if left, _ := os.ReadDir(dir); len(left) == 0 {
		_ = os.Remove(dir)
	}
	if firstErr != nil {
		return errors.New("some old files couldn't be deleted (maybe something still has them open): " + firstErr.Error())
	}
	return nil
}

// emptyFolder removes what a failed copy left in a folder that was empty before.
func emptyFolder(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}
