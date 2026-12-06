// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build windows

package config

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// The chosen folders are kept in the registry, where the installer also writes them:
// HKEY_CURRENT_USER\Software\Kaffeprat, values DataDir and TempDir.
const regKey = `Software\Kaffeprat`

func savedValue(name string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, regKey, registry.QUERY_VALUE)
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
