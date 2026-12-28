// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"errors"
)

// File is a file that belongs to a message: a document to translate, or the translation. It's
// encrypted with the chat's key like the words are, and goes when the message does.
type File struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Size int    `json:"size"`
	Data []byte `json:"data,omitempty"` // only when asked for: FileData, backups and copies of a chat
}

// A file's name, or what's in it, as stored. Accounts without keys have no encryption yet.
func sealFile(key []byte, chatID string, f *File) (name string, data []byte, sealed bool) {
	if key == nil {
		return f.Name, f.Data, false
	}
	return encryptText(key, f.Name, chatID+"/filename"), seal(key, f.Data, chatID+"/file"), true
}

func addFiles(db execer, key []byte, m *Message) error {
	for i := range m.Files {
		f := &m.Files[i]
		f.Size = len(f.Data)
		name, data, sealed := sealFile(key, m.ChatID, f)
		res, err := db.Exec(`INSERT INTO message_files(chat_id,message_id,name,size,data,sealed) VALUES(?,?,?,?,?,?)`, m.ChatID, m.ID, name, f.Size, data, sealed)
		if err != nil {
			return err
		}
		f.ID, _ = res.LastInsertId()
	}
	return nil
}

// addFileNames fills in which files a chat's messages have, without what's in them.
func (s *Store) addFileNames(chatID string, msgs []Message) error {
	rows, err := s.DB.Query(`SELECT id,message_id,name,size FROM message_files WHERE chat_id=? ORDER BY id`, chatID)
	if err != nil {
		return err
	}
	defer rows.Close()
	key := s.keys.chat(chatID)
	for rows.Next() {
		var f File
		var of int64
		if err := rows.Scan(&f.ID, &of, &f.Name, &f.Size); err != nil {
			return err
		}
		name, ok := decryptText(key, f.Name, chatID+"/filename")
		if !ok {
			continue
		}
		f.Name = name
		for i := range msgs {
			if msgs[i].ID == of {
				msgs[i].Files = append(msgs[i].Files, f)
			}
		}
	}
	return rows.Err()
}

// FileData is a file in a chat with what's in it. Caller checks read access.
func (s *Store) FileData(chatID string, id int64) (*File, error) {
	f := &File{ID: id}
	var sealed bool
	err := s.DB.QueryRow(`SELECT name,size,data,sealed FROM message_files WHERE chat_id=? AND id=?`, chatID, id).Scan(&f.Name, &f.Size, &f.Data, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	key := s.keys.chat(chatID)
	name, ok := decryptText(key, f.Name, chatID+"/filename")
	if !ok || sealed && key == nil {
		return nil, ErrLocked
	}
	f.Name = name
	if sealed {
		if f.Data, err = open(key, f.Data, chatID+"/file"); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// LoadFiles reads what's in the files of some of a chat's messages, to copy or save them.
func (s *Store) LoadFiles(chatID string, msgs []Message) error {
	for i := range msgs {
		for j := range msgs[i].Files {
			f, err := s.FileData(chatID, msgs[i].Files[j].ID)
			if err != nil {
				return err
			}
			msgs[i].Files[j] = *f
		}
	}
	return nil
}

// encryptFiles is part of encryptChat, for files saved before the account had keys.
func encryptFiles(tx *sql.Tx, key []byte, chatID string) error {
	rows, err := tx.Query(`SELECT id FROM message_files WHERE chat_id=? AND sealed=0`, chatID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		var f File
		if err := tx.QueryRow(`SELECT name,data FROM message_files WHERE id=?`, id).Scan(&f.Name, &f.Data); err != nil {
			return err
		}
		name, data, sealed := sealFile(key, chatID, &f)
		if _, err := tx.Exec(`UPDATE message_files SET name=?,data=?,sealed=? WHERE id=?`, name, data, sealed, id); err != nil {
			return err
		}
	}
	return nil
}
