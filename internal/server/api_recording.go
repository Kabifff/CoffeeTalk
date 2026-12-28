// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
)

// Recordings: a meeting, a lecture or a voice note turned into a transcript, a summary and a to-do
// list (see notes.go), in a chat where more can be asked about it.
//
// The page opens the file (browsers can read every common kind of recording; see recording.js) and
// sends it as pieces of about two minutes of plain sound. They wait here in the temporary files
// folder, encrypted with a key that's only ever in memory, and are deleted as they're written down.
// Once the last piece has arrived the page can go away: like a reply, the work goes on, and every
// device sees how far it has got (jobs.go, sync.go).

const (
	maxPiece  = 16 << 20 // bytes in one piece; two minutes are about 4 MB
	maxPieces = 600      // about 20 hours
	// pieceWait is how long to wait for a page that has stopped sending: a phone may have put it
	// to sleep, and carries on when someone looks at it again.
	pieceWait = 15 * time.Minute
)

type recordings struct {
	mu sync.Mutex
	m  map[string]*recording
}

// recording is one being turned into text.
type recording struct {
	id      string
	userID  int64
	chat    *store.Chat
	message *store.Message // where the transcript goes
	name    string
	seconds float64 // how long it is
	notes   bool    // write a summary and a to-do list too
	dir     string
	seal    cipher.AEAD

	mu      sync.Mutex
	starts  map[int]float64 // the pieces here so far, and the second each starts at
	total   int             // how many there are, or -1 while more may come
	problem string          // why the page couldn't send all of it
	closed  bool
	news    chan struct{} // a piece arrived, or the last one has
}

func (rec *recording) file(n int) string { return filepath.Join(rec.dir, strconv.Itoa(n)) }

func (rec *recording) tell() {
	select {
	case rec.news <- struct{}{}:
	default:
	}
}

func newRecording(dir string) (*recording, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	seal, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	id := store.NewID()
	rec := &recording{id: id, dir: filepath.Join(dir, "recording-"+id), seal: seal, total: -1, starts: map[int]float64{}, news: make(chan struct{}, 1)}
	return rec, os.MkdirAll(rec.dir, 0o700)
}

// nonce is a piece's own number: the key is used for one recording only, and each piece once.
func (rec *recording) nonce(n int) []byte {
	b := make([]byte, rec.seal.NonceSize())
	b[0], b[1] = byte(n), byte(n>>8)
	return b
}

var errRecordingOver = errors.New("this recording isn't being written down any more")

// add keeps a piece until its turn. A piece sent twice (the answer to the first was lost) is fine.
func (rec *recording) add(n int, start float64, audio []byte) error {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.closed || rec.total >= 0 {
		return errRecordingOver
	}
	if _, ok := rec.starts[n]; ok {
		return nil
	}
	if err := os.WriteFile(rec.file(n), rec.seal.Seal(nil, rec.nonce(n), audio, nil), 0o600); err != nil {
		return err
	}
	rec.starts[n] = start
	rec.tell()
	return nil
}

func (rec *recording) end(total int, problem string) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.total < 0 {
		rec.total, rec.problem = total, problem
		rec.tell()
	}
}

// next is piece n, once it's here. ok is false when there are no more.
func (rec *recording) next(ctx context.Context, n int, wait time.Duration) (audio []byte, start float64, ok bool, err error) {
	late := time.NewTimer(wait)
	defer late.Stop()
	for {
		rec.mu.Lock()
		start, here := rec.starts[n]
		over := rec.total >= 0 && n >= rec.total
		missing := rec.total >= 0 && !here
		rec.mu.Unlock()
		switch {
		case over:
			return nil, 0, false, nil
		case here:
			data, err := os.ReadFile(rec.file(n))
			if err == nil {
				audio, err = rec.seal.Open(nil, rec.nonce(n), data, nil)
			}
			_ = os.Remove(rec.file(n))
			if err != nil {
				return nil, 0, false, errors.New("part of the recording went missing from the temporary files folder")
			}
			return audio, start, true, nil
		case missing:
			return nil, 0, false, errors.New("part of the recording didn't arrive")
		}
		select {
		case <-rec.news:
		case <-ctx.Done():
			return nil, 0, false, ctx.Err()
		case <-late.C:
			return nil, 0, false, errors.New("the rest of the recording didn't arrive. Keep CoffeeTalk open until it has all been sent")
		}
	}
}

// close forgets the recording and whatever is left of its sound.
func (rec *recording) close() {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.closed = true
	_ = os.RemoveAll(rec.dir)
}

func (l *recordings) get(id string, userID int64) *recording {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rec := l.m[id]; rec != nil && rec.userID == userID {
		return rec
	}
	return nil
}

// handleNewRecording starts writing a recording down in a chat: {name, seconds, notes}. The pieces
// follow, to the address in the answer.
func (s *Server) handleNewRecording(w http.ResponseWriter, r *http.Request, u *store.User) {
	if s.mover.Busy() {
		writeErr(w, http.StatusServiceUnavailable, "CoffeeTalk is moving its data folder. Try again in a few minutes.")
		return
	}
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	var in struct {
		Name    string  `json:"name"`
		Seconds float64 `json:"seconds"`
		Notes   bool    `json:"notes"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.Voice.Status().Ready {
		writeErr(w, http.StatusConflict, "there's no speech model yet: an admin can download one in Settings → Voice")
		return
	}
	name := strings.Join(strings.Fields(strings.NewReplacer(`"`, "'", "<", " ", ">", " ").Replace(in.Name)), " ")
	if name == "" {
		name = "Recording"
	}
	// One at a time in a chat, checked and noted together.
	l := &s.recordings
	l.mu.Lock()
	defer l.mu.Unlock()
	if s.jobs.running(c.ID) {
		writeErr(w, http.StatusConflict, "a reply is still being written in this chat")
		return
	}
	rec, err := newRecording(s.Opts.ScratchDir())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't use the temporary files folder: "+err.Error())
		return
	}
	rec.userID, rec.chat, rec.name, rec.seconds, rec.notes = u.ID, c, name, math.Max(in.Seconds, 1), in.Notes
	rec.message = &store.Message{ChatID: c.ID, UserID: u.ID, Author: u.DisplayName, Role: "user", Content: recordingText(name, "…", in.Notes)}
	if err := s.St.AddMessage(rec.message); err != nil {
		rec.close()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c.Title == "New chat" {
		c.Title = strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
		if c.Title == "" {
			c.Title = name
		}
		if err := s.St.UpdateChat(c); err != nil {
			Logf("naming a chat: %v", err)
		}
		s.syncChat(c.ID, "", false, nil)
	}
	s.syncMessage(rec.message, originOf(r))
	if l.m == nil {
		l.m = map[string]*recording{}
	}
	l.m[rec.id] = rec
	ctx, done := s.jobs.start(c.ID, r.Context())
	lw := s.startLive(c, "")
	go func() {
		defer done()
		defer func() {
			rec.close()
			l.mu.Lock()
			delete(l.m, rec.id)
			l.mu.Unlock()
		}()
		// Nothing here is read for things to remember: it's what others said.
		defer s.startReplying(u, c, nil, nil)()
		lw.finish(s.writeRecording(ctx, rec, lw.add))
	}()
	writeJSON(w, http.StatusOK, map[string]any{"id": rec.id, "title": c.Title})
}

// handleRecordingPiece takes one piece: a WAV file, with the second it starts at in ?start.
func (s *Server) handleRecordingPiece(w http.ResponseWriter, r *http.Request, u *store.User) {
	rec := s.recordings.get(r.PathValue("id"), u.ID)
	if rec == nil {
		writeErr(w, http.StatusGone, errRecordingOver.Error())
		return
	}
	n, err := strconv.Atoi(r.PathValue("piece"))
	start, err2 := strconv.ParseFloat(r.URL.Query().Get("start"), 64)
	if err != nil || err2 != nil || n < 0 || n >= maxPieces || !(start >= 0 && start < 1e7) {
		writeErr(w, http.StatusBadRequest, "which piece?")
		return
	}
	audio, err := io.ReadAll(io.LimitReader(r.Body, maxPiece+1))
	if err != nil || len(audio) == 0 || len(audio) > maxPiece {
		writeErr(w, http.StatusBadRequest, "couldn't read that piece of the recording")
		return
	}
	switch err := rec.add(n, start, audio); {
	case errors.Is(err, errRecordingOver):
		writeErr(w, http.StatusGone, err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "couldn't keep that piece of the recording: "+err.Error())
	default:
		ok(w)
	}
}

// handleRecordingEnd says how many pieces there were, and why they aren't the whole recording if
// the page couldn't read all of it.
func (s *Server) handleRecordingEnd(w http.ResponseWriter, r *http.Request, u *store.User) {
	rec := s.recordings.get(r.PathValue("id"), u.ID)
	if rec == nil {
		writeErr(w, http.StatusGone, errRecordingOver.Error())
		return
	}
	var in struct {
		Pieces  int    `json:"pieces"`
		Problem string `json:"problem"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Pieces < 0 || in.Pieces > maxPieces {
		writeErr(w, http.StatusBadRequest, "how many pieces?")
		return
	}
	rec.end(in.Pieces, clip(in.Problem, 300))
	ok(w)
}

// recordingText is the message a recording becomes: its transcript as an attached document, then
// what's asked about it.
func recordingText(name, transcript string, notes bool) string {
	text := `<document name="` + name + `" type="recording">` + "\n" + strings.ReplaceAll(transcript, "</document>", "") + "\n</document>"
	if notes {
		text += "\n\n" + notesRequest
	}
	return text
}

// writeRecording writes a recording down piece by piece, then the notes on it.
func (s *Server) writeRecording(ctx context.Context, rec *recording, emit func(event)) error {
	var t transcript
	save := func() error {
		text := t.String()
		if text == "" {
			text = "(no speech yet)"
		}
		rec.message.Content = recordingText(rec.name, text, rec.notes)
		return s.St.UpdateMessage(rec.message)
	}
	emit(event{Type: "status", Text: "Listening to the recording…"})
	began := time.Now()
	lang, problem := "", ""
	for n := 0; ; n++ {
		audio, start, more, err := rec.next(ctx, n, pieceWait)
		if err != nil && ctx.Err() == nil {
			problem = err.Error()
		}
		if err != nil || !more {
			break
		}
		segs, heard, err := s.Voice.TranscribeTimed(ctx, audio, lang)
		if err != nil && ctx.Err() == nil {
			// The speech engine may have been restarted by a change in Settings → Voice.
			segs, heard, err = s.Voice.TranscribeTimed(ctx, audio, lang)
		}
		if err != nil {
			if ctx.Err() == nil {
				problem = err.Error()
			}
			break
		}
		if t.add(start, segs); lang == "" && len(t.String()) > 200 {
			lang = heard // so a cough later on isn't taken for another language
		}
		if err := save(); err != nil {
			return fmt.Errorf("couldn't save the transcript: %w", err)
		}
		at := start + float64(len(audio))/(16000*2)
		emit(event{Type: "status", Text: progressText(at, rec.seconds, time.Since(began))})
	}
	stopped := ctx.Err() != nil
	if err := save(); err != nil {
		return fmt.Errorf("couldn't save the transcript: %w", err)
	}
	s.syncChat(rec.chat.ID, "", false, nil) // pages show the transcript now
	rec.mu.Lock()
	if problem == "" {
		problem = rec.problem
	}
	rec.mu.Unlock()
	switch {
	case stopped:
		return s.say(rec.chat, "*(stopped)*", emit)
	case problem != "" && t.String() == "":
		return s.say(rec.chat, "I couldn’t write this recording down: "+problem+".", emit)
	case problem != "":
		return s.say(rec.chat, "I wrote down the first part, up to "+clock(t.end)+", and then had to stop: "+problem+".", emit)
	case t.String() == "":
		return s.say(rec.chat, "I didn’t hear anyone speaking in this recording.", emit)
	case !rec.notes:
		return s.say(rec.chat, "The transcript is ready. Open it above, or ask me about it.", emit)
	}
	// The chat's model may have been changed, or deleted, in the meantime.
	c, err := s.St.GetChat(rec.userID, rec.chat.ID)
	if err != nil {
		return err
	}
	mod := s.resolveModel(c.Model, true)
	if mod == nil {
		return s.say(c, "The transcript is ready, but there’s no model to write the notes. Download one on the Models page, then press Try again.", emit)
	}
	_, err = s.writeReply(ctx, c, mod, replyOpts{}, emit)
	if err != nil && ctx.Err() == nil {
		// Said in the chat, as nobody may be looking right now.
		if last, _ := s.St.Messages(c.ID); len(last) > 0 && last[len(last)-1].Role == "user" {
			return s.say(c, "The transcript is ready, but I couldn’t write the notes: "+err.Error(), emit)
		}
	}
	return err
}

// say adds a message from CoffeeTalk itself to a chat.
func (s *Server) say(c *store.Chat, text string, emit func(event)) error {
	return s.sayMessage(c, &store.Message{ChatID: c.ID, Role: "assistant", Content: text}, emit)
}

func (s *Server) sayMessage(c *store.Chat, m *store.Message, emit func(event)) error {
	if err := s.St.AddMessage(m); err != nil {
		return err
	}
	emit(event{Type: "start", Message: m})
	emit(event{Type: "delta", Text: m.Content})
	emit(event{Type: "done", Message: m, Text: c.Title})
	return nil
}

// progressText says how far along a transcript is, and how long the rest will take once that can
// be told.
func progressText(at, total float64, took time.Duration) string {
	done := math.Min(at/total, 1)
	text := fmt.Sprintf("Writing down what was said… %d%%", int(done*100))
	if left := took.Minutes() * (1 - done) / math.Max(done, 0.001); took > 10*time.Second && left >= 1 {
		text += fmt.Sprintf(" · about %d min left", int(math.Ceil(left)))
	}
	return text
}

// transcript puts what was heard in paragraphs, each with the time it starts at.
type transcript struct {
	b      strings.Builder
	para   int     // characters in the paragraph being written
	end    float64 // when the last words ended
	last   string
	repeat int
}

const paragraphLength = 500

func (t *transcript) String() string { return t.b.String() }

func (t *transcript) add(offset float64, segs []voice.Segment) {
	for _, g := range segs {
		text := strings.TrimSpace(g.Text)
		if text == "" {
			continue
		}
		// Whisper sometimes gets stuck on one sentence, above all where nobody is speaking.
		if text == t.last {
			if t.repeat++; t.repeat >= 2 {
				continue
			}
		} else {
			t.last, t.repeat = text, 0
		}
		start := offset + g.Start
		so := strings.TrimRight(t.b.String(), `"”’')`)
		sentence := so == "" || strings.ContainsAny(so[len(so)-1:], ".?!") || strings.HasSuffix(so, "。") || strings.HasSuffix(so, "？")
		if t.b.Len() == 0 || start-t.end > 2.5 || t.para > paragraphLength && sentence || t.para > 2*paragraphLength {
			if t.b.Len() > 0 {
				t.b.WriteString("\n")
			}
			t.b.WriteString("[" + clock(start) + "] ")
			t.para = 0
		} else {
			t.b.WriteString(" ")
		}
		t.b.WriteString(text)
		t.para += len(text)
		t.end = math.Max(start, offset+g.End)
	}
}

// clock is a time in a recording: 4:05, or 1:04:05.
func clock(seconds float64) string {
	n := int(seconds)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}
