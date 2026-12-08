// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// CoffeeTalk used to be called Kaffeprat. Copies installed under the old name keep working: their
// data folder, database, saved folder choices, environment variables and portable marker are all
// still found, and are moved over to the new names where that's safe.

// LegacyName is the program's old name.
const LegacyName = "Kaffeprat"

// DBName is the database file in the data folder; LegacyDBName is what it was called before.
const (
	DBName       = "coffeetalk.db"
	LegacyDBName = "kaffeprat.db"
)

// dbSuffixes are the database file and the files SQLite keeps beside it.
var dbSuffixes = []string{"", "-wal", "-shm", "-journal"}

// Env reads a COFFEETALK_ environment variable, or the KAFFEPRAT_ one from before.
func Env(name string) string {
	if v := os.Getenv("COFFEETALK_" + name); v != "" {
		return v
	}
	return os.Getenv("KAFFEPRAT_" + name)
}

// HasDB reports whether a folder holds CoffeeTalk's database, under its new or old name.
func HasDB(dir string) bool {
	return fileExists(filepath.Join(dir, DBName)) || fileExists(filepath.Join(dir, LegacyDBName))
}

// MigrateDB renames a database from before the rename (kaffeprat.db and the files beside it) to
// coffeetalk.db. Nothing happens when there's already a coffeetalk.db.
func MigrateDB(dataDir string) error {
	if fileExists(filepath.Join(dataDir, DBName)) || !fileExists(filepath.Join(dataDir, LegacyDBName)) {
		return nil
	}
	// The side files first, so the main file appears last and only once everything is in place.
	for i := len(dbSuffixes) - 1; i >= 0; i-- {
		old := filepath.Join(dataDir, LegacyDBName+dbSuffixes[i])
		if !fileExists(old) {
			continue
		}
		if err := os.Rename(old, filepath.Join(dataDir, DBName+dbSuffixes[i])); err != nil {
			return err
		}
	}
	return nil
}

// legacyStandardDataDir is where the data folder used to be when nobody chose another.
func legacyStandardDataDir() string {
	switch runtime.GOOS {
	case "windows":
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			return filepath.Join(v, LegacyName)
		}
		return ""
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support", LegacyName)
		}
		return ""
	}
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, "kaffeprat")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "kaffeprat")
	}
	return ""
}

// LegacyPortableFile is the old name of the portable marker file.
const LegacyPortableFile = LegacyName + ".portable"

// LegacyExe is the old program file name on Windows.
const LegacyExe = LegacyName + ".exe"
