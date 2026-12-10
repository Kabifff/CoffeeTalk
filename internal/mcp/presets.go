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
	Headers     map[string]string `json:"headers,omitempty"`
	Inputs      []Input           `json:"inputs,omitempty"`
	Homepage    string            `json:"homepage"`
	License     string            `json:"license"`
	AutoApprove bool              `json:"autoApprove"`
}

// Input is something a preset needs from the person, like a folder or a token. "{key}" in Args,
// Env, URL or Headers is replaced with the answer.
type Input struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
	Secret      bool   `json:"secret"`
	Help        string `json:"help,omitempty"`    // a sentence on where to find it
	HelpURL     string `json:"helpUrl,omitempty"` // a page where it's made
	Default     string `json:"default,omitempty"`
	Kind        string `json:"kind,omitempty"`     // "url" trims a trailing slash
	Optional    bool   `json:"optional,omitempty"` // left empty, headers that use it are dropped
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

	// Built into CoffeeTalk: nothing to download, works on phones too.
	{ID: "weather", Name: "Weather (National Weather Service)", Emoji: "🌦️",
		About:     "Forecasts, hour-by-hour weather, current conditions and active alerts for U.S. places, straight from the National Weather Service. Free, no account. Built in, so it works on phones too.",
		Transport: "builtin", Command: "weather",
		Homepage: "https://www.weather.gov/documentation/services-web-api", License: "Built in (U.S. government data)", AutoApprove: true},
	{ID: "calculator", Name: "Calculator and unit converter", Emoji: "🧮",
		About:     "Works out math exactly instead of guessing, and converts units: lengths, weights, cooking measures, temperatures, speeds, pressure, energy and more. Built in, so it works on phones too.",
		Transport: "builtin", Command: "calculator",
		Homepage: "https://github.com/Kabifff/CoffeeTalk", License: "Built in", AutoApprove: true},

	// Your accounts and devices, reached over the web: these work on phones too.
	{ID: "homeassistant", Name: "Home Assistant", Emoji: "🏠",
		About:     "Turns lights and switches on and off, reads sensors and runs scripts in your Home Assistant. First turn on Home Assistant's \"Model Context Protocol Server\" integration (Settings → Devices & services → Add integration).",
		Transport: "http", URL: "{url}/api/mcp", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs: []Input{
			{Key: "url", Label: "Home Assistant address", Placeholder: "http://homeassistant.local:8123", Kind: "url"},
			{Key: "token", Label: "Long-lived access token", Secret: true,
				Help: "In Home Assistant: your profile → Security → Long-lived access tokens → Create token."},
		},
		Homepage: "https://www.home-assistant.io/integrations/mcp_server/", License: "Apache-2.0"},
	{ID: "github", Name: "GitHub", Emoji: "🐙",
		About:     "Works with your GitHub account: repositories, files, issues, pull requests, Actions runs, releases and code search. It can make changes, so CoffeeTalk asks before each one.",
		Transport: "http", URL: "https://api.githubcopilot.com/mcp/", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs: []Input{{Key: "token", Label: "GitHub personal access token", Secret: true, Placeholder: "github_pat_…",
			Help:    "Make a fine-grained token, choose the repositories, and give it the permissions you want the model to have.",
			HelpURL: "https://github.com/settings/personal-access-tokens/new"}},
		Homepage: "https://github.com/github/github-mcp-server", License: "MIT"},
	{ID: "cloudflare", Name: "Cloudflare", Emoji: "☁️",
		About:     "Works with your whole Cloudflare account through Cloudflare's API: DNS, Workers, Pages, R2, D1, KV, caching, security rules, analytics and more. It can make changes, so CoffeeTalk asks before each one.",
		Transport: "http", URL: "https://mcp.cloudflare.com/mcp", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs: []Input{{Key: "token", Label: "Cloudflare API token", Secret: true,
			Help:    "Create a token with the permissions you want the model to have. Leave \"Client IP address filtering\" empty; it isn't supported.",
			HelpURL: "https://dash.cloudflare.com/profile/api-tokens"}},
		Homepage: "https://github.com/cloudflare/mcp", License: "Apache-2.0"},
	{ID: "context7", Name: "Programming docs (Context7)", Emoji: "📚",
		About:     "Looks up current documentation and examples for thousands of programming libraries, so code answers match today's versions. Free, no account needed.",
		Transport: "http", URL: "https://mcp.context7.com/mcp", Headers: map[string]string{"CONTEXT7_API_KEY": "{key}"},
		Inputs: []Input{{Key: "key", Label: "Context7 API key (optional, for higher limits)", Secret: true, Optional: true,
			HelpURL: "https://context7.com/dashboard"}},
		Homepage: "https://github.com/upstash/context7", License: "MIT", AutoApprove: true},
	{ID: "deepwiki", Name: "Ask about GitHub projects (DeepWiki)", Emoji: "📖",
		About:     "Answers questions about any public GitHub repository from its code and docs. Free, no account.",
		Transport: "http", URL: "https://mcp.deepwiki.com/mcp",
		Homepage: "https://docs.devin.ai/work-with-devin/deepwiki-mcp", License: "Free service", AutoApprove: true},

	// Programs that run on this computer (not on phones).
	{ID: "sqlite", Name: "SQLite database", Emoji: "🗃️",
		About:     "Reads and changes a SQLite database file: lists tables, runs queries, and keeps a notes memo of what it learned. CoffeeTalk asks before changes.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-sqlite", "--db-path", "{file}"},
		Inputs:   []Input{{Key: "file", Label: "Database file", Placeholder: `C:\Users\you\Documents\data.db`, Help: "A new file is made if it doesn't exist yet."}},
		Homepage: "https://pypi.org/project/mcp-server-sqlite/", License: "MIT"},
	{ID: "git", Name: "Git repository", Emoji: "🌿",
		About:     "Reads a Git repository on this computer: status, history, differences and branches, and can commit when you allow it.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-git", "--repository", "{folder}"},
		Inputs:   []Input{{Key: "folder", Label: "Repository folder", Placeholder: `C:\Users\you\code\project`}},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/git", License: "MIT"},
	{ID: "browser", Name: "Web browser (Playwright)", Emoji: "🧭",
		About:     "Opens a real browser on this computer to click through sites, fill in forms and read pages that need JavaScript. Downloads a browser the first time.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@playwright/mcp@latest"},
		Homepage: "https://github.com/microsoft/playwright-mcp", License: "Apache-2.0"},
	{ID: "wikipedia", Name: "Wikipedia", Emoji: "🏛️",
		About:     "Searches and reads Wikipedia articles. Free, no account.",
		Transport: "stdio", Command: "uvx", Args: []string{"wikipedia-mcp"},
		Homepage: "https://github.com/Rudra-ravi/wikipedia-mcp", License: "MIT", AutoApprove: true},
}
