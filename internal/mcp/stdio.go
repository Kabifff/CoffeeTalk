// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/proc"
)

// stdio runs a tool server as a program on this computer and talks to it over its input and output.
type stdio struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	wsem chan struct{} // held while writing a message
	log  *tail
	done chan struct{}
	r    *rpc
}

func startStdio(command string, args []string, env []string, dir string, r *rpc) (*stdio, error) {
	cmd := exec.Command(command, args...)
	cmd.Env = append(os.Environ(), env...)
	if dir != "" {
		cmd.Dir = dir
	}
	proc.HideWindow(cmd)
	proc.NewGroup(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	t := &tail{max: 8000}
	cmd.Stderr = t
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("couldn't start %s: %w", command, err)
	}
	s := &stdio{cmd: cmd, in: in, wsem: make(chan struct{}, 1), log: t, done: make(chan struct{}), r: r}
	r.setSend(s.send)
	go func() {
		br := bufio.NewReaderSize(out, 1<<20)
		for {
			line, err := br.ReadBytes('\n')
			if l := strings.TrimSpace(string(line)); l != "" && (l[0] == '{' || l[0] == '[') {
				r.deliver([]byte(l))
			}
			if err != nil {
				break
			}
		}
		werr := cmd.Wait()
		msg := "the tool server stopped"
		if last := t.lastLine(); last != "" {
			msg += ": " + last
		} else if werr != nil {
			msg += ": " + werr.Error()
		}
		r.shutdown(errors.New(msg))
		close(s.done)
	}()
	return s, nil
}

func (s *stdio) send(ctx context.Context, msg []byte) error {
	stopped := errors.New("the tool server isn't running")
	select {
	case <-s.done:
		return stopped
	default:
	}
	select {
	case s.wsem <- struct{}{}:
	case <-s.done:
		return stopped
	case <-ctx.Done():
		return ctx.Err()
	}
	// A server that has stopped reading would hold up the write, so giving up doesn't wait for it.
	wrote := make(chan error, 1)
	go func() {
		_, err := s.in.Write(append(msg, '\n'))
		<-s.wsem
		wrote <- err
	}()
	select {
	case err := <-wrote:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *stdio) close() {
	_ = s.in.Close()
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		proc.KillTree(s.cmd)
		select {
		case <-s.done:
		case <-time.After(5 * time.Second): // something it started still holds its output open
		}
	}
}

func (s *stdio) logText() string { return s.log.String() }

// tail keeps the last part of a program's error output, for explaining problems.
type tail struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

func (t *tail) lastLine() string {
	lines := strings.Split(strings.TrimSpace(t.String()), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if len(l) > 300 {
				l = l[:300] + "…"
			}
			return l
		}
	}
	return ""
}
