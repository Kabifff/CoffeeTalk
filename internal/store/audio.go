// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Audio is a document that is read aloud: its words, and the sound made from them so far, in parts
// of about a minute. The words and names are encrypted here with the person's account key. So is the
// sound, which is in files of its own (SealAudio, OpenAudio).

// How far making the sound has got.
const (
	AudioWaiting = "waiting" // being made, or waiting its turn
	AudioReady   = "ready"
	AudioStopped = "stopped" // by its owner
	AudioFailed  = "failed"
)

// Audio is one document to listen to.
type Audio struct {
	ID        string  `json:"id"`
	OwnerID   int64   `json:"-"`
	Title     string  `json:"title"`
	Source    string  `json:"source"` // a file's name or a web page's address
	Voice     string  `json:"voice"`
	State     string  `json:"state"`
	Problem   string  `json:"problem"` // why it failed
	Chars     int     `json:"chars"`   // characters in all of it
	Pieces    int     `json:"-"`       // paragraphs in all of it
	At        float64 `json:"at"`      // the second its owner got to
	PlayedAt  int64   `json:"playedAt"`
	CreatedAt int64   `json:"createdAt"`
	// What has been made.
	Done    int     `json:"done"` // characters
	Parts   int     `json:"parts"`
	Seconds float64 `json:"seconds"`
	Bytes   int64   `json:"bytes"`
}

// AudioPart is about a minute of sound.
type AudioPart struct {
	N       int       `json:"n"`
	First   int       `json:"first"`  // the piece of the script it starts with
	Starts  []float64 `json:"starts"` // the second in this part that each of its pieces starts at
	Chars   int       `json:"-"`
	Seconds float64   `json:"seconds"`
	Bytes   int64     `json:"-"`
}

// ErrAudioLocked means a person's audio can't be opened until they sign in.
var ErrAudioLocked = errors.New("your audio is locked: sign in with your password once so CoffeeTalk can open it")

// ErrAudioGone means it was deleted, stopped or finished in the meantime.
var ErrAudioGone = errors.New("this isn't being made any more")

func (s *Store) audioKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return derive(uk.account, nil, "coffeetalk audio")
	}
	return nil
}

func partName(id string, n int) string { return fmt.Sprintf("%s/part/%d", id, n) }

// SealAudio encrypts a part's sound for its file.
func (s *Store) SealAudio(userID int64, id string, n int, sound []byte) ([]byte, error) {
	key := s.audioKey(userID)
	if key == nil {
		return nil, ErrAudioLocked
	}
	return seal(key, sound, partName(id, n)), nil
}

// OpenAudio is the sound in a part's file.
func (s *Store) OpenAudio(userID int64, id string, n int, box []byte) ([]byte, error) {
	key := s.audioKey(userID)
	if key == nil {
		return nil, ErrAudioLocked
	}
	return open(key, box, partName(id, n))
}

const audioCols = `a.id,a.owner_id,a.title,a.source,a.voice,a.state,a.problem,a.chars,a.pieces,a.at,a.played_at,a.created_at,
COALESCE(SUM(p.chars),0),COUNT(p.n),COALESCE(SUM(p.seconds),0),COALESCE(SUM(p.bytes),0)`

func (s *Store) audioWhere(where string, args ...any) ([]Audio, error) {
	rows, err := s.DB.Query(`SELECT `+audioCols+` FROM audio a LEFT JOIN audio_parts p ON p.audio_id=a.id WHERE `+where+` GROUP BY a.id ORDER BY a.created_at DESC, a.rowid DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Audio{}
	for rows.Next() {
		var a Audio
		if err := rows.Scan(&a.ID, &a.OwnerID, &a.Title, &a.Source, &a.Voice, &a.State, &a.Problem, &a.Chars, &a.Pieces, &a.At, &a.PlayedAt, &a.CreatedAt,
			&a.Done, &a.Parts, &a.Seconds, &a.Bytes); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) openAudioNames(a *Audio) error {
	key := s.audioKey(a.OwnerID)
	if key == nil {
		return ErrAudioLocked
	}
	var ok, ok2 bool
	a.Title, ok = decryptText(key, a.Title, a.ID+"/title")
	a.Source, ok2 = decryptText(key, a.Source, a.ID+"/source")
	if !ok || !ok2 {
		return ErrAudioLocked
	}
	return nil
}

// ListAudio is everything a person can listen to, newest first.
func (s *Store) ListAudio(userID int64) ([]Audio, error) {
	list, err := s.audioWhere(`a.owner_id=?`, userID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if err := s.openAudioNames(&list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// GetAudio finds one of a person's documents.
func (s *Store) GetAudio(userID int64, id string) (*Audio, error) {
	list, err := s.audioWhere(`a.owner_id=? AND a.id=?`, userID, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], s.openAudioNames(&list[0])
}

// AudioToMake is everyone's documents that aren't finished. Their names stay encrypted.
func (s *Store) AudioToMake() ([]Audio, error) { return s.audioWhere(`a.state=?`, AudioWaiting) }

// AddAudio saves a new document with its script (which this package only keeps).
func (s *Store) AddAudio(a *Audio, script string) error {
	key := s.audioKey(a.OwnerID)
	if key == nil {
		return ErrAudioLocked
	}
	a.ID, a.State, a.CreatedAt = NewID(), AudioWaiting, now()
	_, err := s.DB.Exec(`INSERT INTO audio(id,owner_id,title,source,script,voice,state,chars,pieces,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		a.ID, a.OwnerID, encryptText(key, a.Title, a.ID+"/title"), encryptText(key, a.Source, a.ID+"/source"), encryptText(key, script, a.ID+"/script"),
		a.Voice, a.State, a.Chars, a.Pieces, a.CreatedAt)
	return err
}

// AudioScript is the script a document was saved with.
func (s *Store) AudioScript(userID int64, id string) (string, error) {
	var script string
	if err := s.DB.QueryRow(`SELECT script FROM audio WHERE id=? AND owner_id=?`, id, userID).Scan(&script); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	key := s.audioKey(userID)
	if key == nil {
		return "", ErrAudioLocked
	}
	script, ok := decryptText(key, script, id+"/script")
	if !ok {
		return "", ErrAudioLocked
	}
	return script, nil
}

// AudioParts lists the parts made so far.
func (s *Store) AudioParts(id string) ([]AudioPart, error) {
	rows, err := s.DB.Query(`SELECT n,first,starts,chars,seconds,bytes FROM audio_parts WHERE audio_id=? ORDER BY n`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AudioPart{}
	for rows.Next() {
		var p AudioPart
		var starts string
		if err := rows.Scan(&p.N, &p.First, &starts, &p.Chars, &p.Seconds, &p.Bytes); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(starts), &p.Starts); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddAudioPart saves that a part was made, and that all of it is when this was the last. It gives
// ErrAudioGone when it was deleted or stopped meanwhile.
func (s *Store) AddAudioPart(id string, p *AudioPart, last bool) error {
	starts, _ := json.Marshal(p.Starts)
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state := AudioWaiting
	if last {
		state = AudioReady
	}
	res, err := tx.Exec(`UPDATE audio SET state=? WHERE id=? AND state=?`, state, id, AudioWaiting)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAudioGone
	}
	if _, err := tx.Exec(`INSERT INTO audio_parts(audio_id,n,first,starts,chars,seconds,bytes) VALUES(?,?,?,?,?,?,?)`,
		id, p.N, p.First, string(starts), p.Chars, p.Seconds, p.Bytes); err != nil {
		return err
	}
	return tx.Commit()
}

// SetAudioState stops one that's being made, has it carry on, or says why it failed. It changes
// nothing, and gives ErrAudioGone, unless it is in one of the states from.
func (s *Store) SetAudioState(id, state, problem string, from ...string) error {
	for _, f := range from {
		res, err := s.DB.Exec(`UPDATE audio SET state=?,problem=? WHERE id=? AND state=?`, state, problem, id, f)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	return ErrAudioGone
}

// SetAudioVoice changes the voice for the parts still to be made.
func (s *Store) SetAudioVoice(id, voice string) error {
	_, err := s.DB.Exec(`UPDATE audio SET voice=? WHERE id=?`, voice, id)
	return err
}

// SetAudioAt remembers how far someone has listened.
func (s *Store) SetAudioAt(userID int64, id string, at float64) error {
	return changed(s.DB.Exec(`UPDATE audio SET at=?,played_at=? WHERE id=? AND owner_id=?`, at, now(), id, userID))
}

// RenameAudio gives a document another name.
func (s *Store) RenameAudio(userID int64, id, title string) error {
	key := s.audioKey(userID)
	if key == nil {
		return ErrAudioLocked
	}
	return changed(s.DB.Exec(`UPDATE audio SET title=? WHERE id=? AND owner_id=?`, encryptText(key, title, id+"/title"), id, userID))
}

// DeleteAudio forgets a document. Its files are the caller's to delete.
func (s *Store) DeleteAudio(userID int64, id string) error {
	return changed(s.DB.Exec(`DELETE FROM audio WHERE id=? AND owner_id=?`, id, userID))
}

// AudioIDs is every document there is, to tell which files belong to none.
func (s *Store) AudioIDs() (map[string]bool, error) {
	rows, err := s.DB.Query(`SELECT id FROM audio`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
