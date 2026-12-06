// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build !windows

package config

import (
	"os"
	"path/filepath"
	"strings"
)

func savedFile() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "kaffeprat", "data-folder.txt")
}

// SavedDataDir is the data folder chosen in Settings, or "".
func SavedDataDir() string {
	if f := savedFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// SaveDataDir remembers a new data folder for next time.
func SaveDataDir(dir string) error {
	f := savedFile()
	if f == "" {
		return os.ErrNotExist
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(dir+"\n"), 0o644)
}
