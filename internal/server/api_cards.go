// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"errors"
	"net/http"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// The opening cards (store/cards.go). Answers null while someone hasn't changed theirs.

func (s *Server) handleCards(w http.ResponseWriter, r *http.Request, u *store.User) {
	c, err := s.St.GetCards(u.ID)
	if errors.Is(err, store.ErrCardsLocked) {
		writeJSON(w, http.StatusOK, map[string]bool{"locked": true})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleSaveCards(w http.ResponseWriter, r *http.Request, u *store.User) {
	var c store.Cards
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.St.SaveCards(u.ID, &c); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrCardsLocked) {
			code = http.StatusConflict
		}
		writeErr(w, code, err.Error())
		return
	}
	s.cardsChanged(r, u)
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleResetCards(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.St.DeleteCards(u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.cardsChanged(r, u)
	ok(w)
}

func (s *Server) cardsChanged(r *http.Request, u *store.User) {
	s.hub.send([]int64{u.ID}, syncEvent{Type: "cards", Origin: r.Header.Get("X-Kaffeprat-Client")})
}
