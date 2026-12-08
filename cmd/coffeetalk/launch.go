// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/auth"
)

// launch runs another AI tool pointed at CoffeeTalk, like "ollama launch".
// It makes (or reuses) an API key for the first admin account and sets the tool's settings for this run only.
func (a *app) launch(tool string, extra []string) {
	if tool == "" {
		fatal(errors.New("say which tool, e.g. coffeetalk launch claude"))
	}
	if !alreadyRunning(a.opts.Listen) {
		fatal(errors.New("start CoffeeTalk first (open the app, or run coffeetalk serve in another window)"))
	}
	users, _ := a.st.ListUsers()
	var userID int64
	for _, u := range users {
		if u.IsAdmin && !u.Disabled {
			userID = u.ID
			break
		}
	}
	if userID == 0 {
		fatal(errors.New("finish setting up CoffeeTalk first"))
	}
	key := auth.NewToken("kp_")
	if _, err := a.st.CreateAPIKey(userID, "coffeetalk launch "+tool, key[:9]+"…", auth.HashToken(key)); err != nil {
		fatal(err)
	}
	model := a.st.GetSetting("models.default", "")
	if model == "" {
		if list, _ := a.st.ListModels(); len(list) > 0 {
			model = list[0].ID
		}
	}
	if model == "" {
		fatal(errors.New("download a model first: coffeetalk pull qwen3-coder-30b-a3b"))
	}
	host := a.opts.Listen
	if h, p, err := net.SplitHostPort(host); err == nil && (h == "" || h == "0.0.0.0") {
		host = net.JoinHostPort("127.0.0.1", p)
	}
	base := "http://" + host
	env := os.Environ()
	var bin string
	switch strings.ToLower(tool) {
	case "claude", "claude-code":
		bin = "claude"
		env = append(env, "ANTHROPIC_BASE_URL="+base, "ANTHROPIC_AUTH_TOKEN="+key, "ANTHROPIC_API_KEY=",
			"ANTHROPIC_MODEL="+model, "ANTHROPIC_SMALL_FAST_MODEL="+model, "ANTHROPIC_DEFAULT_HAIKU_MODEL="+model,
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
	case "opencode", "codex", "openai", "continue":
		fmt.Printf(`Point %s (or any OpenAI-compatible app) at CoffeeTalk with:

  Base URL:  %s/v1
  API key:   %s
  Model:     %s

This key stays valid until you delete it under Account → API keys.
`, tool, base, key, model)
		return
	default:
		fatal(fmt.Errorf("don't know how to launch %q; try claude (or opencode/codex for setup details)", tool))
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		fatal(fmt.Errorf("%s isn't installed or isn't on your PATH", bin))
	}
	fmt.Printf("Starting %s with CoffeeTalk model %s…\n", bin, model)
	cmd := exec.Command(path, extra...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	// The key was only for this session.
	if keys, _ := a.st.ListAPIKeys(userID); len(keys) > 0 {
		for _, k := range keys {
			if k.Prefix == key[:9]+"…" {
				_ = a.st.DeleteAPIKey(userID, k.ID)
			}
		}
	}
	if err != nil && runtime.GOOS != "windows" {
		os.Exit(1)
	}
}
