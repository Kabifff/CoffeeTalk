// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

// Preset is a ready-made tool server people can add with one click.
type Preset struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Emoji       string            `json:"emoji"`
	About       string            `json:"about"`
	Transport   string            `json:"transport"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	URL         string            `json:"url,omitempty"`
	Inputs      []Input           `json:"inputs,omitempty"`
	Homepage    string            `json:"homepage"`
	License     string            `json:"license"`
	AutoApprove bool              `json:"autoApprove"`
}

// Input is something a preset needs from the person, like a folder. "{key}" in Args or Env is
// replaced with the answer.
type Input struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
	Secret      bool   `json:"secret"`
}

// Presets are well-known, free, open-source MCP servers. They're downloaded from npm or PyPI
// the first time they start, not shipped with CoffeeTalk.
var Presets = []Preset{
	{ID: "search", Name: "Web search (DuckDuckGo)", Emoji: "🔎",
		About:     "Searches the web and reads pages, so answers can include today's news, prices and hours. Free, no account.",
		Transport: "stdio", Command: "uvx", Args: []string{"duckduckgo-mcp-server"},
		Homepage: "https://github.com/nickclyde/duckduckgo-mcp-server", License: "MIT", AutoApprove: true},
	{ID: "fetch", Name: "Read web pages", Emoji: "🌐",
		About:     "Opens a web address and turns the page into text the model can read.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-fetch"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/fetch", License: "MIT", AutoApprove: true},
	{ID: "time", Name: "Time and time zones", Emoji: "🕰️",
		About:     "Knows the current time anywhere and converts between time zones.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-time"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/time", License: "MIT", AutoApprove: true},
	{ID: "filesystem", Name: "Files in a folder", Emoji: "📁",
		About:     "Reads, searches and (when you allow it) edits files, only inside the folder you choose.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem", "{folder}"},
		Inputs:   []Input{{Key: "folder", Label: "Folder it may use", Placeholder: `C:\Users\you\Documents\CoffeeTalk`}},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem", License: "MIT"},
	{ID: "memory", Name: "Memory", Emoji: "🧠",
		About:     "Lets the model keep notes about people, places and projects between chats, saved in CoffeeTalk's folder.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-memory"},
		Env:      map[string]string{"MEMORY_FILE_PATH": "{data}/mcp-memory.jsonl"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/memory", License: "MIT"},
	{ID: "thinking", Name: "Step-by-step thinking", Emoji: "🪜",
		About:     "Helps models work through hard problems one step at a time.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-sequential-thinking"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/sequentialthinking", License: "MIT", AutoApprove: true},
}
