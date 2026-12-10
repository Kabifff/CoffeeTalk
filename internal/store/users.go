// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// User is an account.
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
	Disabled    bool   `json:"disabled"`
	Color       string `json:"color"`
	CreatedAt   int64  `json:"createdAt"`
	TwoStep     bool   `json:"twoStep"` // signs in with a code from an authenticator app too
	PwHash      string `json:"-"`
}

const userCols = `id,username,display_name,is_admin,disabled,color,created_at,totp_on,pw_hash`

func scanUser(r interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	err := r.Scan(&u.ID, &u.Username, &u.DisplayName, &u.IsAdmin, &u.Disabled, &u.Color, &u.CreatedAt, &u.TwoStep, &u.PwHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// CountUsers returns how many accounts exist.
func (s *Store) CountUsers() int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n
}

// CreateUser adds an account. The password must already be hashed.
func (s *Store) CreateUser(username, displayName, pwHash string, admin bool, color string) (*User, error) {
	username = strings.TrimSpace(username)
	if displayName == "" {
		displayName = username
	}
	res, err := s.DB.Exec(`INSERT INTO users(username,display_name,pw_hash,is_admin,color,created_at) VALUES(?,?,?,?,?,?)`,
		username, displayName, pwHash, admin, color, now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, errors.New("that username is taken")
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.UserByID(id)
}

// UserByID looks up an account.
func (s *Store) UserByID(id int64) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
}

// UserByName looks up an account by username (case-insensitive).
func (s *Store) UserByName(name string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE username=?`, strings.TrimSpace(name)))
}

// ListUsers returns every account.
func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.DB.Query(`SELECT ` + userCols + ` FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

// UpdateUser changes profile and admin fields.
func (s *Store) UpdateUser(u *User) error {
	_, err := s.DB.Exec(`UPDATE users SET display_name=?,is_admin=?,disabled=?,color=? WHERE id=?`,
		u.DisplayName, u.IsAdmin, u.Disabled, u.Color, u.ID)
	return err
}

// SetPassword replaces a password hash and signs the user out everywhere else.
func (s *Store) SetPassword(id int64, pwHash string) error {
	_, err := s.DB.Exec(`UPDATE users SET pw_hash=? WHERE id=?`, pwHash, id)
	return err
}

// DeleteUser removes an account and everything it owns.
func (s *Store) DeleteUser(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

// CountAdmins returns how many enabled admins exist.
func (s *Store) CountAdmins() int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE is_admin=1 AND disabled=0`).Scan(&n)
	return n
}

// --- sessions and API keys ---

// Session is a signed-in device.
type Session struct {
	TokenHash string `json:"-"`
	ID        string `json:"id"` // first 12 chars of the hash, safe to show
	Label     string `json:"label"`
	CreatedAt int64  `json:"createdAt"`
	LastSeen  int64  `json:"lastSeen"`
	Current   bool   `json:"current"`
}

// CreateSession stores a hashed session token.
func (s *Store) CreateSession(tokenHash string, userID int64, label string, ttl time.Duration) error {
	t := now()
	_, err := s.DB.Exec(`INSERT INTO sessions(token_hash,user_id,label,created_at,last_seen,expires_at) VALUES(?,?,?,?,?,?)`,
		tokenHash, userID, label, t, t, t+int64(ttl.Seconds()))
	return err
}

// SessionDays is how long a signed-in device stays signed in without being used.
const SessionDays = 60

// SessionUser returns the user for a session token hash, refreshing last-seen.
func (s *Store) SessionUser(tokenHash string) (*User, error) {
	var uid, exp, seen int64
	err := s.DB.QueryRow(`SELECT user_id,expires_at,last_seen FROM sessions WHERE token_hash=?`, tokenHash).Scan(&uid, &exp, &seen)
	if err != nil {
		return nil, ErrNotFound
	}
	t := now()
	if exp < t {
		_, _ = s.DB.Exec(`DELETE FROM sessions WHERE token_hash=?`, tokenHash)
		return nil, ErrNotFound
	}
	if t-seen > 300 {
		// A device that keeps being used stays signed in: each use pushes the end back to
		// SessionDays from now (a linked phone shouldn't need its password again every two months).
		_, _ = s.DB.Exec(`UPDATE sessions SET last_seen=?, expires_at=MAX(expires_at, ?) WHERE token_hash=?`, t, t+SessionDays*86400, tokenHash)
	}
	return s.UserByID(uid)
}

// DeleteSession signs out one device.
func (s *Store) DeleteSession(tokenHash string) {
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE token_hash=?`, tokenHash)
}

// ListSessions lists a user's signed-in devices.
func (s *Store) ListSessions(userID int64, currentHash string) ([]Session, error) {
	rows, err := s.DB.Query(`SELECT token_hash,label,created_at,last_seen FROM sessions WHERE user_id=? AND expires_at>? ORDER BY last_seen DESC`, userID, now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var x Session
		if err := rows.Scan(&x.TokenHash, &x.Label, &x.CreatedAt, &x.LastSeen); err != nil {
			return nil, err
		}
		x.ID = x.TokenHash[:12]
		x.Current = x.TokenHash == currentHash
		out = append(out, x)
	}
	return out, rows.Err()
}

// DeleteSessionByPrefix signs out a device by the short ID shown in the list.
func (s *Store) DeleteSessionByPrefix(userID int64, prefix string) error {
	if len(prefix) < 12 {
		return ErrNotFound
	}
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE user_id=? AND substr(token_hash,1,12)=?`, userID, prefix[:12])
	return err
}

// DeleteUserSessions signs a user out everywhere, except the given session.
func (s *Store) DeleteUserSessions(userID int64, keepHash string) {
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, userID, keepHash)
}

// APIKey is a personal key for other programs (OpenAI-compatible tools, Claude Code, scripts).
type APIKey struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	CreatedAt int64  `json:"createdAt"`
	LastUsed  int64  `json:"lastUsed"`
}

// CreateAPIKey stores a hashed key.
func (s *Store) CreateAPIKey(userID int64, name, prefix, keyHash string) (*APIKey, error) {
	res, err := s.DB.Exec(`INSERT INTO api_keys(user_id,name,prefix,key_hash,created_at) VALUES(?,?,?,?,?)`, userID, name, prefix, keyHash, now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &APIKey{ID: id, Name: name, Prefix: prefix, CreatedAt: now()}, nil
}

// APIKeyUser finds the owner of a key hash.
func (s *Store) APIKeyUser(keyHash string) (*User, error) {
	var uid, id int64
	if err := s.DB.QueryRow(`SELECT id,user_id FROM api_keys WHERE key_hash=?`, keyHash).Scan(&id, &uid); err != nil {
		return nil, ErrNotFound
	}
	_, _ = s.DB.Exec(`UPDATE api_keys SET last_used=? WHERE id=?`, now(), id)
	return s.UserByID(uid)
}

// ListAPIKeys lists a user's keys.
func (s *Store) ListAPIKeys(userID int64) ([]APIKey, error) {
	rows, err := s.DB.Query(`SELECT id,name,prefix,created_at,last_used FROM api_keys WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.CreatedAt, &k.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteAPIKey removes one of the user's keys.
func (s *Store) DeleteAPIKey(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM api_keys WHERE id=? AND user_id=?`, id, userID)
	return err
}
