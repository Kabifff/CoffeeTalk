// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"net/http"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/store"
)

// API keys let scripts and other apps use CoffeeTalk: the same API the app itself uses (/api/…),
// plus the OpenAI-, Anthropic- and Ollama-style model APIs. Each key has a permission:
//
//   - models: only the model APIs (/v1/… and Ollama's /api/chat, /api/generate and the like)
//   - read:   the model APIs, and reading (GET) anything the account can see
//   - full:   everything the account can do
//
// Whatever its permission, a key can't manage the account's security: keys, password, two-step
// sign-in, signed-in devices, link codes and other people's accounts need a real sign-in.

// ollamaPaths are Ollama's API, which shares /api/ with CoffeeTalk's own.
var ollamaPaths = map[string]bool{
	"/api/version": true, "/api/tags": true, "/api/ps": true, "/api/show": true, "/api/chat": true,
	"/api/generate": true, "/api/embed": true, "/api/embeddings": true, "/api/pull": true, "/api/delete": true, "/api/copy": true,
}

// isModelAPI: the OpenAI-, Anthropic-, LM Studio- and Ollama-style model APIs.
func isModelAPI(path string) bool {
	return strings.HasPrefix(path, "/v1/") || strings.HasPrefix(path, "/api/v0/") || ollamaPaths[path]
}

// securityPaths need a real sign-in, never an API key.
func isSecurityPath(path string) bool {
	for _, p := range []string{"/api/me/keys", "/api/me/password", "/api/me/two-step", "/api/me/sessions", "/api/me/link", "/api/me/sign-ins", "/api/admin/users"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// keyRefusal says why a key with scope may not make this request, or "" if it may.
func keyRefusal(scope string, r *http.Request) string {
	path := r.URL.Path
	if isSecurityPath(path) {
		return "API keys can't manage keys, passwords, two-step sign-in, devices or accounts: sign in to CoffeeTalk for that"
	}
	if isModelAPI(path) || !strings.HasPrefix(path, "/api/") {
		return ""
	}
	switch scope {
	case store.ScopeFull:
		return ""
	case store.ScopeRead:
		if path == "/api/mcp" || strings.HasPrefix(path, "/api/mcp/") {
			// Tool server settings hold other services' tokens.
			return "tool server settings hold tokens for other services: only a key with full permission can read them"
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			return ""
		}
		return "this API key can only read: give it full permission under Account → API keys to make changes"
	default:
		return "this API key can only use the model APIs (/v1/…): give it more permission under Account → API keys"
	}
}

// currentKey is the API key a request came with, or nil (a browser or app sign-in).
func currentKey(r *http.Request) *store.APIKey {
	k, _ := r.Context().Value(keyKey).(*store.APIKey)
	return k
}
