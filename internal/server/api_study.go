// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Flashcards and quizzes made from a person's knowledge bases (store/study.go keeps them, study.go
// here writes them). Writing goes on when the page goes away, like a reply, and the cards made so
// far can be used meanwhile.

// studyJobs holds how far along the decks being written are, and why the last try at one ended early.
type studyJobs struct {
	mu sync.Mutex
	m  map[string]*studyJob // by deck ID
}

type studyJob struct {
	Running bool   `json:"running"`
	Done    int    `json:"done"`  // cards written
	Total   int    `json:"total"` // cards asked for
	Text    string `json:"text"`  // what it's doing, while running
	Note    string `json:"note"`  // why there are fewer cards than asked for, afterwards
}

func (j *studyJobs) begin(deck string, total int) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.m[deck] != nil && j.m[deck].Running {
		return false
	}
	if j.m == nil {
		j.m = map[string]*studyJob{}
	}
	j.m[deck] = &studyJob{Running: true, Total: total}
	return true
}

func (j *studyJobs) change(deck string, fn func(*studyJob)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if x := j.m[deck]; x != nil {
		fn(x)
	}
}

func (j *studyJobs) get(deck string) *studyJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	if x := j.m[deck]; x != nil {
		cp := *x
		return &cp
	}
	return nil
}

func (j *studyJobs) forget(deck string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	delete(j.m, deck)
}

// studyJobName is a deck's name among the replies being written (jobs.go).
func studyJobName(deck string) string { return "flashcards/" + deck }

type deckView struct {
	store.Deck
	Making *studyJob `json:"making,omitempty"`
}

func (s *Server) deckView(d *store.Deck) deckView {
	return deckView{Deck: *d, Making: s.study.get(d.ID)}
}

func studyErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "those flashcards aren't there anymore")
	case errors.Is(err, store.ErrStudyLocked), errors.Is(err, store.ErrKnowledgeLocked):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

// syncStudy tells a person's devices that their flashcards changed.
func (s *Server) syncStudy(userID int64, origin string) {
	s.hub.send([]int64{userID}, syncEvent{Type: "study", Origin: origin})
}

func (s *Server) handleDecks(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.Decks(u.ID)
	if err != nil {
		studyErr(w, err)
		return
	}
	out := make([]deckView, 0, len(list))
	for i := range list {
		out = append(out, s.deckView(&list[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeck(w http.ResponseWriter, r *http.Request, u *store.User) {
	d, err := s.St.Deck(u.ID, r.PathValue("id"))
	if err != nil {
		studyErr(w, err)
		return
	}
	cards, err := s.St.StudyCards(u.ID, d.ID)
	if err != nil {
		studyErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deck": s.deckView(d), "cards": cards, "now": time.Now().Unix()})
}

// cardsWanted is what a person asks for.
type cardsWanted struct {
	Knowledge string `json:"knowledge"` // the knowledge base, for a new deck
	Name      string `json:"name"`      // of a new deck
	Doc       string `json:"doc"`       // only this document in it, or "" for all of them
	Topic     string `json:"topic"`     // what the questions should be about, or "" for all of it
	Count     int    `json:"count"`
	Model     string `json:"model"`
}

const maxCardsAtOnce = 100

func deckName(name string) string { return clip(strings.Join(strings.Fields(name), " "), 80) }

// handleNewDeck starts writing flashcards from a knowledge base in a new deck. Without a knowledge
// base it's an empty deck, for cards someone writes themselves.
func (s *Server) handleNewDeck(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in cardsWanted
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Name = deckName(in.Name)
	if in.Knowledge == "" {
		if in.Name == "" {
			writeErr(w, http.StatusBadRequest, "give it a name")
			return
		}
		d, err := s.St.AddDeck(u.ID, in.Name, "")
		if err != nil {
			studyErr(w, err)
			return
		}
		s.syncStudy(u.ID, originOf(r))
		writeJSON(w, http.StatusOK, s.deckView(d))
		return
	}
	s.startCards(w, r, u, nil, in)
}

func (s *Server) handleMoreCards(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in cardsWanted
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	d, err := s.St.Deck(u.ID, r.PathValue("id"))
	if err != nil {
		studyErr(w, err)
		return
	}
	if d.KB == "" {
		writeErr(w, http.StatusBadRequest, "this deck wasn't made from a knowledge base")
		return
	}
	in.Knowledge = d.KB
	s.startCards(w, r, u, d, in)
}

// startCards checks that there's something to make cards from, and a model, and starts writing them.
// Without a deck it makes one.
func (s *Server) startCards(w http.ResponseWriter, r *http.Request, u *store.User, d *store.Deck, in cardsWanted) {
	if why := s.backupBlocked(); why != "" {
		writeErr(w, http.StatusServiceUnavailable, why)
		return
	}
	if in.Count < 1 || in.Count > maxCardsAtOnce {
		writeErr(w, http.StatusBadRequest, "how many cards?")
		return
	}
	in.Topic = clip(strings.TrimSpace(in.Topic), 300)
	ix, err := s.openKnowledge(u.ID, in.Knowledge)
	if err != nil {
		knowledgeErr(w, err)
		return
	}
	var have []store.StudyCard
	if d != nil {
		if have, err = s.St.StudyCards(u.ID, d.ID); err != nil {
			studyErr(w, err)
			return
		}
		in.Count = min(in.Count, store.MaxDeckCards-len(have))
		if in.Count <= 0 {
			writeErr(w, http.StatusConflict, "this deck is full: start another one")
			return
		}
	}
	passages := studyPassages(ix, in.Doc, in.Topic, have)
	if len(passages) == 0 {
		msg := "there's no text in this knowledge base yet: add a document first"
		if in.Topic != "" {
			msg = "nothing about that was found in these documents: try other words"
		}
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	mod := s.resolveModel(in.Model, true)
	if mod == nil {
		writeErr(w, http.StatusConflict, "there's no model to write them: download one on the Models page first")
		return
	}
	if d == nil {
		if in.Name == "" {
			in.Name = deckName(ix.kb.Name)
		}
		if d, err = s.St.AddDeck(u.ID, in.Name, in.Knowledge); err != nil {
			studyErr(w, err)
			return
		}
	}
	if !s.study.begin(d.ID, in.Count) {
		writeErr(w, http.StatusConflict, "cards are already being written for this deck")
		return
	}
	ctx, done := s.jobs.start(studyJobName(d.ID), r.Context())
	go func() {
		defer done()
		// Nothing here is read for things to remember: it's what documents say.
		defer s.startReplying(u, nil, nil, nil)()
		note := s.writeCards(ctx, u, d, mod, passages, in, have)
		made := 0
		s.study.change(d.ID, func(j *studyJob) { j.Running, j.Text, j.Note, made = false, "", note, j.Done })
		kind := "done"
		if made == 0 {
			kind = "failed"
		}
		if ctx.Err() != nil {
			kind = "" // whoever stopped it knows
		}
		s.hub.send([]int64{u.ID}, syncEvent{Type: "study", Kind: kind, Title: d.Name, Text: d.ID})
	}()
	s.syncStudy(u.ID, originOf(r))
	writeJSON(w, http.StatusAccepted, s.deckView(d))
}

// handleStopCards ends the writing of cards. The ones written so far stay.
func (s *Server) handleStopCards(w http.ResponseWriter, r *http.Request, u *store.User) {
	d, err := s.St.Deck(u.ID, r.PathValue("id"))
	if err != nil {
		studyErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": s.jobs.stop(studyJobName(d.ID))})
}

func (s *Server) handleRenameDeck(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Name = deckName(in.Name); in.Name == "" {
		writeErr(w, http.StatusBadRequest, "give it a name")
		return
	}
	s.studyChanged(w, r, u, s.St.RenameDeck(u.ID, r.PathValue("id"), in.Name))
}

func (s *Server) handleDeleteDeck(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := r.PathValue("id")
	err := s.St.DeleteDeck(u.ID, id)
	if err == nil {
		s.jobs.stop(studyJobName(id))
		s.study.forget(id)
	}
	s.studyChanged(w, r, u, err)
}

// studyChanged answers a change, and has the person's other pages show it.
func (s *Server) studyChanged(w http.ResponseWriter, r *http.Request, u *store.User, err error) {
	if err != nil {
		studyErr(w, err)
		return
	}
	s.syncStudy(u.ID, originOf(r))
	ok(w)
}

const maxCardText = 1000 // characters of a question or an answer someone types

// handleSaveStudyCard changes what a card says, or adds one that someone wrote themselves.
func (s *Server) handleSaveStudyCard(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Question string   `json:"question"`
		Answer   string   `json:"answer"`
		Wrong    []string `json:"wrong"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	text := store.CardText{Question: strings.TrimSpace(in.Question), Answer: strings.TrimSpace(in.Answer)}
	if text.Question == "" || text.Answer == "" {
		writeErr(w, http.StatusBadRequest, "a card needs a question and an answer")
		return
	}
	for _, t := range append([]string{text.Question, text.Answer}, in.Wrong...) {
		if utf8.RuneCountInString(t) > maxCardText {
			writeErr(w, http.StatusBadRequest, "that's too long for a card")
			return
		}
	}
	text.Wrong = wrongAnswers(text.Answer, in.Wrong)
	deck, id := r.PathValue("id"), r.PathValue("card")
	if id == "" {
		_, err := s.St.AddStudyCard(u.ID, deck, text)
		s.studyChanged(w, r, u, err)
		return
	}
	cards, err := s.St.StudyCards(u.ID, deck)
	if err != nil {
		studyErr(w, err)
		return
	}
	i := slices.IndexFunc(cards, func(c store.StudyCard) bool { return c.ID == id })
	if i < 0 {
		studyErr(w, store.ErrNotFound)
		return
	}
	old := cards[i].CardText
	text.Doc, text.Where, text.Text, text.Quote = old.Doc, old.Where, old.Text, old.Quote
	s.studyChanged(w, r, u, s.St.ChangeStudyCard(u.ID, deck, id, text))
}

func (s *Server) handleDeleteStudyCard(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.studyChanged(w, r, u, s.St.DeleteStudyCard(u.ID, r.PathValue("id"), r.PathValue("card")))
}

// handleStudyAnswer notes whether someone knew a card, on its own or in a quiz.
func (s *Server) handleStudyAnswer(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Known *bool `json:"known"`
	}
	if err := readJSON(r, &in); err != nil || in.Known == nil {
		writeErr(w, http.StatusBadRequest, "known or missed?")
		return
	}
	c, err := s.St.StudyAnswer(u.ID, r.PathValue("id"), r.PathValue("card"), *in.Known, time.Now())
	if err != nil {
		studyErr(w, err)
		return
	}
	s.syncStudy(u.ID, originOf(r))
	writeJSON(w, http.StatusOK, map[string]any{"stage": c.Stage, "dueAt": c.DueAt, "right": c.Right, "missed": c.Missed})
}
