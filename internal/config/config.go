// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

// Package config works out where Kaffeprat keeps its data.
package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// Version is set at build time with -ldflags "-X github.com/Kabifff/Kaffeprat/internal/config.Version=…".
var Version = "0.1.0-dev"

// AppName is the product name shown everywhere.
const AppName = "Kaffeprat"

// Options are the paths and switches the program starts with.
type Options struct {
	DataDir       string // where the database, models and engine live
	Portable      bool   // true when data sits next to the program (portable Windows build)
	Listen        string // host:port for the local web server
	LlamaServer   string // fixed llama-server path (Android bundles its own)
	WhisperServer string // fixed whisper-server path (Android bundles its own)
	Mobile        bool   // running inside the Android app
	// DataFixed is true when the data folder was given on the command line or in KAFFEPRAT_HOME,
	// or is the portable data folder: then it can't be moved from inside Kaffeprat.
	DataFixed bool
}

// IsPortable reports whether a portable marker file sits next to the executable.
func IsPortable() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Dir(exe)
	for _, name := range []string{"portable.txt", "Kaffeprat.portable"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// DefaultDataDir picks the data folder for this platform.
func DefaultDataDir(portable bool) string {
	if portable {
		if exe, err := os.Executable(); err == nil {
			return filepath.Join(filepath.Dir(exe), "data")
		}
	}
	if v := os.Getenv("KAFFEPRAT_HOME"); v != "" {
		return v
	}
	if v := SavedDataDir(); v != "" { // chosen in the installer or in Settings
		return v
	}
	return StandardDataDir()
}

// StandardDataDir is the usual data folder when nobody has chosen another.
func StandardDataDir() string {
	switch runtime.GOOS {
	case "windows":
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			return filepath.Join(v, AppName)
		}
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support", AppName)
		}
	}
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, "kaffeprat")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "kaffeprat")
	}
	return "kaffeprat-data"
}

// ModelsDir is where downloaded model files go.
func (o Options) ModelsDir() string { return filepath.Join(o.DataDir, "models") }

// EngineDir is where llama.cpp builds are unpacked.
func (o Options) EngineDir() string { return filepath.Join(o.DataDir, "engine") }

// ToolsDir holds helper programs such as cloudflared.
func (o Options) ToolsDir() string { return filepath.Join(o.DataDir, "tools") }

// DBPath is the SQLite database file.
func (o Options) DBPath() string { return filepath.Join(o.DataDir, "kaffeprat.db") }
