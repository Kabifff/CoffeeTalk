// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// The opening cards: ideas on the New chat page that start a chat. The ideas that come with
// CoffeeTalk are in web/static/cards.js; what a person changed about them, and the cards they
// wrote, are kept here, encrypted like assistants' instructions.

// Card is one card.
type Card struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Color string `json:"color,omitempty"`
	Off   bool   `json:"off,omitempty"`
}

// Cards is everything a person chose about their cards.
type Cards struct {
	Change string   `json:"change"` // when others are shown: open, chat, day or never
	Count  int      `json:"count"`
	Tap    string   `json:"tap"`    // send, or box to put the words in the message box
	Own    []Card   `json:"own"`    // cards they wrote
	Edited []Card   `json:"edited"` // CoffeeTalk's own, reworded
	Off    []string `json:"off"`    // CoffeeTalk's own, turned off
	Pins   []string `json:"pins"`   // always shown, in this order
	// Locked: the owner's keys aren't open yet, so these are the usual cards.
	Locked bool `json:"locked,omitempty"`
}

const (
	maxCards     = 300
	maxPins      = 12
	maxCardTitle = 80
	maxCardText  = 4000
)

// ErrCardsLocked means the cards can't be opened, so they can't be changed either.
var ErrCardsLocked = errors.New("your cards are locked: sign in with your password once so CoffeeTalk can open them")

// tidy drops what doesn't fit: the cards may come from a file.
func (c *Cards) tidy() {
	if c.Change != "chat" && c.Change != "day" && c.Change != "never" {
		c.Change = "open"
	}
	if c.Tap != "box" {
		c.Tap = "send"
	}
	c.Count = min(max(c.Count, 0), maxPins)
	c.Own, c.Edited = tidyCards(c.Own), tidyCards(c.Edited)
	c.Off, c.Pins = tidyIDs(c.Off, maxCards), tidyIDs(c.Pins, maxPins)
	c.Locked = false
}

func tidyCards(in []Card) []Card {
	out, seen := []Card{}, map[string]bool{}
	for _, x := range in {
		x.Title, x.Text = cut(strings.TrimSpace(x.Title), maxCardTitle), cut(strings.TrimSpace(x.Text), maxCardText)
		if x.ID == "" || len(x.ID) > 40 || x.Text == "" || seen[x.ID] || len(out) == maxCards {
			continue
		}
		if len(x.Color) > 20 {
			x.Color = ""
		}
		seen[x.ID] = true
		out = append(out, x)
	}
	return out
}

func tidyIDs(in []string, most int) []string {
	out, seen := []string{}, map[string]bool{}
	for _, id := range in {
		if id != "" && len(id) <= 40 && !seen[id] && len(out) < most {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func cut(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most])
}

// GetCards returns what a person chose, or nil if they never changed anything.
func (s *Store) GetCards(userID int64) (*Cards, error) {
	var stored string
	err := s.DB.QueryRow(`SELECT data FROM cards WHERE user_id=?`, userID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	text, ok := decryptText(s.accountAssistantKey(userID), stored, "cards")
	if !ok {
		return nil, ErrCardsLocked
	}
	var c Cards
	if err := json.Unmarshal([]byte(text), &c); err != nil {
		return nil, err
	}
	c.tidy()
	return &c, nil
}

// SaveCards replaces what a person chose, and tidies c to what was saved.
func (s *Store) SaveCards(userID int64, c *Cards) error {
	key := s.accountAssistantKey(userID)
	if key == nil {
		var stored string
		if err := s.DB.QueryRow(`SELECT data FROM cards WHERE user_id=?`, userID).Scan(&stored); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if isEncrypted(stored) {
			return ErrCardsLocked
		}
	}
	c.tidy()
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO cards(user_id,data) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET data=excluded.data`,
		userID, encryptText(key, string(b), "cards"))
	return err
}

// DeleteCards goes back to the usual cards.
func (s *Store) DeleteCards(userID int64) error {
	_, err := s.DB.Exec(`DELETE FROM cards WHERE user_id=?`, userID)
	return err
}

// ImportCards brings cards back from a backup. Someone who has changed theirs here keeps their
// choices, and gets only the cards they wrote that are missing. It returns how many of those were
// added and how many were already here.
func (s *Store) ImportCards(userID int64, in *Cards) (added, kept int, err error) {
	in.tidy()
	have, err := s.GetCards(userID)
	if err != nil {
		return 0, 0, err
	}
	if have == nil {
		return len(in.Own), 0, s.SaveCards(userID, in)
	}
	here := map[string]bool{}
	for _, x := range have.Own {
		here[x.ID] = true
	}
	for _, x := range in.Own {
		if here[x.ID] {
			kept++
		} else if len(have.Own) < maxCards {
			have.Own = append(have.Own, x)
			added++
		}
	}
	if added == 0 {
		return 0, kept, nil
	}
	return added, kept, s.SaveCards(userID, have)
}

// encryptCards locks cards saved before the account had keys.
func (s *Store) encryptCards(userID int64, account []byte) error {
	var stored string
	err := s.DB.QueryRow(`SELECT data FROM cards WHERE user_id=?`, userID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) || err == nil && isEncrypted(stored) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE cards SET data=? WHERE user_id=?`, encryptText(assistantKey(account), stored, "cards"), userID)
	return err
}
