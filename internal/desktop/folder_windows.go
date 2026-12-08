// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

package desktop

import (
	"encoding/json"
	"runtime"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

var (
	ole32                   = syscall.NewLazyDLL("ole32.dll")
	shell32                 = syscall.NewLazyDLL("shell32.dll")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	procCoUninitialize      = ole32.NewProc("CoUninitialize")
	procCoCreateInstance    = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	procSHCreateItemFromPth = shell32.NewProc("SHCreateItemFromParsingName")
)

type guid struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

var (
	clsidFileOpenDialog = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidFileOpenDialog   = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidShellItem        = guid{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// Places in the COM tables (vtables) of IFileOpenDialog and IShellItem.
const (
	vRelease        = 2
	vShow           = 3
	vSetOptions     = 9
	vGetOptions     = 10
	vSetFolder      = 12
	vSetTitle       = 17
	vSetOkLabel     = 18
	vGetResult      = 20
	vGetDisplayName = 5 // IShellItem

	fosPickFolders     = 0x20
	fosForceFileSystem = 0x40
	fosPathMustExist   = 0x800
	sigdnFileSysPath   = 0x80058000
)

func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(**[32]uintptr)(obj)
	r, _, _ := syscall.SyscallN(vtbl[index], append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func wstr(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

// pickFolder shows Windows' own "choose a folder" box and returns the folder, or "" if the
// person cancels. It runs on its own thread so the CoffeeTalk window keeps drawing.
func pickFolder(owner uintptr, start, title string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0x2|0x4) // apartment threaded, no OLE1
	defer procCoUninitialize.Call()

	var dlg unsafe.Pointer
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg))); hr != 0 || dlg == nil {
		return ""
	}
	defer comCall(dlg, vRelease)
	var opts uint32
	comCall(dlg, vGetOptions, uintptr(unsafe.Pointer(&opts)))
	comCall(dlg, vSetOptions, uintptr(opts|fosPickFolders|fosForceFileSystem|fosPathMustExist))
	if title == "" {
		title = "Choose a folder for CoffeeTalk"
	}
	comCall(dlg, vSetTitle, wstr(title))
	comCall(dlg, vSetOkLabel, wstr("Choose this folder"))
	if start != "" {
		var item unsafe.Pointer
		if hr, _, _ := procSHCreateItemFromPth.Call(wstr(start), 0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item))); hr == 0 && item != nil {
			comCall(dlg, vSetFolder, uintptr(item))
			comCall(item, vRelease)
		}
	}
	if hr := comCall(dlg, vShow, owner); hr != 0 {
		return "" // cancelled (or it failed)
	}
	var item unsafe.Pointer
	if hr := comCall(dlg, vGetResult, uintptr(unsafe.Pointer(&item))); hr != 0 || item == nil {
		return ""
	}
	defer comCall(item, vRelease)
	var name *uint16
	if hr := comCall(item, vGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name))); hr != 0 || name == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return windows.UTF16PtrToString(name)
}

// bindFolderPicker gives the page kaffepratPickFolder(start, title). The answer comes back through
// window.kaffepratFolderPicked(path), because the box can't be shown while the page waits.
func bindFolderPicker(w webview2.WebView) {
	_ = w.Bind("kaffepratPickFolder", func(start, title string) {
		owner := uintptr(w.Window())
		go func() {
			path := pickFolder(owner, start, title)
			b, _ := json.Marshal(path)
			w.Dispatch(func() {
				w.Eval("window.kaffepratFolderPicked && window.kaffepratFolderPicked(" + string(b) + ")")
			})
		}()
	})
}
