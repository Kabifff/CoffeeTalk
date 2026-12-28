// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// CoffeeTalk: free, private AI chat that runs on your own computer.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/anywhere"
	"github.com/Kabifff/CoffeeTalk/internal/auth"
	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/desktop"
	"github.com/Kabifff/CoffeeTalk/internal/download"
	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/mcp"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/pictures"
	"github.com/Kabifff/CoffeeTalk/internal/proc"
	"github.com/Kabifff/CoffeeTalk/internal/remote"
	"github.com/Kabifff/CoffeeTalk/internal/report"
	"github.com/Kabifff/CoffeeTalk/internal/server"
	"github.com/Kabifff/CoffeeTalk/internal/storage"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/update"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
	"github.com/Kabifff/CoffeeTalk/web"
)

// DefaultPort is where CoffeeTalk listens on this computer.
const DefaultPort = 11500

const usage = `CoffeeTalk %s — free, private AI chat on your own computer.

Usage:
  coffeetalk                    Start (opens the app window on Windows)
  coffeetalk serve              Start the server only (no window)
  coffeetalk models             List the free model catalog and installed models
  coffeetalk pull <model-id>    Download a model from the catalog (e.g. qwen3.5-9b)
  coffeetalk engine [type]      Install or update the llama.cpp engine
  coffeetalk launch claude      Run Claude Code using your CoffeeTalk models
  coffeetalk run <model> [text] Chat in this window (or answer one question), like ollama run
  coffeetalk ps                 List the models that are loaded right now
  coffeetalk stop <model>       Unload a model (frees the graphics card)
  coffeetalk show <model>       What a model's file says: size, context length, abilities
  coffeetalk cp <model> <name>  Another entry for the same file, with its own settings
  coffeetalk rm <model>         Remove a model
  coffeetalk reset-password <username>
  coffeetalk reset-two-step <username>  (turn off two-step sign-in, for a lost phone)
  coffeetalk version

Options (put them before the command):
`

type app struct {
	opts   config.Options
	st     *store.Store
	eng    *engine.Manager
	mods   *models.Manager
	srv    *server.Server
	remote *remote.Manager
	voice  *voice.Manager
	speech *voice.Speech
	pics   *pictures.Manager
	mcp    *mcp.Manager
	upd    *update.Manager
	rep    *report.Manager
	port   int
	// trayOnly starts with just the tray icon (used when CoffeeTalk starts with Windows).
	trayOnly bool
	// quit ends a window-less run early (for an update); afterExit runs once everything has stopped.
	quit      chan struct{}
	afterExit func()
}

func main() {
	var opts config.Options
	var noWindow, trayOnly bool
	var afterUpdate string
	flag.StringVar(&opts.DataDir, "data", "", "data folder (default: per-user app data, or ./data in portable mode)")
	flag.StringVar(&opts.TempDir, "temp", "", `temporary files folder (default: a "temp" folder inside the data folder)`)
	flag.StringVar(&opts.Listen, "listen", "", fmt.Sprintf("address to listen on (default 127.0.0.1:%d)", DefaultPort))
	flag.BoolVar(&opts.Portable, "portable", false, "keep all data next to the program")
	flag.StringVar(&opts.LlamaServer, "llama-server", "", "use this llama-server program instead of installing one")
	flag.StringVar(&opts.WhisperServer, "whisper-server", "", "use this whisper-server program for speech recognition")
	flag.BoolVar(&opts.Mobile, "mobile", false, "running inside the Android app")
	flag.BoolVar(&noWindow, "no-window", false, "don't open the app window")
	flag.BoolVar(&trayOnly, "tray", false, "start in the tray without opening the window (Windows)")
	flag.StringVar(&afterUpdate, "after-update", "", "")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, usage, config.Version)
		flag.PrintDefaults()
	}
	flag.Parse()
	// Started by the installer, CoffeeTalk has a Windows setting that breaks uv's tool servers:
	// start again from the desktop instead (see guard.go).
	if leaveRedirectionGuard(flag.Arg(0)) {
		return
	}
	config.MigrateSaved() // folder choices saved under the old name
	if !opts.Portable {
		opts.Portable = config.IsPortable()
	}
	// The portable version keeps its folder choices in portable.txt, so COFFEETALK_HOME doesn't fix them.
	opts.DataFixed = opts.DataDir != "" || opts.Mobile || (!opts.Portable && config.Env("HOME") != "")
	// With a data folder from --data or COFFEETALK_HOME, temporary files always follow it (a test
	// copy never shares the installed copy's), so they can't be changed from Settings either.
	opts.TempFixed = opts.TempDir != "" || opts.Mobile || config.Env("TEMP") != "" || (opts.DataFixed && !opts.Portable)
	if opts.DataDir == "" {
		opts.DataDir = config.DefaultDataDir(opts.Portable)
	}
	if abs, err := filepath.Abs(opts.DataDir); err == nil {
		opts.DataDir = abs
	}
	if opts.TempDir == "" {
		opts.TempDir = config.DefaultTempDir(opts.DataDir, opts.Portable, !opts.DataFixed)
	}
	if abs, err := filepath.Abs(opts.TempDir); err == nil {
		opts.TempDir = abs
	}
	if opts.Listen == "" {
		opts.Listen = "127.0.0.1:" + strconv.Itoa(DefaultPort)
	}
	// A data folder from before the rename: its database becomes coffeetalk.db.
	if err := config.MigrateDB(opts.DataDir); err != nil {
		log.Printf("Couldn't rename the database to %s: %v", config.DBName, err)
	}
	if flag.Arg(0) == "uninstall-cleanup" { // run by the uninstaller
		uninstallCleanup(opts)
		return
	}
	if err := os.MkdirAll(opts.DataDir, 0o755); err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(opts.ScratchDir(), 0o755); err != nil {
		// A temporary files folder on a drive that isn't plugged in: use the usual one for now.
		std := config.StandardTempDir(opts.DataDir)
		log.Printf("Can't use the temporary files folder %s (%v); using %s this time", opts.TempDir, err, std)
		opts.TempDir = std
		if err := os.MkdirAll(opts.ScratchDir(), 0o755); err != nil {
			fatal(err)
		}
	}
	proc.UseTemp(opts.ScratchDir())
	// Minimized or in the tray, CoffeeTalk keeps thinking at full speed (Windows 11 slows down
	// programs with no window showing unless they ask it not to).
	proc.NoThrottle(os.Getpid())
	download.PartDir = opts.PartialDir()
	fixAndroidNetwork()

	cmd := flag.Arg(0)
	switch cmd {
	case "version":
		fmt.Println("CoffeeTalk", config.Version)
		return
	case "help", "-h", "--help":
		flag.Usage()
		return
	}

	a, err := open(opts)
	if err != nil {
		fatal(err)
	}
	defer a.st.Close()

	switch cmd {
	case "", "serve", "desktop":
		withWindow := cmd != "serve" && !noWindow && desktop.Available
		a.trayOnly = trayOnly || afterUpdate == "tray"
		if err := a.run(withWindow); err != nil {
			fatal(err)
		}
	case "models", "list":
		a.listModels()
	case "pull":
		a.pull(flag.Arg(1))
	case "engine":
		a.installEngine(flag.Arg(1))
	case "reset-password":
		a.resetPassword(flag.Arg(1))
	case "reset-two-step":
		a.resetTwoStep(flag.Arg(1))
	case "launch":
		a.launch(flag.Arg(1), flag.Args()[min(2, len(flag.Args())):])
	case "ps":
		a.ps()
	case "run", "chat":
		a.runChat(flag.Arg(1), flag.Args()[min(2, len(flag.Args())):])
	case "stop", "unload":
		a.stop(flag.Arg(1))
	case "show", "info":
		a.show(flag.Arg(1))
	case "cp", "copy":
		a.cp(flag.Arg(1), flag.Arg(2))
	case "rm", "remove", "delete":
		a.rm(flag.Arg(1))
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q.\n\n", cmd)
		flag.Usage()
		os.Exit(2)
	}
}

func fatal(err error) {
	log.SetFlags(0)
	desktop.ShowError("CoffeeTalk", err.Error())
	log.Fatal("CoffeeTalk: ", err)
}

func open(opts config.Options) (*app, error) {
	st, err := store.Open(opts.DBPath())
	if err != nil {
		return nil, fmt.Errorf("opening the database: %w", err)
	}
	_, portStr, err := net.SplitHostPort(opts.Listen)
	if err != nil {
		return nil, fmt.Errorf("bad --listen address: %w", err)
	}
	port, _ := strconv.Atoi(portStr)
	a := &app{opts: opts, st: st, port: port}
	a.eng = engine.New(opts.EngineDir(), opts.LlamaServer, st)
	if opts.Mobile && st.GetSetting("engine.idleMinutes", "") == "" {
		a.eng.IdleTimeout = 15 * time.Minute // on a phone, give memory and battery back when idle
	}
	a.eng.ArchiveDir = opts.ArchivesDir()
	a.mods = models.NewManager(opts.ModelsDir(), st)
	a.mods.RepairPaths() // after the data folder moved, models find their files in the new one
	a.srv = server.New(opts, st, a.eng, a.mods, web.Static())
	go a.srv.SweepTemporaryChats() // temporary chats left behind by a closed browser
	a.voice = voice.New(opts.DataDir, opts.WhisperServer, opts.Mobile, st)
	a.voice.ArchiveDir = opts.ArchivesDir()
	a.srv.Voice = a.voice
	a.mcp = mcp.New(opts.DataDir, opts.Mobile, st)
	a.mcp.ArchiveDir = opts.ArchivesDir()
	a.srv.MCP = a.mcp
	a.speech = voice.NewSpeech(opts.DataDir, st)
	if voice.Supported() {
		a.speech.Runtime = a.mcp.Resolve
	}
	a.srv.Speech = a.speech
	a.pics = pictures.New(opts.DataDir, opts.Mobile)
	a.pics.ArchiveDir = opts.ArchivesDir()
	a.srv.UsePictures(a.pics)
	a.upd = update.New(opts, st)
	a.upd.Busy = a.srv.Busy
	a.upd.Relaunch = func() string {
		if desktop.Visible() {
			return "window"
		}
		return "tray"
	}
	a.srv.Update = a.upd
	a.rep = report.New(opts.DataDir, platformName(opts), st)
	log.SetOutput(io.MultiWriter(os.Stderr, a.rep.Log))
	logGuardNote()
	a.srv.Reports = a.rep
	a.eng.OnCrash = func(model string, err error, output string) {
		why := "it stopped"
		if err != nil {
			why = err.Error()
		}
		a.rep.Crash("The engine stopped while running "+model+" ("+why+")", output)
	}
	a.quit = make(chan struct{}, 1)
	return a, nil
}

// run starts the web server (and remote access, and the window on Windows).
func (a *app) run(withWindow bool) error {
	a.rep.CaptureCrashes() // last run's crash becomes a report; this run's would be saved
	ln, err := net.Listen("tcp", a.opts.Listen)
	if err != nil {
		// Already running? Then just open a window onto it.
		if alreadyRunning(a.opts.Listen) {
			if a.trayOnly {
				return nil
			}
			if withWindow {
				desktop.OpenWindowOnly("http://"+a.opts.Listen+"/", a.opts.DataDir)
				return nil
			}
			return errors.New("CoffeeTalk is already running at http://" + a.opts.Listen)
		}
		return fmt.Errorf("couldn't listen on %s: %w", a.opts.Listen, err)
	}
	handler := a.srv.Handler()
	if !a.opts.Mobile {
		a.remote = remote.New(a.st, a.opts.DataDir, a.opts.ToolsDir(), handler, a.port)
		a.srv.Remote = a.remote
		go a.remote.Apply()
	}
	hs := &http.Server{Handler: handler, ReadHeaderTimeout: 20 * time.Second}
	go func() {
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("server:", err)
		}
	}()
	url := "http://" + a.opts.Listen + "/"
	log.Printf("CoffeeTalk %s is running at %s (data: %s, temporary files: %s)", config.Version, url, a.opts.DataDir, a.opts.TempDir)
	go func() {
		storage.TidyTemp(a.opts.TempDir, a.opts.DataDir)
		storage.FinishProgramMove(a.opts.DataDir, config.ExeDir()) // after the portable program moved
	}()
	a.eng.WarmUp()
	a.mcp.Start()
	go a.srv.RunTasks()
	go a.srv.MakeAudio()
	a.upd.Exit = func(after func()) {
		a.afterExit = after
		if withWindow {
			desktop.Quit()
		} else {
			a.quit <- struct{}{}
		}
	}
	a.upd.Start()
	// restartFrom quits and starts CoffeeTalk again: the same program, or exe after the portable
	// program has been copied to a new folder.
	restartFrom := func(exe string) {
		mode := "window"
		if !withWindow || !desktop.Visible() {
			mode = "tray"
		}
		a.upd.Exit(func() {
			_ = a.st.Close()
			args := restartArgs(os.Args[1:], withWindow, mode)
			var err error
			if exe == "" {
				err = proc.StartAgain(args)
			} else {
				err = proc.StartProgram(exe, args)
			}
			if err != nil {
				log.Println("couldn't start CoffeeTalk again:", err)
			}
		})
	}
	var other *anywhere.Manager
	if withWindow {
		if other = anywhere.New(server.AnywhereBrain{S: a.srv}); other != nil {
			a.srv.OtherApps = other
			other.OnDictated = desktop.AddTrayItem("Copy what I last dictated", "For when it didn't end up where you wanted it", other.CopyLast)
			other.Apply(a.srv.AnywhereSettings())
		}
	}

	a.srv.Restart = func() { restartFrom("") }
	a.srv.RestartFrom = restartFrom

	shutdown := func() {
		if other != nil {
			other.Stop()
		}
		a.srv.StopReplies() // what was written so far is saved
		if a.remote != nil {
			a.remote.Stop()
		}
		a.eng.StopAll()
		a.voice.Stop()
		a.speech.Stop()
		a.pics.Stop()
		a.mcp.StopAll()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hs.Shutdown(ctx)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if withWindow {
		go func() { <-sig; shutdown(); os.Exit(0) }()
		desktop.Run(url, a.opts.DataDir, !a.trayOnly, shutdown) // returns when the person picks Quit
	} else {
		select {
		case <-sig:
		case <-a.quit:
		}
		log.Println("Stopping…")
		shutdown()
	}
	if a.afterExit != nil {
		a.afterExit() // install an update and start the new version
	}
	return nil
}

// restartArgs repeats this run's command line for a restart, telling a
// desktop run whether to show its window again.
func restartArgs(args []string, withWindow bool, mode string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "--after-update") || strings.HasPrefix(a, "-after-update") || a == "--tray" || a == "-tray" {
			continue
		}
		out = append(out, a)
	}
	if withWindow {
		out = append([]string{"--after-update=" + mode}, out...)
	}
	return out
}

func alreadyRunning(addr string) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + addr + "/api/status")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

func (a *app) listModels() {
	installed, _ := a.st.ListModels()
	have := map[string]bool{}
	tw := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "INSTALLED\tNAME\tSIZE")
	for _, m := range installed {
		have[m.CatalogID] = true
		fmt.Fprintf(tw, "%s\t%s\t%.1f GB\n", m.ID, m.Name, float64(m.Size)/1e9)
	}
	tw.Flush()
	fmt.Println()
	tw = tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "FREE CATALOG\tNAME\tDOWNLOAD\tMEMORY\tLICENSE")
	for _, e := range models.Catalog() {
		mark := ""
		if have[e.ID] {
			mark = " ✓"
		}
		fmt.Fprintf(tw, "%s%s\t%s\t%.1f GB\t%.0f GB\t%s\n", e.ID, mark, e.Name, e.SizeGB, e.MinRamGB, e.License)
	}
	tw.Flush()
}

func (a *app) pull(id string) {
	if id == "" {
		fatal(errors.New("say which model, e.g. coffeetalk pull qwen3.5-9b (see coffeetalk models)"))
	}
	req := models.Request{CatalogID: id}
	if strings.Contains(id, "/") { // owner/repo/file.gguf
		parts := strings.SplitN(id, "/", 3)
		if len(parts) == 3 {
			req = models.Request{Repo: parts[0] + "/" + parts[1], Files: []string{parts[2]}}
		}
	}
	mid, err := a.mods.Start(req)
	if err != nil {
		fatal(err)
	}
	for {
		time.Sleep(500 * time.Millisecond)
		for _, j := range a.mods.Jobs() {
			if j.ID != mid {
				continue
			}
			switch j.Status {
			case "downloading":
				if j.Total > 0 {
					fmt.Printf("\r%s  %5.1f%%  %.2f / %.2f GB   ", filepath.Base(j.File), 100*float64(j.Done)/float64(j.Total), float64(j.Done)/1e9, float64(j.Total)/1e9)
				}
			case "done":
				fmt.Printf("\nInstalled %s.\n", j.Name)
				return
			default:
				fmt.Println()
				fatal(errors.New(j.Error))
			}
		}
	}
}

func (a *app) installEngine(variant string) {
	vs := engine.Variants()
	if len(vs) == 0 {
		fatal(errors.New("no prebuilt engine for this system; use --llama-server to point at your own"))
	}
	if variant == "" {
		variant = vs[0].ID
		fmt.Println("Engine types for this computer:")
		for _, v := range vs {
			fmt.Printf("  %-18s %s\n", v.ID, v.Label)
		}
		fmt.Printf("Installing %s…\n", variant)
	}
	if err := a.eng.Install(variant); err != nil {
		fatal(err)
	}
	for {
		time.Sleep(500 * time.Millisecond)
		s := a.eng.Status().Install
		if s.Total > 0 {
			fmt.Printf("\r%s %5.1f%%   ", s.Stage, 100*float64(s.Done)/float64(s.Total))
		}
		if !s.Active {
			fmt.Println()
			if s.Error != "" {
				fatal(errors.New(s.Error))
			}
			st := a.eng.Status()
			fmt.Printf("llama.cpp %s (%s) is ready.\n", st.Version, st.Variant)
			return
		}
	}
}

func (a *app) resetPassword(username string) {
	u, err := a.st.UserByName(username)
	if err != nil {
		fatal(errors.New("no account called " + username))
	}
	pw := auth.NewToken("")[:16]
	hash, err := auth.HashPassword(pw)
	if err != nil {
		fatal(err)
	}
	// The keys that lock this person's chats are locked with their old password, so they
	// get new ones. Chats only they could open can't be opened again.
	if n := a.st.ChatsLostOnReset(u.ID); n > 0 {
		fmt.Printf("%s has %d chats that only their old password can open. A new password removes them for good.\n", u.Username, n)
		fmt.Println("If CoffeeTalk is running and they have used it since it started, set the password in Settings → Accounts instead: nothing is lost there.")
		fmt.Printf("Type %s to go ahead: ", u.Username)
		var answer string
		_, _ = fmt.Scanln(&answer)
		if strings.TrimSpace(answer) != u.Username {
			fmt.Println("Nothing changed.")
			return
		}
	}
	removed, err := a.st.ResetPassword(u.ID, hash, pw)
	if err != nil {
		fatal(err)
	}
	if removed > 0 {
		fmt.Printf("Removed %d chats.\n", removed)
	}
	a.st.DeleteUserSessions(u.ID, "")
	fmt.Printf("New password for %s: %s\nSign in and change it under Account.\n", u.Username, pw)
}

// resetTwoStep turns off two-step sign-in for someone who lost their phone and recovery codes.
// It's on the command line so it works even when the only admin is the one locked out.
func (a *app) resetTwoStep(username string) {
	u, err := a.st.UserByName(username)
	if err != nil {
		fatal(errors.New("no account called " + username))
	}
	if !u.TwoStep {
		fmt.Printf("%s doesn't use two-step sign-in.\n", u.Username)
		return
	}
	if err := a.st.TurnOffTwoStep(u.ID); err != nil {
		fatal(err)
	}
	fmt.Printf("Two-step sign-in is off for %s. They can sign in with their password and turn it on again under Account.\n", u.Username)
	if v := a.st.GetSetting("accounts.twoStep", ""); v == "all" || (v == "admins" && u.IsAdmin) {
		fmt.Println("It's required for their account, so they'll set it up again as they sign in.")
	}
}

// platformName says which kind of CoffeeTalk this is, for crash and bug reports.
func platformName(opts config.Options) string {
	switch update.DetectKind(opts) {
	case update.KindInstaller:
		return "windows-installer"
	case update.KindPortable:
		return "windows-portable"
	case update.KindAndroid:
		return "android-phone-server"
	}
	return runtime.GOOS
}
