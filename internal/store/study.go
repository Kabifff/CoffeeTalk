// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Flashcards: questions about a person's own documents, in decks. A card with wrong answers beside
// the right one can also be asked in a quiz. Each card comes back when it's time to see it again:
// soon after a miss, and later and later the more often it's known. What cards and decks say is
// encrypted with their owner's account key; when a card comes back isn't.

// Deck is a set of flashcards.
type Deck struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	KB        string `json:"kb"` // the knowledge base it's made from, or ""
	Cards     int    `json:"cards"`
	Due       int    `json:"due"`    // to go over now, new ones included
	Known     int    `json:"known"`  // known last time
	NextAt    int64  `json:"nextAt"` // when the next one that isn't due comes back, or 0
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Locked    bool   `json:"locked,omitempty"`
}

// CardText is what a card says.
type CardText struct {
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Wrong    []string `json:"wrong,omitempty"`
	Doc      string   `json:"doc,omitempty"`   // the document it's from
	Where    string   `json:"where,omitempty"` // "page 3"
	Text     string   `json:"text,omitempty"`  // the passage it's from
	Quote    string   `json:"quote,omitempty"` // the words in it that give the answer
}

// StudyCard is a card and how it's going.
type StudyCard struct {
	ID string `json:"id"`
	CardText
	Stage  int   `json:"stage"` // times in a row it was known when it came back; 0 when new or missed
	DueAt  int64 `json:"dueAt"` // 0 when it's new
	Right  int   `json:"right"`
	Missed int   `json:"missed"`
}

// ErrStudyLocked means a person's flashcards can't be read or changed until they sign in.
var ErrStudyLocked = errors.New("your flashcards are locked: sign in with your password once so CoffeeTalk can open them")

const (
	MaxDecks     = 200  // for one person
	MaxDeckCards = 1000 // in one deck
)

const studySchema = `
CREATE TABLE IF NOT EXISTS study_decks(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  kb_id TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS study_decks_owner ON study_decks(owner_id);
CREATE TABLE IF NOT EXISTS study_cards(
  id TEXT PRIMARY KEY,
  deck_id TEXT NOT NULL REFERENCES study_decks(id) ON DELETE CASCADE,
  data TEXT NOT NULL,
  stage INTEGER NOT NULL DEFAULT 0,
  due_at INTEGER NOT NULL DEFAULT 0,
  known INTEGER NOT NULL DEFAULT 0,
  missed INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS study_cards_deck ON study_cards(deck_id);
`

func (s *Store) studyKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return derive(uk.account, nil, "coffeetalk flashcards")
	}
	return nil
}

const deckCols = `SELECT d.id,d.name,d.kb_id,d.created_at,d.updated_at,COUNT(c.id),
  COUNT(CASE WHEN c.due_at<=:now THEN 1 END),COUNT(CASE WHEN c.stage>0 THEN 1 END),
  COALESCE(MIN(CASE WHEN c.due_at>:now THEN c.due_at END),0)
FROM study_decks d LEFT JOIN study_cards c ON c.deck_id=d.id WHERE d.owner_id=:uid`

func (s *Store) scanDeck(userID int64, r interface{ Scan(...any) error }) (*Deck, error) {
	var d Deck
	err := r.Scan(&d.ID, &d.Name, &d.KB, &d.CreatedAt, &d.UpdatedAt, &d.Cards, &d.Due, &d.Known, &d.NextAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	name, ok := decryptText(s.studyKey(userID), d.Name, d.ID+"/deck")
	if !ok {
		name, d.Locked = "🔒", true
	}
	d.Name = name
	return &d, nil
}

// Decks lists a person's decks, newest first.
func (s *Store) Decks(userID int64) ([]Deck, error) {
	rows, err := s.DB.Query(deckCols+` GROUP BY d.id ORDER BY d.created_at DESC, d.rowid DESC`, sql.Named("now", now()), sql.Named("uid", userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deck{}
	for rows.Next() {
		d, err := s.scanDeck(userID, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// Deck returns one of a person's decks. One that can't be opened is ErrStudyLocked.
func (s *Store) Deck(userID int64, id string) (*Deck, error) {
	d, err := s.scanDeck(userID, s.DB.QueryRow(deckCols+` AND d.id=:id GROUP BY d.id`, sql.Named("now", now()), sql.Named("uid", userID), sql.Named("id", id)))
	if err == nil && d.Locked {
		return nil, ErrStudyLocked
	}
	return d, err
}

// AddDeck makes an empty deck.
func (s *Store) AddDeck(userID int64, name, kb string) (*Deck, error) {
	key := s.studyKey(userID)
	if key == nil {
		return nil, ErrStudyLocked
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM study_decks WHERE owner_id=?`, userID).Scan(&n); err != nil {
		return nil, err
	}
	if n >= MaxDecks {
		return nil, errors.New("that's as many decks as one person can have: delete one first")
	}
	id, t := NewID(), now()
	if _, err := s.DB.Exec(`INSERT INTO study_decks(id,owner_id,name,kb_id,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		id, userID, encryptText(key, name, id+"/deck"), kb, t, t); err != nil {
		return nil, err
	}
	return s.Deck(userID, id)
}

// RenameDeck gives a deck another name.
func (s *Store) RenameDeck(userID int64, id, name string) error {
	key := s.studyKey(userID)
	if key == nil {
		return ErrStudyLocked
	}
	return changed(s.DB.Exec(`UPDATE study_decks SET name=?,updated_at=? WHERE id=? AND owner_id=?`, encryptText(key, name, id+"/deck"), now(), id, userID))
}

// DeleteDeck removes a deck and its cards. It works while they're locked too.
func (s *Store) DeleteDeck(userID int64, id string) error {
	return changed(s.DB.Exec(`DELETE FROM study_decks WHERE id=? AND owner_id=?`, id, userID))
}

// StudyCards returns a deck's cards, oldest first.
func (s *Store) StudyCards(userID int64, deckID string) ([]StudyCard, error) {
	key := s.studyKey(userID)
	if key == nil {
		return nil, ErrStudyLocked
	}
	rows, err := s.DB.Query(`SELECT c.id,c.data,c.stage,c.due_at,c.known,c.missed FROM study_cards c
JOIN study_decks d ON d.id=c.deck_id WHERE d.id=? AND d.owner_id=? ORDER BY c.rowid`, deckID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudyCard{}
	for rows.Next() {
		var c StudyCard
		var data string
		if err := rows.Scan(&c.ID, &data, &c.Stage, &c.DueAt, &c.Right, &c.Missed); err != nil {
			return nil, err
		}
		plain, ok := decryptText(key, data, c.ID+"/card")
		if !ok {
			return nil, ErrStudyLocked
		}
		if err := json.Unmarshal([]byte(plain), &c.CardText); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddStudyCard adds a new card to a deck.
func (s *Store) AddStudyCard(userID int64, deckID string, text CardText) (*StudyCard, error) {
	d, err := s.Deck(userID, deckID)
	if err != nil {
		return nil, err
	}
	if d.Cards >= MaxDeckCards {
		return nil, errors.New("this deck is full: start another one")
	}
	c := &StudyCard{ID: NewID(), CardText: text}
	data, _ := json.Marshal(text)
	if _, err := s.DB.Exec(`INSERT INTO study_cards(id,deck_id,data) VALUES(?,?,?)`, c.ID, deckID, encryptText(s.studyKey(userID), string(data), c.ID+"/card")); err != nil {
		return nil, err
	}
	_, err = s.DB.Exec(`UPDATE study_decks SET updated_at=? WHERE id=?`, now(), deckID)
	return c, err
}

const ownCard = ` WHERE id=? AND deck_id IN (SELECT id FROM study_decks WHERE id=? AND owner_id=?)`

// ChangeStudyCard changes what a card says. When it comes back stays the same.
func (s *Store) ChangeStudyCard(userID int64, deckID, id string, text CardText) error {
	key := s.studyKey(userID)
	if key == nil {
		return ErrStudyLocked
	}
	data, _ := json.Marshal(text)
	return changed(s.DB.Exec(`UPDATE study_cards SET data=?`+ownCard, encryptText(key, string(data), id+"/card"), id, deckID, userID))
}

// DeleteStudyCard removes one card.
func (s *Store) DeleteStudyCard(userID int64, deckID, id string) error {
	return changed(s.DB.Exec(`DELETE FROM study_cards`+ownCard, id, deckID, userID))
}

// studyDays is how many days later a card comes back, by how many times in a row it was known.
var studyDays = []int{1, 3, 7, 14, 30, 60, 120}

// studyDayStarts is the hour a card's day starts, so that cards gone over late in the evening are
// there again the next morning, and ones after midnight count for the day before.
const studyDayStarts = 4

// NextStudy is a card's stage and when it comes back, after it was known or missed at a time. A
// missed card is due at once. Knowing a card before it's due changes nothing: seeing it twice in an
// evening doesn't show it'll be remembered in a month.
func NextStudy(stage int, dueAt int64, known bool, at time.Time) (int, int64) {
	if !known {
		return 0, at.Unix()
	}
	if dueAt > at.Unix() {
		return stage, dueAt
	}
	days := studyDays[min(stage, len(studyDays)-1)]
	day := at.Add(-studyDayStarts * time.Hour)
	return stage + 1, time.Date(day.Year(), day.Month(), day.Day()+days, studyDayStarts, 0, 0, 0, at.Location()).Unix()
}

// StudyAnswer notes whether a card was known, and says when it comes back.
func (s *Store) StudyAnswer(userID int64, deckID, id string, known bool, at time.Time) (*StudyCard, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	c := StudyCard{ID: id}
	err = tx.QueryRow(`SELECT stage,due_at,known,missed FROM study_cards`+ownCard, id, deckID, userID).Scan(&c.Stage, &c.DueAt, &c.Right, &c.Missed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Stage, c.DueAt = NextStudy(c.Stage, c.DueAt, known, at)
	if known {
		c.Right++
	} else {
		c.Missed++
	}
	if _, err := tx.Exec(`UPDATE study_cards SET stage=?,due_at=?,known=?,missed=? WHERE id=?`, c.Stage, c.DueAt, c.Right, c.Missed, id); err != nil {
		return nil, err
	}
	return &c, tx.Commit()
}

// DeckBackup is a whole deck.
type DeckBackup struct {
	Deck
	List []StudyCard `json:"list"`
}

// ExportDeck reads one of a person's decks whole.
func (s *Store) ExportDeck(userID int64, id string) (*DeckBackup, error) {
	d, err := s.Deck(userID, id)
	if err != nil {
		return nil, err
	}
	cards, err := s.StudyCards(userID, id)
	if err != nil {
		return nil, err
	}
	return &DeckBackup{Deck: *d, List: cards}, nil
}

// ImportDeck adds a deck with its cards and how they're going, unless this person already has it.
func (s *Store) ImportDeck(userID int64, d *DeckBackup) (bool, error) {
	key := s.studyKey(userID)
	if key == nil {
		return false, ErrStudyLocked
	}
	id, have, err := s.placeFor("study_decks", d.ID, userID)
	if err != nil || have {
		return false, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO study_decks(id,owner_id,name,kb_id,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		id, userID, encryptText(key, d.Name, id+"/deck"), d.KB, pastTime(d.CreatedAt), pastTime(d.UpdatedAt)); err != nil {
		return false, err
	}
	for _, c := range d.List {
		data, _ := json.Marshal(c.CardText)
		card := NewID()
		if _, err := tx.Exec(`INSERT INTO study_cards(id,deck_id,data,stage,due_at,known,missed) VALUES(?,?,?,?,?,?,?)`,
			card, id, encryptText(key, string(data), card+"/card"), max(c.Stage, 0), max(c.DueAt, 0), c.Right, c.Missed); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}
