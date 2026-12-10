// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func knowledgeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "knowledge base not found")
	case errors.Is(err, store.ErrKnowledgeLocked):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) handleListKnowledge(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListKnowledge(u.ID)
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetKnowledge(w http.ResponseWriter, r *http.Request, u *store.User) {
	kb, err := s.St.GetKnowledge(u.ID, r.PathValue("id"))
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	docs, err := s.St.KnowledgeDocs(u.ID, kb.ID)
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"knowledge": kb, "docs": docs})
}

func (s *Server) handleSaveKnowledge(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Name       *string `json:"name"`
		EmbedModel *string `json:"embedModel"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	kb := &store.Knowledge{}
	if id := r.PathValue("id"); id != "" {
		old, err := s.St.GetKnowledge(u.ID, id)
		if err != nil {
			knowledgeErr(w, err)
			return
		}
		if old.Locked {
			knowledgeErr(w, store.ErrKnowledgeLocked)
			return
		}
		kb = old
	}
	if in.Name != nil {
		kb.Name = strings.TrimSpace(*in.Name)
	}
	if kb.Name == "" {
		writeErr(w, http.StatusBadRequest, "give it a name")
		return
	}
	if utf8.RuneCountInString(kb.Name) > 80 {
		writeErr(w, http.StatusBadRequest, "that name is too long")
		return
	}
	if in.EmbedModel != nil {
		kb.EmbedModel = *in.EmbedModel
		if kb.EmbedModel != "" {
			mod, err := s.St.GetModel(kb.EmbedModel)
			if err != nil {
				writeErr(w, http.StatusBadRequest, "that model isn't installed")
				return
			}
			if !engine.ParseSettings(mod.Settings).Embedding {
				writeErr(w, http.StatusBadRequest, mod.Name+" isn't set up as an embedding model: turn on “Embedding model” in its settings")
				return
			}
		}
	}
	if err := s.St.SaveKnowledge(u.ID, kb); err != nil {
		knowledgeErr(w, err)
		return
	}
	s.forgetKnowledge(kb.ID)
	kb, _ = s.St.GetKnowledge(u.ID, kb.ID)
	writeJSON(w, http.StatusOK, kb)
}

func (s *Server) handleDeleteKnowledge(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := r.PathValue("id")
	if err := s.St.DeleteKnowledge(u.ID, id); err != nil {
		knowledgeErr(w, err)
		return
	}
	s.forgetKnowledge(id)
	ok(w)
}

// handleAddKnowledgeDoc adds a document's text, read in the page (like attachments are), so
// every kind of file the page can read works here too. Search vectors are added afterwards by
// handleEmbedKnowledge, a batch at a time, so the page can show how it's going.
func (s *Server) handleAddKnowledgeDoc(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = "Document"
	}
	size := utf8.RuneCountInString(in.Text)
	if size > maxKnowledgeDoc {
		writeErr(w, http.StatusRequestEntityTooLarge, "that document is too long: split it into smaller files")
		return
	}
	chunks := chunkText(in.Text)
	if len(chunks) == 0 {
		writeErr(w, http.StatusBadRequest, "no text found in "+in.Name)
		return
	}
	doc, err := s.St.AddKnowledgeDoc(u.ID, r.PathValue("id"), in.Name, size, chunks)
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleDeleteKnowledgeDoc(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.St.DeleteKnowledgeDoc(u.ID, r.PathValue("id"), r.PathValue("doc")); err != nil {
		knowledgeErr(w, err)
		return
	}
	ok(w)
}

// embedBatch is how many passages one request to the embedding model carries.
const embedBatch = 16

// handleEmbedKnowledge gives search vectors to passages that don't have one yet, for up to
// about 20 seconds, and says how many are done. The page calls it again until all are.
func (s *Server) handleEmbedKnowledge(w http.ResponseWriter, r *http.Request, u *store.User) {
	ix, err := s.openKnowledge(u.ID, r.PathValue("id"))
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	if ix.kb.EmbedModel == "" {
		writeErr(w, http.StatusBadRequest, "pick a model to search by meaning first")
		return
	}
	mod, err := s.St.GetModel(ix.kb.EmbedModel)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "the knowledge base's embedding model isn't installed any more")
		return
	}
	var todo []int
	for i, c := range ix.chunks {
		if len(c.Vec) == 0 {
			todo = append(todo, i)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute) // includes loading the model
	defer cancel()
	deadline := time.Now().Add(20 * time.Second)
	done := 0
	for len(todo) > 0 && time.Now().Before(deadline) {
		n := min(embedBatch, len(todo))
		texts := make([]string, n)
		for j := 0; j < n; j++ {
			c := ix.chunks[todo[j]]
			texts[j] = c.Text
		}
		vecs, err := s.embedTexts(ctx, mod, embedPassage, texts)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		for j := 0; j < n; j++ {
			c := ix.chunks[todo[j]]
			if err := s.St.SetChunkVector(u.ID, c.DocID, c.Seq, vecs[j]); err != nil {
				knowledgeErr(w, err)
				return
			}
		}
		todo, done = todo[n:], done+n
	}
	s.forgetKnowledge(ix.kb.ID)
	total := len(ix.chunks)
	writeJSON(w, http.StatusOK, map[string]int{"done": total - len(todo), "total": total, "now": done})
}

// handleSearchKnowledge is "Try a search" on a knowledge base's page: what a question would be
// given, with the scores.
func (s *Server) handleSearchKnowledge(w http.ResponseWriter, r *http.Request, u *store.User) {
	ix, err := s.openKnowledge(u.ID, r.PathValue("id"))
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var qvec []float32
	meaning := ""
	if ix.kb.EmbedModel != "" && hasVectors(ix) {
		if mod, err := s.St.GetModel(ix.kb.EmbedModel); err == nil {
			if v, err := s.embedTexts(r.Context(), mod, embedQuery, []string{q}); err == nil && len(v) == 1 {
				qvec = v[0]
			} else if err != nil {
				meaning = err.Error()
			}
		}
	}
	type result struct {
		Doc     string  `json:"doc"`
		Where   string  `json:"where,omitempty"`
		Text    string  `json:"text"`
		Words   float64 `json:"words"`
		Meaning float64 `json:"meaning"` // -1: not searched by meaning
	}
	out := []result{}
	for _, h := range ix.search(words(q), qvec, 8) {
		c := ix.chunks[h.i]
		out = append(out, result{Doc: c.DocName, Where: c.Where, Text: c.Text, Words: h.words, Meaning: h.sim})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out, "meaningError": meaning})
}
