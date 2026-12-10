// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/download"
)

// Most tool servers are started with npx (Node.js) or uvx (Python). If those aren't installed,
// CoffeeTalk downloads Bun (which can run Node.js packages) or uv (which installs Python and Python
// packages by itself) into its own folder, the same way Jan does, so presets work out of the box.

type rtInfo struct {
	name, url, bin string
}

func runtimeFor(name string) (rtInfo, error) {
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	arch := map[string]string{"amd64": "x64", "arm64": "aarch64"}[runtime.GOARCH]
	switch name {
	case "bun":
		asset := map[string]string{
			"windows/amd64": "bun-windows-x64-baseline.zip", "windows/arm64": "bun-windows-aarch64.zip",
			"linux/amd64": "bun-linux-x64-baseline.zip", "linux/arm64": "bun-linux-aarch64.zip",
			"darwin/amd64": "bun-darwin-x64-baseline.zip", "darwin/arm64": "bun-darwin-aarch64.zip",
		}[runtime.GOOS+"/"+runtime.GOARCH]
		if asset == "" || arch == "" {
			break
		}
		return rtInfo{"Bun", "https://github.com/oven-sh/bun/releases/latest/download/" + asset, "bun" + exe}, nil
	case "uv":
		asset := map[string]string{
			"windows/amd64": "uv-x86_64-pc-windows-msvc.zip", "windows/arm64": "uv-aarch64-pc-windows-msvc.zip",
			"linux/amd64": "uv-x86_64-unknown-linux-gnu.tar.gz", "linux/arm64": "uv-aarch64-unknown-linux-gnu.tar.gz",
			"darwin/amd64": "uv-x86_64-apple-darwin.tar.gz", "darwin/arm64": "uv-aarch64-apple-darwin.tar.gz",
		}[runtime.GOOS+"/"+runtime.GOARCH]
		if asset == "" {
			break
		}
		return rtInfo{"uv", "https://github.com/astral-sh/uv/releases/latest/download/" + asset, "uv" + exe}, nil
	}
	return rtInfo{}, fmt.Errorf("no %s download for this kind of computer", name)
}

func (m *Manager) runtimesDir() string { return filepath.Join(m.Dir, "runtimes") }

// runtimeEnv keeps Bun's and uv's caches inside CoffeeTalk's folder (so portable mode stays portable).
func (m *Manager) runtimeEnv() []string {
	c := filepath.Join(m.runtimesDir(), "cache")
	return []string{
		"BUN_INSTALL_CACHE_DIR=" + filepath.Join(c, "bun"),
		"UV_CACHE_DIR=" + filepath.Join(c, "uv"),
		"UV_TOOL_DIR=" + filepath.Join(c, "uv-tools"),
		"UV_PYTHON_INSTALL_DIR=" + filepath.Join(c, "python"),
	}
}

// ensureRuntime returns the path to Bun or uv, downloading it the first time.
func (m *Manager) ensureRuntime(ctx context.Context, name string) (string, error) {
	info, err := runtimeFor(name)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(m.runtimesDir(), name)
	if p := findFile(dir, info.bin); p != "" {
		return p, nil
	}
	m.rtMu.Lock()
	defer m.rtMu.Unlock()
	if p := findFile(dir, info.bin); p != "" {
		return p, nil
	}
	m.rtNote.Store("Downloading " + info.name + " (needed to run this tool server, one time only)…")
	defer m.rtNote.Store("")
	archives := m.ArchiveDir
	if archives == "" {
		archives = m.runtimesDir()
	}
	tmp := filepath.Join(archives, "runtime-"+filepath.Base(info.url))
	if err := os.MkdirAll(archives, 0o755); err != nil {
		return "", err
	}
	if err := download.File(ctx, info.url, tmp, nil, nil); err != nil {
		return "", fmt.Errorf("couldn't download %s: %w", info.name, err)
	}
	defer os.Remove(tmp)
	_ = os.RemoveAll(dir)
	if err := download.Extract(tmp, dir); err != nil {
		return "", err
	}
	p := findFile(dir, info.bin)
	if p == "" {
		return "", fmt.Errorf("%s downloaded, but its program wasn't in it", info.name)
	}
	_ = os.Chmod(p, 0o755)
	return p, nil
}

func findFile(dir, name string) string {
	var found string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), name) {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// Resolve finds a program the way tool servers' commands are found, downloading uv or Bun the
// first time they're needed (natural voices run Piper with uv). It returns the program, its
// arguments and the environment that keeps their caches in CoffeeTalk's folder.
func (m *Manager) Resolve(ctx context.Context, command string, args []string) (string, []string, []string, error) {
	return m.resolve(ctx, command, args)
}

// resolve finds the program to run, swapping in Bun for npx/node and uv for uvx when needed.
func (m *Manager) resolve(ctx context.Context, command string, args []string) (string, []string, []string, error) {
	if command == "" {
		return "", nil, nil, errors.New("no command to run")
	}
	env := m.runtimeEnv()
	if filepath.IsAbs(command) {
		return command, args, env, nil
	}
	if p, err := exec.LookPath(command); err == nil {
		return p, args, env, nil
	}
	base := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(command), ".cmd"), ".exe"))
	switch base {
	case "npx", "bunx":
		bun, err := m.ensureRuntime(ctx, "bun")
		if err != nil {
			return "", nil, nil, err
		}
		for len(args) > 0 && (args[0] == "-y" || args[0] == "--yes") {
			args = args[1:]
		}
		return bun, append([]string{"x", "--bun"}, args...), env, nil
	case "node", "bun":
		bun, err := m.ensureRuntime(ctx, "bun")
		if err != nil {
			return "", nil, nil, err
		}
		return bun, args, env, nil
	case "uvx":
		uv, err := m.ensureRuntime(ctx, "uv")
		if err != nil {
			return "", nil, nil, err
		}
		return uv, append([]string{"tool", "run"}, args...), env, nil
	case "uv":
		uv, err := m.ensureRuntime(ctx, "uv")
		if err != nil {
			return "", nil, nil, err
		}
		return uv, args, env, nil
	case "docker":
		return "", nil, nil, errors.New("this tool server needs Docker. Install Docker Desktop, then try again")
	}
	return "", nil, nil, fmt.Errorf("couldn't find the program %q on this computer. Install it, or check the command", command)
}
