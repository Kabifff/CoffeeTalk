// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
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

// handleVoiceAsk is the one-step call the watch uses: recording (or typed text) in, spoken-style answer out.
// Fields: file (WAV), text, chatId (to continue a conversation), lang. A question named with the
// X-Kaffeprat-Ask header can be collected again from /api/voice/ask/{name} if the connection drops.
func (s *Server) handleVoiceAsk(w http.ResponseWriter, r *http.Request, u *store.User) {
	audio, fields, err := readAudio(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var res *askResult
	if key := askKey(u, r.Header.Get("X-Kaffeprat-Ask")); key != "" {
		var first bool
		if res, first = s.asks.begin(key); !first {
			// Sent twice: answer with the first one's answer.
			select {
			case <-res.done:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(res.status)
				_, _ = w.Write(res.body)
			case <-r.Context().Done():
			}
			return
		}
	}
	status, out := http.StatusInternalServerError, any(map[string]string{"error": "something went wrong inside CoffeeTalk"})
	if res != nil {
		// Even after a crash, so the watch doesn't wait for this answer for good.
		defer func() { res.finish(status, out) }()
	}
	status, out = s.voiceAsk(r, u, audio, fields)
	writeJSON(w, status, out)
}

func (s *Server) voiceAsk(r *http.Request, u *store.User, audio []byte, fields map[string]string) (int, any) {
	fail := func(code int, msg string) (int, any) { return code, map[string]string{"error": msg} }
	// The answer is written even if the watch's connection drops part-way (see jobs.go).
	ctx := context.WithoutCancel(r.Context())
	text := strings.TrimSpace(fields["text"])
	var err error
	if len(audio) > 0 {
		if s.Voice == nil {
			return fail(http.StatusNotFound, "voice isn't available here")
		}
		if text, err = s.Voice.Transcribe(ctx, audio, fields["lang"]); err != nil {
			return fail(http.StatusBadGateway, err.Error())
		}
	}
	if text == "" {
		return fail(http.StatusUnprocessableEntity, "I didn't catch that. Try again?")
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
		return fail(http.StatusBadRequest, "no models yet: download one on the Models page")
	}
	if c == nil {
		if c, err = s.St.CreateChat(u.ID, "", mod.ID, "", "", "{}"); err != nil {
			return fail(http.StatusInternalServerError, err.Error())
		}
		s.syncChat(c.ID, originOf(r), false, nil)
	}
	um := &store.Message{ChatID: c.ID, UserID: u.ID, Author: u.DisplayName, Role: "user", Content: text}
	if err := s.St.AddMessage(um); err != nil {
		return fail(http.StatusInternalServerError, err.Error())
	}
	s.syncMessage(um, originOf(r)) // the watch's question shows on the phone and computer straight away
	s.replying.Add(1)
	s.lastChat.Store(time.Now().Unix())
	defer func() { s.replying.Add(-1); s.lastChat.Store(time.Now().Unix()) }()
	am, err := s.replyTo(ctx, c, mod, replyOpts{Voice: true, Tools: true, User: u, Origin: originOf(r)}, func(event) {})
	if err != nil {
		return fail(http.StatusBadGateway, err.Error())
	}
	return http.StatusOK, map[string]any{"chatId": c.ID, "title": c.Title, "question": text, "answer": am.Content, "model": mod.Name}
}

// ---------- natural voices ----------

func (s *Server) handleSpeechStatus(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Speech == nil {
		writeJSON(w, http.StatusOK, voice.SpeechStatus{})
		return
	}
	writeJSON(w, http.StatusOK, s.Speech.Status())
}

func (s *Server) handleSpeechSettings(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Download string `json:"download"`
		Remove   string `json:"remove"`
		Default  string `json:"default"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Speech == nil {
		writeErr(w, http.StatusNotFound, "natural voices aren't available here")
		return
	}
	var err error
	switch {
	case in.Download != "":
		err = s.Speech.Download(in.Download)
	case in.Remove != "":
		err = s.Speech.Remove(in.Remove)
	case in.Default != "":
		err = s.Speech.SetDefault(in.Default)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Speech.Status())
}

// handleSpeak reads text aloud with a natural voice: JSON {text, voice, rate} in, a WAV file out.
// The voice used is in the X-Voice header (it follows the text's language when it can).
func (s *Server) handleSpeak(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Text  string  `json:"text"`
		Voice string  `json:"voice"`
		Rate  float64 `json:"rate"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Speech == nil {
		writeErr(w, http.StatusNotFound, "natural voices aren't available here")
		return
	}
	if len(in.Text) > 20000 {
		writeErr(w, http.StatusRequestEntityTooLarge, "that's too much to read aloud at once")
		return
	}
	wav, id, err := s.Speech.Speak(r.Context(), in.Text, in.Voice, in.Rate)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("X-Voice", id)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(wav)
}
