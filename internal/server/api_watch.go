// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// The watch asks for chats with ?brief=1: only what fits on a small screen, so lists and
// conversations load quickly over Bluetooth through the phone.

// briefChat is one line of the watch's conversation list.
type briefChat struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	UpdatedAt int64  `json:"updatedAt"`
	Pinned    bool   `json:"pinned,omitempty"`
	OwnerName string `json:"ownerName,omitempty"`
	Live      bool   `json:"live,omitempty"` // a reply is being written right now
}

// briefMessage is one turn of a conversation, text only.
type briefMessage struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`
	Author    string `json:"author,omitempty"`
	Content   string `json:"content"`
	CreatedAt int64  `json:"createdAt"`
}

const briefTextLimit = 6000 // characters of one message the watch gets

func wantsBrief(r *http.Request) bool { return r.URL.Query().Get("brief") == "1" }

// briefLimit reads ?limit=, between 1 and most.
func briefLimit(r *http.Request, def, most int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n < 1 {
		return def
	}
	return min(n, most)
}

func (s *Server) briefChats(r *http.Request, u *store.User, list []store.Chat) []briefChat {
	live := s.hub.liveChats(u.ID)
	limit := briefLimit(r, 30, 200)
	out := make([]briefChat, 0, min(len(list), limit))
	for _, c := range list {
		if len(out) == limit {
			break
		}
		b := briefChat{ID: c.ID, Title: c.Title, UpdatedAt: c.UpdatedAt, Pinned: c.Pinned, Live: slices.Contains(live, c.ID)}
		if c.OwnerID != u.ID {
			b.OwnerName = c.OwnerName
		}
		out = append(out, b)
	}
	return out
}

// briefConversation is the last few turns of a chat, and the reply being written, if any.
func (s *Server) briefConversation(r *http.Request, u *store.User, c *store.Chat, msgs []store.Message) map[string]any {
	limit := briefLimit(r, 30, 200)
	var turns []briefMessage
	for _, m := range msgs {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		text := m.Content
		if strings.TrimSpace(text) == "" {
			// A reply that used tools keeps its words in parts.
			var parts []string
			for _, p := range m.Parts {
				if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
					parts = append(parts, strings.TrimSpace(p.Text))
				}
			}
			text = strings.Join(parts, "\n\n")
		}
		if strings.TrimSpace(text) == "" {
			if len(m.Images) == 0 {
				continue
			}
			text = "(a picture)"
		}
		turns = append(turns, briefMessage{ID: m.ID, Role: m.Role, Author: m.Author, Content: clip(text, briefTextLimit), CreatedAt: m.CreatedAt})
	}
	more := len(turns) > limit
	if more {
		turns = turns[len(turns)-limit:]
	}
	if turns == nil {
		turns = []briefMessage{}
	}
	out := map[string]any{
		"chat":     briefChat{ID: c.ID, Title: c.Title, UpdatedAt: c.UpdatedAt, Pinned: c.Pinned},
		"messages": turns,
		"more":     more,
	}
	if lr := s.hub.liveFor(c.ID, u.ID); lr != nil {
		out["live"] = map[string]string{"content": clip(lr.Content, briefTextLimit), "status": lr.Status}
	}
	return out
}

// clip shortens text to at most n characters.
func clip(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	r := []rune(text)
	return string(r[:n]) + "…"
}
