// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package storage

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
)

// MovedFromFile is left in the data folder after the portable program moves, so the copy that
// starts from the new folder can tidy away the old one once the old copy has quit.
const MovedFromFile = "moved-from.txt"

// markerFiles mark a portable copy; they move with the program.
var markerFiles = []string{"portable.txt", "CoffeeTalk.portable", config.LegacyPortableFile}

// ProgramTarget checks a folder someone chose for the program and returns where it will actually
// go: the folder itself if it's empty or new, otherwise a "CoffeeTalk" folder inside it.
func ProgramTarget(cur, chosen, dataDir string) (string, error) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" || !filepath.IsAbs(chosen) {
		return "", errors.New(`choose a full folder path, like D:\Programs\CoffeeTalk`)
	}
	to := filepath.Clean(chosen)
	if config.SameFolder(to, cur) {
		return "", errors.New("CoffeeTalk is already in that folder")
	}
	if entries, err := os.ReadDir(to); err == nil && len(entries) > 0 {
		if hasProgram(to) {
			return "", errors.New("that folder already has a copy of CoffeeTalk in it; choose an empty folder")
		}
		to = filepath.Join(to, "CoffeeTalk")
		if config.SameFolder(to, cur) {
			return "", errors.New("CoffeeTalk is already in that folder")
		}
		if entries, err := os.ReadDir(to); err == nil && len(entries) > 0 {
			return "", fmt.Errorf("%s isn't empty; choose an empty folder", to)
		}
	}
	switch {
	case config.Inside(to, cur):
		return "", errors.New("choose a folder outside CoffeeTalk's current folder")
	case config.SameFolder(to, dataDir) || config.Inside(to, dataDir):
		return "", errors.New("choose a folder outside the data folder")
	}
	if err := writable(to); err != nil {
		return "", err
	}
	return to, nil
}

func hasProgram(dir string) bool {
	for _, name := range []string{"CoffeeTalk.exe", config.LegacyExe} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

func hasAnyPart(dir string) bool {
	for _, part := range append(append([]string{}, config.PortableParts...), markerFiles...) {
		if _, err := os.Stat(filepath.Join(dir, part)); err == nil {
			return true
		}
	}
	return false
}

// writable makes the folder if needed and checks CoffeeTalk can write in it.
func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("couldn't make that folder: %w", err)
	}
	test := filepath.Join(dir, ".coffeetalk-write-test")
	if err := os.WriteFile(test, []byte("ok"), 0o644); err != nil {
		return errors.New("CoffeeTalk can't write to that folder; choose one you own, like one in your user folder or on another drive")
	}
	_ = os.Remove(test)
	return nil
}

// CopyProgram copies a portable copy's program files (not its data) from → to.
func (m *Mover) CopyProgram(from, to string) error {
	parts := append(append([]string{}, config.PortableParts...), markerFiles...)
	var total int64
	for _, p := range parts {
		total += Size(filepath.Join(from, p))
	}
	m.SetStep("Copying the program", from, to, total)
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	var done int64
	buf := make([]byte, 4<<20)
	for _, part := range parts {
		src := filepath.Join(from, part)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(from, p)
			dst := filepath.Join(to, rel)
			if d.IsDir() {
				return os.MkdirAll(dst, 0o755)
			}
			if !d.Type().IsRegular() {
				return nil
			}
			n, err := copyFile(p, dst, buf)
			done += n
			m.Progress(done, total)
			if err != nil {
				return fmt.Errorf("couldn't copy %s: %w", rel, err)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, buf []byte) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return 0, err
	}
	n, err := io.CopyBuffer(out, in, buf)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if info, serr := os.Stat(src); serr == nil {
			_ = os.Chtimes(dst, time.Now(), info.ModTime())
		}
	}
	return n, err
}

// RemoveProgram deletes a portable copy's program files from dir, and dir itself if that
// leaves it empty. Anything else in the folder, like the data folder, is left alone.
func RemoveProgram(dir string) error {
	var firstErr error
	for _, part := range append(append([]string{}, config.PortableParts...), markerFiles...) {
		for _, name := range []string{part, part + ".old"} {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	if left, err := os.ReadDir(dir); err == nil && len(left) == 0 {
		_ = os.Remove(dir)
	}
	return firstErr
}

// FinishProgramMove runs in the copy that started from the new folder after the portable program
// moved: once the old copy has quit, it deletes the old program files. dataDir holds the note
// saying where the program was.
func FinishProgramMove(dataDir, exeDir string) {
	note := filepath.Join(dataDir, MovedFromFile)
	b, err := os.ReadFile(note)
	if err != nil {
		return
	}
	old := strings.TrimSpace(string(b))
	if old == "" || config.SameFolder(old, exeDir) || !hasAnyPart(old) {
		_ = os.Remove(note)
		return
	}
	// The old copy may take a few seconds to quit and let go of its files.
	for i := 0; i < 60; i++ {
		if err = RemoveProgram(old); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		return // try again at the next start
	}
	_ = os.Remove(note)
}

// appDataNames are the things CoffeeTalk keeps in a data folder. Anything else in one is something
// the person put there themselves, and is never deleted.
var appDataNames = map[string]bool{"coffeetalk.db": true, "coffeetalk.db-wal": true, "coffeetalk.db-shm": true, "coffeetalk.db-journal": true,
	"kaffeprat.db": true, "kaffeprat.db-wal": true, "kaffeprat.db-shm": true, "kaffeprat.db-journal": true, // from before the rename
	"models": true, "engine": true, "tools": true, "voice-models": true, "whisper-engine": true, "runtimes": true,
	"picture-models": true, "picture-engine": true,
	"reports": true, "updates": true, "tailscale": true, "webview": true, "mcp-memory.jsonl": true,
	"updated-from.txt": true, "temp": true, MovedFromFile: true}

// RemoveAppData deletes a data folder's contents, but only things CoffeeTalk puts in one, and the
// folder itself if that leaves it empty.
func RemoveAppData(dir string) error {
	return removeKnown(dir, appDataNames, "some files couldn't be deleted (maybe something still has them open): ")
}

// RemoveTempFolders deletes CoffeeTalk's own folders in a temporary files folder, and the folder
// itself if that leaves it empty.
func RemoveTempFolders(dir string) error {
	return removeKnown(dir, map[string]bool{config.TempScratch: true, config.TempPartial: true, config.TempArchives: true, config.TempUpdates: true},
		"some temporary files couldn't be deleted: ")
}

func removeKnown(dir string, known map[string]bool, errText string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var firstErr error
	for _, e := range entries {
		if !known[e.Name()] {
			continue // something the person put there themselves: leave it
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if left, _ := os.ReadDir(dir); len(left) == 0 {
		_ = os.Remove(dir)
	}
	if firstErr != nil {
		return errors.New(errText + firstErr.Error())
	}
	return nil
}
