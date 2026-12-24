// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Built-in tool servers are part of CoffeeTalk itself: nothing to download, no Node or Python,
// and they work on a phone running CoffeeTalk by itself too. They speak MCP like any other
// server, just without a program or a network in between (Transport "builtin", Command = name).

// builtinTool is one tool of a built-in server.
type builtinTool struct {
	Name        string
	Description string
	Schema      map[string]any
	ReadOnly    bool
	Run         func(ctx context.Context, args map[string]any) (string, error)
}

type builtinServer struct {
	Name  string
	Tools []builtinTool
}

// builtins are the built-in servers by name.
var builtins = map[string]func() builtinServer{
	"weather":    weatherServer,
	"calculator": calculatorServer,
}

// IsBuiltin reports whether name is a built-in server.
func IsBuiltin(name string) bool { _, ok := builtins[name]; return ok }

// startBuiltin connects r to a built-in server, answering each message in the background.
func startBuiltin(name string, r *rpc) (func(), error) {
	mk, ok := builtins[name]
	if !ok {
		return nil, fmt.Errorf("CoffeeTalk has no built-in tools called %q", name)
	}
	srv := mk()
	ctx, cancel := context.WithCancel(context.Background())
	r.setSend(func(_ context.Context, msg []byte) error {
		go func() {
			if out := srv.handle(ctx, msg); out != nil {
				r.deliver(out)
			}
		}()
		return nil
	})
	return func() { cancel(); r.shutdown(errors.New("closed")) }, nil
}

func (s builtinServer) handle(ctx context.Context, msg []byte) []byte {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(msg, &m) != nil || len(m.ID) == 0 || string(m.ID) == "null" {
		return nil // a notification
	}
	var result any
	switch m.Method {
	case "initialize":
		result = map[string]any{"protocolVersion": ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "coffeetalk-" + s.Name, "version": "1"}}
	case "ping":
		result = map[string]any{}
	case "tools/list":
		list := []any{}
		for _, t := range s.Tools {
			list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Schema,
				"annotations": map[string]any{"readOnlyHint": t.ReadOnly}})
		}
		result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(m.Params, &p)
		var tool *builtinTool
		for i := range s.Tools {
			if s.Tools[i].Name == p.Name {
				tool = &s.Tools[i]
			}
		}
		if tool == nil {
			return rpcError(m.ID, -32602, "unknown tool "+p.Name)
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		text, err := tool.Run(cctx, p.Arguments)
		cancel()
		isErr := err != nil
		if isErr {
			text = err.Error()
		}
		result = map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isErr}
	default:
		return rpcError(m.ID, -32601, "unknown method "+m.Method)
	}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
	return b
}

func rpcError(id json.RawMessage, code int, msg string) []byte {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
	return b
}

// Helpers for reading tool arguments.

func argString(args map[string]any, k string) string {
	if v, ok := args[k].(string); ok {
		return v
	}
	if v, ok := args[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

func argNumber(args map[string]any, k string, def float64) float64 {
	switch v := args[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	case string:
		var f float64
		if _, err := fmt.Sscan(v, &f); err == nil {
			return f
		}
	}
	return def
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}
func numProp(desc string) map[string]any {
	return map[string]any{"type": "number", "description": desc}
}
