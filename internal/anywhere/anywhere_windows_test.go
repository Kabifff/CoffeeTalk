// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package anywhere

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// These press real keys in a real text box, so they need a desktop nobody else is using.

type fakeBrain struct {
	mu      sync.Mutex
	said    string
	heard   int
	asked   []string
	rewrite func(ctx context.Context, text string) string
	problem string
}

func (b *fakeBrain) Problem(bool) string { b.mu.Lock(); defer b.mu.Unlock(); return b.problem }
func (b *fakeBrain) Warm()               {}
func (b *fakeBrain) Dictate(ctx context.Context, wav []byte, tidy bool) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.heard = len(wav)
	return b.said, nil
}
func (b *fakeBrain) Rewrite(ctx context.Context, style, text string, status func(string)) (string, error) {
	b.mu.Lock()
	b.asked = append(b.asked, style+": "+text)
	f := b.rewrite
	b.mu.Unlock()
	return f(ctx, text), ctx.Err()
}

func (b *fakeBrain) set(f func()) { b.mu.Lock(); defer b.mu.Unlock(); f() }

// textBox opens a window that's one big text box, and returns it.
func textBox(t *testing.T, title string) uintptr {
	t.Helper()
	made := make(chan uintptr)
	go func() {
		runtime.LockOSThread()
		h, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(utf16ptr("EDIT"))), uintptr(unsafe.Pointer(utf16ptr(""))),
			0x10CF0000|0x4, 100, 100, 600, 300, 0, 0, 0, 0) // WS_OVERLAPPEDWINDOW | WS_VISIBLE | ES_MULTILINE
		made <- h
		var msg message
		for {
			if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	h := <-made
	if h == 0 {
		t.Fatal("no text box")
	}
	t.Cleanup(func() { pPostMessage.Call(h, 0x10, 0, 0) })
	return h
}

func boxText(h uintptr) string {
	var buf [4096]uint16
	user32.NewProc("SendMessageW").Call(h, 0x0D, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0]))) // WM_GETTEXT
	b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), 2*len(buf))
	return clipText(b)
}

func setBox(h uintptr, text string) {
	user32.NewProc("SendMessageW").Call(h, 0x0C, 0, uintptr(unsafe.Pointer(utf16ptr(text)))) // WM_SETTEXT
	user32.NewProc("SendMessageW").Call(h, 0xB1, 0, ^uintptr(0))                             // EM_SETSEL: all of it
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 250 {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s didn't happen", what)
}

func hold(s Shortcut, d time.Duration) {
	var down, up []input
	for _, m := range []struct {
		bit uint32
		vk  uint16
	}{{modCtrl, vkCtrl}, {modAlt, vkAlt}, {modShift, vkShift}} {
		if s.Mods&m.bit != 0 {
			down = append(down, key(m.vk, 0))
			up = append(up, key(m.vk, keyUp))
		}
	}
	send(append(down, key(uint16(s.Key), 0))...)
	time.Sleep(d)
	send(append([]input{key(uint16(s.Key), keyUp)}, up...)...)
}

func TestInAnotherProgram(t *testing.T) {
	box := textBox(t, "one")
	if !toFront(box) {
		t.Skip("no desktop to type on")
	}
	sound := bytes.Repeat([]byte{0, 32}, sampleRate/2)
	openMic = func() *recorder {
		r := &recorder{quit: make(chan struct{}), done: make(chan struct{}), pcm: sound, open: true, now: .1, top: .25}
		close(r.done)
		return r
	}
	defer func() { openMic = record }()

	b := &fakeBrain{said: "Hello there."}
	m := New(b)
	offered := make(chan bool, 1)
	m.OnDictated = func() { offered <- true }
	if p := m.Apply(Settings{On: true, Dictate: DefaultDictate, Rewrite: DefaultRewrite}); p != (Problems{}) {
		t.Fatalf("shortcuts: %+v", p)
	}
	defer m.Stop()
	l := m.loop
	dictate, rewrite := l.dictate, l.rewrite
	idle := func() bool {
		c := make(chan bool, 1)
		l.do(func() { c <- l.rec == nil && l.waiting == 0 && !l.escape })
		return <-c
	}
	noted := func() string {
		c := make(chan string, 1)
		l.do(func() { c <- l.note })
		return <-c
	}
	copied := func() (list []clip) { list, _ = saveClipboard(l.hwnd); return }
	html := format("HTML Format")
	before := func(t *testing.T) {
		t.Helper()
		if err := setClipboard(l.hwnd, []clip{textClip("copied before"), {html, []byte("<b>copied before</b>")}}); err != nil {
			t.Fatal(err)
		}
	}
	unchanged := func(t *testing.T) {
		t.Helper()
		got := copied()
		if len(got) < 2 || clipText(got[0].data) != "copied before" || !strings.HasPrefix(string(got[1].data), "<b>copied before</b>") {
			t.Errorf("the clipboard has %d formats, starting with %q", len(got), clipText(got[0].data))
		}
	}

	t.Run("hold and talk", func(t *testing.T) {
		before(t)
		setBox(box, "")
		hold(dictate, 600*time.Millisecond)
		waitFor(t, "writing", func() bool { return boxText(box) == "Hello there. " })
		waitFor(t, "finishing", idle)
		unchanged(t)
		if b.heard != 44+len(sound) {
			t.Errorf("heard %d bytes", b.heard)
		}
		select {
		case <-offered:
		default:
			t.Error("the tray wasn't told")
		}
	})

	t.Run("tap, talk, tap", func(t *testing.T) {
		b.set(func() { b.said = "First line.\nSecond line: æøå 🎙" })
		setBox(box, "")
		hold(dictate, 60*time.Millisecond)
		time.Sleep(time.Second)
		if boxText(box) != "" || idle() {
			t.Fatal("it stopped listening")
		}
		hold(dictate, 60*time.Millisecond)
		waitFor(t, "writing", func() bool { return boxText(box) == "First line.\nSecond line: æøå 🎙 " })
		waitFor(t, "finishing", idle)
	})

	t.Run("Esc stops it", func(t *testing.T) {
		setBox(box, "")
		hold(dictate, 60*time.Millisecond)
		time.Sleep(200 * time.Millisecond)
		send(key(vkEscape, 0), key(vkEscape, keyUp))
		waitFor(t, "stopping", idle)
		time.Sleep(300 * time.Millisecond)
		if got := boxText(box); got != "" {
			t.Errorf("wrote %q", got)
		}
	})

	t.Run("fix", func(t *testing.T) {
		before(t)
		b.set(func() {
			b.rewrite = func(_ context.Context, s string) string { return strings.ReplaceAll(s, "teh", "the") }
		})
		setBox(box, "teh cat\r\nand teh dog")
		hold(rewrite, 100*time.Millisecond)
		waitFor(t, "the menu", func() bool { return foreground() == l.hwnd })
		time.Sleep(200 * time.Millisecond)
		send(key('F', 0), key('F', keyUp))
		waitFor(t, "fixing", func() bool { return boxText(box) == "the cat\nand the dog" })
		waitFor(t, "finishing", idle)
		unchanged(t)
		if got := strings.Join(b.asked, "|"); got != "fix: teh cat\nand teh dog" {
			t.Errorf("asked %q", got)
		}
	})

	t.Run("closing the menu", func(t *testing.T) {
		setBox(box, "teh cat")
		hold(rewrite, 100*time.Millisecond)
		waitFor(t, "the menu", func() bool { return foreground() == l.hwnd })
		time.Sleep(200 * time.Millisecond)
		send(key(vkEscape, 0), key(vkEscape, keyUp))
		waitFor(t, "finishing", idle)
		if boxText(box) != "teh cat" || foreground() != box || len(b.asked) != 1 {
			t.Errorf("text %q, asked %d times", boxText(box), len(b.asked))
		}
	})

	t.Run("nothing selected", func(t *testing.T) {
		before(t)
		setBox(box, "teh cat")
		user32.NewProc("SendMessageW").Call(box, 0xB1, 0, 0)
		hold(rewrite, 100*time.Millisecond)
		waitFor(t, "a hint", func() bool { return strings.HasPrefix(noted(), "Select some text first") })
		waitFor(t, "finishing", idle)
		unchanged(t)
	})

	t.Run("something else selected meanwhile", func(t *testing.T) {
		setBox(box, "teh cat")
		b.set(func() {
			b.rewrite = func(context.Context, string) string {
				user32.NewProc("SendMessageW").Call(box, 0xB1, 4, 7) // only "cat"
				return "the cat"
			}
		})
		hold(rewrite, 100*time.Millisecond)
		waitFor(t, "the menu", func() bool { return foreground() == l.hwnd })
		time.Sleep(200 * time.Millisecond)
		send(key('F', 0), key('F', keyUp))
		waitFor(t, "copying", func() bool { c := copied(); return len(c) > 0 && clipText(c[0].data) == "the cat" })
		waitFor(t, "finishing", idle)
		if got := boxText(box); got != "teh cat" {
			t.Errorf("text %q", got)
		}
	})

	t.Run("another window in front", func(t *testing.T) {
		b.set(func() { b.said = "Hello there." })
		setBox(box, "")
		other := textBox(t, "two")
		toFront(box)
		hold(dictate, 60*time.Millisecond)
		time.Sleep(300 * time.Millisecond)
		if !toFront(other) {
			t.Fatal("no second window")
		}
		hold(dictate, 60*time.Millisecond)
		waitFor(t, "copying", func() bool { c := copied(); return len(c) > 0 && clipText(c[0].data) == "Hello there." })
		waitFor(t, "finishing", idle)
		if boxText(box) != "" || boxText(other) != "" {
			t.Errorf("wrote %q and %q", boxText(box), boxText(other))
		}
		before(t)
		m.CopyLast()
		if c := copied(); len(c) == 0 || clipText(c[0].data) != "Hello there." {
			t.Error("the last dictation wasn't copied")
		}
	})

	t.Run("a shortcut that's taken", func(t *testing.T) {
		m2 := New(b)
		defer m2.Stop()
		if p := m2.Apply(Settings{On: true, Dictate: DefaultDictate, Rewrite: "Ctrl+Alt+F9"}); !strings.Contains(p.Dictate, "already uses Ctrl+Alt+D") || p.Rewrite != "" {
			t.Errorf("problems: %+v", p)
		}
	})

	t.Run("off", func(t *testing.T) {
		m.Apply(Settings{})
		toFront(box)
		setBox(box, "")
		n := b.heard
		b.set(func() { b.heard = 0 })
		hold(dictate, 500*time.Millisecond)
		time.Sleep(300 * time.Millisecond)
		if b.heard != 0 {
			t.Errorf("still listening (%d)", n)
		}
	})
}

// TestMicrophone only checks that recording ends cleanly: there may be no microphone.
func TestMicrophone(t *testing.T) {
	r := record()
	time.Sleep(700 * time.Millisecond)
	pcm, heard, err := r.stop()
	t.Logf("%d bytes, heard something: %v, %v", len(pcm), heard, err)
	if err == nil && len(pcm) < sampleRate/2 {
		t.Errorf("only %d bytes in 0.7 seconds", len(pcm))
	}
}
