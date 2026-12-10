// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strings"
	"unicode"
)

// Two-step sign-in: an authenticator app's secret per account, and one-time recovery codes for
// when the phone is lost. Only hashes of the recovery codes are kept.

// TwoStep is an account's authenticator secret. On is false while it's being set up (the secret
// is saved, but sign-in doesn't ask for a code until the first code has been typed correctly).
type TwoStep struct {
	Secret   string
	On       bool
	LastStep int64 // the last code used, so a code can't be used twice
}

// GetTwoStep reads an account's authenticator settings.
func (s *Store) GetTwoStep(userID int64) (TwoStep, error) {
	var t TwoStep
	err := s.DB.QueryRow(`SELECT totp_secret,totp_on,totp_step FROM users WHERE id=?`, userID).Scan(&t.Secret, &t.On, &t.LastStep)
	return t, err
}

// StartTwoStep saves a new secret that isn't switched on yet. It doesn't touch one that is on.
func (s *Store) StartTwoStep(userID int64, secret string) error {
	_, err := s.DB.Exec(`UPDATE users SET totp_secret=?,totp_step=0 WHERE id=? AND totp_on=0`, secret, userID)
	return err
}

// UseTOTPStep records that the code for step was used, refusing (false) a step at or before the
// last one used. Two sign-ins racing with the same code can't both win.
func (s *Store) UseTOTPStep(userID, step int64) bool {
	res, err := s.DB.Exec(`UPDATE users SET totp_step=? WHERE id=? AND totp_step<?`, step, userID, step)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

// TurnOnTwoStep switches two-step sign-in on and replaces the recovery codes.
func (s *Store) TurnOnTwoStep(userID int64, recoveryCodes []string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET totp_on=1 WHERE id=? AND totp_secret<>''`, userID); err != nil {
		return err
	}
	if err := setRecoveryCodes(tx, userID, recoveryCodes); err != nil {
		return err
	}
	return tx.Commit()
}

// TurnOffTwoStep switches two-step sign-in off and forgets the secret and recovery codes.
func (s *Store) TurnOffTwoStep(userID int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET totp_on=0,totp_secret='',totp_step=0 WHERE id=?`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id=?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceRecoveryCodes swaps an account's recovery codes for new ones.
func (s *Store) ReplaceRecoveryCodes(userID int64, codes []string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := setRecoveryCodes(tx, userID, codes); err != nil {
		return err
	}
	return tx.Commit()
}

func setRecoveryCodes(tx *sql.Tx, userID int64, codes []string) error {
	if _, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id=?`, userID); err != nil {
		return err
	}
	for _, c := range codes {
		if _, err := tx.Exec(`INSERT INTO recovery_codes(user_id,code_hash) VALUES(?,?)`, userID, hashCode(c)); err != nil {
			return err
		}
	}
	return nil
}

// UseRecoveryCode spends a recovery code. False if it's wrong or used.
func (s *Store) UseRecoveryCode(userID int64, code string) bool {
	res, err := s.DB.Exec(`UPDATE recovery_codes SET used_at=? WHERE user_id=? AND code_hash=? AND used_at=0`, now(), userID, hashCode(code))
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

// RecoveryCodesLeft counts the unused recovery codes.
func (s *Store) RecoveryCodesLeft(userID int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM recovery_codes WHERE user_id=? AND used_at=0`, userID).Scan(&n)
	return n
}

// hashCode hashes a normalized recovery code. They're random (about 40 bits each), and wrong tries
// are limited, so a plain hash is enough.
func hashCode(code string) string {
	// The same code typed as "K7XM 3QPD" or "k7xm-3qpd" is the same code.
	code = strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return unicode.ToLower(r)
	}, strings.TrimSpace(code))
	h := sha256.Sum256([]byte("coffeetalk-recovery:" + code))
	return hex.EncodeToString(h[:])
}

// --- sign-in activity ---

// SignInEvent is one sign-in attempt. What is "password", "code", "recovery" or "blocked".
type SignInEvent struct {
	At       int64  `json:"at"`
	UserID   int64  `json:"userId"`
	Username string `json:"username"`
	IP       string `json:"ip"`
	OK       bool   `json:"ok"`
	What     string `json:"what"`
}

// signInKeep is how long sign-in activity is kept.
const signInKeep = 30 * 24 * 3600

// LogSignIn records a sign-in attempt and forgets ones older than 30 days.
func (s *Store) LogSignIn(e SignInEvent) {
	if e.At == 0 {
		e.At = now()
	}
	if len(e.Username) > 64 {
		e.Username = e.Username[:64]
	}
	_, _ = s.DB.Exec(`INSERT INTO signin_events(at,user_id,username,ip,ok,what) VALUES(?,?,?,?,?,?)`, e.At, e.UserID, e.Username, e.IP, e.OK, e.What)
	_, _ = s.DB.Exec(`DELETE FROM signin_events WHERE at<?`, now()-signInKeep)
}

// SignInEvents lists recent sign-in attempts, newest first: everyone's when userID is 0.
func (s *Store) SignInEvents(userID int64, limit int) ([]SignInEvent, error) {
	q := `SELECT at,user_id,username,ip,ok,what FROM signin_events`
	args := []any{}
	if userID != 0 {
		q += ` WHERE user_id=?`
		args = append(args, userID)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SignInEvent{}
	for rows.Next() {
		var e SignInEvent
		if err := rows.Scan(&e.At, &e.UserID, &e.Username, &e.IP, &e.OK, &e.What); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// FailedSignIns counts failed sign-in attempts since a time.
func (s *Store) FailedSignIns(since int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM signin_events WHERE ok=0 AND at>=?`, since).Scan(&n)
	return n
}
