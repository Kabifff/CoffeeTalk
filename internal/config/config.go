// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package config works out where CoffeeTalk keeps its program, its data and its temporary files.
package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Version is set at build time with -ldflags "-X github.com/Kabifff/CoffeeTalk/internal/config.Version=…".
var Version = "0.1.0-dev"

// AppName is the product name shown everywhere.
const AppName = "CoffeeTalk"

// Options are the paths and switches the program starts with.
type Options struct {
	DataDir       string // where the database, models and engine live
	TempDir       string // temporary files: downloads in progress, unpacking, updates, scratch space for engines and tools
	Portable      bool   // true for the portable Windows build (its folder choices live in portable.txt)
	Listen        string // host:port for the local web server
	LlamaServer   string // fixed llama-server path (Android bundles its own)
	WhisperServer string // fixed whisper-server path (Android bundles its own)
	Mobile        bool   // running inside the Android app
	// DataFixed is true when the data folder was given on the command line or in COFFEETALK_HOME,
	// or on the phone: then it can't be moved from inside CoffeeTalk.
	DataFixed bool
	// TempFixed is the same for the temporary files folder (--temp or COFFEETALK_TEMP, or a data
	// folder that's fixed, which temporary files then follow).
	TempFixed bool
}

// ExeDir is the folder holding the running program.
func ExeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// IsPortable reports whether a portable marker file sits next to the executable.
func IsPortable() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Dir(exe)
	for _, name := range []string{"portable.txt", "CoffeeTalk.portable", LegacyPortableFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// DefaultDataDir picks the data folder for this platform.
func DefaultDataDir(portable bool) string {
	if portable {
		if dir := ExeDir(); dir != "" {
			if data, _ := ReadPortable(dir); data != "" { // chosen on the first run or in Settings
				return data
			}
			return filepath.Join(dir, "data")
		}
	}
	if v := Env("HOME"); v != "" {
		return v
	}
	if v := SavedDataDir(); v != "" { // chosen in the installer or in Settings
		return v
	}
	return StandardDataDir()
}

// StandardDataDir is the usual data folder when nobody has chosen another. A copy from before the
// rename keeps using the folder it already has (named Kaffeprat), so nothing needs moving.
func StandardDataDir() string {
	if old := legacyStandardDataDir(); old != "" && HasDB(old) && !HasDB(newStandardDataDir()) {
		return old
	}
	return newStandardDataDir()
}

func newStandardDataDir() string {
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
		return filepath.Join(v, "coffeetalk")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "share", "coffeetalk")
	}
	return "coffeetalk-data"
}

// DefaultTempDir picks the temporary files folder. Unless someone chose another, it's the "temp"
// folder inside the data folder, so big downloads finish on the same drive the models go to.
// useSaved is false when the data folder came from the command line, so a test copy never shares
// the installed copy's temporary files.
func DefaultTempDir(dataDir string, portable, useSaved bool) string {
	if v := Env("TEMP"); v != "" {
		return v
	}
	if portable {
		if dir := ExeDir(); dir != "" {
			if _, temp := ReadPortable(dir); temp != "" {
				return temp
			}
		}
	} else if useSaved {
		if v := SavedTempDir(); v != "" {
			return v
		}
	}
	return StandardTempDir(dataDir)
}

// StandardTempDir is the usual temporary files folder for a data folder.
func StandardTempDir(dataDir string) string { return filepath.Join(dataDir, "temp") }

// RememberFolders saves the data and temporary files folders for the next start: in portable.txt
// beside the program for the portable version (exeDir is where that copy of the program is),
// otherwise in the registry on Windows or a small settings file elsewhere. temp "" means
// "the temp folder inside the data folder".
func RememberFolders(portable bool, exeDir, data, temp string) error {
	if portable {
		return WritePortable(exeDir, data, temp)
	}
	if temp != "" && SameFolder(temp, StandardTempDir(data)) {
		temp = ""
	}
	if SameFolder(data, StandardDataDir()) {
		data = ""
	}
	if err := SaveDataDir(data); err != nil {
		return err
	}
	return SaveTempDir(temp)
}

// SameFolder reports whether two paths name the same folder (ignoring case, as Windows does).
func SameFolder(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// Inside reports whether p is somewhere inside dir (and isn't dir itself).
func Inside(p, dir string) bool {
	if p == "" || dir == "" {
		return false
	}
	rel, err := filepath.Rel(strings.ToLower(filepath.Clean(dir)), strings.ToLower(filepath.Clean(p)))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// The folders inside the temporary files folder. CoffeeTalk only ever makes, empties or deletes
// these, so the temporary files folder can be one that other programs use too.
const (
	TempScratch  = "tmp"      // TEMP and TMP for CoffeeTalk and the programs it starts; emptied at every start
	TempPartial  = "partial"  // downloads in progress, so they can carry on after a restart
	TempArchives = "archives" // engine, speech and tool downloads waiting to be unpacked
	TempUpdates  = "updates"  // downloaded updates and installers
)

// PortableParts are the files and folders that make up a portable copy of the program. The data
// folder is never among them, even when it sits beside the program.
// LegacyExe is listed so a copy updated from before the rename moves (and tidies) its old program file.
var PortableParts = []string{"CoffeeTalk.exe", LegacyExe, "engine", "whisper", "README.txt", "LICENSE.txt", "THIRD_PARTY_NOTICES.md"}

// TempParts lists the folders above.
var TempParts = []string{TempScratch, TempPartial, TempArchives, TempUpdates}

// ScratchDir is where CoffeeTalk and the programs it starts keep short-lived files.
func (o Options) ScratchDir() string { return filepath.Join(o.TempDir, TempScratch) }

// PartialDir is where downloads in progress are kept.
func (o Options) PartialDir() string { return filepath.Join(o.TempDir, TempPartial) }

// ArchivesDir is where downloaded archives wait to be unpacked.
func (o Options) ArchivesDir() string { return filepath.Join(o.TempDir, TempArchives) }

// UpdatesDir is where downloaded updates wait to be installed.
func (o Options) UpdatesDir() string { return filepath.Join(o.TempDir, TempUpdates) }

// ModelsDir is where downloaded model files go.
func (o Options) ModelsDir() string { return filepath.Join(o.DataDir, "models") }

// EngineDir is where llama.cpp builds are unpacked.
func (o Options) EngineDir() string { return filepath.Join(o.DataDir, "engine") }

// ToolsDir holds helper programs such as cloudflared.
func (o Options) ToolsDir() string { return filepath.Join(o.DataDir, "tools") }

// DBPath is the SQLite database file.
func (o Options) DBPath() string { return filepath.Join(o.DataDir, DBName) }
