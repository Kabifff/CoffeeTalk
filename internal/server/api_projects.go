// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Projects: folders of chats with shared instructions, files and a default model.

type projectInput struct {
	Name         string              `json:"name"`
	Color        string              `json:"color"`
	Instructions string              `json:"instructions"`
	Model        string              `json:"model"`
	Files        []store.ProjectFile `json:"files"`
}

func (in *projectInput) apply(p *store.Project) error {
	p.Name = strings.TrimSpace(in.Name)
	if p.Name == "" || len(p.Name) > 80 {
		return errors.New("give the project a name (up to 80 characters)")
	}
	if len(in.Color) == 7 && in.Color[0] == '#' {
		p.Color = in.Color
	}
	p.Instructions, p.Model = strings.TrimSpace(in.Instructions), in.Model
	p.Files = []store.ProjectFile{}
	for _, f := range in.Files {
		if n := strings.TrimSpace(f.Name); n != "" && strings.TrimSpace(f.Text) != "" {
			p.Files = append(p.Files, store.ProjectFile{Name: n, Text: f.Text})
		}
	}
	return nil
}

func projectErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "project not found")
	case errors.Is(err, store.ErrProjectLocked):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListProjects(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request, u *store.User) {
	p, err := s.St.GetProject(u.ID, r.PathValue("id"))
	if err != nil {
		projectErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleSaveProject(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in projectInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	p := &store.Project{}
	if id := r.PathValue("id"); id != "" {
		old, err := s.St.GetProject(u.ID, id)
		if err != nil {
			projectErr(w, err)
			return
		}
		if old.Locked {
			projectErr(w, store.ErrProjectLocked)
			return
		}
		p = old
	}
	if err := in.apply(p); err != nil {
		projectErr(w, err)
		return
	}
	if err := s.St.SaveProject(u.ID, p); err != nil {
		projectErr(w, err)
		return
	}
	s.syncChats(u.ID)
	p, _ = s.St.GetProject(u.ID, p.ID)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.St.DeleteProject(u.ID, r.PathValue("id"), r.URL.Query().Get("chats") == "delete"); err != nil {
		projectErr(w, err)
		return
	}
	s.syncChats(u.ID)
	ok(w)
}

// projectPrompt is what a chat's project adds to its instructions: the project's own
// instructions, then its files. Empty when the chat isn't in a project or it can't be opened.
func (s *Server) projectPrompt(c *store.Chat) string {
	if c.ProjectID == "" {
		return ""
	}
	p, err := s.St.GetProject(c.OwnerID, c.ProjectID)
	if err != nil || p.Locked {
		return ""
	}
	var b strings.Builder
	if p.Instructions != "" {
		b.WriteString(p.Instructions)
	}
	if len(p.Files) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("These files are part of the project \"" + p.Name + "\". Use them when they help:\n")
		for _, f := range p.Files {
			b.WriteString("\n<document name=\"" + strings.ReplaceAll(f.Name, `"`, "'") + "\">\n" + f.Text + "\n</document>\n")
		}
	}
	return b.String()
}

// Temporary chats are deleted when their page leaves them. These are the ones left behind (a
// closed browser, a phone that went to sleep): gone once nobody has touched them for a while.
const temporaryChatLife = 6 * time.Hour

func (s *Server) sweepTemporaryChats() {
	gone, err := s.St.StaleTemporaryChats(time.Now().Add(-temporaryChatLife).Unix())
	if err != nil {
		Logf("removing old temporary chats: %v", err)
	}
	for id, owner := range gone {
		s.hub.send([]int64{owner}, syncEvent{Type: "chat", ChatID: id, Deleted: true})
	}
}

// SweepTemporaryChats removes left-behind temporary chats now and every 15 minutes, for good.
func (s *Server) SweepTemporaryChats() {
	for {
		s.sweepTemporaryChats()
		time.Sleep(15 * time.Minute)
	}
}
