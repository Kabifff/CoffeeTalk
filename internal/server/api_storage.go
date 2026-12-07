// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/config"
	"github.com/Kabifff/Kaffeprat/internal/storage"
	"github.com/Kabifff/Kaffeprat/internal/store"
	"github.com/Kabifff/Kaffeprat/internal/update"
)

// Kaffeprat has three folders people can choose, in the installer, on the portable version's
// first run, or later in Settings → Folders:
//
//   - the program folder: moved by running the installer again into the new folder, or for the
//     portable version by copying the program there and starting it from the new place;
//   - the data folder: copied with progress, then Kaffeprat restarts from the new place;
//   - the temporary files folder: just remembered, then Kaffeprat restarts.

// firstRunSetting is set once the portable version's first-run folder question is answered.
const firstRunSetting = "setup.foldersChosen"

// adminOrFirstRun lets the person at this computer see and choose folders before the first account
// exists (the portable version asks on its first run). After that it's admins only.
func (s *Server) adminOrFirstRun(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil && s.St.CountUsers() == 0 && IsLocal(r) {
			if !fromKaffeprat(r) {
				writeErr(w, http.StatusForbidden, "this request didn't come from Kaffeprat's own page")
				return
			}
			h(w, r, nil)
			return
		}
		s.admin(h)(w, r)
	}
}

// chooseFolders reports whether the portable version should ask about folders before setup.
func (s *Server) chooseFolders() bool {
	return s.Opts.Portable && !s.Opts.Mobile && s.St.CountUsers() == 0 && s.St.GetSetting(firstRunSetting, "") == ""
}

func (s *Server) exeDir() string {
	if s.Update != nil && s.Update.ExeDir != "" {
		return s.Update.ExeDir
	}
	return config.ExeDir()
}

func (s *Server) installKind() string {
	if s.Update != nil {
		return s.Update.Kind
	}
	return update.DetectKind(s.Opts)
}

// tempFollowsData is true when temporary files are in the usual "temp" folder inside the data folder.
func (s *Server) tempFollowsData() bool {
	return config.SameFolder(s.Opts.TempDir, config.StandardTempDir(s.Opts.DataDir))
}

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request, u *store.User) {
	dir := s.Opts.DataDir
	exe := s.exeDir()
	kind := s.installKind()
	program := map[string]any{"dir": exe, "kind": kind, "canMove": kind == update.KindInstaller || kind == update.KindPortable}
	switch kind {
	case update.KindInstaller:
		program["note"] = "Kaffeprat runs its installer again into the new folder, which moves the shortcuts too."
	case update.KindPortable:
		program["note"] = "Kaffeprat copies itself to the new folder and starts from there."
	default:
		program["note"] = "This copy of Kaffeprat wasn't installed with the Windows installer or the portable zip, so it can't move itself."
	}
	temp := map[string]any{
		"dir":         s.Opts.TempDir,
		"followsData": s.tempFollowsData(),
		"standard":    config.StandardTempDir(dir),
		"fixed":       s.Opts.TempFixed,
		"size":        storage.TempSize(s.Opts.TempDir),
	}
	if free, err := storage.FreeSpace(s.Opts.TempDir); err == nil {
		temp["free"] = free
	}
	out := map[string]any{
		"dir":           dir,
		"fixed":         s.Opts.DataFixed,
		"portable":      s.Opts.Portable,
		"standard":      config.StandardDataDir(),
		"size":          storage.Size(dir),
		"move":          s.mover.Status(),
		"temp":          temp,
		"program":       program,
		"chooseFolders": s.chooseFolders(),
	}
	// The default data folder: inside the program folder for the installed and portable versions.
	if kind == update.KindInstaller || kind == update.KindPortable || s.Opts.Portable {
		out["standard"] = filepath.Join(exe, "data")
	}
	if free, err := storage.FreeSpace(dir); err == nil {
		out["free"] = free
	}
	if old := s.St.GetSetting("storage.oldDir", ""); old != "" && !config.SameFolder(old, dir) {
		if _, err := os.Stat(filepath.Join(old, "kaffeprat.db")); err == nil {
			out["oldDir"], out["oldSize"] = old, storage.Size(old)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// pathsRequest asks for new folders. An empty field means "leave it where it is".
type pathsRequest struct {
	Program     string `json:"program"`
	Data        string `json:"data"`
	Temp        string `json:"temp"`
	TempDefault bool   `json:"tempDefault"` // put temporary files back in the data folder
}

// pathPlan is a checked request: where everything is now and where it will be.
type pathPlan struct {
	kind             string
	oldExe, newExe   string // newExe "" when the program stays
	oldData, newData string // newData "" when the data stays
	oldTemp          string
	temp             string // the temporary files setting afterwards ("" = inside the data folder)
	tempChanged      bool
}

func (p *pathPlan) exe() string {
	if p.newExe != "" {
		return p.newExe
	}
	return p.oldExe
}

func (p *pathPlan) data() string {
	if p.newData != "" {
		return p.newData
	}
	return p.oldData
}

func (p *pathPlan) tempDir() string {
	if p.temp == "" {
		return config.StandardTempDir(p.data())
	}
	return p.temp
}

func (p *pathPlan) nothing() bool { return p.newExe == "" && p.newData == "" && !p.tempChanged }

func (s *Server) planPaths(in pathsRequest) (*pathPlan, error) {
	p := &pathPlan{kind: s.installKind(), oldExe: s.exeDir(), oldData: s.Opts.DataDir, oldTemp: s.Opts.TempDir}
	if !s.tempFollowsData() {
		p.temp = s.Opts.TempDir
	}
	if in.Program != "" {
		if (p.kind != update.KindInstaller && p.kind != update.KindPortable) || (p.kind == update.KindInstaller && s.Update == nil) {
			return nil, errors.New("this copy of Kaffeprat wasn't installed with the Windows installer or the portable zip, so it can't move itself")
		}
		to, err := storage.ProgramTarget(p.oldExe, in.Program, p.oldData)
		if err != nil {
			return nil, err
		}
		p.newExe = to
	}
	if err := s.fixedFolders(in); err != nil {
		return nil, err
	}
	if in.Data != "" {
		to, err := storage.Target(p.oldData, in.Data)
		if err != nil {
			return nil, err
		}
		if p.newExe != "" && (config.SameFolder(to, p.newExe) || config.Inside(p.newExe, to)) {
			return nil, errors.New("the program folder can't be inside the data folder")
		}
		p.newData = to
	} else if p.newExe != "" && config.Inside(p.oldData, p.oldExe) && !s.Opts.DataFixed {
		// The data sits in the program folder (the usual place), so it goes along with the program.
		rel, err := filepath.Rel(p.oldExe, p.oldData)
		if err != nil {
			rel = "data"
		}
		p.newData = filepath.Join(p.newExe, rel)
	}
	switch {
	case in.TempDefault:
		p.temp = ""
	case in.Temp != "":
		to, err := storage.TempTarget(in.Temp, p.data(), p.exe())
		if err != nil {
			return nil, err
		}
		p.temp = to
		if config.SameFolder(to, config.StandardTempDir(p.data())) {
			p.temp = ""
		}
	case p.temp != "" && p.newExe != "" && config.Inside(p.temp, p.oldExe):
		// A temporary files folder inside the program folder goes along too.
		if rel, err := filepath.Rel(p.oldExe, p.temp); err == nil {
			p.temp = filepath.Join(p.newExe, rel)
		}
	}
	p.tempChanged = !config.SameFolder(p.tempDir(), p.oldTemp)
	return p, nil
}

// handleSetPaths changes the program, data and temporary files folders, then restarts.
// fixedFolders refuses changes to folders that were set when Kaffeprat was started.
func (s *Server) fixedFolders(in pathsRequest) error {
	if in.Data != "" && s.Opts.DataFixed {
		return errors.New("this copy of Kaffeprat keeps its data in a folder set when it was started (with --data or KAFFEPRAT_HOME), so it can't be moved here")
	}
	if (in.Temp != "" || in.TempDefault) && s.Opts.TempFixed {
		return errors.New("the temporary files folder was set when Kaffeprat was started (with --data, --temp, KAFFEPRAT_HOME or KAFFEPRAT_TEMP), so it can't be changed here")
	}
	return nil
}

func (s *Server) handleSetPaths(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in pathsRequest
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.setPaths(w, in)
}

// handleMoveData is the older way to ask for a new data folder.
func (s *Server) handleMoveData(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Path == "" {
		writeErr(w, http.StatusBadRequest, "choose a folder")
		return
	}
	s.setPaths(w, pathsRequest{Data: in.Path})
}

// movingBlocked says why folders can't change right now, or "".
func (s *Server) movingBlocked() string {
	if s.mover.Busy() {
		return "Kaffeprat is already moving its folders"
	}
	if s.replying.Load() > 0 {
		return "wait until the reply being written is finished"
	}
	for _, j := range s.Models.Jobs() {
		if j.Status == "downloading" {
			return "wait until model downloads finish"
		}
	}
	if s.Eng != nil && s.Eng.Status().Install.Active {
		return "wait until the engine finishes installing"
	}
	if s.Update != nil {
		if st := s.Update.Status().State; st == "downloading" || st == "installing" {
			return "wait until the update finishes"
		}
	}
	return ""
}

func (s *Server) setPaths(w http.ResponseWriter, in pathsRequest) {
	if err := s.fixedFolders(in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if why := s.movingBlocked(); why != "" {
		writeErr(w, http.StatusConflict, why)
		return
	}
	p, err := s.planPaths(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Answered: the portable version doesn't ask again on its first run (also when nothing changes).
	_ = s.St.SetSetting(firstRunSetting, "1")
	if p.nothing() {
		writeJSON(w, http.StatusOK, map[string]any{"restart": false})
		return
	}
	// Stop everything that writes into these folders; they start again on demand.
	s.Eng.StopAll()
	if s.Voice != nil {
		s.Voice.Stop()
	}
	if s.MCP != nil {
		s.MCP.StopAll()
	}
	s.mover.Begin()
	go s.applyPaths(p)
	writeJSON(w, http.StatusAccepted, map[string]any{"restart": true, "move": s.mover.Status()})
}

func (s *Server) applyPaths(p *pathPlan) {
	var installer string
	var madeExe, madeData bool
	fail := func(err error) {
		log.Println("changing folders:", err)
		if madeData {
			emptyFolder(p.newData) // it was empty before we started
			if p.newExe != "" && config.Inside(p.newData, p.newExe) {
				_ = os.Remove(p.newData)
			}
		}
		if madeExe {
			_ = storage.RemoveProgram(p.newExe)
		}
		_ = s.St.SetSetting("storage.oldDir", "")
		_ = s.St.SetSetting("storage.oldProgramDir", "")
		s.mover.End(err)
		if s.MCP != nil {
			s.MCP.Start()
		}
	}
	// 1. The program. The installer is fetched first, as that's the step most likely to fail.
	if p.newExe != "" {
		switch p.kind {
		case update.KindInstaller:
			s.mover.SetStep("Downloading the installer", "", p.newExe, 0)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			f, err := s.Update.GetInstaller(ctx, s.mover.Progress)
			cancel()
			if err != nil {
				fail(err)
				return
			}
			installer = f
		case update.KindPortable:
			madeExe = true
			if err := s.mover.CopyProgram(p.oldExe, p.newExe); err != nil {
				fail(err)
				return
			}
		}
	}
	// 2. The data. The settings say where the old copy is, so the new copy can offer to delete it.
	if p.newData != "" {
		_ = s.St.SetSetting("storage.oldDir", p.oldData)
		// Before the first account exists the old copy holds nothing worth keeping; it's
		// deleted when the first account is made.
		_ = s.St.SetSetting("storage.oldFromFirstRun", map[bool]string{true: "1", false: ""}[s.St.CountUsers() == 0])
		if p.newExe != "" && config.Inside(p.oldData, p.oldExe) {
			_ = s.St.SetSetting("storage.oldProgramDir", p.oldExe) // tidied once the old data is deleted
		}
		madeData = true
		if err := s.mover.CopyData(s.St.DB, p.oldData, p.newData); err != nil {
			fail(err)
			return
		}
	}
	// 3. Remember the new places.
	s.mover.SetStep("Saving", "", "", 0)
	if err := config.RememberFolders(p.kind == update.KindPortable || s.Opts.Portable, p.exe(), p.data(), p.temp); err != nil {
		fail(errors.New("couldn't save the new folders: " + err.Error()))
		return
	}
	if p.newExe != "" && p.kind == update.KindPortable {
		// The copy that starts from the new folder deletes the old program files.
		_ = os.WriteFile(filepath.Join(p.data(), storage.MovedFromFile), []byte(p.oldExe), 0o644)
	}
	if p.tempChanged {
		storage.LeaveTemp(p.oldTemp, p.tempDir())
	}
	s.mover.End(nil)
	log.Printf("Folders changed (program %s, data %s, temporary files %s); restarting", p.exe(), p.data(), p.tempDir())
	time.Sleep(1500 * time.Millisecond) // let the page see "done"
	switch {
	case installer != "":
		if err := s.Update.ReinstallTo(installer, p.newExe); err != nil {
			log.Println("moving the program:", err)
		}
	case p.newExe != "" && s.RestartFrom != nil:
		s.RestartFrom(filepath.Join(p.newExe, "Kaffeprat.exe"))
	case s.Restart != nil:
		s.Restart()
	}
}

// handleClearTemp empties Kaffeprat's temporary files.
func (s *Server) handleClearTemp(w http.ResponseWriter, r *http.Request, u *store.User) {
	if why := s.movingBlocked(); why != "" {
		writeErr(w, http.StatusConflict, why)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"freed": storage.ClearTemp(s.Opts.TempDir)})
}

// handleDeleteOldData removes the old copy left behind by a move.
func (s *Server) handleDeleteOldData(w http.ResponseWriter, r *http.Request, u *store.User) {
	old := s.St.GetSetting("storage.oldDir", "")
	if old == "" || config.SameFolder(old, s.Opts.DataDir) {
		writeErr(w, http.StatusNotFound, "there's no old copy to delete")
		return
	}
	if _, err := os.Stat(filepath.Join(old, "kaffeprat.db")); err != nil {
		_ = s.St.SetSetting("storage.oldDir", "")
		writeErr(w, http.StatusNotFound, "the old copy is already gone")
		return
	}
	if err := s.deleteOldCopy(old); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ok(w)
}

// deleteOldCopy removes the old data folder left by a move, and the old portable program folder
// if the data was the last thing in it.
func (s *Server) deleteOldCopy(old string) error {
	if err := removeOldData(old); err != nil {
		return err
	}
	_ = s.St.SetSetting("storage.oldDir", "")
	_ = s.St.SetSetting("storage.oldFromFirstRun", "")
	if prog := s.St.GetSetting("storage.oldProgramDir", ""); prog != "" && !config.SameFolder(prog, s.exeDir()) {
		if left, err := os.ReadDir(prog); err == nil && len(left) == 0 {
			_ = os.Remove(prog)
		}
	}
	_ = s.St.SetSetting("storage.oldProgramDir", "")
	return nil
}

// forgetFirstRunCopy deletes the copy left behind when folders were chosen on the first run.
func (s *Server) forgetFirstRunCopy() {
	if s.St.GetSetting("storage.oldFromFirstRun", "") != "1" {
		return
	}
	if old := s.St.GetSetting("storage.oldDir", ""); old != "" && !config.SameFolder(old, s.Opts.DataDir) {
		if err := s.deleteOldCopy(old); err != nil {
			log.Println("removing the first run's data folder:", err)
		}
	}
}

// removeOldData deletes an old data folder, but only things Kaffeprat puts in one.
func removeOldData(dir string) error {
	known := map[string]bool{"kaffeprat.db": true, "kaffeprat.db-wal": true, "kaffeprat.db-shm": true, "kaffeprat.db-journal": true,
		"models": true, "engine": true, "tools": true, "voice-models": true, "whisper-engine": true, "runtimes": true,
		"reports": true, "updates": true, "tailscale": true, "webview": true, "mcp-memory.jsonl": true,
		"updated-from.txt": true, "temp": true, storage.MovedFromFile: true}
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
