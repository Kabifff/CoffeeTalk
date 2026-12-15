// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import "testing"

func TestChatFormat(t *testing.T) {
	if chatFormat(map[string]any{}) != nil || chatFormat(map[string]any{"format": ""}) != nil {
		t.Fatal("no format means ordinary writing")
	}
	if rf := chatFormat(map[string]any{"format": "json"}); rf["type"] != "json_object" {
		t.Fatalf("json: %v", rf)
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"answer": map[string]any{"type": "string"}}}
	rf := chatFormat(map[string]any{"format": schema})
	if rf["type"] != "json_schema" {
		t.Fatalf("schema: %v", rf)
	}
	if rf := chatFormat(map[string]any{"format": `{"type":"object"}`}); rf["type"] != "json_schema" {
		t.Fatalf("schema as text: %v", rf)
	}
}
