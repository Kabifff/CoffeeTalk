// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package proc

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' RedirectionGuard stops a process from following folder links (junctions) that a normal,
// non-administrator user made, failing with error 448: "The path cannot be traversed because it
// contains an untrusted mount point". Installers turn it on for themselves, and every program they
// start inherits it, including CoffeeTalk when its installer opens it or restarts it after an
// update. uv makes such links for the Python it installs, so tool servers started with uvx failed.

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procGetShellWindow             = user32.NewProc("GetShellWindow")
	procGetProcessMitigationPolicy = kernel32.NewProc("GetProcessMitigationPolicy")
	procSetProcessMitigationPolicy = kernel32.NewProc("SetProcessMitigationPolicy")
)

const (
	processRedirectionTrustPolicy = 16 // PROCESS_MITIGATION_POLICY ProcessRedirectionTrustPolicy
	enforceRedirectionTrust       = 0x1
)

// RedirectionGuarded is true when RedirectionGuard is on for this process. It's false on Windows
// versions without it.
func RedirectionGuarded() bool {
	return redirectionGuarded(windows.CurrentProcess())
}

func redirectionGuarded(h windows.Handle) bool {
	if procGetProcessMitigationPolicy.Find() != nil {
		return false
	}
	var flags uint32
	ok, _, _ := procGetProcessMitigationPolicy.Call(uintptr(h), processRedirectionTrustPolicy, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags))
	return ok != 0 && flags&enforceRedirectionTrust != 0
}

// enableRedirectionGuard turns RedirectionGuard on for this process, the way an installer does
// (for tests). It can't be turned off again.
func enableRedirectionGuard() error {
	if err := procSetProcessMitigationPolicy.Find(); err != nil {
		return err
	}
	flags := uint32(enforceRedirectionTrust)
	ok, _, err := procSetProcessMitigationPolicy.Call(processRedirectionTrustPolicy, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags))
	if ok == 0 {
		return err
	}
	return nil
}

// StartFromDesktop starts this program again with args, as if it were opened from the Start menu:
// as a child of the Windows desktop (Explorer) rather than of this process, so it gets Explorer's
// settings (no RedirectionGuard, not running as administrator) instead of this one's. env is added
// to this process's environment.
func StartFromDesktop(args []string, env ...string) error {
	hwnd, _, _ := procGetShellWindow.Call()
	if hwnd == 0 {
		return errors.New("no Windows desktop to start from")
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid); err != nil || pid == 0 {
		return errors.New("couldn't find the Windows desktop")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return startWithParent(pid, exe, args, env)
}

// startWithParent starts exe as a child of the process pid, so it inherits that process's settings.
func startWithParent(pid uint32, exe string, args, env []string) error {
	parent, err := windows.OpenProcess(windows.PROCESS_CREATE_PROCESS|windows.PROCESS_DUP_HANDLE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(parent)
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		ParentProcess: syscall.Handle(parent),
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
