// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// rpc is the JSON-RPC 2.0 layer shared by every transport: it matches answers to questions,
// answers the server's own small questions (like ping), and passes on notifications.
type rpc struct {
	mu      sync.Mutex
	next    int64
	pending map[int64]chan reply
	// These two are set while messages may already be coming in, so they're used under mu too.
	send     func(ctx context.Context, msg []byte) error
	onNotify func(method string)
	closed   chan struct{}
	closeErr error
	once     sync.Once
}

type reply struct {
	result json.RawMessage
	err    error
}

type wire struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func newRPC() *rpc {
	return &rpc{pending: map[int64]chan reply{}, closed: make(chan struct{})}
}

func (r *rpc) setSend(f func(ctx context.Context, msg []byte) error) {
	r.mu.Lock()
	r.send = f
	r.mu.Unlock()
}

func (r *rpc) setNotify(f func(method string)) {
	r.mu.Lock()
	r.onNotify = f
	r.mu.Unlock()
}

// write sends one message to the server.
func (r *rpc) write(ctx context.Context, msg []byte) error {
	r.mu.Lock()
	send := r.send
	r.mu.Unlock()
	if send == nil {
		return errors.New("the tool server isn't connected yet")
	}
	return send(ctx, msg)
}

// writeSoon sends something nobody waits for, giving up after a few seconds.
func (r *rpc) writeSoon(msg []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = r.write(ctx, msg)
}

// shutdown fails every waiting call with err.
func (r *rpc) shutdown(err error) {
	r.once.Do(func() {
		r.mu.Lock()
		r.closeErr = err
		for id, ch := range r.pending {
			ch <- reply{err: err}
			delete(r.pending, id)
		}
		r.mu.Unlock()
		close(r.closed)
	})
}

// deliver handles one message (or a batch) from the server.
func (r *rpc) deliver(b []byte) {
	if len(b) > 0 && b[0] == '[' {
		var batch []json.RawMessage
		if json.Unmarshal(b, &batch) == nil {
			for _, m := range batch {
				r.deliver(m)
			}
		}
		return
	}
	var m wire
	if json.Unmarshal(b, &m) != nil {
		return
	}
	switch {
	case m.Method != "" && len(m.ID) > 0: // the server asks us something
		go r.answer(m)
	case m.Method != "": // a notification
		r.mu.Lock()
		notified := r.onNotify
		r.mu.Unlock()
		if notified != nil {
			notified(m.Method)
		}
	case len(m.ID) > 0: // an answer to one of our calls
		var id int64
		if json.Unmarshal(m.ID, &id) != nil {
			return
		}
		r.mu.Lock()
		ch := r.pending[id]
		delete(r.pending, id)
		r.mu.Unlock()
		if ch == nil {
			return
		}
		if m.Error != nil {
			ch <- reply{err: fmt.Errorf("%s (code %d)", m.Error.Message, m.Error.Code)}
		} else {
			ch <- reply{result: m.Result}
		}
	}
}

func (r *rpc) answer(m wire) {
	out := map[string]any{"jsonrpc": "2.0", "id": m.ID}
	switch m.Method {
	case "ping":
		out["result"] = map[string]any{}
	default:
		out["error"] = map[string]any{"code": -32601, "message": "CoffeeTalk doesn't support " + m.Method}
	}
	b, _ := json.Marshal(out)
	r.writeSoon(b)
}

func (r *rpc) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	r.mu.Lock()
	if r.closeErr != nil {
		r.mu.Unlock()
		return nil, r.closeErr
	}
	r.next++
	id := r.next
	ch := make(chan reply, 1)
	r.pending[id] = ch
	r.mu.Unlock()
	msg := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	b, _ := json.Marshal(msg)
	if err := r.write(ctx, b); err != nil {
		r.mu.Lock()
		delete(r.pending, id)
		r.mu.Unlock()
		return nil, err
	}
	select {
	case rep := <-ch:
		return rep.result, rep.err
	case <-ctx.Done():
		r.mu.Lock()
		delete(r.pending, id)
		r.mu.Unlock()
		// Tell the server we've given up, as the protocol asks.
		cb, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/cancelled",
			"params": map[string]any{"requestId": id, "reason": "cancelled"}})
		go r.writeSoon(cb)
		return nil, ctx.Err()
	case <-r.closed:
		if r.closeErr != nil {
			return nil, r.closeErr
		}
		return nil, errors.New("the tool server stopped")
	}
}

func (r *rpc) notify(ctx context.Context, method string, params any) error {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		msg["params"] = params
	}
	b, _ := json.Marshal(msg)
	return r.write(ctx, b)
}
