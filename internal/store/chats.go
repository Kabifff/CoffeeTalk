// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Access levels for a chat.
const (
	NoAccess = 0
	CanRead  = 1
	CanWrite = 2
	IsOwner  = 3
)

// Chat is a conversation.
type Chat struct {
	ID           string `json:"id"`
	OwnerID      int64  `json:"ownerId"`
	OwnerName    string `json:"ownerName"`
	Title        string `json:"title"`
	Model        string `json:"model"`
	AssistantID  string `json:"assistantId"`
	SystemPrompt string `json:"systemPrompt"`
	Params       string `json:"params"`
	Pinned       bool   `json:"pinned"`
	ProjectID    string `json:"projectId"`        // the owner's project it's in, or ""
	Temporary    bool   `json:"temporary"`        // not listed or searched; deleted once left
	TaskID       string `json:"taskId,omitempty"` // the owner's scheduled task that made it, or ""
	Unread       bool   `json:"unread,omitempty"` // a task's answer its owner hasn't opened yet
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
	Access       int    `json:"access"`
	Locked       bool   `json:"locked,omitempty"` // encrypted, and nobody who can open it has signed in yet
}

// Message is one turn in a chat.
type Message struct {
	ID        int64    `json:"id"`
	ChatID    string   `json:"chatId"`
	UserID    int64    `json:"userId"`
	Author    string   `json:"author"`
	Role      string   `json:"role"`
	Content   string   `json:"content"`
	Reasoning string   `json:"reasoning"`
	Model     string   `json:"model"`
	Tokens    int      `json:"tokens"`
	TPS       float64  `json:"tps"`
	Images    []string `json:"images"`            // data: URLs of attached pictures
	Parts     []Part   `json:"parts"`             // a reply that used tools: its text and tool calls in order
	Sources   []Source `json:"sources,omitempty"` // knowledge base passages, or web pages read for a report, that it could cite as [N]
	Files     []File   `json:"files,omitempty"`   // documents to translate, and translated ones (files.go)
	// A reply's use of the model's memory for the conversation (its context), in tokens, once it was
	// written: everything the model read, plus what it wrote. 0 when it isn't known.
	CtxUsed   int    `json:"ctxUsed,omitempty"`
	CtxSize   int    `json:"ctxSize,omitempty"`
	Cut       string `json:"cut,omitempty"` // why a reply ends part-way: "", CutLimit or CutFull
	CreatedAt int64  `json:"createdAt"`
}

// Why a reply was cut off.
const (
	CutLimit = "limit" // it reached the longest reply the chat or model allows
	CutFull  = "full"  // the model's memory for the conversation was full
)

// Part is a piece of a reply: some text, or one tool call.
type Part struct {
	Type string   `json:"type"` // "text" or "tool"
	Text string   `json:"text,omitempty"`
	Tool *ToolUse `json:"tool,omitempty"`
}

// ToolUse is one tool call a model made, and what came of it.
type ToolUse struct {
	ID       string `json:"id"`
	Name     string `json:"name"` // the name the model used
	Tool     string `json:"tool"` // the tool's own name
	Server   string `json:"server"`
	ServerID string `json:"serverId"`
	Args     string `json:"args"`
	Result   string `json:"result"`
	Status   string `json:"status"` // asking, running, done, error, denied
}

// The access expression: owner, explicit per-chat share, or a whole-history share.
const accessExpr = `CASE WHEN c.owner_id=:uid THEN 3
  WHEN cs.can_write=1 THEN 2
  WHEN cs.user_id IS NOT NULL OR hs.viewer_id IS NOT NULL THEN 1 ELSE 0 END`

const chatSelect = `SELECT c.id,c.owner_id,u.display_name,c.title,c.model,c.assistant_id,c.system_prompt,c.params,c.pinned,c.project_id,c.temporary,c.task_id,c.unread,c.created_at,c.updated_at,` + accessExpr + ` AS lvl
FROM chats c JOIN users u ON u.id=c.owner_id
LEFT JOIN chat_shares cs ON cs.chat_id=c.id AND cs.user_id=:uid
LEFT JOIN history_shares hs ON hs.owner_id=c.owner_id AND hs.viewer_id=:uid `

func scanChat(r interface{ Scan(...any) error }) (*Chat, error) {
	c := &Chat{}
	err := r.Scan(&c.ID, &c.OwnerID, &c.OwnerName, &c.Title, &c.Model, &c.AssistantID, &c.SystemPrompt, &c.Params, &c.Pinned, &c.ProjectID, &c.Temporary, &c.TaskID, &c.Unread, &c.CreatedAt, &c.UpdatedAt, &c.Access)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// CreateChat starts a new chat owned by userID.
func (s *Store) CreateChat(userID int64, title, model, assistantID, systemPrompt, params string) (*Chat, error) {
	if title == "" {
		title = "New chat"
	}
	if params == "" {
		params = "{}"
	}
	id := NewID()
	t := now()
	key, sealed := s.newChatKey(userID)
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO chats(id,owner_id,title,model,assistant_id,system_prompt,params,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, userID, encryptText(key, title, id+"/title"), model, assistantID, encryptText(key, systemPrompt, id+"/prompt"), params, t, t)
	if err != nil {
		return nil, err
	}
	if key != nil {
		if _, err := tx.Exec(`INSERT INTO chat_keys(chat_id,user_id,sealed) VALUES(?,?,?)`, id, userID, sealed); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if key != nil {
		s.keys.setChat(id, key)
	}
	return s.GetChat(userID, id)
}

// GetChat returns a chat if userID may at least read it.
func (s *Store) GetChat(userID int64, id string) (*Chat, error) {
	c, err := scanChat(s.DB.QueryRow(chatSelect+`WHERE c.id=:cid`, sql.Named("uid", userID), sql.Named("cid", id)))
	if err != nil {
		return nil, err
	}
	if c.Access == NoAccess {
		return nil, ErrNotFound
	}
	s.openChat(c)
	return c, nil
}

// ListChats returns every chat the user owns or can see, newest first. Temporary chats aren't
// listed.
func (s *Store) ListChats(userID int64) ([]Chat, error) {
	rows, err := s.DB.Query(`SELECT * FROM (`+chatSelect+` WHERE c.temporary=0) WHERE lvl>0 ORDER BY pinned DESC, updated_at DESC LIMIT 2000`, sql.Named("uid", userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		c, err := scanChat(rows)
		if err != nil {
			return nil, err
		}
		s.openChat(c)
		out = append(out, *c)
	}
	return out, rows.Err()
}

// openChat decrypts a chat's title and instructions, or marks them locked.
func (s *Store) openChat(c *Chat) {
	key := s.keys.chat(c.ID)
	if t, ok := decryptText(key, c.Title, c.ID+"/title"); ok {
		c.Title = t
	} else {
		c.Title, c.Locked = LockedTitle, true
	}
	if p, ok := decryptText(key, c.SystemPrompt, c.ID+"/prompt"); ok {
		c.SystemPrompt = p
	} else {
		c.SystemPrompt, c.Locked = "", true
	}
}

// UpdateChat saves title, model, prompt, params and pin. Caller checks write access.
func (s *Store) UpdateChat(c *Chat) error {
	key, err := s.chatKey(c.ID)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE chats SET title=?,model=?,assistant_id=?,system_prompt=?,params=?,pinned=?,updated_at=? WHERE id=?`,
		encryptText(key, c.Title, c.ID+"/title"), c.Model, c.AssistantID, encryptText(key, c.SystemPrompt, c.ID+"/prompt"), c.Params, c.Pinned, now(), c.ID)
	return err
}

// TouchChat bumps the chat's updated time.
func (s *Store) TouchChat(id string) {
	_, _ = s.DB.Exec(`UPDATE chats SET updated_at=? WHERE id=?`, now(), id)
}

// DeleteChat removes a chat. Only the owner may do this.
func (s *Store) DeleteChat(userID int64, id string) error {
	res, err := s.DB.Exec(`DELETE FROM chats WHERE id=? AND owner_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PruneOldChats deletes non-temporary, unpinned chats owned by userID whose last update is older
// than olderThanDays. Returns the number of chats removed. Zero or negative olderThanDays is a no-op.
func (s *Store) PruneOldChats(userID int64, olderThanDays int) (int64, error) {
	if olderThanDays <= 0 {
		return 0, nil
	}
	cutoff := now() - int64(olderThanDays)*86400
	res, err := s.DB.Exec(`DELETE FROM chats WHERE owner_id=? AND temporary=0 AND pinned=0 AND updated_at < ?`, userID, cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		s.dropStaleKeys()
	}
	return n, nil
}

// AddMessage appends a message.
func (s *Store) AddMessage(m *Message) error {
	m.CreatedAt = now()
	if m.Images == nil {
		m.Images = []string{}
	}
	if m.Parts == nil {
		m.Parts = []Part{}
	}
	key, err := s.chatKey(m.ChatID)
	if err != nil {
		return err
	}
	imgs, _ := json.Marshal(m.Images)
	parts, _ := json.Marshal(m.Parts)
	c, r, i, p := encryptMessage(key, m.ChatID, m.Content, m.Reasoning, string(imgs), string(parts))
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO messages(chat_id,user_id,role,content,reasoning,model,tokens,tps,images,parts,sources,ctx_used,ctx_size,cut,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ChatID, m.UserID, m.Role, c, r, m.Model, m.Tokens, m.TPS, i, p, sourcesText(key, m), m.CtxUsed, m.CtxSize, m.Cut, m.CreatedAt)
	if err != nil {
		return err
	}
	m.ID, _ = res.LastInsertId()
	if err := addFiles(tx, key, m); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for i := range m.Files {
		m.Files[i].Data = nil // it's saved, and the message itself goes to every device
	}
	s.TouchChat(m.ChatID)
	return nil
}

// UpdateMessage rewrites a message's text (used when a reply finishes streaming).
func (s *Store) UpdateMessage(m *Message) error {
	if m.Parts == nil {
		m.Parts = []Part{}
	}
	key, err := s.chatKey(m.ChatID)
	if err != nil {
		return err
	}
	parts, _ := json.Marshal(m.Parts)
	c, r, _, p := encryptMessage(key, m.ChatID, m.Content, m.Reasoning, "", string(parts))
	_, err = s.DB.Exec(`UPDATE messages SET content=?,reasoning=?,tokens=?,tps=?,parts=?,sources=?,ctx_used=?,ctx_size=?,cut=? WHERE id=? AND chat_id=?`, c, r, m.Tokens, m.TPS, p, sourcesText(key, m), m.CtxUsed, m.CtxSize, m.Cut, m.ID, m.ChatID)
	return err
}

// sourcesText is a message's sources as stored: JSON, encrypted with the chat's key.
func sourcesText(key []byte, m *Message) string {
	if len(m.Sources) == 0 {
		return ""
	}
	b, _ := json.Marshal(m.Sources)
	return encryptText(key, string(b), m.ChatID+"/sources")
}

// Messages lists a chat's messages in order. Caller checks read access.
func (s *Store) Messages(chatID string) ([]Message, error) {
	rows, err := s.DB.Query(`SELECT m.id,m.chat_id,COALESCE(m.user_id,0),COALESCE(u.display_name,''),m.role,m.content,m.reasoning,m.model,m.tokens,m.tps,m.images,m.parts,m.sources,m.ctx_used,m.ctx_size,m.cut,m.created_at
FROM messages m LEFT JOIN users u ON u.id=m.user_id WHERE m.chat_id=? ORDER BY m.id`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	key := s.keys.chat(chatID)
	out := []Message{}
	for rows.Next() {
		var m Message
		var imgs, parts, sources string
		if err := rows.Scan(&m.ID, &m.ChatID, &m.UserID, &m.Author, &m.Role, &m.Content, &m.Reasoning, &m.Model, &m.Tokens, &m.TPS, &imgs, &parts, &sources, &m.CtxUsed, &m.CtxSize, &m.Cut, &m.CreatedAt); err != nil {
			return nil, err
		}
		ok := true
		dec := func(v *string, field string) {
			if t, good := decryptText(key, *v, chatID+"/"+field); good {
				*v = t
			} else {
				*v, ok = "", false
			}
		}
		dec(&m.Content, "content")
		dec(&m.Reasoning, "reasoning")
		dec(&imgs, "images")
		dec(&parts, "parts")
		dec(&sources, "sources")
		if !ok {
			m.Content, imgs, parts, sources = LockedText, "", "", ""
		}
		if sources != "" {
			_ = json.Unmarshal([]byte(sources), &m.Sources)
		}
		_ = json.Unmarshal([]byte(parts), &m.Parts)
		if m.Parts == nil {
			m.Parts = []Part{}
		}
		_ = json.Unmarshal([]byte(imgs), &m.Images)
		if m.Images == nil {
			m.Images = []string{}
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, s.addFileNames(chatID, out)
}

// TruncateFrom deletes a message and everything after it (for edit and regenerate).
func (s *Store) TruncateFrom(chatID string, messageID int64) error {
	_, err := s.DB.Exec(`DELETE FROM messages WHERE chat_id=? AND id>=?`, chatID, messageID)
	return err
}

// --- sharing ---

// Share is one person a chat is shared with.
type Share struct {
	UserID      int64  `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	CanWrite    bool   `json:"canWrite"`
}

// ChatReaders lists everyone who may read a chat: its owner, the people it's shared with, and
// the people the owner shares their whole history with.
func (s *Store) ChatReaders(chatID string) ([]int64, error) {
	rows, err := s.DB.Query(`SELECT owner_id FROM chats WHERE id=:cid
UNION SELECT user_id FROM chat_shares WHERE chat_id=:cid
UNION SELECT h.viewer_id FROM history_shares h JOIN chats c ON c.owner_id=h.owner_id WHERE c.id=:cid`, sql.Named("cid", chatID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ChatShares lists who a chat is shared with.
func (s *Store) ChatShares(chatID string) ([]Share, error) {
	rows, err := s.DB.Query(`SELECT u.id,u.username,u.display_name,cs.can_write FROM chat_shares cs JOIN users u ON u.id=cs.user_id WHERE cs.chat_id=? ORDER BY u.username`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var x Share
		if err := rows.Scan(&x.UserID, &x.Username, &x.DisplayName, &x.CanWrite); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SetChatShares replaces a chat's share list. Caller must be the owner.
func (s *Store) SetChatShares(chatID string, ownerID int64, shares []Share) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM chat_shares WHERE chat_id=?`, chatID); err != nil {
		return err
	}
	for _, x := range shares {
		if x.UserID == ownerID {
			continue
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO chat_shares(chat_id,user_id,can_write) VALUES(?,?,?)`, chatID, x.UserID, x.CanWrite); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.dropStaleKeys()
	s.handOutKeys([]string{chatID})
	return nil
}

// HistoryViewers lists who may read all of ownerID's chats.
func (s *Store) HistoryViewers(ownerID int64) ([]Share, error) {
	return s.shareList(`SELECT u.id,u.username,u.display_name,0 FROM history_shares h JOIN users u ON u.id=h.viewer_id WHERE h.owner_id=? ORDER BY u.username`, ownerID)
}

// HistoryOwners lists whose whole history viewerID may read.
func (s *Store) HistoryOwners(viewerID int64) ([]Share, error) {
	return s.shareList(`SELECT u.id,u.username,u.display_name,0 FROM history_shares h JOIN users u ON u.id=h.owner_id WHERE h.viewer_id=? ORDER BY u.username`, viewerID)
}

func (s *Store) shareList(q string, id int64) ([]Share, error) {
	rows, err := s.DB.Query(q, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var x Share
		if err := rows.Scan(&x.UserID, &x.Username, &x.DisplayName, &x.CanWrite); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SetHistoryViewers replaces who may read all of ownerID's chats.
func (s *Store) SetHistoryViewers(ownerID int64, viewers []int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM history_shares WHERE owner_id=?`, ownerID); err != nil {
		return err
	}
	for _, v := range viewers {
		if v == ownerID {
			continue
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO history_shares(owner_id,viewer_id) VALUES(?,?)`, ownerID, v); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.dropStaleKeys()
	s.handOutOwnerKeys(ownerID)
	return nil
}

// SearchHit is a chat matching a search.
type SearchHit struct {
	ChatID  string `json:"chatId"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// Search finds text in chats the user can see. Chats are encrypted, so it opens each one and looks.
func (s *Store) Search(userID int64, q string) ([]SearchHit, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []SearchHit{}, nil
	}
	lq := strings.ToLower(q)
	chats, err := s.ListChats(userID)
	if err != nil {
		return nil, err
	}
	out := []SearchHit{}
	for _, c := range chats {
		if c.Locked {
			continue
		}
		hit := strings.Contains(strings.ToLower(c.Title), lq)
		snip := ""
		if found, ok := s.searchMessages(c.ID, lq); ok {
			hit, snip = true, found
		}
		if hit {
			out = append(out, SearchHit{ChatID: c.ID, Title: c.Title, Snippet: snippet(snip, q)})
			if len(out) >= 50 {
				break
			}
		}
	}
	return out, nil
}

// searchMessages finds the first message in a chat whose text contains lq (lower case). Only
// the text is read and opened, not pictures, thinking or tool calls, so searching stays quick.
func (s *Store) searchMessages(chatID, lq string) (string, bool) {
	rows, err := s.DB.Query(`SELECT content FROM messages WHERE chat_id=? ORDER BY id`, chatID)
	if err != nil {
		return "", false
	}
	defer rows.Close()
	key := s.keys.chat(chatID)
	for rows.Next() {
		var c string
		if rows.Scan(&c) != nil {
			continue
		}
		t, ok := decryptText(key, c, chatID+"/content")
		if ok && strings.Contains(strings.ToLower(t), lq) {
			return t, true
		}
	}
	return "", false
}

// snippet is the part of text around the first place q is in it. It works in characters, one at a
// time: lower case can take more bytes than upper case (İ), so a place in the lower-case text
// isn't the same place in the text itself.
func snippet(text, q string) string {
	r, want := []rune(text), []rune(q)
	at := 0
	for i := 0; i+len(want) <= len(r); i++ {
		if strings.EqualFold(string(r[i:i+len(want)]), q) {
			at = i
			break
		}
	}
	start := max(at-60, 0)
	return strings.TrimSpace(string(r[start:min(start+180, len(r))]))
}

// dropStaleKeys takes chat keys back from people who may no longer read those chats.
func (s *Store) dropStaleKeys() {
	_, _ = s.DB.Exec(`DELETE FROM chat_keys WHERE NOT EXISTS(SELECT 1 FROM chats c WHERE c.id=chat_keys.chat_id AND (c.owner_id=chat_keys.user_id
  OR EXISTS(SELECT 1 FROM chat_shares cs WHERE cs.chat_id=c.id AND cs.user_id=chat_keys.user_id)
  OR EXISTS(SELECT 1 FROM history_shares hs WHERE hs.owner_id=c.owner_id AND hs.viewer_id=chat_keys.user_id)))`)
}
