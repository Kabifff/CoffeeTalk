// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/pictures"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Making and changing pictures in a chat. The picture model needs the graphics card, so the chat
// model is unloaded while it draws, and loads again with the next question. Each waits for the
// other: a picture for answers being written, a chat model for the picture being drawn.

// pictureAsk is what a message says about the picture it wants.
type pictureAsk struct {
	Shape string `json:"shape"` // square, wide or tall; "" is like the attached picture, or square
}

// madeNote stands for a made picture in what the chat model reads.
const madeNote = "(I made the picture you asked for.)"

// UsePictures connects the picture engine and the chat engine, which share the graphics card.
func (s *Server) UsePictures(p *pictures.Manager) {
	s.Pics = p
	p.Free = s.Eng.FreeCard
	s.Eng.BeforeLoad = p.MakeRoom
	s.Eng.Drawing = p.Drawing
}

func (s *Server) picturesOn(h userHandler) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if s.Pics == nil {
			writeErr(w, http.StatusNotFound, "making pictures isn't available here")
			return
		}
		h(w, r, u)
	}
}

func (s *Server) handlePictures(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.Pics == nil {
		writeJSON(w, http.StatusOK, pictures.Status{})
		return
	}
	st := s.Pics.Status()
	if !u.IsAdmin {
		st.Dir, st.Progress = "", pictures.Progress{Active: st.Progress.Active}
	}
	writeJSON(w, http.StatusOK, struct {
		pictures.Status
		Slow bool `json:"slow"` // no graphics card: small pictures, drawn on the processor
	}{st, !s.hasCard()})
}

func (s *Server) handleGetPictures(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.mover.Busy() {
		writeErr(w, http.StatusConflict, "CoffeeTalk is moving its folders. Try again when that's done.")
		return
	}
	if err := s.Pics.Setup(); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.Pics.Status())
}

func (s *Server) handleStopGettingPictures(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.Pics.CancelSetup()
	ok(w)
}

func (s *Server) handleRemovePictures(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.Pics.Remove(); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	ok(w)
}

// handleSavePicture hands over a picture in a chat as a file. The Android app can only save things
// that have an address.
func (s *Server) handleSavePicture(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanRead)
	if c == nil {
		return
	}
	msgs, err := s.St.Messages(c.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("msg"), 10, 64)
	n, err := strconv.Atoi(r.PathValue("n"))
	for _, m := range msgs {
		if m.ID != id || err != nil || n < 0 || n >= len(m.Images) {
			continue
		}
		head, b64, _ := strings.Cut(m.Images[n], ";base64,")
		ext := map[string]string{"data:image/jpeg": "jpg", "data:image/png": "png", "data:image/webp": "webp"}[head]
		b, err := base64.StdEncoding.DecodeString(b64)
		if ext == "" || err != nil {
			break
		}
		w.Header().Set("Content-Type", strings.TrimPrefix(head, "data:"))
		w.Header().Set("Content-Disposition", `attachment; filename="`+safeName(c.Title)+` `+strconv.FormatInt(id, 10)+`.`+ext+`"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
		return
	}
	writeErr(w, http.StatusNotFound, "that picture isn't here any more")
}

// hasCard reports whether there's a graphics card with its own memory to draw on.
func (s *Server) hasCard() bool {
	for _, d := range s.Eng.Status().Devices {
		if !d.Integrated {
			return true
		}
	}
	return false
}

// pictureProblem says why a message can't ask for a picture, or "".
func (s *Server) pictureProblem(in sendInput) (int, string) {
	switch {
	case s.Pics == nil || !s.Pics.Ready():
		return http.StatusConflict, "making pictures isn't set up yet: an admin can do that in Settings → Pictures"
	case in.Continue:
		return http.StatusBadRequest, "a picture can't be continued"
	case !in.Regenerate && strings.TrimSpace(in.Content) == "":
		return http.StatusBadRequest, "describe the picture first"
	case len(in.Images) > pictures.MaxRefs:
		return http.StatusBadRequest, "attach up to 4 pictures at a time"
	case !slices.Contains([]string{"", "square", "wide", "tall"}, in.Picture.Shape):
		return http.StatusBadRequest, "unknown picture shape"
	}
	return 0, ""
}

// drawReply answers the chat's newest message with a picture.
func (s *Server) drawReply(ctx context.Context, c *store.Chat, _ *store.Model, o replyOpts, emit func(event)) (*store.Message, error) {
	history, err := s.St.Messages(c.ID)
	if err != nil {
		return nil, errors.New("couldn't read the chat: " + err.Error())
	}
	if len(history) == 0 || history[len(history)-1].Role != "user" {
		return nil, errors.New("there's no message to answer")
	}
	ask := history[len(history)-1]
	if strings.TrimSpace(ask.Content) == "" {
		return nil, errors.New("describe the picture first")
	}
	refs := ask.Images
	if len(refs) > pictures.MaxRefs {
		refs = refs[:pictures.MaxRefs]
	}
	last := ""
	jpg, err := s.Pics.Make(ctx, pictures.Request{Prompt: ask.Content, Refs: refs, Shape: o.Picture.Shape, Small: !s.hasCard()}, func(text string) {
		if text != last {
			last = text
			emit(event{Type: "status", Text: text})
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("Stopped before the picture was finished.")
		}
		return nil, err
	}
	am := &store.Message{ChatID: c.ID, Role: "assistant", Model: pictures.ModelName,
		Images: []string{"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg)}}
	if err := s.St.AddMessage(am); err != nil {
		return nil, err
	}
	s.nameChat(c, history)
	emit(event{Type: "done", Message: am, Text: c.Title})
	return am, nil
}
