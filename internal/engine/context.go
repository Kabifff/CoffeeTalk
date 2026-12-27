// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package engine

import (
	"context"
	"encoding/json"
	"net/http"
)

// readContext asks a running engine how many tokens one conversation can hold. Without a size in
// the model's settings the engine picks one that fits the memory, so only it knows. 0: it didn't say.
func readContext(ctx context.Context, client *http.Client, base string) int {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/props", nil)
	if err != nil {
		return 0
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	var props struct {
		Defaults struct {
			Context int `json:"n_ctx"`
		} `json:"default_generation_settings"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&props) != nil {
		return 0
	}
	return max(props.Defaults.Context, 0)
}

// LoadedContext is how many tokens a conversation can hold in a loaded model (0: not loaded, or not
// known).
func (m *Manager) LoadedContext(id string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.runners[id]; ok {
		return r.Context
	}
	return 0
}

// Loaded is a model that's ready to use right now, or nil. It never loads one.
func (m *Manager) Loaded(id string) *Runner {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runners[id]
}
