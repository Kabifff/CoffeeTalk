// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build windows

package config

import "golang.org/x/sys/windows/registry"

// The chosen data folder is kept in the registry, where the installer also writes it:
// HKEY_CURRENT_USER\Software\Kaffeprat, value DataDir.
const regKey = `Software\Kaffeprat`

// SavedDataDir is the data folder chosen in the installer or in Settings, or "".
func SavedDataDir() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, regKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("DataDir")
	if err != nil {
		return ""
	}
	return v
}

// SaveDataDir remembers a new data folder for next time.
func SaveDataDir(dir string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, regKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("DataDir", dir)
}
