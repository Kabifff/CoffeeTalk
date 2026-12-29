// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// Live sync. Every device signed in to an account (the CoffeeTalk window on the computer, the phone
// app, a browser) keeps one Server-Sent Events connection open to /api/events. When a chat changes
// anywhere (a new chat, a message, a reply being written word by word, a rename, a share) everyone
// who can read that chat hears about it at once, so all their devices show the same thing. The
// history itself only ever lives on the computer running CoffeeTalk.

// syncEvent is one message on /api/events.
type syncEvent struct {
	Type    string         `json:"type"` // hello, chats, chat, message, reply, assistants, cards, models, tasks, task, memory, study, audio
	ChatID  string         `json:"chatId,omitempty"`
	Deleted bool           `json:"deleted,omitempty"`
	Kind    string         `json:"kind,omitempty"` // reply: start, status, delta, aside, reasoning, tool, done, error; task: how it went
	Offset  int            `json:"offset"`         // delta and reasoning: where Text goes in the reply so far
	Text    string         `json:"text,omitempty"` // the words, a status line or an error
	Message *store.Message `json:"message,omitempty"`
	Tool    *liveTool      `json:"tool,omitempty"`
	Title   string         `json:"title,omitempty"`
	Origin  string         `json:"origin,omitempty"` // the page that caused it, which already shows it
	Live    []string       `json:"live,omitempty"`   // hello: chats with a reply being written right now
}

// liveTool is a tool call in a reply being written. At is how much of the reply's text came before
// it, so every device lays out words and tool cards in the same order.
type liveTool struct {
	At   int            `json:"at"`
	Tool *store.ToolUse `json:"tool"`
}

// liveReply is a reply being written right now, for devices that open the chat part-way through.
type liveReply struct {
	MessageID int64       `json:"messageId"`
	Model     string      `json:"model"`
	Status    string      `json:"status"`
	Content   string      `json:"content"`
	Reasoning string      `json:"reasoning"`
	Tools     []*liveTool `json:"tools"`
	Origin    string      `json:"origin"`

	chatID  string
	readers []int64
}

type subscriber struct {
	userID int64
	ch     chan []byte
}

// syncHub hands events to the devices that should see them.
type syncHub struct {
	mu   sync.Mutex
	subs map[*subscriber]bool
	live map[string]*liveReply // by chat ID
}

func (h *syncHub) subscribe(userID int64) *subscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[*subscriber]bool{}
	}
	sub := &subscriber{userID: userID, ch: make(chan []byte, 512)}
	h.subs[sub] = true
	return sub
}

func (h *syncHub) unsubscribe(sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[sub] {
		delete(h.subs, sub)
		close(sub.ch)
	}
}

// send gives an event to every device of the listed accounts. A device that has fallen far behind
// (a very slow connection) is cut off; it reconnects and catches up by reloading.
func (h *syncHub) send(userIDs []int64, e syncEvent) {
	if len(userIDs) == 0 {
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		if !slices.Contains(userIDs, sub.userID) {
			continue
		}
		select {
		case sub.ch <- b:
		default:
			delete(h.subs, sub)
			close(sub.ch)
		}
	}
}

// liveFor returns the reply being written in a chat, as it stands, if userID may read it.
func (h *syncHub) liveFor(chatID string, userID int64) *liveReply {
	h.mu.Lock()
	defer h.mu.Unlock()
	lr := h.live[chatID]
	if lr == nil || !slices.Contains(lr.readers, userID) {
		return nil
	}
	cp := *lr
	cp.Tools = append([]*liveTool(nil), lr.Tools...)
	return &cp
}

// liveChats lists the chats userID can read that have a reply being written.
func (h *syncHub) liveChats(userID int64) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for id, lr := range h.live {
		if slices.Contains(lr.readers, userID) {
			out = append(out, id)
		}
	}
	return out
}

// --- what the handlers call ---

// readers is everyone who may read a chat.
func (s *Server) readers(chatID string) []int64 {
	ids, err := s.St.ChatReaders(chatID)
	if err != nil {
		log.Println("live sync:", err)
	}
	return ids
}

// syncChats tells these accounts their chat list changed.
func (s *Server) syncChats(userIDs ...int64) {
	s.hub.send(userIDs, syncEvent{Type: "chats"})
}

// syncChat tells everyone who can read a chat that it changed (title, settings, messages removed),
// or was deleted. readers is who could read it before the change, when that matters (deleting,
// unsharing); otherwise it's looked up.
func (s *Server) syncChat(chatID, origin string, deleted bool, readers []int64) {
	if readers == nil {
		readers = s.readers(chatID)
	}
	s.hub.send(readers, syncEvent{Type: "chat", ChatID: chatID, Deleted: deleted, Origin: origin})
	s.hub.send(readers, syncEvent{Type: "chats"})
}

// syncMessage tells everyone who can read the chat about a new message.
func (s *Server) syncMessage(m *store.Message, origin string) {
	readers := s.readers(m.ChatID)
	s.hub.send(readers, syncEvent{Type: "message", ChatID: m.ChatID, Message: m, Origin: origin})
	s.hub.send(readers, syncEvent{Type: "chats"})
}

// liveWriter passes a reply's progress to every device that can read the chat, as it's written.
type liveWriter struct {
	s  *Server
	lr *liveReply
	// The reply's words so far. Reading a strings.Builder doesn't copy it, so lr can always hold
	// the reply exactly as it stands for a device that opens the chat part-way through.
	content, reasoning           strings.Builder
	contentUnits, reasoningUnits int  // JavaScript string offsets are in UTF-16 code units
	ended                        bool // a done or error event went out
}

func (s *Server) startLive(c *store.Chat, origin string) *liveWriter {
	lr := &liveReply{chatID: c.ID, readers: s.readers(c.ID), Origin: origin, Tools: []*liveTool{}}
	s.hub.mu.Lock()
	if s.hub.live == nil {
		s.hub.live = map[string]*liveReply{}
	}
	s.hub.live[c.ID] = lr
	s.hub.mu.Unlock()
	return &liveWriter{s: s, lr: lr}
}

// add passes on one piece of the reply (the same events the sending page gets).
func (lw *liveWriter) add(e event) {
	h := &lw.s.hub
	ev := syncEvent{Type: "reply", ChatID: lw.lr.chatID, Kind: e.Type, Origin: lw.lr.Origin}
	h.mu.Lock()
	lr := lw.lr
	switch e.Type {
	case "status":
		lr.Status, ev.Text = e.Text, e.Text
	case "start":
		if e.Message != nil {
			lr.MessageID, lr.Model, lr.Status = e.Message.ID, e.Message.Model, ""
		}
		ev.Message = e.Message
	case "delta":
		ev.Offset, ev.Text = lw.contentUnits, e.Text
		for _, r := range e.Text {
			lw.contentUnits += utf16.RuneLen(r)
		}
		lw.content.WriteString(e.Text)
		lr.Status = ""
	case "aside":
		// Words before a tool call move from the reply to its thinking (a reasoning event follows).
		all := lw.content.String()
		if !strings.HasSuffix(all, e.Text) {
			h.mu.Unlock()
			return
		}
		lw.content.Reset()
		lw.content.WriteString(strings.TrimSuffix(all, e.Text))
		for _, r := range e.Text {
			lw.contentUnits -= utf16.RuneLen(r)
		}
		ev.Offset, ev.Text = lw.contentUnits, e.Text
	case "reasoning":
		ev.Offset, ev.Text = lw.reasoningUnits, e.Text
		for _, r := range e.Text {
			lw.reasoningUnits += utf16.RuneLen(r)
		}
		lw.reasoning.WriteString(e.Text)
		lr.Status = ""
	case "tool":
		if e.Tool == nil {
			h.mu.Unlock()
			return
		}
		lr.Status = ""
		if e.Tool.Status != "running" && e.Tool.Status != "asking" {
			lr.Status = "Writing the answer…"
		}
		cp := *e.Tool
		lt := &liveTool{At: lw.contentUnits, Tool: &cp}
		replaced := false
		for i, t := range lr.Tools {
			if t.Tool.ID == cp.ID {
				lt.At = t.At
				lr.Tools[i] = lt
				replaced = true
			}
		}
		if !replaced {
			lr.Tools = append(lr.Tools, lt)
		}
		ev.Tool = lt
	case "done":
		ev.Message, ev.Title = e.Message, e.Text
		lw.ended = true
	case "error":
		ev.Text = e.Text
		lw.ended = true
	default:
		h.mu.Unlock()
		return
	}
	lr.Content, lr.Reasoning = lw.content.String(), lw.reasoning.String()
	readers := lr.readers
	h.mu.Unlock()
	h.send(readers, ev)
}

// finish ends the live reply: the finished message is in the database now.
func (lw *liveWriter) finish(err error) {
	if err != nil {
		lw.add(event{Type: "error", Text: err.Error()})
	}
	if !lw.ended { // stopped part-way: other devices load the chat as it was saved
		lw.s.hub.send(lw.lr.readers, syncEvent{Type: "reply", ChatID: lw.lr.chatID, Kind: "end", Origin: lw.lr.Origin})
	}
	h := &lw.s.hub
	h.mu.Lock()
	if h.live[lw.lr.chatID] == lw.lr {
		delete(h.live, lw.lr.chatID)
	}
	readers := lw.lr.readers
	h.mu.Unlock()
	h.send(readers, syncEvent{Type: "chats"})
}

// handleEvents is the live connection each signed-in page keeps open.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request, u *store.User) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "live updates aren't available")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	sub := s.hub.subscribe(u.ID)
	defer s.hub.unsubscribe(sub)
	hello, _ := json.Marshal(syncEvent{Type: "hello", Live: s.hub.liveChats(u.ID)})
	fmt.Fprintf(w, "retry: 3000\n\ndata: %s\n\n", hello)
	flusher.Flush()
	// A comment now and then keeps tunnels and phone networks from closing a quiet connection,
	// and is a moment to check this device is still signed in.
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	sess := currentSession(r)
	// Models load and unload for many reasons (a button on any device, a message, the APIs, unused
	// for a while, a crash), so look instead of having each of them tell. How far a load has got is
	// left to the page, which asks while one is going on.
	look := time.NewTicker(500 * time.Millisecond)
	defer look.Stop()
	models := s.modelsState()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if sess != "" {
				if su, err := s.St.SessionUser(sess); err != nil || su == nil || su.Disabled {
					return
				}
			}
			if _, err := fmt.Fprint(w, ": still here\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-look.C:
			now := s.modelsState()
			if now == models {
				continue
			}
			models = now
			if _, err := fmt.Fprint(w, "data: {\"type\":\"models\"}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case b, ok := <-sub.ch:
			if !ok {
				return // fell behind; the page reconnects and catches up
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// modelsState changes when a model starts loading, is loaded, or is unloaded.
func (s *Server) modelsState() string {
	loaded, loading := s.Eng.Snapshot()
	var ids []string
	for id := range loaded {
		ids = append(ids, "loaded "+id)
	}
	for id, l := range loading {
		ids = append(ids, fmt.Sprintf("loading %s %t %t", id, l.Freeing, l.Waiting))
	}
	slices.Sort(ids)
	return strings.Join(ids, "\n")
}

// originOf is the page a request came from (each page names itself), so it can skip its own events.
func originOf(r *http.Request) string {
	o := r.Header.Get("X-Kaffeprat-Client")
	if len(o) > 64 {
		o = o[:64]
	}
	return o
}
