// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Manager turns the shortcuts on and off.
type Manager struct {
	brain    Brain
	mu       sync.Mutex
	loop     *loop
	problems Problems
	lastMu   sync.Mutex
	last     string // what was dictated last, for CopyLast
	// OnDictated hears about the first dictation, so the tray can offer to copy it.
	OnDictated func()
}

// New makes a manager. Nothing happens until Apply turns it on.
func New(b Brain) *Manager { return &Manager{brain: b} }

// Apply starts or stops watching for the shortcuts.
func (m *Manager) Apply(s Settings) Problems {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	m.problems = Problems{}
	if s.On {
		m.loop, m.problems = start(m, s)
	}
	return m.problems
}

// Problems are the shortcuts that couldn't be set up.
func (m *Manager) Problems() Problems {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.problems
}

// Stop lets go of the shortcuts and the microphone.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *Manager) stopLocked() {
	if l := m.loop; l != nil {
		m.loop = nil
		l.do(l.quit)
		<-l.ended
	}
}

// CopyLast copies what was dictated last, for when it was written somewhere that didn't take it.
func (m *Manager) CopyLast() {
	m.mu.Lock()
	l := m.loop
	m.mu.Unlock()
	m.lastMu.Lock()
	text := m.last
	m.lastMu.Unlock()
	if l == nil || text == "" {
		return
	}
	if err := setClipboard(l.hwnd, []clip{textClip(text)}); err != nil {
		l.say(sentence(err))
		return
	}
	l.say("Copied. Press Ctrl+V where you want it.")
}

func (m *Manager) dictated(text string) {
	m.lastMu.Lock()
	first := m.last == ""
	m.last = text
	m.lastMu.Unlock()
	if first && m.OnDictated != nil {
		m.OnDictated()
	}
}

const (
	wmPaint      = 0x000F
	wmEraseBkgnd = 0x0014
	wmTimer      = 0x0113
	wmHotKey     = 0x0312
	wmApp        = 0x8000

	hotDictate = 1
	hotRewrite = 2
	hotEscape  = 3
	hotEscape2 = 4 // with the dictation shortcut's Ctrl, Alt… still held

	noRepeat = 0x4000
)

// loop is the thread that has the shortcuts, the menu and the little panel at the bottom of the
// screen. The fields without a note are only used on that thread (see do).
type loop struct {
	m        *Manager
	set      Settings
	dictate  Shortcut
	rewrite  Shortcut
	hwnd     uintptr // hidden; has the shortcuts, the menu and the clipboard. Never changes
	panel    uintptr
	ended    chan struct{} // closed when it's all over
	jobs     chan func()   // done one at a time, in order
	callMu   sync.Mutex
	calls    []func()
	quitting bool

	rec     *recorder
	recFrom uintptr // the window that was in front
	recAt   time.Time
	latched bool        // goes on until the next press
	talking atomic.Bool // rec isn't nil, for other threads

	ctx     context.Context // ends when Esc is pressed
	cancel  context.CancelFunc
	waiting int  // jobs not finished yet
	rewrote bool // one of them is a rewrite
	pasted  bool // the first of them only has to put the clipboard back
	menu    bool // the menu is open
	escape  bool // Esc is ours for now

	status string // what the job says it's doing
	note   string // the last thing said
	noteTo time.Time
	shown  look
}

var (
	loops    sync.Map // hwnd → *loop
	classPtr = utf16ptr("CoffeeTalkAnywhere")
	register = sync.OnceValue(func() uintptr {
		inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
		c := wndClassEx{wndProc: syscall.NewCallback(wndProc), instance: inst, className: classPtr}
		c.size = uint32(unsafe.Sizeof(c))
		pRegisterClass.Call(uintptr(unsafe.Pointer(&c)))
		return inst
	})
)

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if v, ok := loops.Load(hwnd); ok {
		if v.(*loop).handle(hwnd, uint32(msg), wParam) {
			return 0
		}
		if msg == wmEraseBkgnd {
			return 1
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wParam, lParam)
	return r
}

// guard keeps a mistake here from closing all of CoffeeTalk.
func guard(what string) {
	if e := recover(); e != nil {
		log.Printf("other apps: %s: %v\n%s", what, e, debug.Stack())
	}
}

func start(m *Manager, s Settings) (*loop, Problems) {
	l := &loop{m: m, set: s, ended: make(chan struct{}), jobs: make(chan func(), 100)}
	l.ctx, l.cancel = context.WithCancel(context.Background())
	ready := make(chan Problems)
	go l.run(ready)
	p, ok := <-ready
	if !ok {
		return nil, Problems{Dictate: "Windows didn't let CoffeeTalk set this up", Rewrite: "Windows didn't let CoffeeTalk set this up"}
	}
	go func() {
		for job := range l.jobs {
			func() {
				defer guard("job")
				job()
			}()
			l.do(func() { l.waiting--; l.status, l.pasted = "", false; l.refresh() })
		}
	}()
	return l, p
}

func (l *loop) run(ready chan Problems) {
	defer close(l.ended)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inst := register()
	const popup, tool, topmost, noActivate, layered, clickThrough = 0x80000000, 0x80, 0x8, 0x08000000, 0x80000, 0x20
	title := utf16ptr("CoffeeTalk")
	window := func(ex uintptr) uintptr {
		h, _, _ := pCreateWindow.Call(ex, uintptr(unsafe.Pointer(classPtr)), uintptr(unsafe.Pointer(title)), popup, 0, 0, 0, 0, 0, 0, inst, 0)
		return h
	}
	l.hwnd = window(tool)
	l.panel = window(tool | topmost | noActivate | layered | clickThrough)
	if l.hwnd == 0 || l.panel == 0 {
		close(ready)
		return
	}
	pSetLayered.Call(l.panel, 0, 245, 2)
	loops.Store(l.hwnd, l)
	loops.Store(l.panel, l)
	defer func() {
		for id := uintptr(hotDictate); id <= hotEscape2; id++ {
			pUnregisterHotKey.Call(l.hwnd, id)
		}
		if l.rec != nil {
			l.rec.stop()
		}
		l.callMu.Lock()
		l.quitting = true
		l.calls = nil
		l.callMu.Unlock()
		l.cancel()
		close(l.jobs) // nothing adds to it after this thread
		for _, h := range []uintptr{l.hwnd, l.panel} {
			loops.Delete(h)
			pDestroyWindow.Call(h)
		}
	}()
	var p Problems
	l.dictate, p.Dictate = l.claim(hotDictate, l.set.Dictate)
	l.rewrite, p.Rewrite = l.claim(hotRewrite, l.set.Rewrite)
	ready <- p
	var msg message
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// claim asks Windows for a shortcut.
func (l *loop) claim(id uintptr, text string) (Shortcut, string) {
	if text == "" {
		return Shortcut{}, "" // turned off
	}
	s, err := ParseShortcut(text)
	if err != nil {
		return s, err.Error()
	}
	r, _, err := pRegisterHotKey.Call(l.hwnd, id, uintptr(s.Mods|noRepeat), uintptr(s.Key))
	if r == 0 {
		if err == windows.ERROR_HOTKEY_ALREADY_REGISTERED {
			return s, fmt.Sprintf("Another program already uses %s. Pick another shortcut.", s)
		}
		return s, fmt.Sprintf("Windows didn't let CoffeeTalk use %s. Pick another shortcut.", s)
	}
	return s, ""
}

// do runs something on the loop's thread. After it has quit, nothing happens.
func (l *loop) do(f func()) {
	l.callMu.Lock()
	defer l.callMu.Unlock()
	if !l.quitting {
		l.calls = append(l.calls, f)
		pPostMessage.Call(l.hwnd, wmApp, 0, 0)
	}
}

func (l *loop) quit() {
	if l.menu {
		pEndMenu.Call()
	}
	pPostQuitMessage.Call(0)
}

func (l *loop) handle(hwnd uintptr, msg uint32, wParam uintptr) bool {
	defer guard("message")
	switch msg {
	case wmPaint:
		if hwnd == l.panel {
			l.paint()
			return true
		}
	case wmApp:
		l.callMu.Lock()
		calls := l.calls
		l.calls = nil
		l.callMu.Unlock()
		for _, f := range calls {
			f()
		}
		return true
	case wmTimer:
		l.tick()
		return true
	case wmHotKey:
		switch wParam {
		case hotDictate:
			unmenu(l.dictate)
			l.pressedDictate()
		case hotRewrite:
			unmenu(l.rewrite)
			l.pressedRewrite()
		default:
			l.pressedEscape()
		}
		return true
	}
	return false
}

// unmenu presses a key that doesn't exist: letting go of Alt or Win with nothing pressed in
// between would open a program's menu or the Start menu.
func unmenu(s Shortcut) {
	if s.Mods&(modAlt|modWin) != 0 {
		send(key(vkNothing, 0), key(vkNothing, keyUp))
	}
}

func sentence(err error) string {
	s := err.Error()
	if s != "" {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	return strings.TrimRight(s, ".") + "."
}

// say shows something for a few seconds. It works from any thread.
func (l *loop) say(text string) {
	l.do(func() {
		l.note, l.noteTo = text, time.Now().Add(2*time.Second+time.Duration(len(text))*50*time.Millisecond)
		l.refresh()
	})
}

func (l *loop) doing(text string) { l.do(func() { l.status = text; l.refresh() }) }

// add queues a job. ctx ends when the person presses Esc.
func (l *loop) add(job func(ctx context.Context)) {
	ctx := l.ctx
	select {
	case l.jobs <- func() {
		if ctx.Err() == nil {
			job(ctx)
		}
	}:
		l.waiting++
	default:
	}
}

// ---------- dictating ----------

func (l *loop) pressedDictate() {
	if l.menu {
		return
	}
	if l.rec != nil {
		if l.latched {
			l.finishTalking()
		}
		return
	}
	if p := l.m.brain.Problem(true); p != "" {
		l.say(p)
		return
	}
	go l.m.brain.Warm()
	l.rec, l.recFrom, l.recAt, l.latched, l.note = openMic(), foreground(), time.Now(), false, ""
	l.refresh()
}

// tick runs 25 times a second while there's something to see.
func (l *loop) tick() {
	if l.rec != nil {
		held := isDown(l.dictate.Key)
		_, _, err := l.rec.state()
		switch {
		case err != nil:
			l.rec.stop()
			l.rec = nil
			l.say(sentence(err))
		case time.Since(l.recAt) > longestTalk:
			l.finishTalking()
		case !held && !l.latched && time.Since(l.recAt) < tapTime:
			l.latched = true
		case !held && !l.latched:
			l.finishTalking()
		}
	}
	l.refresh()
}

func (l *loop) finishTalking() {
	rec, from, key := l.rec, l.recFrom, l.dictate.Key
	l.rec = nil
	l.add(func(ctx context.Context) {
		pcm, heard, err := rec.stop()
		if err != nil {
			l.say(sentence(err))
			return
		}
		if !heard {
			l.say("CoffeeTalk didn't hear anything. Check the microphone in Windows Settings → Sound.")
			return
		}
		l.doing("Writing it down…")
		text, err := l.m.brain.Dictate(ctx, wavFile(pcm), l.set.Tidy)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			l.say(sentence(err))
			return
		}
		if text = strings.TrimSpace(text); text == "" {
			l.say("CoffeeTalk didn't catch that. Try again?")
			return
		}
		l.m.dictated(text)
		handsOff(l.talking.Load, key)
		l.write(ctx, from, text)
	})
	l.refresh()
}

// write puts dictated text where the cursor is.
func (l *loop) write(ctx context.Context, hwnd uintptr, text string) {
	if ctx.Err() != nil {
		return
	}
	if hwnd == 0 || foreground() != hwnd {
		l.handOver(text, "You moved to another window, so your words are copied instead.")
		return
	}
	if _, elevated := owner(hwnd); elevated {
		l.handOver(text, "That program runs as administrator, so your words are copied instead.")
		return
	}
	if isTerminal(hwnd) {
		// A new line would run the command.
		if !typeText(strings.Join(strings.Fields(text), " ") + " ") {
			l.handOver(text, "Windows didn't let CoffeeTalk type there, so your words are copied instead.")
		}
		return
	}
	after, err := paste(l.hwnd, text+" ") // the space is for the next sentence
	if err != nil {
		l.handOver(text, sentence(err)+" Your words are copied instead.")
		return
	}
	l.finish(after)
}

// finish waits for the end of pasting. There's nothing left to stop, so Esc works as usual again.
func (l *loop) finish(after func()) {
	l.do(func() { l.status, l.pasted = "", true; l.refresh() })
	after()
}

// handOver leaves text on the clipboard when it can't be written where it should go.
func (l *loop) handOver(text, why string) {
	if err := setClipboard(l.hwnd, []clip{textClip(text)}); err != nil {
		l.say(why + " " + sentence(err))
		return
	}
	l.say(why + " Press Ctrl+V where you want them.")
}

// ---------- rewriting ----------

func (l *loop) pressedRewrite() {
	if l.menu || l.rec != nil || l.rewrote {
		return // Esc stops one that's going on
	}
	from := foreground()
	l.rewrote, l.note = true, ""
	l.add(func(ctx context.Context) {
		defer l.do(func() { l.rewrote = false })
		if msg := l.rewriteIn(ctx, from); msg != "" && ctx.Err() == nil {
			l.say(msg)
		}
	})
	l.refresh()
}

// rewriteIn changes the text selected in a window, and returns what to tell the person.
func (l *loop) rewriteIn(ctx context.Context, hwnd uintptr) string {
	exe, elevated := owner(hwnd)
	switch {
	case hwnd == 0 || foreground() != hwnd:
		return "Click in the text you want to change, select it, and try again."
	case elevated:
		return "That program runs as administrator, so CoffeeTalk can't reach its text."
	case isTerminal(hwnd):
		return "This doesn't work in a terminal window."
	}
	if p := l.m.brain.Problem(false); p != "" {
		return p
	}
	handsOff(l.talking.Load, l.rewrite.Key)
	text, err := copySelection(l.hwnd, exe)
	if err != nil {
		return sentence(err)
	}
	if strings.TrimSpace(text) == "" {
		return "Select some text first, then press " + l.rewrite.String() + "."
	}
	style := l.choose()
	toFront(hwnd)
	if style == "" || ctx.Err() != nil {
		return ""
	}
	l.doing("Rewriting…")
	out, err := l.m.brain.Rewrite(ctx, style, text, l.doing)
	if err != nil {
		return sentence(err)
	}
	if out == text {
		return "There was nothing to change."
	}
	// Only over the same words. Someone may have clicked elsewhere while a model was loading.
	still := foreground() == hwnd
	if still {
		handsOff(l.talking.Load)
		again, err := copySelection(l.hwnd, exe)
		still = err == nil && again == text && foreground() == hwnd
	}
	if ctx.Err() != nil {
		return ""
	}
	if !still {
		if err := setClipboard(l.hwnd, []clip{textClip(out)}); err != nil {
			return sentence(err)
		}
		return "Your text isn't selected any more, so the new version is copied. Press Ctrl+V where you want it."
	}
	after, err := paste(l.hwnd, out)
	if err != nil {
		return sentence(err)
	}
	l.say("Done. Ctrl+Z brings the old text back.")
	l.finish(after)
	return ""
}

// choose opens the menu by the mouse and waits for an answer: a style's ID, or "".
func (l *loop) choose() string {
	picked := make(chan int, 1)
	l.do(func() {
		defer func() { l.menu = false }()
		h, _, _ := pCreatePopupMenu.Call()
		defer pDestroyMenu.Call(h)
		for i, s := range Styles {
			pAppendMenu.Call(h, 0, uintptr(i+1), uintptr(unsafe.Pointer(utf16ptr(s.Label))))
		}
		var p point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		l.menu = true
		toFront(l.hwnd)                                                                          // or the menu wouldn't hear the keyboard, or close on a click elsewhere
		n, _, _ := pTrackPopupMenu.Call(h, 0x100|0x80, uintptr(p.x), uintptr(p.y), 0, l.hwnd, 0) // TPM_RETURNCMD | TPM_NONOTIFY
		picked <- int(n)
	})
	select {
	case n := <-picked:
		if n > 0 && n <= len(Styles) {
			return Styles[n-1].ID
		}
	case <-l.ended:
	}
	return ""
}

func (l *loop) pressedEscape() {
	if l.menu {
		pEndMenu.Call()
		return
	}
	if l.rec != nil {
		rec := l.rec
		l.rec = nil
		go rec.stop()
	}
	l.cancel()
	l.ctx, l.cancel = context.WithCancel(context.Background())
	l.say("Stopped.")
}
