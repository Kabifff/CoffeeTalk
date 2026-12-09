// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// Projects are folders of chats that share instructions, files and a default model. A project's
// name, instructions and files are encrypted with its owner's key, like assistants'
// instructions, so they can only be read while the owner's keys are open.

// ProjectFile is a document added to a project. Its text goes to the model with every message
// in the project's chats.
type ProjectFile struct {
	Name string `json:"name"`
	Text string `json:"text,omitempty"`
	Size int    `json:"size"` // characters
}

// Project is a folder of chats.
type Project struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Color        string        `json:"color"`
	Instructions string        `json:"instructions"`
	Files        []ProjectFile `json:"files"`
	Model        string        `json:"model"`
	CreatedAt    int64         `json:"createdAt"`
	UpdatedAt    int64         `json:"updatedAt"`
	Chats        int           `json:"chats"`
	// Locked: it's encrypted and the owner's keys aren't open, so it can't be shown or used.
	Locked bool `json:"locked,omitempty"`
}

// ErrProjectLocked means a project can't be opened or changed until its owner signs in.
var ErrProjectLocked = errors.New("this project is locked: sign in with your password once so CoffeeTalk can open it")

// MaxProjectText caps the text of all of a project's files together, in characters.
const MaxProjectText = 400000

// projectKey is the key for a person's projects, from their account key.
func projectKey(account []byte) []byte {
	return derive(account, nil, "kaffeprat projects")
}

func (s *Store) accountProjectKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return projectKey(uk.account)
	}
	return nil
}

const projectCols = `p.id,p.name,p.color,p.instructions,p.files,p.model,p.created_at,p.updated_at,
  (SELECT COUNT(*) FROM chats c WHERE c.project_id=p.id AND c.temporary=0)`

func (s *Store) scanProject(userID int64, r interface{ Scan(...any) error }, withText bool) (*Project, error) {
	var p Project
	var files string
	err := r.Scan(&p.ID, &p.Name, &p.Color, &p.Instructions, &files, &p.Model, &p.CreatedAt, &p.UpdatedAt, &p.Chats)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	key := s.accountProjectKey(userID)
	name, ok1 := decryptText(key, p.Name, p.ID+"/name")
	instr, ok2 := decryptText(key, p.Instructions, p.ID+"/instructions")
	fj, ok3 := decryptText(key, files, p.ID+"/files")
	if !ok1 || !ok2 || !ok3 {
		return &Project{ID: p.ID, Name: "🔒", Color: p.Color, Model: p.Model, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, Chats: p.Chats, Files: []ProjectFile{}, Locked: true}, nil
	}
	p.Name, p.Instructions, p.Files = name, instr, []ProjectFile{}
	if fj != "" {
		_ = json.Unmarshal([]byte(fj), &p.Files)
	}
	if !withText {
		for i := range p.Files {
			p.Files[i].Text = ""
		}
	}
	return &p, nil
}

// ListProjects returns a person's projects, by name. File texts are left out.
func (s *Store) ListProjects(userID int64) ([]Project, error) {
	rows, err := s.DB.Query(`SELECT `+projectCols+` FROM projects p WHERE p.owner_id=? ORDER BY p.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := s.scanProject(userID, rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// GetProject returns one of a person's projects, with its files' text.
func (s *Store) GetProject(userID int64, id string) (*Project, error) {
	return s.scanProject(userID, s.DB.QueryRow(`SELECT `+projectCols+` FROM projects p WHERE p.owner_id=? AND p.id=?`, userID, id), true)
}

// SaveProject creates (no ID) or updates a project. Its owner's keys must be open.
func (s *Store) SaveProject(userID int64, p *Project) error {
	key := s.accountProjectKey(userID)
	if key == nil {
		return ErrProjectLocked
	}
	if p.Files == nil {
		p.Files = []ProjectFile{}
	}
	total := 0
	for i := range p.Files {
		p.Files[i].Size = len([]rune(p.Files[i].Text))
		total += p.Files[i].Size
	}
	if total > MaxProjectText {
		return errors.New("the project's files are too long together; remove some or use shorter ones")
	}
	fj, _ := json.Marshal(p.Files)
	t := now()
	if p.ID == "" {
		p.ID, p.CreatedAt = NewID(), t
		_, err := s.DB.Exec(`INSERT INTO projects(id,owner_id,name,color,instructions,files,model,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			p.ID, userID, encryptText(key, p.Name, p.ID+"/name"), p.Color, encryptText(key, p.Instructions, p.ID+"/instructions"),
			encryptText(key, string(fj), p.ID+"/files"), p.Model, t, t)
		p.UpdatedAt = t
		return err
	}
	res, err := s.DB.Exec(`UPDATE projects SET name=?,color=?,instructions=?,files=?,model=?,updated_at=? WHERE id=? AND owner_id=?`,
		encryptText(key, p.Name, p.ID+"/name"), p.Color, encryptText(key, p.Instructions, p.ID+"/instructions"),
		encryptText(key, string(fj), p.ID+"/files"), p.Model, t, p.ID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	p.UpdatedAt = t
	return nil
}

// DeleteProject removes a project. Its chats stay, outside any project, unless deleteChats.
func (s *Store) DeleteProject(userID int64, id string, deleteChats bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM projects WHERE id=? AND owner_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if deleteChats {
		_, err = tx.Exec(`DELETE FROM chats WHERE project_id=? AND owner_id=?`, id, userID)
	} else {
		_, err = tx.Exec(`UPDATE chats SET project_id='' WHERE project_id=? AND owner_id=?`, id, userID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// SetChatProject puts one of the owner's chats in one of their projects ("" for none).
func (s *Store) SetChatProject(ownerID int64, chatID, projectID string) error {
	if projectID != "" {
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM projects WHERE id=? AND owner_id=?`, projectID, ownerID).Scan(&n); err != nil || n == 0 {
			return ErrNotFound
		}
	}
	res, err := s.DB.Exec(`UPDATE chats SET project_id=? WHERE id=? AND owner_id=?`, projectID, chatID, ownerID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetChatTemporary marks one of the owner's chats temporary, or keeps it (false).
func (s *Store) SetChatTemporary(ownerID int64, chatID string, temporary bool) error {
	_, err := s.DB.Exec(`UPDATE chats SET temporary=? WHERE id=? AND owner_id=?`, temporary, chatID, ownerID)
	return err
}

// StaleTemporaryChats deletes temporary chats nobody has touched since before, returning each
// one's ID and owner, so devices can be told.
func (s *Store) StaleTemporaryChats(before int64) (map[string]int64, error) {
	rows, err := s.DB.Query(`SELECT id,owner_id FROM chats WHERE temporary=1 AND updated_at<?`, before)
	if err != nil {
		return nil, err
	}
	gone := map[string]int64{}
	for rows.Next() {
		var id string
		var owner int64
		if rows.Scan(&id, &owner) == nil {
			gone[id] = owner
		}
	}
	rows.Close()
	for id := range gone {
		if _, err := s.DB.Exec(`DELETE FROM chats WHERE id=? AND temporary=1`, id); err != nil {
			return gone, err
		}
	}
	return gone, nil
}
