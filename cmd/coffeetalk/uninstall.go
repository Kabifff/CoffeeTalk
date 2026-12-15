// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import (
	"log"
	"os"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/desktop"
	"github.com/Kabifff/CoffeeTalk/internal/storage"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// uninstallCleanup removes everything CoffeeTalk keeps on this computer, for the uninstaller: the
// data folder (chats, accounts, settings, downloaded models, engines, the app window's browser
// data), the temporary files folder, an old copy left behind by moving the data folder, the
// remembered folder choices (registry), and firewall rules for the program. Only things CoffeeTalk
// itself puts in those folders are deleted; anything else in them is left, and so are model files
// it only used from where they already were (from Ollama, or "Bring your own").
func uninstallCleanup(opts config.Options) {
	var old string
	if _, err := os.Stat(opts.DBPath()); err == nil {
		if st, err := store.Open(opts.DBPath()); err == nil {
			old = st.GetSetting("storage.oldDir", "")
			st.Close()
		}
	}
	report := func(what string, err error) {
		if err != nil {
			log.Printf("%s: %v", what, err)
		}
	}
	if desktop.StartAtLogin() {
		report("starting with Windows", desktop.SetStartAtLogin(false))
	}
	// The app window's browser helpers and the engines can hold files open for a few seconds
	// after CoffeeTalk is closed, so each folder gets a few tries.
	retry := func(f func() error) error {
		var err error
		for i := 0; i < 8; i++ {
			if err = f(); err == nil {
				return nil
			}
			time.Sleep(1500 * time.Millisecond)
		}
		return err
	}
	report("temporary files", retry(func() error { return storage.RemoveTempFolders(opts.TempDir) }))
	report("data", retry(func() error { return storage.RemoveAppData(opts.DataDir) }))
	if old != "" && !config.SameFolder(old, opts.DataDir) {
		if _, err := os.Stat(old); err == nil {
			report("old copy of the data", retry(func() error { return storage.RemoveAppData(old) }))
		}
	}
	report("saved settings", config.ForgetAll())
	report("firewall rules", removeFirewallRules())
}
