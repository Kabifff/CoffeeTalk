// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package config

import (
	"crypto/rand"
	"errors"

	"golang.org/x/sys/windows/registry"
)

// The chosen folders are kept in the registry, where the installer also writes them:
// HKEY_CURRENT_USER\Software\CoffeeTalk, values DataDir and TempDir. Before the rename they were
// under Software\Kaffeprat; MigrateSaved moves them over.
var (
	regKey       = `Software\CoffeeTalk`
	legacyRegKey = `Software\` + LegacyName
)

func readValue(key, name string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

func savedValue(name string) string {
	if v := readValue(regKey, name); v != "" {
		return v
	}
	return readValue(legacyRegKey, name)
}

// MigrateSaved moves the folder choices saved before the rename to their new place.
func MigrateSaved() {
	key, err := registry.OpenKey(registry.CURRENT_USER, legacyRegKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	key.Close()
	for _, name := range []string{"DataDir", "TempDir"} {
		if readValue(regKey, name) == "" {
			if v := readValue(legacyRegKey, name); v != "" {
				if saveValue(name, v) != nil {
					return // keep the old key until the values are safely in the new one
				}
			}
		}
	}
	_ = registry.DeleteKey(registry.CURRENT_USER, legacyRegKey)
}

// saveValue stores a folder, or removes the value when dir is "" (back to the usual place).
func saveValue(name, dir string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, regKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if dir == "" {
		if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return k.SetStringValue(name, dir)
}

// SavedDataDir is the data folder chosen in the installer or in Settings, or "".
func SavedDataDir() string { return savedValue("DataDir") }

// SaveDataDir remembers a new data folder for next time ("" for the usual place).
func SaveDataDir(dir string) error { return saveValue("DataDir", dir) }

// SavedTempDir is the temporary files folder chosen in the installer or in Settings, or "".
func SavedTempDir() string { return savedValue("TempDir") }

// SaveTempDir remembers a new temporary files folder ("" for the temp folder inside the data folder).
func SaveTempDir(dir string) error { return saveValue("TempDir", dir) }

// ForgetAll removes everything CoffeeTalk keeps in the registry (when it's uninstalled).
func ForgetAll() error {
	_ = registry.DeleteKey(registry.CURRENT_USER, legacyRegKey)
	err := registry.DeleteKey(registry.CURRENT_USER, regKey)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

// IsolateFoldersForTest redirects both registry paths for a non-parallel test.
// Windows ignores HOME and XDG_CONFIG_HOME for these settings.
func IsolateFoldersForTest(t interface{ Cleanup(func()) }) {
	current, legacy := regKey, legacyRegKey
	regKey = `Software\CoffeeTalkTest-` + rand.Text()
	legacyRegKey = regKey + "-legacy"
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, regKey)
		regKey, legacyRegKey = current, legacy
	})
}
