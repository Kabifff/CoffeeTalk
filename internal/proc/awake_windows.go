// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package proc

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
	procSetProcessInformation   = kernel32.NewProc("SetProcessInformation")
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001

	processPowerThrottling        = 4 // PROCESS_INFORMATION_CLASS ProcessPowerThrottling
	powerThrottlingCurrentVersion = 1
	powerThrottlingExecutionSpeed = 0x1
)

var (
	awakeOnce sync.Once
	awakeCh   chan bool
)

// KeepAwake asks Windows not to go to sleep while a reply is being written (the screen may still
// turn off), and lets it sleep again afterwards. Windows ties this to one thread, so one thread
// that never changes does all the asking.
func KeepAwake(on bool) {
	awakeOnce.Do(func() {
		awakeCh = make(chan bool, 16)
		go func() {
			runtime.LockOSThread()
			for on := range awakeCh {
				flags := uintptr(esContinuous)
				if on {
					flags |= esSystemRequired
				}
				_, _, _ = procSetThreadExecutionState.Call(flags)
			}
		}()
	})
	awakeCh <- on // the thread answers at once; never dropped, or the computer could stay awake
}

// NoThrottle asks Windows 11 not to slow a process down when none of its windows are showing
// (minimized, in the tray, behind other windows). CoffeeTalk and the engines it starts keep thinking
// at full speed while you do something else.
func NoThrottle(pid int) {
	if procSetProcessInformation.Find() != nil {
		return // older Windows: nothing to turn off
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	state := struct{ Version, ControlMask, StateMask uint32 }{powerThrottlingCurrentVersion, powerThrottlingExecutionSpeed, 0}
	_, _, _ = procSetProcessInformation.Call(uintptr(h), processPowerThrottling, uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state))
}
