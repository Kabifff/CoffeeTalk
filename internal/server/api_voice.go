// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/store"
)

func (s *Server) handleVoiceStatus(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Voice == nil {
		writeJSON(w, http.StatusOK, map[string]any{"engine": false, "ready": false})
		return
	}
	writeJSON(w, http.StatusOK, s.Voice.Status())
}

func (s *Server) handleVoiceSettings(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Model    string `json:"model"`
		Language string `json:"language"`
		Download bool   `json:"download"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var err error
	if in.Download {
		err = s.Voice.Download(in.Model)
	} else {
		err = s.Voice.SetModel(in.Model, in.Language)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Voice.Status())
}

func (s *Server) handleVoiceEngine(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.Voice.InstallEngine(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Voice.Status())
}

// readAudio accepts a WAV file as the request body or as a multipart "file" field.
func readAudio(r *http.Request) ([]byte, map[string]string, error) {
	fields := map[string]string{}
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/"):
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			return nil, nil, errors.New("couldn't read the recording")
		}
		for k, v := range r.MultipartForm.Value {
			if len(v) > 0 {
				fields[k] = v[0]
			}
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			return nil, fields, nil // text only
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 32<<20))
		return b, fields, err
	case strings.HasPrefix(ct, "audio/"), ct == "application/octet-stream":
		b, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
		for k, v := range r.URL.Query() {
			fields[k] = v[0]
		}
		return b, fields, err
	default:
		var in map[string]string
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, nil, errors.New("couldn't read the request")
		}
		return nil, in, nil
	}
}

// handleTranscribe turns a recording into text.
func (s *Server) handleTranscribe(w http.ResponseWriter, r *http.Request, u *store.User) {
	audio, fields, err := readAudio(r)
	if err != nil || len(audio) == 0 {
		writeErr(w, http.StatusBadRequest, "send a WAV recording")
		return
	}
	text, err := s.Voice.Transcribe(r.Context(), audio, fields["lang"])
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}

// handleVoiceAsk is the one-step call the watch uses: recording (or text) in, spoken-style answer out.
// Fields: file (WAV), text, chatId (to continue a conversation), lang.
func (s *Server) handleVoiceAsk(w http.ResponseWriter, r *http.Request, u *store.User) {
	audio, fields, err := readAudio(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	text := strings.TrimSpace(fields["text"])
	if len(audio) > 0 {
		if text, err = s.Voice.Transcribe(r.Context(), audio, fields["lang"]); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	if text == "" {
		writeErr(w, http.StatusUnprocessableEntity, "I didn't catch that. Try again?")
		return
	}
	var c *store.Chat
	if id := fields["chatId"]; id != "" {
		if c, err = s.St.GetChat(u.ID, id); err != nil || c.Access < store.CanWrite {
			c = nil
		}
	}
	mod := s.resolveModel(func() string {
		if c != nil {
			return c.Model
		}
		return ""
	}(), true)
	if mod == nil {
		writeErr(w, http.StatusBadRequest, "no models yet: download one on the Models page")
		return
	}
	if c == nil {
		if c, err = s.St.CreateChat(u.ID, "", mod.ID, "", "", "{}"); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.syncChat(c.ID, originOf(r), false, nil)
	}
	um := &store.Message{ChatID: c.ID, UserID: u.ID, Author: u.DisplayName, Role: "user", Content: text}
	if err := s.St.AddMessage(um); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.syncMessage(um, originOf(r)) // the watch's question shows on the phone and computer straight away
	s.replying.Add(1)
	s.lastChat.Store(time.Now().Unix())
	defer func() { s.replying.Add(-1); s.lastChat.Store(time.Now().Unix()) }()
	am, err := s.replyTo(r.Context(), c, mod, replyOpts{Voice: true, Tools: true, User: u, Origin: originOf(r)}, func(event) {})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chatId": c.ID, "title": c.Title, "question": text, "answer": am.Content, "model": mod.Name})
}
