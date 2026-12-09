// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"errors"
)

// Assistant is a saved set of instructions (a "persona") a user can start chats with.
type Assistant struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Emoji        string `json:"emoji"`
	Instructions string `json:"instructions"`
	Model        string `json:"model"`
	Params       string `json:"params"`
	CreatedAt    int64  `json:"createdAt"`
	// Locked: the instructions are encrypted and the owner's keys aren't open yet, so they
	// can't be shown, used or changed until the owner signs in with their password.
	Locked bool `json:"locked,omitempty"`
}

// ErrAssistantLocked means an assistant's instructions can't be opened yet.
var ErrAssistantLocked = errors.New("this assistant's instructions are locked: sign in with your password once so CoffeeTalk can open them")

// ListAssistants returns a user's assistants.
func (s *Store) ListAssistants(userID int64) ([]Assistant, error) {
	rows, err := s.DB.Query(`SELECT id,name,emoji,instructions,model,params,created_at FROM assistants WHERE owner_id=? ORDER BY name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Assistant{}
	for rows.Next() {
		var a Assistant
		if err := rows.Scan(&a.ID, &a.Name, &a.Emoji, &a.Instructions, &a.Model, &a.Params, &a.CreatedAt); err != nil {
			return nil, err
		}
		s.openAssistant(userID, &a)
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAssistant returns one of the user's assistants.
func (s *Store) GetAssistant(userID int64, id string) (*Assistant, error) {
	var a Assistant
	err := s.DB.QueryRow(`SELECT id,name,emoji,instructions,model,params,created_at FROM assistants WHERE owner_id=? AND id=?`, userID, id).
		Scan(&a.ID, &a.Name, &a.Emoji, &a.Instructions, &a.Model, &a.Params, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err == nil {
		s.openAssistant(userID, &a)
	}
	return &a, err
}

func (s *Store) openAssistant(userID int64, a *Assistant) {
	if t, ok := decryptText(s.accountAssistantKey(userID), a.Instructions, a.ID+"/instructions"); ok {
		a.Instructions = t
	} else {
		a.Instructions, a.Locked = "", true
	}
}

// SaveAssistant creates or updates an assistant.
func (s *Store) SaveAssistant(userID int64, a *Assistant) error {
	if a.Params == "" {
		a.Params = "{}"
	}
	key := s.accountAssistantKey(userID)
	if a.ID == "" {
		a.ID = NewID()
		a.CreatedAt = now()
		_, err := s.DB.Exec(`INSERT INTO assistants(id,owner_id,name,emoji,instructions,model,params,created_at) VALUES(?,?,?,?,?,?,?,?)`,
			a.ID, userID, a.Name, a.Emoji, encryptText(key, a.Instructions, a.ID+"/instructions"), a.Model, a.Params, a.CreatedAt)
		return err
	}
	a.Locked = false
	var res sql.Result
	var err error
	if key == nil && s.assistantEncrypted(userID, a.ID) {
		// The stored instructions can't be opened, so they can't have been seen or edited: keep
		// them as they are and save the rest.
		res, err = s.DB.Exec(`UPDATE assistants SET name=?,emoji=?,model=?,params=? WHERE id=? AND owner_id=?`,
			a.Name, a.Emoji, a.Model, a.Params, a.ID, userID)
		a.Instructions, a.Locked = "", true
	} else {
		res, err = s.DB.Exec(`UPDATE assistants SET name=?,emoji=?,instructions=?,model=?,params=? WHERE id=? AND owner_id=?`,
			a.Name, a.Emoji, encryptText(key, a.Instructions, a.ID+"/instructions"), a.Model, a.Params, a.ID, userID)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) assistantEncrypted(userID int64, id string) bool {
	var stored string
	_ = s.DB.QueryRow(`SELECT instructions FROM assistants WHERE id=? AND owner_id=?`, id, userID).Scan(&stored)
	return isEncrypted(stored)
}

// DeleteAssistant removes one of the user's assistants.
func (s *Store) DeleteAssistant(userID int64, id string) error {
	_, err := s.DB.Exec(`DELETE FROM assistants WHERE id=? AND owner_id=?`, id, userID)
	return err
}

// Model is a model file installed on this machine.
type Model struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Source    string `json:"source"` // catalog, huggingface, ollama, file
	Repo      string `json:"repo"`
	Path      string `json:"path"`
	MMProj    string `json:"mmproj"`
	Size      int64  `json:"size"`
	CatalogID string `json:"catalogId"`
	Settings  string `json:"settings"` // JSON: ctx, gpuLayers, extraArgs, temperature...
	AddedAt   int64  `json:"addedAt"`
}

// ListModels returns installed models.
func (s *Store) ListModels() ([]Model, error) {
	rows, err := s.DB.Query(`SELECT id,name,source,repo,path,mmproj,size,catalog_id,settings,added_at FROM models ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Model{}
	for rows.Next() {
		var m Model
		if err := rows.Scan(&m.ID, &m.Name, &m.Source, &m.Repo, &m.Path, &m.MMProj, &m.Size, &m.CatalogID, &m.Settings, &m.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetModel returns one installed model.
func (s *Store) GetModel(id string) (*Model, error) {
	var m Model
	err := s.DB.QueryRow(`SELECT id,name,source,repo,path,mmproj,size,catalog_id,settings,added_at FROM models WHERE id=?`, id).
		Scan(&m.ID, &m.Name, &m.Source, &m.Repo, &m.Path, &m.MMProj, &m.Size, &m.CatalogID, &m.Settings, &m.AddedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &m, err
}

// SaveModel adds or replaces an installed model.
func (s *Store) SaveModel(m *Model) error {
	if m.Settings == "" {
		m.Settings = "{}"
	}
	if m.AddedAt == 0 {
		m.AddedAt = now()
	}
	_, err := s.DB.Exec(`INSERT INTO models(id,name,source,repo,path,mmproj,size,catalog_id,settings,added_at) VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name,source=excluded.source,repo=excluded.repo,path=excluded.path,mmproj=excluded.mmproj,size=excluded.size,catalog_id=excluded.catalog_id,settings=excluded.settings`,
		m.ID, m.Name, m.Source, m.Repo, m.Path, m.MMProj, m.Size, m.CatalogID, m.Settings, m.AddedAt)
	return err
}

// DeleteModel forgets an installed model (the caller removes files).
func (s *Store) DeleteModel(id string) error {
	_, err := s.DB.Exec(`DELETE FROM models WHERE id=?`, id)
	return err
}
