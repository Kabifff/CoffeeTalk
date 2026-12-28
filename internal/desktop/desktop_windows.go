// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

//go:build windows

// Package desktop gives CoffeeTalk its Windows window (Microsoft Edge WebView2) and tray icon.
// Closing the window keeps CoffeeTalk running in the tray so your phone can still reach it;
// choose Quit from the tray icon to stop it.
package desktop

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"fyne.io/systray"
	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
)

// Available is true where CoffeeTalk can open its own window.
const Available = true

//go:embed coffeetalk.ico
var iconICO []byte

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procMessageBox       = user32.NewProc("MessageBoxW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procSetForeground    = user32.NewProc("SetForegroundWindow")
	procAttachConsole    = kernel32.NewProc("AttachConsole")
	procSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc   = user32.NewProc("CallWindowProcW")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
)

const (
	wmClose     = 0x0010
	swHide      = 0
	swShow      = 5
	swRestore   = 9
	gwlpWndProc = ^uintptr(3) // -4
)

// configureBrowser enables the native editing menu and microphone for CoffeeTalk.
// (The webview library keeps its browser object private, so it's reached with reflection.)
func configureBrowser(w webview2.WebView) {
	defer func() { _ = recover() }()
	v := reflect.ValueOf(w)
	if v.Kind() != reflect.Ptr {
		return
	}
	f := v.Elem().FieldByName("browser")
	if !f.IsValid() {
		return
	}
	f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
	if c, ok := f.Interface().(*edge.Chromium); ok {
		c.SetGlobalPermission(edge.CoreWebView2PermissionStateAllow)
		// go-webview2 disables both the context menu and developer tools in
		// production. Restore just the standard Cut / Copy / Paste menu.
		if settings, err := c.GetSettings(); err == nil {
			_ = settings.PutAreDefaultContextMenusEnabled(true)
		}
	}
}

// hideOnClose makes the window's close button hide it instead, so "Hey CoffeeTalk" keeps
// listening in the background. Quit from the tray icon to really stop.
func hideOnClose(hwnd uintptr) {
	var old uintptr
	cb := syscall.NewCallback(func(h, msg, wp, lp uintptr) uintptr {
		if msg == wmClose {
			procShowWindow.Call(h, swHide)
			return 0
		}
		r, _, _ := procCallWindowProc.Call(old, h, msg, wp, lp)
		return r
	})
	old, _, _ = procSetWindowLongPtr.Call(hwnd, gwlpWndProc, cb)
}

func init() {
	// The tray's message loop must stay on the main thread.
	runtime.LockOSThread()
	// CoffeeTalk is built as a window program; when started from a terminal, print there anyway.
	if r, _, _ := procAttachConsole.Call(uintptr(0xFFFFFFFF)); r != 0 { // ATTACH_PARENT_PROCESS
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout, os.Stderr = f, f
		}
		if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
			os.Stdin = f
		}
	}
}

// ShowError shows a message box (there's no console to print to when double-clicked).
func ShowError(title, msg string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10) // MB_ICONERROR
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

type windowState struct {
	mu  sync.Mutex
	win webview2.WebView
}

// running is the tray app's window, for Quit and Visible.
var running struct {
	sync.Mutex
	ws *windowState
}

// Visible reports whether the CoffeeTalk window is open on screen (rather than hidden in the tray).
func Visible() bool {
	running.Lock()
	ws := running.ws
	running.Unlock()
	if ws == nil {
		return false
	}
	ws.mu.Lock()
	w := ws.win
	ws.mu.Unlock()
	if w == nil {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(uintptr(w.Window()))
	return r != 0
}

// Quit closes the window and the tray icon, as if the person chose Quit (used to restart for an update).
func Quit() {
	running.Lock()
	ws := running.ws
	running.Unlock()
	if ws != nil {
		ws.mu.Lock()
		if ws.win != nil {
			ws.win.Terminate()
		}
		ws.mu.Unlock()
	}
	systray.Quit()
}

func (s *windowState) show() {
	s.mu.Lock()
	w := s.win
	s.mu.Unlock()
	if w == nil {
		return
	}
	w.Dispatch(func() {
		hwnd := uintptr(w.Window())
		procShowWindow.Call(hwnd, swShow)
		procShowWindow.Call(hwnd, swRestore)
		procSetForeground.Call(hwnd)
		// The page stays open in the tray, so tell it that it's being opened again.
		w.Eval("window.kaffepratOpened && kaffepratOpened()")
	})
}

// open shows the window, creating it if needed. With hidden, it's created but kept out of sight
// (used when starting with Windows, so the wake word can listen from the tray).
func (s *windowState) open(url, dataDir string, done func()) {
	s.create(url, dataDir, done, false, false)
}

func (s *windowState) create(url, dataDir string, done func(), hidden, keepAlive bool) {
	s.mu.Lock()
	if s.win != nil {
		s.mu.Unlock()
		if !hidden {
			s.show()
		}
		return
	}
	s.mu.Unlock()
	// Let "Hey CoffeeTalk" listen and answers play without a click first, and keep listening
	// while the window is hidden in the tray.
	args := "--autoplay-policy=no-user-gesture-required --disable-background-timer-throttling --disable-renderer-backgrounding"
	if old := os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"); old != "" && !strings.Contains(old, "autoplay-policy") {
		args = old + " " + args
	}
	_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", args)
	go func() {
		runtime.LockOSThread()
		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  filepath.Join(dataDir, "webview"),
			WindowOptions: webview2.WindowOptions{
				Title: "CoffeeTalk", Width: 1280, Height: 860, IconId: 1, Center: true,
			},
		})
		if w == nil {
			// WebView2 is part of Windows 11; if it's missing, use the normal browser.
			openBrowser(url)
			if done != nil {
				done()
			}
			return
		}
		configureBrowser(w)
		_ = w.Bind("kaffepratShow", func() { go s.show() })
		bindFolderPicker(w)
		if keepAlive {
			hideOnClose(uintptr(w.Window()))
		}
		if hidden {
			procShowWindow.Call(uintptr(w.Window()), swHide)
		}
		s.mu.Lock()
		s.win = w
		s.mu.Unlock()
		w.Navigate(url)
		w.Run()
		w.Destroy()
		s.mu.Lock()
		s.win = nil
		s.mu.Unlock()
		if done != nil {
			done()
		}
	}()
}

type trayItem struct {
	title, tip string
	click      func()
	mu         sync.Mutex
	item       *systray.MenuItem
	shown      bool
}

var trayItems []*trayItem

// AddTrayItem adds a choice to the tray icon's menu, out of sight until show is called. Call it before Run.
func AddTrayItem(title, tip string, click func()) (show func()) {
	t := &trayItem{title: title, tip: tip, click: click}
	trayItems = append(trayItems, t)
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.shown = true
		if t.item != nil {
			t.item.Show()
		}
	}
}

func addTrayItems() {
	for _, t := range trayItems {
		t.mu.Lock()
		t.item = systray.AddMenuItem(t.title, t.tip)
		if !t.shown {
			t.item.Hide()
		}
		clicked := t.item.ClickedCh
		t.mu.Unlock()
		go func() {
			for range clicked {
				t.click()
			}
		}()
	}
}

// Run shows the tray icon (and the window, unless showWindow is false, as when starting with Windows).
// It returns when the person chooses Quit.
func Run(url, dataDir string, showWindow bool, shutdown func()) {
	ws := &windowState{}
	running.Lock()
	running.ws = ws
	running.Unlock()
	systray.Run(func() {
		systray.SetIcon(iconICO)
		systray.SetTitle("CoffeeTalk")
		systray.SetTooltip("CoffeeTalk is running")
		mOpen := systray.AddMenuItem("Open CoffeeTalk", "Show the CoffeeTalk window")
		mBrowser := systray.AddMenuItem("Open in web browser", "Open CoffeeTalk in your browser")
		addTrayItems()
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit CoffeeTalk", "Stop CoffeeTalk and free the graphics card")
		systray.SetOnTapped(func() { ws.create(url, dataDir, nil, false, true) })
		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					ws.create(url, dataDir, nil, false, true)
				case <-mBrowser.ClickedCh:
					openBrowser(url)
				case <-mQuit.ClickedCh:
					ws.mu.Lock()
					if ws.win != nil {
						ws.win.Terminate()
					}
					ws.mu.Unlock()
					systray.Quit()
					return
				}
			}
		}()
		// The window always exists (hidden when starting in the tray) so the wake word can listen.
		ws.create(url, dataDir, nil, !showWindow, true)
	}, func() {
		if shutdown != nil {
			shutdown()
		}
	})
}

// OpenWindowOnly opens a window onto an already-running CoffeeTalk and waits until it's closed.
func OpenWindowOnly(url, dataDir string) {
	done := make(chan struct{})
	ws := &windowState{}
	ws.open(url, dataDir, func() { close(done) })
	<-done
}
