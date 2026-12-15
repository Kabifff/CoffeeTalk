// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package desktop

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// Starting with Windows, like Ollama and LM Studio's "run the server when I sign in": CoffeeTalk
// starts in the tray, so the phone and watch can reach it without anyone opening it first.

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// CanStartAtLogin is true where CoffeeTalk can start by itself when you sign in.
const CanStartAtLogin = true

// StartAtLogin says whether CoffeeTalk starts when you sign in to Windows.
func StartAtLogin() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("CoffeeTalk")
	return err == nil
}

// SetStartAtLogin turns starting with Windows on or off for this copy of CoffeeTalk.
func SetStartAtLogin(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("CoffeeTalk"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("CoffeeTalk", `"`+exe+`" --tray`)
}
