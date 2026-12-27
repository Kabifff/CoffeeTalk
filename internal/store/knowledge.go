// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

// Knowledge bases are a person's own collections of documents. Chats that use one get the
// passages that best match each question, and the reply cites them by number. Names, passages
// and their search vectors are encrypted with the owner's key, like assistants' instructions.

// Knowledge is a knowledge base.
type Knowledge struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EmbedModel string `json:"embedModel"` // the embedding model that searches by meaning; "" = words only
	Docs       int    `json:"docs"`
	Size       int64  `json:"size"` // characters in all its documents
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	// Locked: it's encrypted and the owner's keys aren't open, so it can't be shown or used.
	Locked bool `json:"locked,omitempty"`
}

// KnowledgeDoc is one document in a knowledge base.
type KnowledgeDoc struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Size      int    `json:"size"` // characters
	Chunks    int    `json:"chunks"`
	Vectors   int    `json:"vectors"` // passages with a search vector from the knowledge base's model
	CreatedAt int64  `json:"createdAt"`
}

// Chunk is a passage of a document: its text, where it is ("page 3"), and its search vector.
type Chunk struct {
	DocID   string    `json:"-"`
	DocName string    `json:"-"`
	Seq     int       `json:"-"`
	Text    string    `json:"t"`
	Where   string    `json:"w,omitempty"`
	Vec     []float32 `json:"-"`
}

// Source is a passage a reply was given to use and may cite as [N].
type Source struct {
	N     int    `json:"n"`
	KB    string `json:"kb"`
	Doc   string `json:"doc"`
	Where string `json:"where,omitempty"`
	Text  string `json:"text"`
	// URL is set for a web page read for a research report. Text is then the notes taken on it, and
	// Where the date on the page.
	URL string `json:"url,omitempty"`
}

// ErrKnowledgeLocked means a knowledge base can't be opened or changed until its owner signs in.
var ErrKnowledgeLocked = errors.New("this knowledge base is locked: sign in with your password once so CoffeeTalk can open it")

const knowledgeSchema = `
CREATE TABLE IF NOT EXISTS knowledge(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  embed_model TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS knowledge_docs(
  id TEXT PRIMARY KEY,
  kb_id TEXT NOT NULL REFERENCES knowledge(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  size INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS knowledge_docs_kb ON knowledge_docs(kb_id);
CREATE TABLE IF NOT EXISTS knowledge_chunks(
  doc_id TEXT NOT NULL REFERENCES knowledge_docs(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  data TEXT NOT NULL,
  vec TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(doc_id, seq)
);
CREATE TABLE IF NOT EXISTS chat_knowledge(
  chat_id TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  kb_id TEXT NOT NULL REFERENCES knowledge(id) ON DELETE CASCADE,
  PRIMARY KEY(chat_id, kb_id)
);
`

// setUpKnowledge adds the knowledge base tables, and the column for the passages a reply cites.
func (s *Store) setUpKnowledge() error {
	if _, err := s.DB.Exec(knowledgeSchema); err != nil {
		return err
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name='sources'`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		_, err := s.DB.Exec(`ALTER TABLE messages ADD COLUMN sources TEXT NOT NULL DEFAULT ''`)
		return err
	}
	return nil
}

// knowledgeKey is the key for a person's knowledge bases, from their account key.
func knowledgeKey(account []byte) []byte {
	return derive(account, nil, "kaffeprat knowledge")
}

func (s *Store) accountKnowledgeKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return knowledgeKey(uk.account)
	}
	return nil
}

const knowledgeCols = `k.id,k.name,k.embed_model,k.created_at,k.updated_at,
  (SELECT COUNT(*) FROM knowledge_docs d WHERE d.kb_id=k.id),
  (SELECT COALESCE(SUM(d.size),0) FROM knowledge_docs d WHERE d.kb_id=k.id)`

func (s *Store) scanKnowledge(userID int64, r interface{ Scan(...any) error }) (*Knowledge, error) {
	var k Knowledge
	err := r.Scan(&k.ID, &k.Name, &k.EmbedModel, &k.CreatedAt, &k.UpdatedAt, &k.Docs, &k.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if name, ok := decryptText(s.accountKnowledgeKey(userID), k.Name, k.ID+"/name"); ok {
		k.Name = name
	} else {
		k.Name, k.Locked = "🔒", true
	}
	return &k, nil
}

// ListKnowledge returns a person's knowledge bases, newest change first.
func (s *Store) ListKnowledge(userID int64) ([]Knowledge, error) {
	rows, err := s.DB.Query(`SELECT `+knowledgeCols+` FROM knowledge k WHERE k.owner_id=? ORDER BY k.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Knowledge{}
	for rows.Next() {
		k, err := s.scanKnowledge(userID, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, rows.Err()
}

// GetKnowledge returns one of a person's knowledge bases.
func (s *Store) GetKnowledge(userID int64, id string) (*Knowledge, error) {
	return s.scanKnowledge(userID, s.DB.QueryRow(`SELECT `+knowledgeCols+` FROM knowledge k WHERE k.owner_id=? AND k.id=?`, userID, id))
}

// SaveKnowledge creates (no ID) or renames a knowledge base and sets its embedding model.
// Changing the model clears the old search vectors. Its owner's keys must be open.
func (s *Store) SaveKnowledge(userID int64, k *Knowledge) error {
	key := s.accountKnowledgeKey(userID)
	if key == nil {
		return ErrKnowledgeLocked
	}
	t := now()
	if k.ID == "" {
		k.ID, k.CreatedAt, k.UpdatedAt = NewID(), t, t
		_, err := s.DB.Exec(`INSERT INTO knowledge(id,owner_id,name,embed_model,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
			k.ID, userID, encryptText(key, k.Name, k.ID+"/name"), k.EmbedModel, t, t)
		return err
	}
	old, err := s.GetKnowledge(userID, k.ID)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE knowledge SET name=?,embed_model=?,updated_at=? WHERE id=? AND owner_id=?`,
		encryptText(key, k.Name, k.ID+"/name"), k.EmbedModel, t, k.ID, userID); err != nil {
		return err
	}
	if old.EmbedModel != k.EmbedModel {
		if _, err := tx.Exec(`UPDATE knowledge_chunks SET vec='' WHERE doc_id IN (SELECT id FROM knowledge_docs WHERE kb_id=?)`, k.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteKnowledge removes a knowledge base and its documents.
func (s *Store) DeleteKnowledge(userID int64, id string) error {
	res, err := s.DB.Exec(`DELETE FROM knowledge WHERE id=? AND owner_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// KnowledgeDocs lists a knowledge base's documents, newest first.
func (s *Store) KnowledgeDocs(userID int64, kbID string) ([]KnowledgeDoc, error) {
	rows, err := s.DB.Query(`SELECT d.id,d.name,d.size,d.created_at,
  (SELECT COUNT(*) FROM knowledge_chunks c WHERE c.doc_id=d.id),
  (SELECT COUNT(*) FROM knowledge_chunks c WHERE c.doc_id=d.id AND c.vec<>'')
FROM knowledge_docs d JOIN knowledge k ON k.id=d.kb_id WHERE d.kb_id=? AND k.owner_id=? ORDER BY d.created_at DESC, d.rowid DESC`, kbID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	key := s.accountKnowledgeKey(userID)
	out := []KnowledgeDoc{}
	for rows.Next() {
		var d KnowledgeDoc
		if err := rows.Scan(&d.ID, &d.Name, &d.Size, &d.CreatedAt, &d.Chunks, &d.Vectors); err != nil {
			return nil, err
		}
		if name, ok := decryptText(key, d.Name, d.ID+"/name"); ok {
			d.Name = name
		} else {
			d.Name = "🔒"
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AddKnowledgeDoc saves a document as passages (and their vectors, if any).
func (s *Store) AddKnowledgeDoc(userID int64, kbID, name string, size int, chunks []Chunk) (*KnowledgeDoc, error) {
	key := s.accountKnowledgeKey(userID)
	if key == nil {
		return nil, ErrKnowledgeLocked
	}
	if _, err := s.GetKnowledge(userID, kbID); err != nil {
		return nil, err
	}
	d := &KnowledgeDoc{ID: NewID(), Name: name, Size: size, Chunks: len(chunks), CreatedAt: now()}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO knowledge_docs(id,kb_id,name,size,created_at) VALUES(?,?,?,?,?)`,
		d.ID, kbID, encryptText(key, name, d.ID+"/name"), size, d.CreatedAt); err != nil {
		return nil, err
	}
	stmt, err := tx.Prepare(`INSERT INTO knowledge_chunks(doc_id,seq,data,vec) VALUES(?,?,?,?)`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	for i, c := range chunks {
		data, _ := json.Marshal(c)
		vec := ""
		if len(c.Vec) > 0 {
			vec = encryptText(key, packVec(c.Vec), chunkAAD(d.ID, i)+"/vec")
			d.Vectors++
		}
		if _, err := stmt.Exec(d.ID, i, encryptText(key, string(data), chunkAAD(d.ID, i)), vec); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE knowledge SET updated_at=? WHERE id=?`, now(), kbID); err != nil {
		return nil, err
	}
	return d, tx.Commit()
}

// DeleteKnowledgeDoc removes a document from a knowledge base.
func (s *Store) DeleteKnowledgeDoc(userID int64, kbID, docID string) error {
	res, err := s.DB.Exec(`DELETE FROM knowledge_docs WHERE id=? AND kb_id=(SELECT id FROM knowledge WHERE id=? AND owner_id=?)`, docID, kbID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, _ = s.DB.Exec(`UPDATE knowledge SET updated_at=? WHERE id=?`, now(), kbID)
	return nil
}

// KnowledgeChunks returns every passage of a knowledge base, opened.
func (s *Store) KnowledgeChunks(userID int64, kbID string) ([]Chunk, error) {
	key := s.accountKnowledgeKey(userID)
	rows, err := s.DB.Query(`SELECT d.id,d.name,c.seq,c.data,c.vec FROM knowledge_chunks c
JOIN knowledge_docs d ON d.id=c.doc_id JOIN knowledge k ON k.id=d.kb_id
WHERE k.id=? AND k.owner_id=? ORDER BY d.created_at, d.rowid, c.seq`, kbID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chunk{}
	names := map[string]string{}
	for rows.Next() {
		var c Chunk
		var data, vec string
		if err := rows.Scan(&c.DocID, &c.DocName, &c.Seq, &data, &vec); err != nil {
			return nil, err
		}
		if n, ok := names[c.DocID]; ok {
			c.DocName = n
		} else if n, ok := decryptText(key, c.DocName, c.DocID+"/name"); ok {
			names[c.DocID], c.DocName = n, n
		} else {
			return nil, ErrKnowledgeLocked
		}
		plain, ok := decryptText(key, data, chunkAAD(c.DocID, c.Seq))
		if !ok {
			return nil, ErrKnowledgeLocked
		}
		_ = json.Unmarshal([]byte(plain), &c)
		if vec != "" {
			if v, ok := decryptText(key, vec, chunkAAD(c.DocID, c.Seq)+"/vec"); ok {
				c.Vec = unpackVec(v)
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetChunkVector saves a passage's search vector (after the embedding model changes).
func (s *Store) SetChunkVector(userID int64, docID string, seq int, vec []float32) error {
	key := s.accountKnowledgeKey(userID)
	if key == nil {
		return ErrKnowledgeLocked
	}
	_, err := s.DB.Exec(`UPDATE knowledge_chunks SET vec=? WHERE doc_id=? AND seq=? AND doc_id IN
  (SELECT d.id FROM knowledge_docs d JOIN knowledge k ON k.id=d.kb_id WHERE k.owner_id=?)`,
		encryptText(key, packVec(vec), chunkAAD(docID, seq)+"/vec"), docID, seq, userID)
	return err
}

// KnowledgeVersion changes whenever a knowledge base's documents or model do (for caches).
func (s *Store) KnowledgeVersion(kbID string) string {
	var t, n, v int64
	var m string
	_ = s.DB.QueryRow(`SELECT k.updated_at,k.embed_model,
  (SELECT COUNT(*) FROM knowledge_chunks c JOIN knowledge_docs d ON d.id=c.doc_id WHERE d.kb_id=k.id),
  (SELECT COUNT(*) FROM knowledge_chunks c JOIN knowledge_docs d ON d.id=c.doc_id WHERE d.kb_id=k.id AND c.vec<>'')
FROM knowledge k WHERE k.id=?`, kbID).Scan(&t, &m, &n, &v)
	return strings.Join([]string{itoa(t), m, itoa(n), itoa(v)}, "/")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// ChatKnowledge lists the knowledge bases a chat uses.
func (s *Store) ChatKnowledge(chatID string) []string {
	rows, err := s.DB.Query(`SELECT kb_id FROM chat_knowledge WHERE chat_id=? ORDER BY rowid`, chatID)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// SetChatKnowledge sets the knowledge bases a chat uses: ones its owner has.
func (s *Store) SetChatKnowledge(chatID string, ownerID int64, ids []string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM chat_knowledge WHERE chat_id=?`, chatID); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO chat_knowledge(chat_id,kb_id) SELECT ?,id FROM knowledge WHERE id=? AND owner_id=?`, chatID, id, ownerID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func chunkAAD(docID string, seq int) string { return docID + "/" + itoa(int64(seq)) }

// packVec stores a vector as base64 of little-endian float32s.
func packVec(v []float32) string {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b64(b)
}

func unpackVec(s string) []float32 {
	b, err := unb64(s)
	if err != nil || len(b)%4 != 0 {
		return nil
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}
