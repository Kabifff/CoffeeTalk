// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Kabifff/CoffeeTalk/internal/listen"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/research"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
)

// Listening to documents: a PDF, a web page, a report or any text, read by a natural voice on this
// computer. The sound is made in parts of about a minute, so listening can start after a few
// seconds while the rest is still being made, and put together it's an MP3 file to save.
//
// One part is made at a time, for whichever document has the least left, so an article isn't stuck
// behind a book. Making goes on when the page closes, and after CoffeeTalk starts again once the
// owner's keys are open (vault.go).

const (
	maxAudioText = 1_000_000 // characters: a long book, about 18 hours
	audioPart    = 60.0      // seconds of sound in a part, at least
	firstPart    = 12.0      // a short first one, so listening starts soon
	audioCheck   = 30 * time.Second
	audioTries   = 3 // for a part, before giving up on the document
)

type audioMaker struct {
	wake chan struct{} // there may be something to make
	stop chan struct{}

	work sync.Mutex // held while a part is made and saved

	mu     sync.Mutex
	now    string // the document whose part is being made
	cancel context.CancelFunc
	tries  map[string]int
	closed bool
}

func (a *audioMaker) more() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// begin is called before a part is made. It gives nil when CoffeeTalk is closing.
func (a *audioMaker) begin(id string) context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.now, a.cancel = id, cancel
	return ctx
}

func (a *audioMaker) end() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancel()
	a.now, a.cancel = "", nil
}

// interrupt drops the part being made of a document, or of any when id is "".
func (a *audioMaker) interrupt(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil && (id == "" || a.now == id) {
		a.cancel()
	}
}

// rest drops the part being made and waits until nothing is being written. The next one starts only
// when the data folder isn't being moved.
func (a *audioMaker) rest() {
	a.interrupt("")
	a.work.Lock()
	defer a.work.Unlock()
}

func (a *audioMaker) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.closed {
		a.closed = true
		close(a.stop)
		if a.cancel != nil {
			a.cancel()
		}
	}
}

// failed counts a part that didn't work, and reports whether to give up.
func (a *audioMaker) failed(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tries == nil {
		a.tries = map[string]int{}
	}
	a.tries[id]++
	if a.tries[id] < audioTries {
		return false
	}
	delete(a.tries, id)
	return true
}

func (a *audioMaker) worked(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.tries, id)
}

func (s *Server) audioDir(id string) string { return filepath.Join(s.Opts.DataDir, "audio", id) }

func (s *Server) audioFile(id string, n int) string {
	return filepath.Join(s.audioDir(id), strconv.Itoa(n))
}

// MakeAudio makes the sound for everyone's documents, until CoffeeTalk closes.
func (s *Server) MakeAudio() {
	if s.Speech == nil || !s.Speech.Status().Supported {
		return
	}
	s.tidyAudio()
	t := time.NewTicker(audioCheck)
	defer t.Stop()
	for {
		wait := time.Duration(0)
		for wait == 0 {
			var did bool
			did, wait = s.makeSomeAudio()
			if !did && wait == 0 {
				break
			}
		}
		var again <-chan time.Time
		if wait > 0 {
			again = time.After(wait)
		}
		select {
		case <-s.audio.stop:
			return
		case <-s.audio.wake:
		case <-again:
		case <-t.C:
		}
	}
}

// makeSomeAudio makes one part of the document with the least left to do. did is false when there
// was nothing it could make; wait is how long to leave it after something went wrong.
func (s *Server) makeSomeAudio() (did bool, wait time.Duration) {
	s.audio.work.Lock()
	defer s.audio.work.Unlock()
	if s.mover.Busy() {
		return false, 0
	}
	list, err := s.St.AudioToMake()
	if err != nil {
		Logf("looking for documents to read aloud: %v", err)
		return false, 0
	}
	list = slices.DeleteFunc(list, func(a store.Audio) bool { return !s.St.HasKeys(a.OwnerID) })
	if len(list) == 0 {
		return false, 0
	}
	a := slices.MinFunc(list, func(a, b store.Audio) int { return (a.Chars - a.Done) - (b.Chars - b.Done) })
	ctx := s.audio.begin(a.ID)
	if ctx == nil {
		return false, 0
	}
	defer s.audio.end()
	defer proc.StayAwake()()
	defer s.syncAudio(a.OwnerID)
	err = s.makeAudioPart(ctx, &a)
	switch {
	case err == nil:
		s.audio.worked(a.ID)
	case ctx.Err() != nil, errors.Is(err, store.ErrAudioGone):
		// Stopped, deleted, or CoffeeTalk is closing: whatever was made of the part isn't kept.
	default:
		Logf("reading a document aloud: %v", err)
		if errors.Is(err, voice.ErrVoiceGone) || s.audio.failed(a.ID) {
			_ = s.St.SetAudioState(a.ID, store.AudioFailed, err.Error(), store.AudioWaiting)
			return true, 0
		}
		return true, 5 * time.Second
	}
	return true, 0
}

func (s *Server) makeAudioPart(ctx context.Context, a *store.Audio) (err error) {
	defer func() {
		if p := recover(); p != nil {
			Logf("reading a document aloud crashed: %v", p)
			err = errors.New("something went wrong inside CoffeeTalk")
		}
	}()
	pieces, err := s.audioScript(a.OwnerID, a.ID)
	if err != nil {
		return err
	}
	parts, err := s.St.AudioParts(a.ID)
	if err != nil {
		return err
	}
	part := store.AudioPart{N: len(parts)}
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		part.First = last.First + len(last.Starts)
	}
	long := audioPart
	if part.N == 0 {
		long = firstPart
	}
	var sound listen.Sound
	next := part.First
	for next < len(pieces) && sound.Seconds() < long {
		p := pieces[next]
		said, err := s.sayPiece(ctx, p.Text, a.Voice)
		if err != nil {
			return err
		}
		part.Starts = append(part.Starts, math.Round(sound.Seconds()*100)/100)
		part.Chars += utf8.RuneCountInString(p.Text)
		if err := sound.Add(said, p.Pause()); err != nil {
			return err
		}
		next++
	}
	if len(part.Starts) == 0 {
		return errors.New("there was nothing left to read")
	}
	file, err := listen.MP3(sound)
	if err != nil {
		return err
	}
	part.Seconds, part.Bytes = sound.Seconds(), int64(len(file))
	box, err := s.St.SealAudio(a.OwnerID, a.ID, part.N, file)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := os.MkdirAll(s.audioDir(a.ID), 0o700); err != nil {
		return fmt.Errorf("couldn't save the sound: %w", err)
	}
	if err := os.WriteFile(s.audioFile(a.ID, part.N), box, 0o600); err != nil {
		return fmt.Errorf("couldn't save the sound: %w", err)
	}
	err = s.St.AddAudioPart(a.ID, &part, next == len(pieces))
	if err != nil {
		_ = os.Remove(s.audioFile(a.ID, part.N))
		_ = os.Remove(s.audioDir(a.ID)) // only if it's empty: it may have been deleted meanwhile
	}
	return err
}

// sayPiece reads one paragraph. A paragraph the voice can't say, such as one in another alphabet,
// is left out rather than ending the whole document there.
func (s *Server) sayPiece(ctx context.Context, text, voiceID string) (listen.Sound, error) {
	say := func(t string) (listen.Sound, error) {
		wav, err := s.Speech.SpeakAs(ctx, t, voiceID)
		if err != nil {
			return listen.Sound{}, err
		}
		return listen.ReadWAV(wav)
	}
	said, err := say(text)
	if err == nil || ctx.Err() != nil || errors.Is(err, voice.ErrVoiceGone) {
		return said, err
	}
	if test, testErr := say("OK."); testErr == nil {
		if said, err = say(text); err != nil {
			Logf("the voice couldn't read a paragraph, so it was left out: %v", err)
			return listen.Sound{Rate: test.Rate}, nil
		}
	}
	return said, err
}

func (s *Server) audioScript(userID int64, id string) ([]listen.Piece, error) {
	text, err := s.St.AudioScript(userID, id)
	if err != nil {
		return nil, err
	}
	var pieces []listen.Piece
	return pieces, json.Unmarshal([]byte(text), &pieces)
}

// tidyAudio deletes the files of documents that are gone, such as those of a deleted account.
func (s *Server) tidyAudio() {
	dirs, err := os.ReadDir(filepath.Join(s.Opts.DataDir, "audio"))
	if err != nil {
		return // there's none yet
	}
	ids, err := s.St.AudioIDs()
	if err != nil {
		return
	}
	for _, d := range dirs {
		if d.IsDir() && !ids[d.Name()] {
			_ = os.RemoveAll(s.audioDir(d.Name()))
		}
	}
}

// --- the API ---

func (s *Server) syncAudio(userID int64) { s.hub.send([]int64{userID}, syncEvent{Type: "audio"}) }

// audioOn answers only where natural voices can run: not on phones running their own models.
func (s *Server) audioOn(next func(http.ResponseWriter, *http.Request, *store.User)) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if s.Speech == nil {
			writeErr(w, http.StatusNotFound, "listening to documents isn't available here")
			return
		}
		next(w, r, u)
	})
}

func audioErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "that isn't here any more")
	case errors.Is(err, store.ErrAudioLocked), errors.Is(err, store.ErrAudioGone):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) handleListAudio(w http.ResponseWriter, r *http.Request, u *store.User) {
	list, err := s.St.ListAudio(u.ID)
	if err != nil && !errors.Is(err, store.ErrAudioLocked) {
		audioErr(w, err)
		return
	}
	if list == nil {
		list = []store.Audio{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "locked": err != nil})
}

// handleNewAudio starts making the sound for {title, source, text}, or for the web page at {url}.
// voice is one of the natural voices, or empty for one that speaks the text's language.
func (s *Server) handleNewAudio(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.mover.Busy() {
		writeErr(w, http.StatusServiceUnavailable, "CoffeeTalk is moving its data folder. Try again in a few minutes.")
		return
	}
	var in struct{ Title, Source, Text, URL, Voice string }
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.Speech.Status().Ready {
		writeErr(w, http.StatusConflict, "there's no natural voice yet: an admin can download one in Settings → Voice")
		return
	}
	if in.URL = strings.TrimSpace(in.URL); in.URL != "" {
		if !strings.Contains(in.URL, "://") {
			in.URL = "https://" + in.URL
		}
		// Only ever the public internet, never this computer or the home network (see page.go).
		p, err := research.Read(r.Context(), in.URL)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "couldn't read that page: "+err.Error())
			return
		}
		in.Text, in.Source = p.Text, p.URL
		if in.Title == "" {
			in.Title = p.Title
		}
	}
	if utf8.RuneCountInString(in.Text) > maxAudioText {
		writeErr(w, http.StatusRequestEntityTooLarge, "that's too long to read aloud in one go")
		return
	}
	pieces := listen.Script(in.Text)
	if len(pieces) == 0 {
		writeErr(w, http.StatusUnprocessableEntity, "there are no words in it to read aloud")
		return
	}
	a := &store.Audio{OwnerID: u.ID, Title: audioTitle(in.Title), Source: clip(strings.TrimSpace(in.Source), 1000), Pieces: len(pieces)}
	if a.Title == "" {
		a.Title = clip(pieces[0].Text, 60)
	}
	for _, p := range pieces {
		a.Chars += utf8.RuneCountInString(p.Text)
	}
	if in.Voice != "" {
		if v, ok := voice.FindSpeechVoice(in.Voice); !ok || !s.Speech.Installed(v) {
			writeErr(w, http.StatusBadRequest, "that voice isn't downloaded")
			return
		}
		a.Voice = in.Voice
	} else if err := s.pickAudioVoice(a, pieces); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	script, err := json.Marshal(pieces)
	if err == nil {
		err = s.St.AddAudio(a, string(script))
	}
	if err != nil {
		audioErr(w, err)
		return
	}
	s.audio.more()
	s.syncAudio(u.ID)
	writeJSON(w, http.StatusOK, a)
}

func audioTitle(t string) string { return clip(strings.Join(strings.Fields(t), " "), 200) }

// pickAudioVoice chooses the voice from a good stretch of the text.
func (s *Server) pickAudioVoice(a *store.Audio, pieces []listen.Piece) error {
	var b strings.Builder
	for _, p := range pieces {
		if b.WriteString(p.Text + "\n"); b.Len() > 8000 {
			break
		}
	}
	v, err := s.Speech.Pick("", b.String())
	a.Voice = v.ID
	return err
}

// handleGetAudio is one document with its words, and when each paragraph starts.
func (s *Server) handleGetAudio(w http.ResponseWriter, r *http.Request, u *store.User) {
	a, err := s.St.GetAudio(u.ID, r.PathValue("id"))
	if err != nil {
		audioErr(w, err)
		return
	}
	parts, err := s.St.AudioParts(a.ID)
	if err != nil {
		audioErr(w, err)
		return
	}
	out := map[string]any{"item": a, "parts": parts}
	if r.URL.Query().Get("words") != "0" { // the page has them already when it only asks how far it is
		if out["pieces"], err = s.audioScript(u.ID, a.ID); err != nil {
			audioErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readAudioPart(userID int64, id string, n int) ([]byte, error) {
	box, err := os.ReadFile(s.audioFile(id, n))
	if err != nil {
		return nil, errors.New("part of the sound is missing from CoffeeTalk's data folder")
	}
	return s.St.OpenAudio(userID, id, n, box)
}

func (s *Server) handleAudioPart(w http.ResponseWriter, r *http.Request, u *store.User) {
	a, err := s.St.GetAudio(u.ID, r.PathValue("id"))
	if err != nil {
		audioErr(w, err)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n >= a.Parts {
		writeErr(w, http.StatusNotFound, "that part isn't made yet")
		return
	}
	sound, err := s.readAudioPart(u.ID, a.ID, n)
	if err != nil {
		audioErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(sound)
}

// handleSaveAudio is the whole thing as an MP3 file. For one that was stopped, it's what there is.
func (s *Server) handleSaveAudio(w http.ResponseWriter, r *http.Request, u *store.User) {
	a, err := s.St.GetAudio(u.ID, r.PathValue("id"))
	if err != nil {
		audioErr(w, err)
		return
	}
	if a.State == store.AudioWaiting || a.Parts == 0 {
		writeErr(w, http.StatusConflict, "the sound isn't finished yet")
		return
	}
	first, err := s.readAudioPart(u.ID, a.ID, 0) // before promising a file
	if err != nil {
		audioErr(w, err)
		return
	}
	tag := listen.Tag(a.Title, "CoffeeTalk")
	h := w.Header()
	h.Set("Content-Type", "audio/mpeg")
	h.Set("Content-Disposition", `attachment; filename="`+safeName(a.Title)+`.mp3"`)
	h.Set("Content-Length", strconv.FormatInt(int64(len(tag))+a.Bytes, 10))
	h.Set("Cache-Control", "no-store")
	_, _ = bytes.NewReader(append(tag, first...)).WriteTo(w)
	for n := 1; n < a.Parts; n++ {
		sound, err := s.readAudioPart(u.ID, a.ID, n)
		if err != nil {
			Logf("saving a sound file: %v", err)
			panic(http.ErrAbortHandler) // the download shows as failed, not as finished
		}
		if _, err := w.Write(sound); err != nil {
			return
		}
	}
}

// handleUpdateAudio takes {at} (the second someone got to), {title}, and {state}: "stopped", or
// "waiting" to have it made after all.
func (s *Server) handleUpdateAudio(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		At    *float64 `json:"at"`
		Title *string  `json:"title"`
		State string   `json:"state"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.St.GetAudio(u.ID, r.PathValue("id"))
	if err != nil {
		audioErr(w, err)
		return
	}
	if in.At != nil {
		if !(*in.At >= 0 && *in.At < 1e7) {
			writeErr(w, http.StatusBadRequest, "where?")
			return
		}
		err = s.St.SetAudioAt(u.ID, a.ID, *in.At)
	}
	if err == nil && in.Title != nil {
		title := audioTitle(*in.Title)
		if title == "" {
			writeErr(w, http.StatusBadRequest, "it needs a name")
			return
		}
		err = s.St.RenameAudio(u.ID, a.ID, title)
	}
	if err == nil {
		switch in.State {
		case "":
		case store.AudioStopped:
			err = s.St.SetAudioState(a.ID, store.AudioStopped, "", store.AudioWaiting)
			s.audio.interrupt(a.ID)
		case store.AudioWaiting:
			err = s.resumeAudio(a)
		default:
			writeErr(w, http.StatusBadRequest, "it can only be stopped or carried on")
			return
		}
	}
	if err != nil {
		audioErr(w, err)
		return
	}
	if in.Title != nil || in.State != "" {
		s.syncAudio(u.ID)
	}
	ok(w)
}

// resumeAudio carries on with one that was stopped or failed.
func (s *Server) resumeAudio(a *store.Audio) error {
	if v, ok := voice.FindSpeechVoice(a.Voice); !ok || !s.Speech.Installed(v) {
		pieces, err := s.audioScript(a.OwnerID, a.ID)
		if err != nil {
			return err
		}
		if err := s.pickAudioVoice(a, pieces); err != nil {
			return err
		}
		if err := s.St.SetAudioVoice(a.ID, a.Voice); err != nil {
			return err
		}
	}
	err := s.St.SetAudioState(a.ID, store.AudioWaiting, "", store.AudioStopped, store.AudioFailed)
	s.audio.more()
	return err
}

func (s *Server) handleDeleteAudio(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := r.PathValue("id")
	if err := s.St.DeleteAudio(u.ID, id); err != nil {
		audioErr(w, err)
		return
	}
	s.audio.interrupt(id)
	if err := os.RemoveAll(s.audioDir(id)); err != nil {
		Logf("deleting a document's sound: %v", err) // tidyAudio tries again at the next start
	}
	s.syncAudio(u.ID)
	ok(w)
}
