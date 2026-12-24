// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
)

// runInstaller starts CoffeeTalk-Setup quietly. It reinstalls over the old version (keeping the
// person's choices, like the desktop icon) and then starts CoffeeTalk again. extra can hold /DIR=
// to install into another folder.
func runInstaller(file, relaunch, logPath string, extra ...string) error {
	args := append([]string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CLOSEAPPLICATIONS",
		"/RELAUNCH=" + relaunch, "/LOG=" + logPath}, extra...)
	cmd := exec.Command(file, args...)
	cmd.Env = proc.OriginalEnv() // the installer unpacks into the usual Windows temp folder
	proc.Detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't start the installer: %w", err)
	}
	return cmd.Process.Release()
}

// The files and folders of a portable copy that an update replaces. The data folder is never touched.
var portableParts = config.PortableParts

// swapPortable moves the new version from staged into dir, keeping the old files as *.old until the
// new version starts, and starts the new version.
func swapPortable(dir, staged, relaunch string) error {
	root := findRoot(staged)
	if root == "" {
		return errors.New("the update didn't contain CoffeeTalk.exe")
	}
	var moved []string
	undo := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			p := filepath.Join(dir, moved[i])
			_ = os.RemoveAll(p)
			_ = os.Rename(p+".old", p)
		}
	}
	for _, name := range portableParts {
		src := filepath.Join(root, name)
		if !exists(src) {
			continue
		}
		dst := filepath.Join(dir, name)
		_ = os.RemoveAll(dst + ".old")
		if exists(dst) {
			// Programs that just stopped can hold their files for a moment.
			if err := retry(func() error { return os.Rename(dst, dst+".old") }); err != nil {
				undo()
				return fmt.Errorf("couldn't move the old %s aside: %w", name, err)
			}
		}
		moved = append(moved, name)
		if err := retry(func() error { return moveOrCopy(src, dst) }); err != nil {
			undo()
			return fmt.Errorf("couldn't put the new %s in place: %w", name, err)
		}
	}
	cmd := exec.Command(filepath.Join(dir, "CoffeeTalk.exe"), "--after-update="+relaunch)
	cmd.Dir = dir
	proc.Detach(cmd)
	if err := cmd.Start(); err != nil {
		undo() // the version that worked is there for the next time it's opened
		return fmt.Errorf("couldn't start the new version, so the old one was put back: %w", err)
	}
	_ = os.RemoveAll(staged)
	return cmd.Process.Release()
}

// cleanupPortable removes the old version's files once the new one is running.
func cleanupPortable(dir string) {
	for _, name := range portableParts {
		_ = os.RemoveAll(filepath.Join(dir, name+".old"))
	}
	// Running as CoffeeTalk.exe: the program file from before the rename isn't needed any more.
	if exe, err := os.Executable(); err == nil && !strings.EqualFold(filepath.Base(exe), config.LegacyExe) {
		_ = os.Remove(filepath.Join(dir, config.LegacyExe))
	}
}

// findRoot finds the folder holding CoffeeTalk.exe (zips may or may not have a top folder).
func findRoot(dir string) string {
	var root string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), "CoffeeTalk.exe") {
			root = filepath.Dir(p)
			return fs.SkipAll
		}
		return nil
	})
	return root
}

func retry(fn func() error) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = fn(); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

func moveOrCopy(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return copyTree(src, dst)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(t, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}
