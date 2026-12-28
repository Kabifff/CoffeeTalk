// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The parts of Windows this needs: windows and menus, keys, the clipboard and the microphone.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")
	winmm    = windows.NewLazySystemDLL("winmm.dll")

	pRegisterClass     = user32.NewProc("RegisterClassExW")
	pCreateWindow      = user32.NewProc("CreateWindowExW")
	pDestroyWindow     = user32.NewProc("DestroyWindow")
	pDefWindowProc     = user32.NewProc("DefWindowProcW")
	pGetMessage        = user32.NewProc("GetMessageW")
	pTranslateMessage  = user32.NewProc("TranslateMessage")
	pDispatchMessage   = user32.NewProc("DispatchMessageW")
	pPostMessage       = user32.NewProc("PostMessageW")
	pPostQuitMessage   = user32.NewProc("PostQuitMessage")
	pShowWindow        = user32.NewProc("ShowWindow")
	pSetWindowPos      = user32.NewProc("SetWindowPos")
	pSetWindowRgn      = user32.NewProc("SetWindowRgn")
	pSetLayered        = user32.NewProc("SetLayeredWindowAttributes")
	pInvalidateRect    = user32.NewProc("InvalidateRect")
	pSetTimer          = user32.NewProc("SetTimer")
	pKillTimer         = user32.NewProc("KillTimer")
	pRegisterHotKey    = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey  = user32.NewProc("UnregisterHotKey")
	pGetAsyncKeyState  = user32.NewProc("GetAsyncKeyState")
	pMapVirtualKey     = user32.NewProc("MapVirtualKeyW")
	pSendInput         = user32.NewProc("SendInput")
	pGetForeground     = user32.NewProc("GetForegroundWindow")
	pSetForeground     = user32.NewProc("SetForegroundWindow")
	pGetWindowThread   = user32.NewProc("GetWindowThreadProcessId")
	pGetClassName      = user32.NewProc("GetClassNameW")
	pGetCursorPos      = user32.NewProc("GetCursorPos")
	pMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	pCreatePopupMenu   = user32.NewProc("CreatePopupMenu")
	pAppendMenu        = user32.NewProc("AppendMenuW")
	pTrackPopupMenu    = user32.NewProc("TrackPopupMenu")
	pDestroyMenu       = user32.NewProc("DestroyMenu")
	pEndMenu           = user32.NewProc("EndMenu")
	pGetClientRect     = user32.NewProc("GetClientRect")
	pBeginPaint        = user32.NewProc("BeginPaint")
	pEndPaint          = user32.NewProc("EndPaint")
	pFillRect          = user32.NewProc("FillRect")
	pDrawText          = user32.NewProc("DrawTextW")
	pGetDC             = user32.NewProc("GetDC")
	pReleaseDC         = user32.NewProc("ReleaseDC")

	pOpenClipboard     = user32.NewProc("OpenClipboard")
	pCloseClipboard    = user32.NewProc("CloseClipboard")
	pEmptyClipboard    = user32.NewProc("EmptyClipboard")
	pGetClipboardData  = user32.NewProc("GetClipboardData")
	pSetClipboardData  = user32.NewProc("SetClipboardData")
	pClipboardHas      = user32.NewProc("IsClipboardFormatAvailable")
	pClipboardSequence = user32.NewProc("GetClipboardSequenceNumber")
	pClipboardOwner    = user32.NewProc("GetClipboardOwner")
	pRegisterFormat    = user32.NewProc("RegisterClipboardFormatW")

	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pCreateFont         = gdi32.NewProc("CreateFontW")
	pCreateRoundRgn     = gdi32.NewProc("CreateRoundRectRgn")
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBM = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pSetTextColor       = gdi32.NewProc("SetTextColor")

	pGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	pGlobalFree   = kernel32.NewProc("GlobalFree")
	pGlobalLock   = kernel32.NewProc("GlobalLock")
	pGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	pGlobalSize   = kernel32.NewProc("GlobalSize")

	pGetDpiForMonitor = shcore.NewProc("GetDpiForMonitor")
)

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }

type message struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type paintStruct struct {
	hdc         uintptr
	erase       int32
	paint       rect
	restore     int32
	incUpdate   int32
	rgbReserved [32]byte
}

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

// at turns an address Windows gave us into a pointer. The memory is Windows' own, so Go's
// collector never moves or frees it.
func at(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func utf16ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil {
		p = new(uint16)
	}
	return p
}

// ---------- the window someone is working in ----------

func foreground() uintptr {
	w, _, _ := pGetForeground.Call()
	return w
}

// toFront makes a window the one being used. Windows only allows that to the program that had the
// last input, so it's given an empty mouse event first.
func toFront(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	for range 10 {
		if foreground() == hwnd {
			return true
		}
		in := input{kind: 0} // an empty mouse event
		pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		pSetForeground.Call(hwnd)
		time.Sleep(20 * time.Millisecond)
	}
	return foreground() == hwnd
}

func className(hwnd uintptr) string {
	var buf [256]uint16
	pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:])
}

// owner is the program a window belongs to: its file name in lower case, and whether it runs as
// administrator while CoffeeTalk doesn't. Windows keeps such programs from getting our keys.
func owner(hwnd uintptr) (exe string, elevated bool) {
	var pid uint32
	pGetWindowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) == nil {
		exe = strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n])))
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		return exe, false
	}
	var t windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_QUERY, &t); err != nil {
		return exe, err == windows.ERROR_ACCESS_DENIED
	}
	defer t.Close()
	return exe, t.IsElevated()
}

// terminals take Ctrl+C as "stop the program", and a pasted new line as Enter.
func isTerminal(hwnd uintptr) bool {
	switch className(hwnd) {
	case "ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS", "mintty", "PuTTY", "KiTTY", "VirtualConsoleClass", "org.wezfurlong.wezterm":
		return true
	}
	exe, _ := owner(hwnd)
	return exe == "alacritty.exe" || exe == "wezterm-gui.exe" || exe == "tabby.exe" || exe == "hyper.exe"
}

// hasTerminal reports whether a program has a terminal inside its window, which can't be told from
// its editor. Ctrl+Insert copies there too, and never stops a program.
func hasTerminal(exe string) bool {
	switch exe {
	case "code.exe", "code - insiders.exe", "vscodium.exe", "cursor.exe", "windsurf.exe", "devenv.exe", "zed.exe":
		return true
	}
	return strings.HasSuffix(exe, "64.exe") // JetBrains: idea64.exe, pycharm64.exe…
}

// ---------- keys ----------

// input is Windows' INPUT with a KEYBDINPUT in it.
type input struct {
	kind  uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

const (
	keyUp      = 2
	keyExtra   = 1 // Insert, arrows and such, rather than the number pad
	keyUnicode = 4

	vkShift   = 0x10
	vkCtrl    = 0x11
	vkAlt     = 0x12
	vkEscape  = 0x1B
	vkInsert  = 0x2D
	vkLWin    = 0x5B
	vkRWin    = 0x5C
	vkNothing = 0xE8 // no key has this code
)

func key(vk uint16, flags uint32) input {
	scan, _, _ := pMapVirtualKey.Call(uintptr(vk), 0)
	if vk == vkInsert || vk == vkLWin || vk == vkRWin {
		flags |= keyExtra
	}
	return input{kind: 1, vk: vk, scan: uint16(scan), flags: flags}
}

func send(in ...input) bool {
	if len(in) == 0 {
		return true
	}
	n, _, _ := pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	return int(n) == len(in)
}

// press sends Ctrl and a key.
func pressCtrl(vk uint16) bool {
	return send(key(vkCtrl, 0), key(vk, 0), key(vk, keyUp), key(vkCtrl, keyUp))
}

func isDown(vk uint32) bool {
	r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

// handsOff waits until the keys of a shortcut are let go: with Alt still down, Ctrl+V would be
// something else. After a few seconds it lets go of them itself, unless they're held because the
// person is talking again already.
func handsOff(talking func() bool, also ...uint32) {
	keys := append([]uint32{vkCtrl, vkAlt, vkShift, vkLWin, vkRWin}, also...)
	for tries := 0; tries < 150; tries++ {
		down := false
		for _, k := range keys {
			down = down || isDown(k)
		}
		if !down {
			return
		}
		if talking() {
			tries = 0
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, k := range keys {
		if isDown(k) {
			send(key(uint16(k), keyUp))
		}
	}
}

// typeText types text as if on a keyboard, without the clipboard.
func typeText(text string) bool {
	var in []input
	for _, u := range utf16.Encode([]rune(text)) {
		in = append(in, input{kind: 1, scan: u, flags: keyUnicode}, input{kind: 1, scan: u, flags: keyUnicode | keyUp})
	}
	for len(in) > 0 {
		n := min(len(in), 100)
		if !send(in[:n]...) {
			return false
		}
		in = in[n:]
		time.Sleep(5 * time.Millisecond)
	}
	return true
}
