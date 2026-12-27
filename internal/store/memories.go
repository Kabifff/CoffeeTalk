// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"errors"
	"strings"
)

// Memories are short facts about a person that every new chat of theirs starts out knowing: ones
// CoffeeTalk picked up from their messages, and ones they typed in themselves. They're encrypted
// with the person's account key, so nobody else, admins included, can read them.

// Memory is one remembered fact.
type Memory struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	ChatID    string `json:"chatId"` // the chat it came from, or "" (typed in, or no longer known)
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

// ErrMemoryLocked means a person's memories can't be read or changed until they sign in.
var ErrMemoryLocked = errors.New("your memories are locked: sign in with your password once so CoffeeTalk can open them")

// ErrMemoryFull means there's no room for another memory.
var ErrMemoryFull = errors.New("memory is full: delete something you don't need first")

const (
	MaxMemories   = 100 // for one person
	MaxMemoryText = 300 // characters
)

func (s *Store) accountMemoryKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return derive(uk.account, nil, "coffeetalk memories")
	}
	return nil
}

// MemoryOn reports whether CoffeeTalk may remember things about this person.
func (s *Store) MemoryOn(userID int64) bool {
	var off bool
	err := s.DB.QueryRow(`SELECT memory_off FROM users WHERE id=?`, userID).Scan(&off)
	return err == nil && !off
}

// SetMemoryOn turns remembering, and using what's remembered, on or off. Memories are kept.
func (s *Store) SetMemoryOn(userID int64, on bool) error {
	_, err := s.DB.Exec(`UPDATE users SET memory_off=? WHERE id=?`, !on, userID)
	return err
}

// Memories lists what's remembered about a person, oldest first.
func (s *Store) Memories(userID int64) ([]Memory, error) {
	key := s.accountMemoryKey(userID)
	if key == nil {
		return nil, ErrMemoryLocked
	}
	rows, err := s.DB.Query(`SELECT id,text,chat_id,created_at,updated_at FROM memories WHERE owner_id=? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Text, &m.ChatID, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		text, ok := decryptText(key, m.Text, m.ID+"/memory")
		if !ok {
			return nil, ErrMemoryLocked
		}
		m.Text = text
		out = append(out, m)
	}
	return out, rows.Err()
}

// memoryText is a memory as it's kept: one line, not too long.
func memoryText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > MaxMemoryText {
		text = string(r[:MaxMemoryText-1]) + "…"
	}
	return text
}

// sameMemory ignores what doesn't change a fact: capitals and the full stop.
func sameMemory(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, ".! "), strings.TrimRight(b, ".! "))
}

// AddMemory remembers something, unless it's there already. It reports whether it was added.
func (s *Store) AddMemory(userID int64, m *Memory) (bool, error) {
	have, err := s.Memories(userID)
	if err != nil {
		return false, err
	}
	m.Text = memoryText(m.Text)
	if m.Text == "" {
		return false, errors.New("type something to remember first")
	}
	for _, x := range have {
		if sameMemory(x.Text, m.Text) {
			*m = x
			return false, nil
		}
	}
	if len(have) >= MaxMemories {
		return false, ErrMemoryFull
	}
	m.ID, m.CreatedAt, m.UpdatedAt = NewID(), pastTime(m.CreatedAt), pastTime(m.UpdatedAt)
	_, err = s.DB.Exec(`INSERT INTO memories(id,owner_id,text,chat_id,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		m.ID, userID, encryptText(s.accountMemoryKey(userID), m.Text, m.ID+"/memory"), m.ChatID, m.CreatedAt, m.UpdatedAt)
	return err == nil, err
}

// UpdateMemory changes one of a person's memories. chatID is the chat the new words came from, or
// "" when they typed them.
func (s *Store) UpdateMemory(userID int64, id, text, chatID string) error {
	key := s.accountMemoryKey(userID)
	if key == nil {
		return ErrMemoryLocked
	}
	if text = memoryText(text); text == "" {
		return errors.New("type something to remember first")
	}
	res, err := s.DB.Exec(`UPDATE memories SET text=?,chat_id=?,updated_at=? WHERE id=? AND owner_id=?`,
		encryptText(key, text, id+"/memory"), chatID, now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteMemory forgets one thing, or everything when id is "". It works while they're locked too.
func (s *Store) DeleteMemory(userID int64, id string) error {
	res, err := s.DB.Exec(`DELETE FROM memories WHERE owner_id=:uid AND (:id='' OR id=:id)`, sql.Named("uid", userID), sql.Named("id", id))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 && id != "" {
		return ErrNotFound
	}
	return nil
}
