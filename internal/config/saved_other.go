// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"strings"
)

func savedFile(name string) string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "coffeetalk", name)
}

// legacySavedFile is where the choice was kept before the rename.
func legacySavedFile(name string) string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "kaffeprat", name)
}

func savedValue(name string) string {
	for _, f := range []string{savedFile(name), legacySavedFile(name)} {
		if f == "" {
			continue
		}
		if b, err := os.ReadFile(f); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// MigrateSaved moves the folder choices saved before the rename to their new place.
func MigrateSaved() {
	old := legacySavedFile("x")
	if old == "" || !fileExists(filepath.Dir(old)) {
		return
	}
	for _, name := range []string{"data-folder.txt", "temp-folder.txt"} {
		if b, err := os.ReadFile(legacySavedFile(name)); err == nil && !fileExists(savedFile(name)) {
			if saveValue(name, strings.TrimSpace(string(b))) != nil {
				return
			}
		}
	}
	_ = os.RemoveAll(filepath.Dir(old))
}

// saveValue stores a folder, or forgets it when dir is "" (back to the usual place).
func saveValue(name, dir string) error {
	f := savedFile(name)
	if f == "" {
		return os.ErrNotExist
	}
	if dir == "" {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(dir+"\n"), 0o644)
}

// SavedDataDir is the data folder chosen in Settings, or "".
func SavedDataDir() string { return savedValue("data-folder.txt") }

// SaveDataDir remembers a new data folder for next time ("" for the usual place).
func SaveDataDir(dir string) error { return saveValue("data-folder.txt", dir) }

// SavedTempDir is the temporary files folder chosen in Settings, or "".
func SavedTempDir() string { return savedValue("temp-folder.txt") }

// SaveTempDir remembers a new temporary files folder ("" for the temp folder inside the data folder).
func SaveTempDir(dir string) error { return saveValue("temp-folder.txt", dir) }

// ForgetAll removes the folder where CoffeeTalk remembers its chosen folders (when it's uninstalled).
func ForgetAll() error {
	if f := legacySavedFile("x"); f != "" {
		_ = os.RemoveAll(filepath.Dir(f))
	}
	if f := savedFile("x"); f != "" {
		return os.RemoveAll(filepath.Dir(f))
	}
	return nil
}

// IsolateFoldersForTest is unnecessary when tests redirect HOME and XDG_CONFIG_HOME.
func IsolateFoldersForTest(t interface{ Cleanup(func()) }) {}
