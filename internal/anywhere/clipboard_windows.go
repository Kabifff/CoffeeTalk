// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"encoding/binary"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Text gets in and out of other programs through the clipboard, as every program knows Ctrl+C and
// Ctrl+V. What the person had copied is put back afterwards.

const (
	cfDIB     = 8
	cfUnicode = 13
	cfFiles   = 15
	cfDIBV5   = 17
)

type clip struct {
	format uint32
	data   []byte
}

func format(name string) uint32 {
	f, _, _ := pRegisterFormat.Call(uintptr(unsafe.Pointer(utf16ptr(name))))
	return uint32(f)
}

// keptFormats are what's saved and put back: words, their formatting, pictures and files. Programs
// offer others too, but those often stand for something in the program that only it can hand over.
var keptFormats = sync.OnceValue(func() []uint32 {
	list := []uint32{cfUnicode, cfFiles}
	for _, n := range []string{"HTML Format", "Rich Text Format", "PNG", "Csv", "Preferred DropEffect", "Shell IDList Array",
		"Chromium Web Custom MIME Data Format", "ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"} {
		if f := format(n); f != 0 {
			list = append(list, f)
		}
	}
	return list
})

// private keeps text that's only passing through out of the clipboard history (Win+V) and other devices.
func private() []clip {
	return []clip{{format("ExcludeClipboardContentFromMonitorProcessing"), make([]byte, 4)},
		{format("CanIncludeInClipboardHistory"), make([]byte, 4)}, {format("CanUploadToCloudClipboard"), make([]byte, 4)}}
}

const largestClip = 128 << 20

// withClipboard runs f with the clipboard open. Another program may have it open for a moment.
func withClipboard(hwnd uintptr, f func() error) error {
	runtime.LockOSThread() // it's open for one thread
	defer runtime.UnlockOSThread()
	for range 50 {
		if r, _, _ := pOpenClipboard.Call(hwnd); r != 0 {
			defer pCloseClipboard.Call()
			return f()
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.New("another program is using the clipboard. Try again")
}

func has(f uint32) bool {
	r, _, _ := pClipboardHas.Call(uintptr(f))
	return r != 0
}

// read copies one format out of the open clipboard.
func read(f uint32) []byte {
	if !has(f) {
		return nil
	}
	h, _, _ := pGetClipboardData.Call(uintptr(f))
	if h == 0 {
		return nil
	}
	size, _, _ := pGlobalSize.Call(h)
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return nil
	}
	defer pGlobalUnlock.Call(h)
	if size == 0 || size > largestClip {
		return nil
	}
	return append([]byte(nil), unsafe.Slice((*byte)(at(p)), size)...)
}

// saveClipboard remembers what's copied.
func saveClipboard(hwnd uintptr) (list []clip, err error) {
	err = withClipboard(hwnd, func() error {
		formats := keptFormats()
		if has(cfDIBV5) {
			formats = append(formats[:len(formats):len(formats)], cfDIBV5)
		} else {
			formats = append(formats[:len(formats):len(formats)], cfDIB)
		}
		for _, f := range formats {
			if b := read(f); b != nil {
				list = append(list, clip{f, b})
			}
		}
		return nil
	})
	return list, err
}

// setClipboard replaces what's copied.
func setClipboard(hwnd uintptr, list []clip) error {
	return withClipboard(hwnd, func() error {
		pEmptyClipboard.Call()
		done := map[uint32]bool{}
		for _, c := range list {
			if c.format == 0 || len(c.data) == 0 || done[c.format] {
				continue
			}
			done[c.format] = true
			h, _, _ := pGlobalAlloc.Call(2, uintptr(len(c.data))) // GMEM_MOVEABLE
			p, _, _ := pGlobalLock.Call(h)
			if p == 0 {
				return errors.New("there isn't enough memory to copy that")
			}
			copy(unsafe.Slice((*byte)(at(p)), len(c.data)), c.data)
			pGlobalUnlock.Call(h)
			if r, _, err := pSetClipboardData.Call(uintptr(c.format), h); r == 0 {
				pGlobalFree.Call(h)
				return err
			}
		}
		return nil
	})
}

func textClip(text string) clip {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	u := append(utf16.Encode([]rune(strings.ReplaceAll(text, "\x00", ""))), 0)
	b := make([]byte, 2*len(u))
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[2*i:], v)
	}
	return clip{cfUnicode, b}
}

func clipText(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i:])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return strings.ReplaceAll(string(utf16.Decode(u)), "\r\n", "\n")
}

func clipboardChanges() uint32 {
	n, _, _ := pClipboardSequence.Call()
	return uint32(n)
}

// copySelection gets the text that's selected in the window in front, or "", and leaves the
// clipboard as it was.
func copySelection(hwnd uintptr, exe string) (string, error) {
	saved, err := saveClipboard(hwnd)
	if err != nil {
		return "", err
	}
	before := clipboardChanges()
	vk := uint16('C')
	if hasTerminal(exe) {
		vk = vkInsert
	}
	if !pressCtrl(vk) {
		return "", errBlocked
	}
	for range 60 {
		time.Sleep(20 * time.Millisecond)
		if clipboardChanges() == before {
			continue
		}
		text := ""
		for range 15 { // some programs empty it first and add the text a moment later
			if err = withClipboard(hwnd, func() error { text = clipText(read(cfUnicode)); return nil }); err != nil || text != "" {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if e := setClipboard(hwnd, append(saved, private()...)); err == nil {
			err = e
		}
		return text, err
	}
	return "", nil
}

// pasteTime is how long a program gets to pick up what's pasted before the old clipboard is back.
const pasteTime = 1200 * time.Millisecond

// paste writes text into the window in front, over anything that's selected. The function it
// returns waits, then puts back what was copied before.
func paste(hwnd uintptr, text string) (after func(), err error) {
	saved, err := saveClipboard(hwnd)
	if err != nil {
		return nil, err
	}
	putBack := func() {
		// If something else was copied since, that stays.
		if o, _, _ := pClipboardOwner.Call(); o == hwnd {
			_ = setClipboard(hwnd, append(saved, private()...))
		}
	}
	if err := setClipboard(hwnd, append([]clip{textClip(text)}, private()...)); err != nil {
		putBack()
		return nil, err
	}
	if !pressCtrl('V') {
		putBack()
		return nil, errBlocked
	}
	return func() { time.Sleep(pasteTime); putBack() }, nil
}

var errBlocked = errors.New("Windows didn't let CoffeeTalk type there")
