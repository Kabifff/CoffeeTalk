// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Replies keep going when the page or app that asked goes away: a phone switching to another app,
// a window minimized or closed to the tray, a watch screen turning off, a dropped connection. The
// answer is still written and saved, every device sees it live, and the one that asked catches up
// when it comes back. Only Stop (from any device that can write in the chat) or CoffeeTalk closing
// ends a reply early. While any reply is being written, the computer is kept from going to sleep.

type replyJobs struct {
	mu   sync.Mutex
	next int64
	jobs map[string]map[int64]context.CancelFunc // by chat ID
}

// start gives a reply its own context: it keeps the request's values but not its cancellation.
func (j *replyJobs) start(chatID string, parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	j.mu.Lock()
	if j.jobs == nil {
		j.jobs = map[string]map[int64]context.CancelFunc{}
	}
	j.next++
	id := j.next
	if j.jobs[chatID] == nil {
		j.jobs[chatID] = map[int64]context.CancelFunc{}
	}
	j.jobs[chatID][id] = cancel
	j.mu.Unlock()
	sleepAgain := proc.StayAwake()
	return ctx, func() {
		cancel()
		sleepAgain()
		j.mu.Lock()
		if m := j.jobs[chatID]; m != nil {
			delete(m, id)
			if len(m) == 0 {
				delete(j.jobs, chatID)
			}
		}
		j.mu.Unlock()
	}
}

// running reports whether a reply is being written in a chat.
func (j *replyJobs) running(chatID string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.jobs[chatID]) > 0
}

// stop ends the replies being written in a chat. It reports whether there were any.
func (j *replyJobs) stop(chatID string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := j.jobs[chatID]
	for _, cancel := range m {
		cancel()
	}
	return len(m) > 0
}

func (j *replyJobs) stopAll() {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, m := range j.jobs {
		for _, cancel := range m {
			cancel()
		}
	}
}

// StopReplies ends every reply being written (CoffeeTalk is closing); what was written is saved.
// No scheduled task starts after it.
func (s *Server) StopReplies() {
	s.tasks.close()
	s.audio.close()
	s.learn.close()
	s.jobs.stopAll()
}

// handleStopReply is the Stop button, from whichever device: the reply ends and what was written
// so far is saved.
func (s *Server) handleStopReply(w http.ResponseWriter, r *http.Request, u *store.User) {
	c := s.chatFor(w, r, u, store.CanWrite)
	if c == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": s.jobs.stop(c.ID)})
}

// --- the watch's questions ---

// A watch (or the phone passing a watch's question on) names each question. If the connection
// drops while the answer is being written (the watch screen turned off, the phone switched
// networks), it asks again for the same question by name and gets the answer, instead of losing it.

type askResult struct {
	done       chan struct{}
	status     int
	body       []byte
	finishedAt time.Time
}

type askResults struct {
	mu sync.Mutex
	m  map[string]*askResult
}

func askKey(u *store.User, id string) string {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 64 {
		return ""
	}
	return strconv.FormatInt(u.ID, 10) + ":" + id
}

// begin registers a named question, or returns the one already registered under that name
// (asked again before the first try finished) with false.
func (a *askResults) begin(key string) (*askResult, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.m == nil {
		a.m = map[string]*askResult{}
	}
	for k, r := range a.m { // keep completed answers for 15 minutes
		select {
		case <-r.done:
			if time.Since(r.finishedAt) > 15*time.Minute {
				delete(a.m, k)
			}
		default:
		}
	}
	if r := a.m[key]; r != nil {
		return r, false
	}
	r := &askResult{done: make(chan struct{})}
	a.m[key] = r
	return r, true
}

func (a *askResults) get(key string) *askResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.m[key]
}

func (r *askResult) finish(status int, v any) {
	r.status = status
	r.body, _ = json.Marshal(v)
	r.finishedAt = time.Now()
	close(r.done)
}

// handleAskResult hands over the answer to a named question, waiting up to 25 seconds for it.
// 202 means it's still being written: ask again.
func (s *Server) handleAskResult(w http.ResponseWriter, r *http.Request, u *store.User) {
	key := askKey(u, r.PathValue("id"))
	res := s.asks.get(key)
	if key == "" || res == nil {
		writeErr(w, http.StatusNotFound, "no question by that name (it may never have arrived, or was answered over 15 minutes ago)")
		return
	}
	select {
	case <-res.done:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(res.status)
		_, _ = w.Write(res.body)
	case <-time.After(25 * time.Second):
		writeJSON(w, http.StatusAccepted, map[string]bool{"pending": true})
	case <-r.Context().Done():
	}
}
