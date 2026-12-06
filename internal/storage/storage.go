// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

// Package storage moves Kaffeprat's folders: the data folder (chats, accounts, models), the
// portable program folder, and the temporary files folder. Data is copied with progress while
// Kaffeprat keeps running, with a clean copy of the database made last; then the new place is
// remembered and Kaffeprat restarts. The old data stays until the person deletes it, so nothing is
// lost if anything goes wrong.
package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Status is what the settings page shows.
type Status struct {
	State string `json:"state"`          // idle, copying, done, error
	Step  string `json:"step,omitempty"` // what's happening, like "Copying your data"
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Error string `json:"error,omitempty"`
}

// Mover copies folders and keeps track of how far it has got.
type Mover struct {
	mu sync.Mutex
	st Status
}

// Begin starts a move made of one or more steps.
func (m *Mover) Begin() { m.set(func(s *Status) { *s = Status{State: "copying"} }) }

// SetStep says what the move is doing now.
func (m *Mover) SetStep(step, from, to string, total int64) {
	m.set(func(s *Status) { s.Step, s.From, s.To, s.Done, s.Total = step, from, to, 0, total })
}

// Progress reports how far the current step has got.
func (m *Mover) Progress(done, total int64) {
	m.set(func(s *Status) {
		s.Done = done
		if total > 0 {
			s.Total = total
		}
	})
}

// End finishes the move: "done" (a restart follows) or "error".
func (m *Mover) End(err error) {
	m.set(func(s *Status) {
		if err != nil {
			s.State, s.Error = "error", err.Error()
		} else {
			s.State, s.Done = "done", s.Total
		}
	})
}

func (m *Mover) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st.State == "" {
		m.st.State = "idle"
	}
	return m.st
}

func (m *Mover) set(fn func(*Status)) { m.mu.Lock(); fn(&m.st); m.mu.Unlock() }

// Busy reports whether a move is under way (or finished, with a restart coming).
func (m *Mover) Busy() bool { st := m.Status().State; return st == "copying" || st == "done" }

// skip lists what isn't copied: the database (copied cleanly at the end), its journal files,
// downloaded updates, temporary files and the crash file this run is writing to.
func skip(rel string) bool {
	rel = filepath.ToSlash(rel)
	switch {
	case rel == "kaffeprat.db", rel == "kaffeprat.db-wal", rel == "kaffeprat.db-shm", rel == "kaffeprat.db-journal",
		rel == "updates" || strings.HasPrefix(rel, "updates/"),
		rel == "temp" || strings.HasPrefix(rel, "temp/"),
		rel == "moved-from.txt",
		rel == "reports/last-crash.txt":
		return true
	}
	return false
}

// browserFile is part of the Windows window's browser profile (page settings, caches).
func browserFile(rel string) bool {
	return strings.HasPrefix(filepath.ToSlash(rel), "webview/")
}

// Size adds up a data folder.
func Size(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// Target checks a folder someone chose and returns where the data will actually go: the folder
// itself if it's empty or new, otherwise a "Kaffeprat" folder inside it.
func Target(from, chosen string) (string, error) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" || !filepath.IsAbs(chosen) {
		return "", errors.New("choose a full folder path, like D:\\Kaffeprat")
	}
	to := filepath.Clean(chosen)
	if entries, err := os.ReadDir(to); err == nil && len(entries) > 0 {
		if _, err := os.Stat(filepath.Join(to, "kaffeprat.db")); err == nil {
			return "", errors.New("that folder already has Kaffeprat data in it; choose an empty folder")
		}
		to = filepath.Join(to, "Kaffeprat")
		if _, err := os.Stat(filepath.Join(to, "kaffeprat.db")); err == nil {
			return "", errors.New("that folder already has Kaffeprat data in it; choose an empty folder")
		}
	}
	fromAbs, _ := filepath.Abs(from)
	if same(to, fromAbs) || inside(to, fromAbs) || inside(fromAbs, to) {
		return "", errors.New("choose a folder outside the current data folder")
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return "", fmt.Errorf("couldn't make that folder: %w", err)
	}
	test := filepath.Join(to, ".kaffeprat-write-test")
	if err := os.WriteFile(test, []byte("ok"), 0o644); err != nil {
		return "", errors.New("Kaffeprat can't write to that folder; choose one you own")
	}
	_ = os.Remove(test)
	return to, nil
}

func same(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

func inside(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// Copy is a move with one step: copying the data folder (see CopyData).
func (m *Mover) Copy(db *sql.DB, from, to string) error {
	m.Begin()
	err := m.CopyData(db, from, to)
	m.End(err)
	return err
}

// CopyData copies the data folder from → to, then makes a clean copy of the open database with
// VACUUM INTO. db is the open database. It reports progress through Status.
func (m *Mover) CopyData(db *sql.DB, from, to string) error {
	m.SetStep("Copying your data", from, to, 0)
	var total int64
	_ = filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(from, p)
		if err == nil && !d.IsDir() && !skip(rel) {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	dbSize := Size(filepath.Join(from, "kaffeprat.db"))
	if free, err := FreeSpace(to); err == nil && free < uint64(total+dbSize+200<<20) {
		return fmt.Errorf("that drive has %s free, but Kaffeprat's data needs %s", human(int64(free)), human(total+dbSize+200<<20))
	}
	m.set(func(s *Status) { s.Total = total + dbSize })
	if err := os.MkdirAll(to, 0o755); err != nil {
		return fmt.Errorf("couldn't make %s: %w", to, err)
	}
	var done int64
	buf := make([]byte, 4<<20)
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if rel == "." {
			return nil
		}
		if skip(rel) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			if browserFile(rel) {
				return nil // the window's browser holds some of its own files open; it rebuilds them
			}
			return fmt.Errorf("couldn't read %s: %w", rel, err)
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return fmt.Errorf("couldn't write %s: %w", rel, err)
		}
		for {
			n, rerr := in.Read(buf)
			if n > 0 {
				if _, werr := out.Write(buf[:n]); werr != nil {
					out.Close()
					return fmt.Errorf("couldn't write %s: %w", rel, werr)
				}
				done += int64(n)
				d := done
				m.set(func(s *Status) { s.Done = d })
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				out.Close()
				if browserFile(rel) {
					_ = os.Remove(dst)
					return nil
				}
				return fmt.Errorf("couldn't read %s: %w", rel, rerr)
			}
		}
		if err := out.Close(); err != nil {
			return err
		}
		if info, err := d.Info(); err == nil {
			_ = os.Chtimes(dst, time.Now(), info.ModTime())
		}
		return nil
	})
	if err != nil {
		return err
	}
	// The database last, as one consistent copy even though Kaffeprat is using it.
	dst := filepath.Join(to, "kaffeprat.db")
	_ = os.Remove(dst)
	if _, err := db.Exec(`VACUUM INTO ?`, dst); err != nil {
		return fmt.Errorf("couldn't copy the database: %w", err)
	}
	m.set(func(s *Status) { s.Done = s.Total })
	return nil
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n>>10)
}
