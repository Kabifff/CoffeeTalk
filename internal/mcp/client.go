// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// client is one connected tool server.
type client struct {
	cfg     Config
	r       *rpc
	info    string
	closeFn func()
	logFn   func() string

	mu    sync.Mutex
	tools []rawTool
}

type rawTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		Title        string `json:"title"`
		ReadOnlyHint bool   `json:"readOnlyHint"`
	} `json:"annotations"`
}

func (c *client) toolList() []rawTool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]rawTool(nil), c.tools...)
}

func (c *client) logText() string {
	if c.logFn == nil {
		return ""
	}
	return c.logFn()
}

func (c *client) close() {
	if c.closeFn != nil {
		c.closeFn()
	}
	c.r.shutdown(errors.New("closed"))
}

// connect starts or reaches a server, introduces CoffeeTalk, and reads its list of tools.
func (m *Manager) connect(ctx context.Context, cfg Config) (*client, error) {
	r := newRPC()
	cl := &client{cfg: cfg, r: r}
	var stream *streamable
	switch cfg.Transport {
	case "http":
		stream = newStreamable(cfg.URL, cfg.Headers, r)
		cl.closeFn = stream.close
	case "builtin":
		closeFn, err := startBuiltin(cfg.Command, r)
		if err != nil {
			return nil, err
		}
		cl.closeFn = closeFn
	default:
		if m.Mobile {
			return nil, errors.New("programs can't run as tool servers on a phone; use a server address (http) instead")
		}
		args := make([]string, len(cfg.Args))
		for i, a := range cfg.Args {
			args[i] = m.expand(a)
		}
		cmd, args, env, err := m.resolve(ctx, m.expand(cfg.Command), args)
		if err != nil {
			return nil, err
		}
		for k, v := range cfg.Env {
			env = append(env, k+"="+m.expand(v))
		}
		s, err := startStdio(cmd, args, env, m.Dir, r)
		if err != nil {
			return nil, err
		}
		cl.closeFn, cl.logFn = s.close, s.logText
	}

	init := map[string]any{"protocolVersion": ProtocolVersion, "capabilities": map[string]any{}, "clientInfo": clientInfo()}
	res, err := r.call(ctx, "initialize", init)
	if errors.Is(err, errOldServer) {
		old, err2 := startLegacySSE(cfg.URL, cfg.Headers, r)
		if err2 != nil {
			return nil, err2
		}
		cl.closeFn = old.close
		stream = nil
		res, err = r.call(ctx, "initialize", init)
	}
	if err != nil {
		cl.close()
		if l := cl.logText(); l != "" && !strings.Contains(err.Error(), ":") {
			err = fmt.Errorf("%w: %s", err, lastLines(l, 3))
		}
		return cl, friendly(err)
	}
	var info struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
		Capabilities struct {
			Tools *struct{} `json:"tools"`
		} `json:"capabilities"`
	}
	_ = json.Unmarshal(res, &info)
	cl.info = strings.TrimSpace(info.ServerInfo.Name + " " + info.ServerInfo.Version)
	if stream != nil {
		stream.mu.Lock()
		stream.version = info.ProtocolVersion
		stream.mu.Unlock()
	}
	if err := r.notify(ctx, "notifications/initialized", nil); err != nil {
		cl.close()
		return cl, err
	}
	if err := cl.refresh(ctx); err != nil {
		cl.close()
		return cl, err
	}
	r.setNotify(func(method string) {
		if method == "notifications/tools/list_changed" {
			go func() {
				c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = cl.refresh(c)
			}()
		}
	})
	return cl, nil
}

// watch calls lost once the server stops (even if it already has).
func (c *client) watch(lost func(error)) {
	go func() {
		<-c.r.closed
		lost(c.r.closeErr)
	}()
}

// refresh reads the server's tool list, page by page.
func (c *client) refresh(ctx context.Context) error {
	var all []rawTool
	cursor := ""
	for page := 0; page < 50; page++ {
		var params map[string]any
		if cursor != "" {
			params = map[string]any{"cursor": cursor}
		}
		res, err := c.r.call(ctx, "tools/list", params)
		if err != nil {
			return fmt.Errorf("couldn't list its tools: %w", err)
		}
		var out struct {
			Tools      []rawTool `json:"tools"`
			NextCursor string    `json:"nextCursor"`
		}
		if err := json.Unmarshal(res, &out); err != nil {
			return err
		}
		for _, t := range out.Tools {
			if len(t.InputSchema) == 0 || string(t.InputSchema) == "null" {
				t.InputSchema = json.RawMessage(`{"type":"object","properties":{}}`)
			}
			if t.Title == "" {
				t.Title = t.Annotations.Title
			}
			all = append(all, t)
		}
		if out.NextCursor == "" {
			break
		}
		cursor = out.NextCursor
	}
	c.mu.Lock()
	c.tools = all
	c.mu.Unlock()
	return nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

func friendly(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("it didn't answer in time (the first start can take a few minutes while it downloads; try Restart)")
	}
	// Windows error 448, ERROR_UNTRUSTED_MOUNT_POINT: RedirectionGuard, or OneDrive's file driver,
	// refused a folder link (uv makes one for the Python it installs). The server's own words stay
	// in its log; this sentence is translated on screen.
	if strings.Contains(err.Error(), "os error 448") || strings.Contains(err.Error(), "untrusted mount point") {
		return errors.New(blockedLink)
	}
	return err
}

const blockedLink = "Windows blocked a folder link this tool server needs (error 448). Quit CoffeeTalk from its tray icon and open it again from the Start menu. If it still happens and CoffeeTalk's data folder is in OneDrive, move it out of OneDrive in Settings → Folders."

// expand fills in {data}, the CoffeeTalk data folder, in commands and settings.
func (m *Manager) expand(s string) string { return strings.ReplaceAll(s, "{data}", m.Dir) }
