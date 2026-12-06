// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors

//go:build windows

// Package desktop gives Kaffeprat its Windows window (Microsoft Edge WebView2) and tray icon.
// Closing the window keeps Kaffeprat running in the tray so your phone can still reach it;
// choose Quit from the tray icon to stop it.
package desktop

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"fyne.io/systray"
	webview2 "github.com/jchv/go-webview2"
)

// Available is true where Kaffeprat can open its own window.
const Available = true

//go:embed kaffeprat.ico
var iconICO []byte

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procMessageBox    = user32.NewProc("MessageBoxW")
	procShowWindow    = user32.NewProc("ShowWindow")
	procSetForeground = user32.NewProc("SetForegroundWindow")
	procAttachConsole = kernel32.NewProc("AttachConsole")
)

func init() {
	// The tray's message loop must stay on the main thread.
	runtime.LockOSThread()
	// Kaffeprat is built as a window program; when started from a terminal, print there anyway.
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

func (s *windowState) open(url, dataDir string, done func()) {
	s.mu.Lock()
	if s.win != nil {
		w := s.win
		s.mu.Unlock()
		w.Dispatch(func() {
			hwnd := uintptr(w.Window())
			procShowWindow.Call(hwnd, 9) // SW_RESTORE
			procSetForeground.Call(hwnd)
		})
		return
	}
	s.mu.Unlock()
	go func() {
		runtime.LockOSThread()
		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  filepath.Join(dataDir, "webview"),
			WindowOptions: webview2.WindowOptions{
				Title: "Kaffeprat", Width: 1280, Height: 860, IconId: 1, Center: true,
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

// Run shows the tray icon (and the window, unless showWindow is false, as when starting with Windows).
// It returns when the person chooses Quit.
func Run(url, dataDir string, showWindow bool, shutdown func()) {
	ws := &windowState{}
	systray.Run(func() {
		systray.SetIcon(iconICO)
		systray.SetTitle("Kaffeprat")
		systray.SetTooltip("Kaffeprat is running")
		mOpen := systray.AddMenuItem("Open Kaffeprat", "Show the Kaffeprat window")
		mBrowser := systray.AddMenuItem("Open in web browser", "Open Kaffeprat in your browser")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit Kaffeprat", "Stop Kaffeprat and free the graphics card")
		systray.SetOnTapped(func() { ws.open(url, dataDir, nil) })
		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					ws.open(url, dataDir, nil)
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
		if showWindow {
			ws.open(url, dataDir, nil)
		}
	}, func() {
		if shutdown != nil {
			shutdown()
		}
	})
}

// OpenWindowOnly opens a window onto an already-running Kaffeprat and waits until it's closed.
func OpenWindowOnly(url, dataDir string) {
	done := make(chan struct{})
	ws := &windowState{}
	ws.open(url, dataDir, func() { close(done) })
	<-done
}
