// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Encrypted accounts. Everyone's chats are stored encrypted, so the database file on its own (a
// copied file, a backup, a stolen drive) shows nobody's conversations, not even to an admin.
//
//   - Each person has a random account key. It's kept only in wrapped form: once locked with their
//     password, and once with each signed-in device's token or API key. Wrapping keys never touch
//     the disk; they come from what the person or device presents.
//   - Each person also has a key pair. The private half is locked with the account key; the public
//     half lets others hand them a chat key without being able to read anything themselves.
//   - Each chat has its own random key, locked separately for everyone who may read the chat (owner,
//     the people it's shared with, the people the owner shares their history with). Sharing a chat
//     hands the reader a copy of its key; nothing is re-encrypted.
//   - Titles, instructions, messages, thinking, pictures and tool calls are encrypted with the chat's
//     key (assistants and opening cards with the owner's account key). Names, times and models aren't.
//
// Keys are opened in memory when someone signs in with their password or a signed-in device makes
// a request, and stay there until CoffeeTalk closes, so replies can still be saved when the device
// that asked has gone away. A forgotten password can't be recovered: an admin can set a new one,
// but chats nobody else can open are lost.

// ErrLocked means a chat is encrypted and nobody who can open it has signed in since CoffeeTalk started.
var ErrLocked = errors.New("this chat is locked: its owner needs to sign in once so CoffeeTalk can open it")

// Shown in place of text that can't be opened yet.
const (
	LockedTitle = "🔒 Locked chat"
	LockedText  = "🔒 Locked. CoffeeTalk can open this once its owner signs in with their password."
)

const encPrefix = "kpe1:"

// keyring holds opened keys in memory only.
type keyring struct {
	mu    sync.RWMutex
	users map[int64]*userKeys
	chats map[string][]byte
}

type userKeys struct {
	account []byte
	private *ecdh.PrivateKey
}

func (k *keyring) user(id int64) *userKeys {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.users[id]
}

func (k *keyring) chat(id string) []byte {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.chats[id]
}

func (k *keyring) setChat(id string, key []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.chats == nil {
		k.chats = map[string][]byte{}
	}
	k.chats[id] = key
}

func (k *keyring) setUser(id int64, u *userKeys) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.users == nil {
		k.users = map[int64]*userKeys{}
	}
	k.users[id] = u
}

func (k *keyring) forget(id int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.users, id)
}

// --- primitives ---

func randomKey() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func seal(key, plain []byte, aad string) []byte {
	block, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(block)
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return g.Seal(nonce, nonce, plain, []byte(aad))
}

func open(key, box []byte, aad string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(box) < g.NonceSize() {
		return nil, errors.New("too short")
	}
	return g.Open(nil, box[:g.NonceSize()], box[g.NonceSize():], []byte(aad))
}

// derive makes a key from a secret that is already random (a token, an exchanged secret).
func derive(secret []byte, salt []byte, info string) []byte {
	k, err := hkdf.Key(sha256.New, secret, salt, info, 32)
	if err != nil {
		panic(err)
	}
	return k
}

// Password wrapping uses Argon2id like the password check, with its own salt.
const (
	vaultArgonTime   = 2
	vaultArgonMemory = 19 * 1024
)

func passwordKey(pw string, salt []byte) []byte {
	return argon2.IDKey([]byte(pw), salt, vaultArgonTime, vaultArgonMemory, 1, 32)
}

func b64(b []byte) string { return base64.RawStdEncoding.EncodeToString(b) }

func unb64(s string) ([]byte, error) { return base64.RawStdEncoding.DecodeString(s) }

// wrapWithPassword returns "salt$box".
func wrapWithPassword(account []byte, pw string) string {
	salt := randomKey()[:16]
	return b64(salt) + "$" + b64(seal(passwordKey(pw, salt), account, "account"))
}

func unwrapWithPassword(wrapped, pw string) ([]byte, error) {
	salt64, box64, ok := strings.Cut(wrapped, "$")
	if !ok {
		return nil, errors.New("bad wrapped key")
	}
	salt, err := unb64(salt64)
	if err != nil {
		return nil, err
	}
	box, err := unb64(box64)
	if err != nil {
		return nil, err
	}
	return open(passwordKey(pw, salt), box, "account")
}

// Device tokens and API keys are 256-bit random secrets, so a key derivation is enough.
func wrapWithToken(account []byte, tok string) string {
	return b64(seal(derive([]byte(tok), nil, "kaffeprat device key"), account, "account"))
}

func unwrapWithToken(wrapped, tok string) ([]byte, error) {
	box, err := unb64(wrapped)
	if err != nil {
		return nil, err
	}
	return open(derive([]byte(tok), nil, "kaffeprat device key"), box, "account")
}

// sealTo locks a chat key so only the holder of pub's private key can open it.
func sealTo(pub *ecdh.PublicKey, chatKey []byte) (string, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	shared, err := eph.ECDH(pub)
	if err != nil {
		return "", err
	}
	epub := eph.PublicKey().Bytes()
	k := derive(shared, append(append([]byte{}, epub...), pub.Bytes()...), "kaffeprat chat key")
	return b64(append(epub, seal(k, chatKey, "chat key")...)), nil
}

func openSealed(priv *ecdh.PrivateKey, sealed string) ([]byte, error) {
	raw, err := unb64(sealed)
	if err != nil {
		return nil, err
	}
	if len(raw) < 32 {
		return nil, errors.New("too short")
	}
	epub, err := ecdh.X25519().NewPublicKey(raw[:32])
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(epub)
	if err != nil {
		return nil, err
	}
	k := derive(shared, append(append([]byte{}, raw[:32]...), priv.PublicKey().Bytes()...), "kaffeprat chat key")
	return open(k, raw[32:], "chat key")
}

// encryptText returns a stored form of s, locked with key. Empty text stays empty.
func encryptText(key []byte, s, aad string) string {
	if s == "" || key == nil {
		return s
	}
	return encPrefix + b64(seal(key, []byte(s), aad))
}

// decryptText opens a stored value. Text saved before encryption is returned as it is.
func decryptText(key []byte, s, aad string) (string, bool) {
	if !strings.HasPrefix(s, encPrefix) {
		return s, true
	}
	if key == nil {
		return "", false
	}
	box, err := unb64(s[len(encPrefix):])
	if err != nil {
		return "", false
	}
	p, err := open(key, box, aad)
	if err != nil {
		return "", false
	}
	return string(p), true
}

func isEncrypted(s string) bool { return strings.HasPrefix(s, encPrefix) }

// --- accounts ---

// SetUpKeys gives an account its keys, locked with its password. An account that already has
// keys keeps them.
func (s *Store) SetUpKeys(userID int64, pw string) error {
	var have string
	if err := s.DB.QueryRow(`SELECT key_pw FROM users WHERE id=?`, userID).Scan(&have); err != nil {
		return err
	}
	if have != "" {
		return nil
	}
	if _, err := s.newKeys(userID, pw); err != nil && !errors.Is(err, errKeysExist) {
		return err
	}
	return nil
}

// errKeysExist means another sign-in set up the account's keys first.
var errKeysExist = errors.New("this account already has keys")

// execer is the database or a transaction on it.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func (s *Store) newKeys(userID int64, pw string) (*userKeys, error) {
	return newKeysIn(s.DB, userID, pw)
}

func newKeysIn(db execer, userID int64, pw string) (*userKeys, error) {
	account := randomKey()
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	// Only if the account has no keys yet: two first sign-ins at once must not make two sets.
	res, err := db.Exec(`UPDATE users SET key_pw=?,pub_key=?,priv_key=? WHERE id=? AND key_pw=''`,
		wrapWithPassword(account, pw), b64(priv.PublicKey().Bytes()), b64(seal(account, priv.Bytes(), "private key")), userID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errKeysExist
	}
	return &userKeys{account: account, private: priv}, nil
}

// UnlockWithPassword opens an account's keys with its password (checked already), setting
// them up on the first sign-in after encryption arrived.
func (s *Store) UnlockWithPassword(userID int64, pw string) error {
	var wrapped string
	if err := s.DB.QueryRow(`SELECT key_pw FROM users WHERE id=?`, userID).Scan(&wrapped); err != nil {
		return err
	}
	if wrapped == "" {
		uk, err := s.newKeys(userID, pw)
		if err == nil {
			return s.unlocked(userID, uk)
		}
		if !errors.Is(err, errKeysExist) {
			return err
		}
		// Another sign-in made them a moment ago: open those instead.
		if err := s.DB.QueryRow(`SELECT key_pw FROM users WHERE id=?`, userID).Scan(&wrapped); err != nil {
			return err
		}
	}
	if s.keys.user(userID) != nil {
		return nil
	}
	account, err := unwrapWithPassword(wrapped, pw)
	if err != nil {
		return err
	}
	return s.unlock(userID, account)
}

// UnlockWithSession opens an account's keys with a signed-in device's token. A device signed
// in before encryption (or while the keys weren't open) gets its own wrapped copy as soon as
// the keys are open.
func (s *Store) UnlockWithSession(userID int64, tokenHash, tok string) {
	s.unlockWithToken(userID, `sessions`, `token_hash`, tokenHash, tok)
}

// UnlockWithAPIKey is UnlockWithSession for API keys and watch keys.
func (s *Store) UnlockWithAPIKey(userID int64, keyHash, tok string) {
	s.unlockWithToken(userID, `api_keys`, `key_hash`, keyHash, tok)
}

func (s *Store) unlockWithToken(userID int64, table, col, hash, tok string) {
	var wrapped string
	if err := s.DB.QueryRow(`SELECT vault FROM `+table+` WHERE `+col+`=? AND user_id=?`, hash, userID).Scan(&wrapped); err != nil {
		return
	}
	if uk := s.keys.user(userID); uk != nil {
		if wrapped == "" {
			_, _ = s.DB.Exec(`UPDATE `+table+` SET vault=? WHERE `+col+`=?`, wrapWithToken(uk.account, tok), hash)
		}
		return
	}
	if wrapped == "" {
		return
	}
	if account, err := unwrapWithToken(wrapped, tok); err == nil {
		_ = s.unlock(userID, account)
	}
}

func (s *Store) unlock(userID int64, account []byte) error {
	var privEnc string
	if err := s.DB.QueryRow(`SELECT priv_key FROM users WHERE id=?`, userID).Scan(&privEnc); err != nil {
		return err
	}
	box, err := unb64(privEnc)
	if err != nil {
		return err
	}
	raw, err := open(account, box, "private key")
	if err != nil {
		return err
	}
	priv, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return err
	}
	return s.unlocked(userID, &userKeys{account: account, private: priv})
}

// unlocked remembers an account's keys, opens every chat key it holds, encrypts what it owns
// that was saved before encryption, and hands chat keys to readers who don't have them yet.
func (s *Store) unlocked(userID int64, uk *userKeys) error {
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	s.keys.setUser(userID, uk)
	rows, err := s.DB.Query(`SELECT chat_id,sealed FROM chat_keys WHERE user_id=?`, userID)
	if err != nil {
		return err
	}
	type kv struct{ id, sealed string }
	var list []kv
	for rows.Next() {
		var x kv
		if rows.Scan(&x.id, &x.sealed) == nil {
			list = append(list, x)
		}
	}
	rows.Close()
	for _, x := range list {
		if s.keys.chat(x.id) != nil {
			continue
		}
		if k, err := openSealed(uk.private, x.sealed); err == nil {
			s.keys.setChat(x.id, k)
		}
	}
	if err := s.encryptOwned(userID); err != nil {
		return err
	}
	if err := s.encryptAssistants(userID, uk.account); err != nil {
		return err
	}
	if err := s.encryptCards(userID, uk.account); err != nil {
		return err
	}
	ids := make([]string, 0, len(list))
	for _, x := range list {
		ids = append(ids, x.id)
	}
	s.handOutKeys(ids)
	return nil
}

// encryptOwned gives each of the user's chats saved before encryption a key, and encrypts it.
func (s *Store) encryptOwned(userID int64) error {
	rows, err := s.DB.Query(`SELECT id FROM chats c WHERE owner_id=? AND NOT EXISTS(SELECT 1 FROM chat_keys k WHERE k.chat_id=c.id)`, userID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if err := s.encryptChat(id, userID); err != nil {
			return err
		}
	}
	s.handOutKeys(ids)
	return nil
}

func (s *Store) encryptChat(chatID string, ownerID int64) error {
	key := randomKey()
	pub, err := s.publicKey(ownerID)
	if err != nil {
		return err
	}
	sealed, err := sealTo(pub, key)
	if err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var title, prompt string
	if err := tx.QueryRow(`SELECT title,system_prompt FROM chats WHERE id=?`, chatID).Scan(&title, &prompt); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE chats SET title=?,system_prompt=? WHERE id=?`,
		encryptText(key, title, chatID+"/title"), encryptText(key, prompt, chatID+"/prompt"), chatID); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT id,content,reasoning,images,parts FROM messages WHERE chat_id=?`, chatID)
	if err != nil {
		return err
	}
	type msg struct {
		id                          int64
		content, reason, imgs, part string
	}
	var msgs []msg
	for rows.Next() {
		var m msg
		if err := rows.Scan(&m.id, &m.content, &m.reason, &m.imgs, &m.part); err != nil {
			rows.Close()
			return err
		}
		msgs = append(msgs, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err // some would be left as they are, in a chat that counts as encrypted
	}
	for _, m := range msgs {
		c, r, i, p := encryptMessage(key, chatID, m.content, m.reason, m.imgs, m.part)
		if _, err := tx.Exec(`UPDATE messages SET content=?,reasoning=?,images=?,parts=? WHERE id=?`, c, r, i, p, m.id); err != nil {
			return err
		}
	}
	if err := encryptFiles(tx, key, chatID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO chat_keys(chat_id,user_id,sealed) VALUES(?,?,?)`, chatID, ownerID, sealed); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.keys.setChat(chatID, key)
	return nil
}

func encryptMessage(key []byte, chatID, content, reasoning, imgs, parts string) (string, string, string, string) {
	if imgs == "[]" {
		imgs = ""
	}
	if parts == "[]" {
		parts = ""
	}
	c := encryptText(key, content, chatID+"/content")
	r := encryptText(key, reasoning, chatID+"/reasoning")
	i := encryptText(key, imgs, chatID+"/images")
	p := encryptText(key, parts, chatID+"/parts")
	if i == "" {
		i = "[]"
	}
	if p == "" {
		p = "[]"
	}
	return c, r, i, p
}

func (s *Store) publicKey(userID int64) (*ecdh.PublicKey, error) {
	var pub64 string
	if err := s.DB.QueryRow(`SELECT pub_key FROM users WHERE id=?`, userID).Scan(&pub64); err != nil {
		return nil, err
	}
	if pub64 == "" {
		return nil, errNoKeys
	}
	raw, err := unb64(pub64)
	if err != nil {
		return nil, err
	}
	return ecdh.X25519().NewPublicKey(raw)
}

var errNoKeys = errors.New("no keys yet")

// handOutKeys makes sure everyone who may read these chats holds their key, as far as the keys
// are open. People without keys yet get theirs when they first sign in after that.
func (s *Store) handOutKeys(chatIDs []string) {
	for _, id := range chatIDs {
		key := s.keys.chat(id)
		if key == nil {
			continue
		}
		readers, err := s.ChatReaders(id)
		if err != nil {
			continue
		}
		for _, uid := range readers {
			var n int
			_ = s.DB.QueryRow(`SELECT COUNT(*) FROM chat_keys WHERE chat_id=? AND user_id=?`, id, uid).Scan(&n)
			if n > 0 {
				continue
			}
			pub, err := s.publicKey(uid)
			if err != nil {
				continue
			}
			if sealed, err := sealTo(pub, key); err == nil {
				_, _ = s.DB.Exec(`INSERT OR IGNORE INTO chat_keys(chat_id,user_id,sealed) VALUES(?,?,?)`, id, uid, sealed)
			}
		}
	}
}

// handOutOwnerKeys is handOutKeys for every chat ownerID owns (after sharing their history).
func (s *Store) handOutOwnerKeys(ownerID int64) {
	rows, err := s.DB.Query(`SELECT id FROM chats WHERE owner_id=?`, ownerID)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	s.handOutKeys(ids)
}

// newChatKey makes the key for a new chat, and its copy locked for the owner. Without the owner's
// keys open (only in tests and on databases from before encryption) it returns nil, and the chat is
// saved unencrypted and encrypted at the owner's next sign-in.
func (s *Store) newChatKey(ownerID int64) ([]byte, string) {
	if s.keys.user(ownerID) == nil {
		return nil, ""
	}
	pub, err := s.publicKey(ownerID)
	if err != nil {
		return nil, ""
	}
	key := randomKey()
	sealed, err := sealTo(pub, key)
	if err != nil {
		return nil, ""
	}
	return key, sealed
}

// chatKey returns the key to save a chat's text with: nil for a chat that isn't encrypted (yet),
// ErrLocked when it is but its key isn't open.
func (s *Store) chatKey(chatID string) ([]byte, error) {
	if k := s.keys.chat(chatID); k != nil {
		return k, nil
	}
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM chat_keys WHERE chat_id=?`, chatID).Scan(&n)
	if n > 0 {
		return nil, ErrLocked
	}
	return nil, nil
}

// ChangePassword locks the account key with a new password. The keys must be open (the old
// password was just checked, or the person is signed in).
func (s *Store) ChangePassword(userID int64, pwHash, newPw string) error {
	uk := s.keys.user(userID)
	if uk == nil {
		var have string
		_ = s.DB.QueryRow(`SELECT key_pw FROM users WHERE id=?`, userID).Scan(&have)
		if have != "" {
			return ErrLocked
		}
		_, err := s.DB.Exec(`UPDATE users SET pw_hash=? WHERE id=?`, pwHash, userID)
		return err
	}
	_, err := s.DB.Exec(`UPDATE users SET pw_hash=?,key_pw=? WHERE id=?`, pwHash, wrapWithPassword(uk.account, newPw), userID)
	return err
}

// ChatsLostOnReset counts the chats a password reset would remove when the person's keys aren't
// open: encrypted chats nobody else can open.
func (s *Store) ChatsLostOnReset(userID int64) int {
	if s.keys.user(userID) != nil {
		return 0
	}
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM chats WHERE owner_id=:uid AND EXISTS(SELECT 1 FROM chat_keys k WHERE k.chat_id=chats.id)
AND NOT EXISTS(SELECT 1 FROM chat_keys k WHERE k.chat_id=chats.id AND k.user_id<>:uid)`, sql.Named("uid", userID)).Scan(&n)
	return n
}

// ResetPassword is an admin setting a new password for someone. If that person's keys are open
// (they've used CoffeeTalk since it started), nothing is lost. Otherwise they get new keys:
// chats someone else can still open come back to them the next time that person signs in, and
// the rest, along with their assistants' instructions, projects, knowledge bases, memories, scheduled tasks and
// audio, can't be opened again and are removed. All of it happens, or none of it.
// It returns how many chats were removed.
func (s *Store) ResetPassword(userID int64, pwHash, newPw string) (int, error) {
	if uk := s.keys.user(userID); uk != nil {
		_, err := s.DB.Exec(`UPDATE users SET pw_hash=?,key_pw=? WHERE id=?`, pwHash, wrapWithPassword(uk.account, newPw), userID)
		return 0, err
	}
	var have string
	_ = s.DB.QueryRow(`SELECT key_pw FROM users WHERE id=?`, userID).Scan(&have)
	if have == "" {
		_, err := s.DB.Exec(`UPDATE users SET pw_hash=? WHERE id=?`, pwHash, userID)
		return 0, err
	}
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Chats only this person could open are gone for good.
	res, err := tx.Exec(`DELETE FROM chats WHERE owner_id=:uid AND EXISTS(SELECT 1 FROM chat_keys k WHERE k.chat_id=chats.id)
AND NOT EXISTS(SELECT 1 FROM chat_keys k WHERE k.chat_id=chats.id AND k.user_id<>:uid)`, sql.Named("uid", userID))
	if err != nil {
		return 0, err
	}
	removed, _ := res.RowsAffected()
	for _, q := range []string{
		`DELETE FROM chat_keys WHERE user_id=?`,
		`DELETE FROM assistants WHERE owner_id=? AND instructions LIKE 'kpe1:%'`,
		`DELETE FROM cards WHERE user_id=? AND data LIKE 'kpe1:%'`,
		`DELETE FROM knowledge WHERE owner_id=? AND name LIKE 'kpe1:%'`,
		`DELETE FROM projects WHERE owner_id=? AND name LIKE 'kpe1:%'`,
		`DELETE FROM memories WHERE owner_id=?`,
		`DELETE FROM scheduled_tasks WHERE owner_id=?`,
		`DELETE FROM study_decks WHERE owner_id=?`,
		`DELETE FROM audio WHERE owner_id=?`,
		`DELETE FROM cloud_config WHERE user_id=? AND data LIKE 'kpe1:%'`,
		`UPDATE chats SET project_id='' WHERE owner_id=? AND project_id<>'' AND project_id NOT IN (SELECT id FROM projects)`,
		`UPDATE sessions SET vault='' WHERE user_id=?`,
		`UPDATE api_keys SET vault='' WHERE user_id=?`,
	} {
		if _, err := tx.Exec(q, userID); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(`UPDATE users SET pw_hash=?,key_pw='' WHERE id=?`, pwHash, userID); err != nil {
		return 0, err
	}
	if _, err := newKeysIn(tx, userID, newPw); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.keys.forget(userID)
	return int(removed), nil
}

// assistantKey is the key for a person's assistants, from their account key.
func assistantKey(account []byte) []byte {
	return derive(account, nil, "kaffeprat assistants")
}

func (s *Store) accountAssistantKey(userID int64) []byte {
	if uk := s.keys.user(userID); uk != nil {
		return assistantKey(uk.account)
	}
	return nil
}

func (s *Store) encryptAssistants(userID int64, account []byte) error {
	key := assistantKey(account)
	rows, err := s.DB.Query(`SELECT id,instructions FROM assistants WHERE owner_id=? AND instructions<>'' AND instructions NOT LIKE 'kpe1:%'`, userID)
	if err != nil {
		return err
	}
	type kv struct{ id, text string }
	var list []kv
	for rows.Next() {
		var x kv
		if rows.Scan(&x.id, &x.text) == nil {
			list = append(list, x)
		}
	}
	rows.Close()
	for _, x := range list {
		if _, err := s.DB.Exec(`UPDATE assistants SET instructions=? WHERE id=?`, encryptText(key, x.text, x.id+"/instructions"), x.id); err != nil {
			return err
		}
	}
	return nil
}

// HasKeys reports whether an account's keys are open right now.
func (s *Store) HasKeys(userID int64) bool { return s.keys.user(userID) != nil }
