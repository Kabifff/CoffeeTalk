// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Kabifff/Kaffeprat/internal/config"
)

// Kaffeprat only ever touches its own folders inside the temporary files folder (config.TempParts).
// When someone picks a folder that already holds other things, like D:\Temp, Kaffeprat makes a
// "Kaffeprat" folder inside it, the same as for the data and program folders.

// TempTarget checks a folder someone chose for temporary files and returns where they will
// actually go. dataDir and exeDir are where the data and the program will be; installed is true
// for a copy installed with the installer, whose program folder is replaced by updates.
func TempTarget(chosen, dataDir, exeDir string, installed bool) (string, error) {
	chosen = strings.TrimSpace(chosen)
	if chosen == "" || !filepath.IsAbs(chosen) {
		return "", errors.New(`choose a full folder path, like D:\Kaffeprat temp`)
	}
	to := filepath.Clean(chosen)
	switch {
	case config.SameFolder(to, dataDir):
		return "", errors.New("choose a folder other than the data folder itself (a folder inside it is fine)")
	case exeDir != "" && config.SameFolder(to, exeDir):
		return "", errors.New("choose a folder other than the program folder")
	}
	if !emptyOrTemp(to) && !config.SameFolder(to, config.StandardTempDir(dataDir)) {
		to = filepath.Join(to, "Kaffeprat")
		if !emptyOrTemp(to) {
			return "", fmt.Errorf("%s isn't empty; choose an empty folder", to)
		}
	}
	switch {
	case config.SameFolder(to, dataDir):
		return "", errors.New("choose a folder other than the data folder itself (a folder inside it is fine)")
	case config.Inside(dataDir, to):
		return "", errors.New("the data folder can't be inside the temporary files folder; choose another folder")
	case exeDir != "" && config.SameFolder(to, exeDir):
		return "", errors.New("choose a folder other than the program folder")
	case installed && exeDir != "" && config.Inside(to, exeDir):
		return "", errors.New("choose a folder outside the program folder, which updates replace")
	case exeDir != "" && (config.Inside(to, filepath.Join(exeDir, "engine")) || config.Inside(to, filepath.Join(exeDir, "whisper")) ||
		config.SameFolder(to, filepath.Join(exeDir, "engine")) || config.SameFolder(to, filepath.Join(exeDir, "whisper"))):
		return "", errors.New("choose a folder outside the program's own folders")
	}
	if err := writable(to); err != nil {
		return "", err
	}
	return to, nil
}

// emptyOrTemp reports whether a folder is missing, empty, or holds only Kaffeprat's temporary files.
func emptyOrTemp(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !slices.Contains(config.TempParts, e.Name()) {
			return false
		}
	}
	return true
}

// TempSize adds up Kaffeprat's temporary files.
func TempSize(dir string) int64 {
	var n int64
	for _, p := range config.TempParts {
		n += Size(filepath.Join(dir, p))
	}
	return n
}

// TidyTemp clears out old temporary files when Kaffeprat starts: scratch files from programs that
// have stopped, downloads nobody finished in a month, and leftovers from older versions of
// Kaffeprat, which kept these in the data folder.
func TidyTemp(tempDir, dataDir string) {
	removeOlder(filepath.Join(tempDir, config.TempScratch), 24*time.Hour)
	removeOlder(filepath.Join(tempDir, config.TempArchives), 24*time.Hour)
	removeOlder(filepath.Join(tempDir, config.TempPartial), 30*24*time.Hour)
	removeOlder(filepath.Join(tempDir, config.TempUpdates), 14*24*time.Hour)
	// Only Kaffeprat's own leftovers: a data folder can be anywhere, so a "downloads" folder in it
	// might be someone's own.
	_ = os.RemoveAll(filepath.Join(dataDir, "engine", "downloads"))
	old := filepath.Join(dataDir, "downloads")
	for _, name := range []string{"whisper-bin-x64.zip", "whisper-bin-x64.zip.part"} {
		_ = os.Remove(filepath.Join(old, name))
	}
	if left, err := os.ReadDir(old); err == nil && len(left) == 0 {
		_ = os.Remove(old)
	}
}

func removeOlder(dir string, age time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < age {
			continue
		}
		_ = os.RemoveAll(filepath.Join(dir, e.Name())) // files still in use stay; that's fine
	}
}

// ClearTemp empties Kaffeprat's temporary files (keeping a downloaded update that's waiting to be
// installed) and returns how many bytes were freed. Anything changed in the last few minutes is
// kept, as a download or a running program may be using it.
func ClearTemp(tempDir string) int64 {
	before := TempSize(tempDir)
	removeOlder(filepath.Join(tempDir, config.TempPartial), 5*time.Minute)
	removeOlder(filepath.Join(tempDir, config.TempArchives), 5*time.Minute)
	removeOlder(filepath.Join(tempDir, config.TempScratch), time.Hour)
	freed := before - TempSize(tempDir)
	if freed < 0 {
		freed = 0
	}
	return freed
}

// LeaveTemp is used when the temporary files folder changes: downloads in progress go along to
// the new folder when that's quick (same drive), and everything else Kaffeprat kept in the old
// folder is deleted. The old folder itself goes too if that leaves it empty.
func LeaveTemp(oldDir, newDir string) {
	if oldDir == "" || config.SameFolder(oldDir, newDir) {
		return
	}
	oldPartial, newPartial := filepath.Join(oldDir, config.TempPartial), filepath.Join(newDir, config.TempPartial)
	if entries, err := os.ReadDir(oldPartial); err == nil && len(entries) > 0 {
		if err := os.MkdirAll(newPartial, 0o755); err == nil {
			for _, e := range entries {
				dst := filepath.Join(newPartial, e.Name())
				if _, err := os.Stat(dst); err == nil {
					continue
				}
				_ = os.Rename(filepath.Join(oldPartial, e.Name()), dst) // only works on the same drive
			}
		}
	}
	for _, p := range config.TempParts {
		_ = os.RemoveAll(filepath.Join(oldDir, p))
	}
	if left, err := os.ReadDir(oldDir); err == nil && len(left) == 0 {
		_ = os.Remove(oldDir)
	}
}
