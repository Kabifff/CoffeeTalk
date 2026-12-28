// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Reading everything a person owns for a backup, and adding what a backup or an exported chat
// holds. Adding never changes or removes anything: what's already there stays as it is. Things
// keep their IDs, so bringing the same backup back twice adds nothing the second time.

// OwnChatIDs lists every chat a person started, except temporary ones, oldest change first.
func (s *Store) OwnChatIDs(userID int64) ([]string, error) {
	rows, err := s.DB.Query(`SELECT id FROM chats WHERE owner_id=? AND temporary=0 ORDER BY updated_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// KnowledgeBackup is a whole knowledge base: its documents' passages and their search vectors.
type KnowledgeBackup struct {
	Knowledge
	Documents []DocBackup `json:"documents"`
}

// DocBackup is one document of a KnowledgeBackup.
type DocBackup struct {
	Name      string        `json:"name"`
	Size      int           `json:"size"`
	CreatedAt int64         `json:"createdAt"`
	Chunks    []ChunkBackup `json:"chunks"`
}

// ChunkBackup is one passage of a DocBackup.
type ChunkBackup struct {
	Text  string `json:"t"`
	Where string `json:"w,omitempty"`
	Vec   string `json:"v,omitempty"` // as packVec writes it
}

// ExportKnowledge reads one of a person's knowledge bases whole.
func (s *Store) ExportKnowledge(userID int64, id string) (*KnowledgeBackup, error) {
	k, err := s.GetKnowledge(userID, id)
	if err != nil {
		return nil, err
	}
	if k.Locked {
		return nil, ErrKnowledgeLocked
	}
	docs, err := s.KnowledgeDocs(userID, id)
	if err != nil {
		return nil, err
	}
	chunks, err := s.KnowledgeChunks(userID, id)
	if err != nil {
		return nil, err
	}
	byDoc := map[string][]ChunkBackup{}
	for _, c := range chunks {
		b := ChunkBackup{Text: c.Text, Where: c.Where}
		if len(c.Vec) > 0 {
			b.Vec = packVec(c.Vec)
		}
		byDoc[c.DocID] = append(byDoc[c.DocID], b)
	}
	out := &KnowledgeBackup{Knowledge: *k, Documents: []DocBackup{}}
	for i := len(docs) - 1; i >= 0; i-- { // KnowledgeDocs is newest first
		d := docs[i]
		out.Documents = append(out.Documents, DocBackup{Name: d.Name, Size: d.Size, CreatedAt: d.CreatedAt, Chunks: byDoc[d.ID]})
	}
	return out, nil
}

// placeFor finds the ID something from a file gets in table: its own, or, when that belongs to
// someone else here or isn't one of ours, another that is always the same for this person. have is
// true when this person already has it.
func (s *Store) placeFor(table, id string, userID int64) (place string, have bool, err error) {
	other := sha256.Sum256([]byte(strconv.FormatInt(userID, 10) + "/" + id))
	tries := []string{id, hex.EncodeToString(other[:8])}
	if !isID(id) {
		tries = tries[1:]
	}
	if id == "" {
		return NewID(), false, nil
	}
	for _, x := range tries {
		var owner int64
		err := s.DB.QueryRow(`SELECT owner_id FROM `+table+` WHERE id=?`, x).Scan(&owner)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return x, false, nil
		case err != nil:
			return "", false, err
		case owner == userID:
			return x, true, nil
		}
	}
	return NewID(), false, nil
}

func isID(id string) bool {
	return len(id) == 16 && strings.Trim(id, "0123456789abcdef") == ""
}

// pastTime is t, or now for a time that's missing or in the future.
func pastTime(t int64) int64 {
	if n := now(); t <= 0 || t > n {
		return n
	}
	return t
}

func orEmptyJSON(s string) string {
	var o map[string]any
	if json.Unmarshal([]byte(s), &o) != nil || o == nil {
		return "{}"
	}
	return s
}

// ImportChat adds a chat with its messages, owned by userID, keeping its times. It returns the
// chat's ID here, and whether it was added: a chat this person already has is left as it is, unless
// asCopy, which adds it as a new one. A message keeps its author only when that is userID.
func (s *Store) ImportChat(userID int64, c *Chat, msgs []Message, asCopy bool) (string, bool, error) {
	id := NewID()
	if !asCopy {
		place, have, err := s.placeFor("chats", c.ID, userID)
		if err != nil || have {
			return place, false, err
		}
		id = place
	}
	title := strings.TrimSpace(c.Title)
	if title == "" {
		title = "New chat"
	}
	key, sealed := s.newChatKey(userID)
	tx, err := s.DB.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO chats(id,owner_id,title,model,assistant_id,system_prompt,params,pinned,project_id,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		id, userID, encryptText(key, title, id+"/title"), c.Model, c.AssistantID, encryptText(key, c.SystemPrompt, id+"/prompt"),
		orEmptyJSON(c.Params), c.Pinned, c.ProjectID, pastTime(c.CreatedAt), pastTime(c.UpdatedAt)); err != nil {
		return "", false, err
	}
	if key != nil {
		if _, err := tx.Exec(`INSERT INTO chat_keys(chat_id,user_id,sealed) VALUES(?,?,?)`, id, userID, sealed); err != nil {
			return "", false, err
		}
	}
	for i := range msgs {
		m := msgs[i]
		m.ChatID = id
		if m.Images == nil {
			m.Images = []string{}
		}
		if m.Parts == nil {
			m.Parts = []Part{}
		}
		if m.UserID != userID {
			m.UserID = 0
		}
		imgs, _ := json.Marshal(m.Images)
		parts, _ := json.Marshal(m.Parts)
		ct, rt, it, pt := encryptMessage(key, id, m.Content, m.Reasoning, string(imgs), string(parts))
		res, err := tx.Exec(`INSERT INTO messages(chat_id,user_id,role,content,reasoning,model,tokens,tps,images,parts,sources,ctx_used,ctx_size,cut,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, m.UserID, m.Role, ct, rt, m.Model, m.Tokens, m.TPS, it, pt, sourcesText(key, &m), m.CtxUsed, m.CtxSize, m.Cut, pastTime(m.CreatedAt))
		if err != nil {
			return "", false, err
		}
		m.ID, _ = res.LastInsertId()
		if err := addFiles(tx, key, &m); err != nil {
			return "", false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	if key != nil {
		s.keys.setChat(id, key)
		s.handOutKeys([]string{id})
	}
	return id, true, nil
}

// ImportProject adds a project, unless this person already has it. It returns its ID here.
func (s *Store) ImportProject(userID int64, p *Project) (string, bool, error) {
	key := s.accountProjectKey(userID)
	if key == nil {
		return "", false, ErrProjectLocked
	}
	id, have, err := s.placeFor("projects", p.ID, userID)
	if err != nil || have {
		return id, false, err
	}
	files := []ProjectFile{}
	total := 0
	for _, f := range p.Files {
		f.Size = len([]rune(f.Text))
		total += f.Size
		files = append(files, f)
	}
	if total > MaxProjectText {
		return "", false, errors.New("the project's files are too long together")
	}
	fj, _ := json.Marshal(files)
	_, err = s.DB.Exec(`INSERT INTO projects(id,owner_id,name,color,instructions,files,model,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, userID, encryptText(key, p.Name, id+"/name"), p.Color, encryptText(key, p.Instructions, id+"/instructions"),
		encryptText(key, string(fj), id+"/files"), p.Model, pastTime(p.CreatedAt), pastTime(p.UpdatedAt))
	return id, err == nil, err
}

// ImportAssistant adds an assistant, unless this person already has it. It returns its ID here.
func (s *Store) ImportAssistant(userID int64, a *Assistant) (string, bool, error) {
	id, have, err := s.placeFor("assistants", a.ID, userID)
	if err != nil || have {
		return id, false, err
	}
	_, err = s.DB.Exec(`INSERT INTO assistants(id,owner_id,name,emoji,instructions,model,params,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		id, userID, a.Name, a.Emoji, encryptText(s.accountAssistantKey(userID), a.Instructions, id+"/instructions"),
		a.Model, orEmptyJSON(a.Params), pastTime(a.CreatedAt))
	return id, err == nil, err
}

// ImportKnowledge adds a knowledge base with its documents, unless this person already has it.
// Search vectors are only kept with the model that made them. It returns its ID here.
func (s *Store) ImportKnowledge(userID int64, k *KnowledgeBackup) (string, bool, error) {
	key := s.accountKnowledgeKey(userID)
	if key == nil {
		return "", false, ErrKnowledgeLocked
	}
	id, have, err := s.placeFor("knowledge", k.ID, userID)
	if err != nil || have {
		return id, false, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO knowledge(id,owner_id,name,embed_model,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		id, userID, encryptText(key, k.Name, id+"/name"), k.EmbedModel, pastTime(k.CreatedAt), pastTime(k.UpdatedAt)); err != nil {
		return "", false, err
	}
	for _, d := range k.Documents {
		doc := NewID()
		if _, err := tx.Exec(`INSERT INTO knowledge_docs(id,kb_id,name,size,created_at) VALUES(?,?,?,?,?)`,
			doc, id, encryptText(key, d.Name, doc+"/name"), d.Size, pastTime(d.CreatedAt)); err != nil {
			return "", false, err
		}
		for i, c := range d.Chunks {
			data, _ := json.Marshal(Chunk{Text: c.Text, Where: c.Where})
			vec := ""
			if k.EmbedModel != "" && len(unpackVec(c.Vec)) > 0 {
				vec = encryptText(key, c.Vec, chunkAAD(doc, i)+"/vec")
			}
			if _, err := tx.Exec(`INSERT INTO knowledge_chunks(doc_id,seq,data,vec) VALUES(?,?,?,?)`,
				doc, i, encryptText(key, string(data), chunkAAD(doc, i)), vec); err != nil {
				return "", false, err
			}
		}
	}
	return id, true, tx.Commit()
}
