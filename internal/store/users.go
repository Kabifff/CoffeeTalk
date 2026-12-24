// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"errors"
	"log"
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

// CountUsers returns how many accounts exist. If the database can't be read just now it says 1:
// 0 means CoffeeTalk hasn't been set up, which would let someone make themselves its admin.
func (s *Store) CountUsers() int {
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		log.Println("counting accounts:", err)
		return 1
	}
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

// UpdateProfile changes only what people may change about themselves, so saving it can't undo an
// admin turning the account off at the same moment.
func (s *Store) UpdateProfile(u *User) error {
	_, err := s.DB.Exec(`UPDATE users SET display_name=?,color=? WHERE id=?`, u.DisplayName, u.Color, u.ID)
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

// APIKey is a personal key for other programs (OpenAI-compatible tools, Claude Code, scripts, the
// watch). Its scope says what it may do (see the Scope constants); a key past ExpiresAt stops working.
type APIKey struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Prefix     string `json:"prefix"`
	Scope      string `json:"scope"`
	ExpiresAt  int64  `json:"expiresAt"` // 0: never
	CreatedAt  int64  `json:"createdAt"`
	LastUsed   int64  `json:"lastUsed"`
	LastIP     string `json:"lastIP"`
	LastClient string `json:"lastClient"`
	Uses       int64  `json:"uses"`
	UserID     int64  `json:"-"`
}

// What an API key may do.
const (
	ScopeModels = "models" // only the OpenAI-, Anthropic- and Ollama-style model APIs
	ScopeRead   = "read"   // the model APIs, and reading everything else the account can see
	ScopeFull   = "full"   // everything the account can do, except managing its own security
)

// ValidScope reports whether s is one of the scopes.
func ValidScope(s string) bool { return s == ScopeModels || s == ScopeRead || s == ScopeFull }

// CreateAPIKey stores a hashed key.
func (s *Store) CreateAPIKey(userID int64, name, prefix, keyHash string) (*APIKey, error) {
	return s.CreateScopedAPIKey(userID, name, prefix, keyHash, ScopeFull, 0)
}

// CreateScopedAPIKey stores a hashed key that may do only what scope allows, until expiresAt (0: always).
func (s *Store) CreateScopedAPIKey(userID int64, name, prefix, keyHash, scope string, expiresAt int64) (*APIKey, error) {
	if !ValidScope(scope) {
		scope = ScopeModels
	}
	t := now()
	res, err := s.DB.Exec(`INSERT INTO api_keys(user_id,name,prefix,key_hash,created_at,scope,expires_at) VALUES(?,?,?,?,?,?,?)`,
		userID, name, prefix, keyHash, t, scope, expiresAt)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &APIKey{ID: id, Name: name, Prefix: prefix, Scope: scope, ExpiresAt: expiresAt, CreatedAt: t, UserID: userID}, nil
}

const apiKeyCols = `id,user_id,name,prefix,scope,expires_at,created_at,last_used,last_ip,last_client,uses`

func scanAPIKey(r interface{ Scan(...any) error }) (*APIKey, error) {
	var k APIKey
	err := r.Scan(&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.Scope, &k.ExpiresAt, &k.CreatedAt, &k.LastUsed, &k.LastIP, &k.LastClient, &k.Uses)
	return &k, err
}

// APIKeyByHash finds a key that still works (not expired).
func (s *Store) APIKeyByHash(keyHash string) (*APIKey, error) {
	k, err := scanAPIKey(s.DB.QueryRow(`SELECT `+apiKeyCols+` FROM api_keys WHERE key_hash=?`, keyHash))
	if err != nil {
		return nil, ErrNotFound
	}
	if k.ExpiresAt > 0 && now() >= k.ExpiresAt {
		return nil, ErrNotFound
	}
	return k, nil
}

// TouchAPIKey records a use of a key: when, from which address and which program.
func (s *Store) TouchAPIKey(id int64, ip, client string) {
	if len(client) > 120 {
		client = client[:120]
	}
	_, _ = s.DB.Exec(`UPDATE api_keys SET last_used=?,last_ip=?,last_client=?,uses=uses+1 WHERE id=?`, now(), ip, client, id)
}

// ListAPIKeys lists a user's keys.
func (s *Store) ListAPIKeys(userID int64) ([]APIKey, error) {
	rows, err := s.DB.Query(`SELECT `+apiKeyCols+` FROM api_keys WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *k)
	}
	return out, rows.Err()
}

// UpdateAPIKey renames a key and changes what it may do and when it stops working.
func (s *Store) UpdateAPIKey(userID, id int64, name, scope string, expiresAt int64) error {
	if !ValidScope(scope) {
		return errors.New("unknown permission")
	}
	res, err := s.DB.Exec(`UPDATE api_keys SET name=?,scope=?,expires_at=? WHERE id=? AND user_id=?`, name, scope, expiresAt, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAPIKey removes one of the user's keys.
func (s *Store) DeleteAPIKey(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM api_keys WHERE id=? AND user_id=?`, id, userID)
	return err
}
