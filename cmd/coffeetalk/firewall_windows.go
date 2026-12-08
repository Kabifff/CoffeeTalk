// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/Kabifff/CoffeeTalk/internal/proc"
)

// removeFirewallRules deletes the Windows Firewall rules for CoffeeTalk and the engines it runs
// (Windows makes them when someone allows CoffeeTalk on the network). Changing the firewall needs an
// administrator, so when the uninstaller isn't running as one and there are rules to remove, Windows
// asks for permission once.
func removeFirewallRules() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	programs := []string{exe}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".exe") && !strings.EqualFold(p, exe) &&
			!strings.HasPrefix(strings.ToLower(d.Name()), "unins") {
			programs = append(programs, p)
		}
		return nil
	})
	show := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name=all", "verbose")
	proc.HideWindow(show)
	out, _ := show.Output()
	text := strings.ToLower(string(out))
	var del []string
	for _, p := range programs {
		if strings.Contains(text, strings.ToLower(p)) {
			del = append(del, `advfirewall firewall delete rule name=all program="`+p+`"`)
		}
	}
	if len(del) == 0 {
		return nil
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		for _, args := range del {
			c := exec.Command("netsh")
			c.SysProcAttr = &windows.SysProcAttr{CmdLine: "netsh " + args, HideWindow: true}
			_ = c.Run()
		}
		return nil
	}
	// One permission prompt for all of them: cmd runs each delete in turn.
	script := "/c netsh " + strings.Join(del, " & netsh ")
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString("cmd.exe")
	params, _ := windows.UTF16PtrFromString(script)
	return windows.ShellExecute(0, verb, file, params, nil, windows.SW_HIDE)
}
