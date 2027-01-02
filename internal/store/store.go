// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package store keeps accounts, chats, messages and settings in SQLite.
//
// Privacy rule: every chat query takes the asking user's ID and only returns chats that user owns
// or that the owner has shared with them. Admins manage accounts but cannot read other people's chats.
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row doesn't exist or the user may not see it.
var ErrNotFound = errors.New("not found")

// Store wraps the database.
type Store struct {
	DB *sql.DB

	keys    keyring    // opened encryption keys, in memory only (see vault.go)
	vaultMu sync.Mutex // one account's keys opened at a time
}

const schema = `
CREATE TABLE IF NOT EXISTS users(
  id INTEGER PRIMARY KEY,
  username TEXT NOT NULL UNIQUE COLLATE NOCASE,
  display_name TEXT NOT NULL DEFAULT '',
  pw_hash TEXT NOT NULL,
  is_admin INTEGER NOT NULL DEFAULT 0,
  disabled INTEGER NOT NULL DEFAULT 0,
  color TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions(
  token_hash TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  label TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  last_seen INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS api_keys(
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  prefix TEXT NOT NULL,
  key_hash TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL,
  last_used INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS chats(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title TEXT NOT NULL DEFAULT 'New chat',
  model TEXT NOT NULL DEFAULT '',
  assistant_id TEXT NOT NULL DEFAULT '',
  system_prompt TEXT NOT NULL DEFAULT '',
  params TEXT NOT NULL DEFAULT '{}',
  pinned INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS chats_owner ON chats(owner_id, updated_at DESC);
CREATE TABLE IF NOT EXISTS messages(
  id INTEGER PRIMARY KEY,
  chat_id TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  user_id INTEGER,
  role TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  reasoning TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  tokens INTEGER NOT NULL DEFAULT 0,
  tps REAL NOT NULL DEFAULT 0,
  images TEXT NOT NULL DEFAULT '[]',
  parts TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS messages_chat ON messages(chat_id, id);
CREATE TABLE IF NOT EXISTS chat_shares(
  chat_id TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  can_write INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(chat_id, user_id)
);
CREATE TABLE IF NOT EXISTS history_shares(
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  viewer_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY(owner_id, viewer_id)
);
CREATE TABLE IF NOT EXISTS assistants(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  emoji TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  params TEXT NOT NULL DEFAULT '{}',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS cards(
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  data TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS models(
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT '',
  repo TEXT NOT NULL DEFAULT '',
  path TEXT NOT NULL,
  mmproj TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL DEFAULT 0,
  catalog_id TEXT NOT NULL DEFAULT '',
  settings TEXT NOT NULL DEFAULT '{}',
  added_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS projects(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  color TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  files TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS recovery_codes(
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash TEXT NOT NULL,
  used_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(user_id, code_hash)
);
CREATE TABLE IF NOT EXISTS signin_events(
  id INTEGER PRIMARY KEY,
  at INTEGER NOT NULL,
  user_id INTEGER NOT NULL DEFAULT 0,
  username TEXT NOT NULL,
  ip TEXT NOT NULL,
  ok INTEGER NOT NULL,
  what TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS signin_events_at ON signin_events(at);
CREATE TABLE IF NOT EXISTS memories(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  text TEXT NOT NULL,
  chat_id TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS memories_owner ON memories(owner_id);
CREATE TABLE IF NOT EXISTS chat_keys(
  chat_id TEXT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  sealed TEXT NOT NULL,
  PRIMARY KEY(chat_id, user_id)
);
CREATE TABLE IF NOT EXISTS message_files(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  chat_id TEXT NOT NULL,
  message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  size INTEGER NOT NULL,
  data BLOB NOT NULL,
  sealed INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS message_files_chat ON message_files(chat_id);
CREATE INDEX IF NOT EXISTS message_files_message ON message_files(message_id);
CREATE TABLE IF NOT EXISTS scheduled_tasks(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  prompt TEXT NOT NULL,
  schedule TEXT NOT NULL,
  model TEXT NOT NULL DEFAULT '',
  project_id TEXT NOT NULL DEFAULT '',
  tools INTEGER NOT NULL DEFAULT 1,
  catch_up INTEGER NOT NULL DEFAULT 1,
  keep INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  next_at INTEGER NOT NULL DEFAULT 0,
  last_at INTEGER NOT NULL DEFAULT 0,
  last_state TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT '',
  last_chat TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS audio(
  id TEXT PRIMARY KEY,
  owner_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT '',
  script TEXT NOT NULL,
  voice TEXT NOT NULL,
  state TEXT NOT NULL,
  problem TEXT NOT NULL DEFAULT '',
  chars INTEGER NOT NULL,
  pieces INTEGER NOT NULL,
  at REAL NOT NULL DEFAULT 0,
  played_at INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS audio_owner ON audio(owner_id);
CREATE TABLE IF NOT EXISTS audio_parts(
  audio_id TEXT NOT NULL REFERENCES audio(id) ON DELETE CASCADE,
  n INTEGER NOT NULL,
  first INTEGER NOT NULL,
  starts TEXT NOT NULL,
  chars INTEGER NOT NULL,
  seconds REAL NOT NULL,
  bytes INTEGER NOT NULL,
  PRIMARY KEY(audio_id, n)
);
`

// Open opens (and if needed creates) the database.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(8000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("creating tables: %w", err)
	}
	st := &Store{DB: db}
	if err := st.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("updating the database: %w", err)
	}
	if err := st.setUpKnowledge(); err != nil {
		db.Close()
		return nil, fmt.Errorf("adding knowledge bases: %w", err)
	}
	if _, err := db.Exec(studySchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("adding flashcards: %w", err)
	}
	if _, err := db.Exec(cloudSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("adding cloud providers: %w", err)
	}
	return st, nil
}

// migrate adds columns that newer versions of CoffeeTalk need to databases made by older ones.
func (s *Store) migrate() error {
	add := []struct{ table, column, def string }{
		{"messages", "parts", "TEXT NOT NULL DEFAULT '[]'"},
		// Encrypted accounts (vault.go).
		{"users", "key_pw", "TEXT NOT NULL DEFAULT ''"},
		{"users", "pub_key", "TEXT NOT NULL DEFAULT ''"},
		{"users", "priv_key", "TEXT NOT NULL DEFAULT ''"},
		{"sessions", "vault", "TEXT NOT NULL DEFAULT ''"},
		{"api_keys", "vault", "TEXT NOT NULL DEFAULT ''"},
		// API key permissions and use (users.go).
		{"api_keys", "scope", "TEXT NOT NULL DEFAULT 'full'"},
		{"api_keys", "expires_at", "INTEGER NOT NULL DEFAULT 0"},
		{"api_keys", "last_ip", "TEXT NOT NULL DEFAULT ''"},
		{"api_keys", "last_client", "TEXT NOT NULL DEFAULT ''"},
		{"api_keys", "uses", "INTEGER NOT NULL DEFAULT 0"},
		// Projects and temporary chats (projects.go).
		{"chats", "project_id", "TEXT NOT NULL DEFAULT ''"},
		{"chats", "temporary", "INTEGER NOT NULL DEFAULT 0"},
		// Chats that scheduled tasks made (tasks.go).
		{"chats", "task_id", "TEXT NOT NULL DEFAULT ''"},
		{"chats", "unread", "INTEGER NOT NULL DEFAULT 0"},
		// How full the conversation is, and why a reply ends part-way (chats.go).
		{"messages", "ctx_used", "INTEGER NOT NULL DEFAULT 0"},
		{"messages", "ctx_size", "INTEGER NOT NULL DEFAULT 0"},
		{"messages", "cut", "TEXT NOT NULL DEFAULT ''"},
		// Two-step sign-in (twostep.go).
		{"users", "totp_secret", "TEXT NOT NULL DEFAULT ''"},
		{"users", "totp_on", "INTEGER NOT NULL DEFAULT 0"},
		{"users", "totp_step", "INTEGER NOT NULL DEFAULT 0"},
		// Whether someone turned memory off (memories.go).
		{"users", "memory_off", "INTEGER NOT NULL DEFAULT 0"},
	}
	for _, a := range add {
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, a.table, a.column).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := s.DB.Exec(`ALTER TABLE ` + a.table + ` ADD COLUMN ` + a.column + ` ` + a.def); err != nil {
				return err
			}
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// NewID returns a random 16-character ID.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func now() int64 { return time.Now().Unix() }

// GetSetting reads a global setting, returning def when unset.
func (s *Store) GetSetting(key, def string) string {
	var v string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

// SetSetting writes a global setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// AllSettings returns every global setting.
func (s *Store) AllSettings() map[string]string {
	out := map[string]string{}
	rows, err := s.DB.Query(`SELECT key,value FROM settings`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			out[k] = v
		}
	}
	return out
}
