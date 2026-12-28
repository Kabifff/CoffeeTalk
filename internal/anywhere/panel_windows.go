// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"time"
	"unsafe"
)

// The panel at the bottom of the screen: what CoffeeTalk is doing in another program. It never
// takes the keyboard or the mouse.

// look is everything the panel shows.
type look struct {
	text string
	mic  bool
	bars int // how loud, from 0 to barCount
}

const barCount = 12

func rgb(hex uint32) uintptr { // Windows wants blue first
	return uintptr(hex&0xFF<<16 | hex&0xFF00 | hex>>16)
}

// The colors of the menu in CoffeeTalk's own window (--side-bg and so on in styles.css).
var (
	panelBack  = rgb(0x2F6B69)
	panelInk   = rgb(0xFBF3DC)
	panelLight = rgb(0xDDA63F)
	panelDim   = rgb(0x4C807C)
)

// refresh shows what's going on now, or hides the panel, and has Esc only while there's something to stop.
func (l *loop) refresh() {
	var v look
	switch {
	case l.rec != nil:
		open, loud, _ := l.rec.state()
		v.text = "Getting the microphone ready…"
		if open {
			v.mic = true
			v.bars = min(int(loud*80), barCount)
			v.text = "Listening… let go when you’re done"
			if l.latched {
				v.text = "Listening… press " + l.dictate.String() + " when you’re done"
			}
		}
	case l.status != "":
		v.text = l.status
	case time.Now().Before(l.noteTo) && l.note != "":
		v.text = l.note
	}
	l.talking.Store(l.rec != nil)
	if busy := l.rec != nil || l.waiting > 1 || l.waiting == 1 && !l.pasted; busy != l.escape {
		l.escape = busy
		if busy {
			pRegisterHotKey.Call(l.hwnd, hotEscape, noRepeat, vkEscape)
			if l.dictate.Mods != 0 {
				pRegisterHotKey.Call(l.hwnd, hotEscape2, uintptr(l.dictate.Mods|noRepeat), vkEscape)
			}
		} else {
			pUnregisterHotKey.Call(l.hwnd, hotEscape)
			pUnregisterHotKey.Call(l.hwnd, hotEscape2)
		}
	}
	if l.rec != nil || v.text != "" {
		pSetTimer.Call(l.hwnd, 1, 40, 0)
	} else {
		pKillTimer.Call(l.hwnd, 1)
	}
	if v == l.shown {
		return
	}
	resize := v.text != l.shown.text || v.mic != l.shown.mic
	l.shown = v
	if v.text == "" {
		pShowWindow.Call(l.panel, 0)
		return
	}
	if resize {
		l.place()
	}
	pInvalidateRect.Call(l.panel, 0, 0)
}

// scale gives sizes for the screen the panel is on.
func (l *loop) scale(mon uintptr) func(int32) int32 {
	dpi, y := uint32(96), uint32(96)
	if pGetDpiForMonitor.Find() == nil {
		pGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dpi)), uintptr(unsafe.Pointer(&y)))
	}
	if dpi == 0 {
		dpi = 96
	}
	return func(n int32) int32 { return n * int32(dpi) / 96 }
}

func panelFont(size int32) uintptr {
	f, _, _ := pCreateFont.Call(uintptr(-size), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16ptr("Segoe UI"))))
	return f
}

const wrapped = 0x10 | 0x800 // DT_WORDBREAK | DT_NOPREFIX

// place gives the panel its size and puts it at the bottom of the screen that's being used.
func (l *loop) place() {
	mon, _, _ := pMonitorFromWindow.Call(foreground(), 1)
	mi := monitorInfo{work: rect{0, 0, 1280, 720}}
	mi.size = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi)))
	px := l.scale(mon)

	dc, _, _ := pGetDC.Call(l.panel)
	font := panelFont(px(16))
	old, _, _ := pSelectObject.Call(dc, font)
	r := rect{right: min(px(560), mi.work.right-mi.work.left-px(80))}
	pDrawText.Call(dc, uintptr(unsafe.Pointer(utf16ptr(l.shown.text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), wrapped|0x400) // DT_CALCRECT
	pSelectObject.Call(dc, old)
	pDeleteObject.Call(font)
	pReleaseDC.Call(l.panel, dc)

	w, h := r.right+px(40), r.bottom+px(24)
	if l.shown.mic {
		w += px(barCount*6 + 12)
	}
	x := mi.work.left + (mi.work.right-mi.work.left-w)/2
	y := mi.work.bottom - h - px(28)
	rgn, _, _ := pCreateRoundRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(px(22)), uintptr(px(22)))
	pSetWindowRgn.Call(l.panel, rgn, 0)
	const noActivate, show = 0x10, 0x40
	pSetWindowPos.Call(l.panel, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(h), noActivate|show) // HWND_TOPMOST
}

func (l *loop) paint() {
	var ps paintStruct
	screen, _, _ := pBeginPaint.Call(l.panel, uintptr(unsafe.Pointer(&ps)))
	if screen == 0 {
		return
	}
	defer pEndPaint.Call(l.panel, uintptr(unsafe.Pointer(&ps)))
	var r rect
	pGetClientRect.Call(l.panel, uintptr(unsafe.Pointer(&r)))
	mon, _, _ := pMonitorFromWindow.Call(l.panel, 2)
	px := l.scale(mon)

	// Drawn out of sight first, so the moving bars don't flicker.
	dc, _, _ := pCreateCompatibleDC.Call(screen)
	bm, _, _ := pCreateCompatibleBM.Call(screen, uintptr(r.right), uintptr(r.bottom))
	oldBM, _, _ := pSelectObject.Call(dc, bm)
	fill := func(r rect, color uintptr) {
		b, _, _ := pCreateSolidBrush.Call(color)
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), b)
		pDeleteObject.Call(b)
	}
	fill(r, panelBack)
	in := rect{px(20), px(12), r.right - px(20), r.bottom - px(12)}
	if l.shown.mic {
		mid := r.bottom / 2
		for i := range int32(barCount) {
			color, half := panelDim, px(2)
			if int(i) < l.shown.bars {
				color, half = panelLight, px(3+i/2)
			}
			x := in.left + px(i*6)
			fill(rect{x, mid - half, x + px(4), mid + half}, color)
		}
		in.left += px(barCount*6 + 12)
	}
	font := panelFont(px(16))
	oldFont, _, _ := pSelectObject.Call(dc, font)
	pSetBkMode.Call(dc, 1)
	pSetTextColor.Call(dc, panelInk)
	pDrawText.Call(dc, uintptr(unsafe.Pointer(utf16ptr(l.shown.text))), ^uintptr(0), uintptr(unsafe.Pointer(&in)), wrapped)
	pBitBlt.Call(screen, 0, 0, uintptr(r.right), uintptr(r.bottom), dc, 0, 0, 0x00CC0020) // SRCCOPY
	pSelectObject.Call(dc, oldFont)
	pDeleteObject.Call(font)
	pSelectObject.Call(dc, oldBM)
	pDeleteObject.Call(bm)
	pDeleteDC.Call(dc)
}
