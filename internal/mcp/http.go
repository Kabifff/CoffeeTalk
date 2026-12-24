// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// httpClient is used for tool servers on the network. Calls can take a while (a search, a page load).
var httpClient = &http.Client{Timeout: 5 * time.Minute}

// streamable is the current MCP network transport: every message is a POST, and the answer
// comes back as JSON or as a short event stream.
type streamable struct {
	url     string
	headers map[string]string
	r       *rpc
	mu      sync.Mutex
	session string
	version string
}

func newStreamable(u string, headers map[string]string, r *rpc) *streamable {
	s := &streamable{url: u, headers: headers, r: r}
	r.setSend(s.send)
	return s
}

// errOldServer means the server only speaks the older HTTP+SSE transport.
var errOldServer = errors.New("old-style server")

func (s *streamable) send(ctx context.Context, msg []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(msg))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	s.mu.Lock()
	if s.session != "" {
		req.Header.Set("Mcp-Session-Id", s.session)
	}
	if s.version != "" {
		req.Header.Set("MCP-Protocol-Version", s.version)
	}
	s.mu.Unlock()
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach the tool server: %w", err)
	}
	defer resp.Body.Close()
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		s.mu.Lock()
		s.session = sid
		s.mu.Unlock()
	}
	switch {
	case resp.StatusCode == http.StatusAccepted:
		return nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("the tool server refused the request (%s). Check its key or token", resp.Status)
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusBadRequest:
		if bytes.Contains(msg, []byte(`"initialize"`)) {
			return errOldServer
		}
		fallthrough
	case resp.StatusCode >= 300:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("the tool server answered %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return readSSE(resp.Body, func(event, data string) bool {
			if event == "" || event == "message" {
				s.r.deliver([]byte(data))
			}
			return true
		})
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(b)) > 0 {
		s.r.deliver(b)
	}
	return nil
}

func (s *streamable) close() {
	s.mu.Lock()
	sid := s.session
	s.mu.Unlock()
	if sid == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, s.url, nil)
	req.Header.Set("Mcp-Session-Id", sid)
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	if resp, err := httpClient.Do(req); err == nil {
		resp.Body.Close()
	}
}

// legacySSE is the older MCP network transport: a long-lived event stream for answers, and
// POSTs to an address the server gives out for questions.
type legacySSE struct {
	headers  map[string]string
	r        *rpc
	endpoint string
	cancel   context.CancelFunc
}

func startLegacySSE(u string, headers map[string]string, r *rpc) (*legacySSE, error) {
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{}).Do(req) // no timeout: the stream stays open
	if err != nil {
		cancel()
		return nil, fmt.Errorf("couldn't reach the tool server: %w", err)
	}
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("the tool server answered %s, and doesn't look like an MCP server", resp.Status)
	}
	s := &legacySSE{headers: headers, r: r, cancel: cancel}
	got := make(chan string, 1)
	go func() {
		defer resp.Body.Close()
		err := readSSE(resp.Body, func(event, data string) bool {
			if event == "endpoint" {
				select {
				case got <- data:
				default:
				}
				return true
			}
			if event == "" || event == "message" {
				r.deliver([]byte(data))
			}
			return true
		})
		if err == nil {
			err = errors.New("the tool server closed the connection")
		}
		r.shutdown(err)
	}()
	select {
	case ep := <-got:
		base, _ := url.Parse(u)
		ref, err := url.Parse(strings.TrimSpace(ep))
		if err != nil {
			cancel()
			return nil, err
		}
		s.endpoint = base.ResolveReference(ref).String()
	case <-time.After(15 * time.Second):
		cancel()
		return nil, errors.New("the tool server didn't say where to send requests")
	}
	r.setSend(s.send)
	return s, nil
}

func (s *legacySSE) send(ctx context.Context, msg []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(msg))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("the tool server answered %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return nil
}

func (s *legacySSE) close() { s.cancel() }

// readSSE reads Server-Sent Events, calling fn for each until it returns false or the stream ends.
func readSSE(r io.Reader, fn func(event, data string) bool) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 32<<20)
	var event string
	var data []string
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if len(data) > 0 {
				if !fn(event, strings.Join(data, "\n")) {
					return nil
				}
			}
			event, data = "", nil
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		k, v, _ := strings.Cut(line, ":")
		v = strings.TrimPrefix(v, " ")
		switch k {
		case "event":
			event = v
		case "data":
			data = append(data, v)
		}
	}
	if len(data) > 0 {
		fn(event, strings.Join(data, "\n"))
	}
	return sc.Err()
}
