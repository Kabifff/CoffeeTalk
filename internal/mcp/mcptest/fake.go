// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package mcptest is a tiny pretend MCP server for CoffeeTalk's tests.
package mcptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Handle answers one JSON-RPC message. It returns nil for notifications.
func Handle(msg []byte) []byte {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(msg, &m) != nil || len(m.ID) == 0 {
		return nil
	}
	var result any
	switch m.Method {
	case "initialize":
		result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "fake-tools", "version": "1.0"}}
	case "tools/list":
		var p struct {
			Cursor string `json:"cursor"`
		}
		_ = json.Unmarshal(m.Params, &p)
		if p.Cursor == "" { // two pages, to test paging
			result = map[string]any{"nextCursor": "page2", "tools": []any{
				map[string]any{"name": "get_time", "description": "The current time in Saint Paul.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
			}}
		} else {
			result = map[string]any{"tools": []any{
				map[string]any{"name": "echo", "description": "Says the text back.", "inputSchema": map[string]any{"type": "object",
					"properties": map[string]any{"text": map[string]any{"type": "string"}}, "required": []string{"text"}}},
				map[string]any{"name": "fail", "description": "Always fails."},
			}}
		}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(m.Params, &p)
		switch p.Name {
		case "get_time":
			result = text("It is 9:41 AM in Saint Paul.", false)
		case "echo":
			result = text(fmt.Sprint(p.Arguments["text"]), false)
		default:
			result = text("That didn't work.", true)
		}
	case "ping":
		result = map[string]any{}
	default:
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "no such method"}})
		return b
	}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
	return b
}

func text(s string, isErr bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": s}}, "isError": isErr}
}

// ServeStdio runs the pretend server over a program's input and output.
func ServeStdio(in io.Reader, out io.Writer) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<16), 1<<22)
	var mu sync.Mutex
	for sc.Scan() {
		if r := Handle(sc.Bytes()); r != nil {
			mu.Lock()
			out.Write(append(r, '\n'))
			mu.Unlock()
		}
	}
}

// HTTPHandler serves the Streamable HTTP transport, answering with JSON or (sse=true) an event stream.
func HTTPHandler(sse bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "post only", http.StatusMethodNotAllowed)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"initialize"`) {
			w.Header().Set("Mcp-Session-Id", "session-1")
		} else if r.Header.Get("Mcp-Session-Id") != "session-1" {
			http.Error(w, "missing session", http.StatusBadRequest)
			return
		}
		res := Handle(b)
		if res == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if sse {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", res)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(res)
	})
}

// LegacySSEHandler serves the older HTTP+SSE transport.
func LegacySSEHandler() http.Handler {
	var mu sync.Mutex
	streams := map[string]chan []byte{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sse", func(w http.ResponseWriter, r *http.Request) {
		ch := make(chan []byte, 16)
		mu.Lock()
		streams["s1"] = ch
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: endpoint\ndata: /messages?session=s1\n\n")
		w.(http.Flusher).Flush()
		for {
			select {
			case b := <-ch:
				fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("POST /messages", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		ch := streams[r.URL.Query().Get("session")]
		mu.Unlock()
		if ch == nil {
			http.Error(w, "no session", 404)
			return
		}
		if res := Handle(b); res != nil {
			ch <- res
		}
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /sse", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "use GET", http.StatusMethodNotAllowed) })
	return mux
}
