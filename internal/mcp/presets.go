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
	// Category groups presets in the Add tools window; Keywords help the search box find them.
	Category string `json:"category"`
	Keywords string `json:"keywords,omitempty"`
	// OS is set for presets that only work on one kind of computer ("windows").
	OS string `json:"os,omitempty"`
}

// Preset categories, in the order the Add tools window shows them.
const (
	CatBuiltin  = "Built in"
	CatWeb      = "Search and the web"
	CatDocs     = "Learning and docs"
	CatFiles    = "Files and documents"
	CatAccounts = "Your accounts and services"
	CatComputer = "Programming and this computer"
	CatHome     = "Home, hobbies and radio"
	CatTesting  = "Testing"
)

// Categories lists the categories in order.
var Categories = []string{CatBuiltin, CatWeb, CatDocs, CatFiles, CatAccounts, CatComputer, CatHome, CatTesting}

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
		Homepage: "https://github.com/nickclyde/duckduckgo-mcp-server", License: "MIT", AutoApprove: true, Category: CatWeb},
	{ID: "fetch", Name: "Read web pages", Emoji: "🌐",
		About:     "Opens a web address and turns the page into text the model can read.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-fetch"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/fetch", License: "MIT", AutoApprove: true, Category: CatWeb},
	{ID: "time", Name: "Time and time zones", Emoji: "🕰️",
		About:     "Knows the current time anywhere and converts between time zones.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-time"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/time", License: "MIT", AutoApprove: true, Category: CatWeb},
	{ID: "filesystem", Name: "Files in a folder", Emoji: "📁",
		About:     "Reads, searches and (when you allow it) edits files, only inside the folder you choose.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem", "{folder}"},
		Inputs:   []Input{{Key: "folder", Label: "Folder it may use", Placeholder: `C:\Users\you\Documents\CoffeeTalk`}},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem", License: "MIT", Category: CatFiles},
	{ID: "memory", Name: "Memory", Emoji: "🧠",
		About:     "Lets the model keep notes about people, places and projects between chats, saved in CoffeeTalk's folder.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-memory"},
		Env:      map[string]string{"MEMORY_FILE_PATH": "{data}/mcp-memory.jsonl"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/memory", License: "MIT", Category: CatFiles},
	{ID: "thinking", Name: "Step-by-step thinking", Emoji: "🪜",
		About:     "Helps models work through hard problems one step at a time.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-sequential-thinking"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/sequentialthinking", License: "MIT", AutoApprove: true, Category: CatDocs},

	// Built into CoffeeTalk: nothing to download, works on phones too.
	{ID: "weather", Name: "Weather (National Weather Service)", Emoji: "🌦️",
		About:     "Forecasts, hour-by-hour weather, current conditions and active alerts for U.S. places, straight from the National Weather Service. Free, no account. Built in, so it works on phones too.",
		Transport: "builtin", Command: "weather",
		Homepage: "https://www.weather.gov/documentation/services-web-api", License: "Built in (U.S. government data)", AutoApprove: true, Category: CatBuiltin},
	{ID: "calculator", Name: "Calculator and unit converter", Emoji: "🧮",
		About:     "Works out math exactly instead of guessing, and converts units: lengths, weights, cooking measures, temperatures, speeds, pressure, energy and more. Built in, so it works on phones too.",
		Transport: "builtin", Command: "calculator",
		Homepage: "https://github.com/Kabifff/CoffeeTalk", License: "Built in", AutoApprove: true, Category: CatBuiltin},

	// Your accounts and devices, reached over the web: these work on phones too.
	{ID: "homeassistant", Name: "Home Assistant", Emoji: "🏠",
		About:     "Turns lights and switches on and off, reads sensors and runs scripts in your Home Assistant. First turn on Home Assistant's \"Model Context Protocol Server\" integration (Settings → Devices & services → Add integration).",
		Transport: "http", URL: "{url}/api/mcp", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs: []Input{
			{Key: "url", Label: "Home Assistant address", Placeholder: "http://homeassistant.local:8123", Kind: "url"},
			{Key: "token", Label: "Long-lived access token", Secret: true,
				Help: "In Home Assistant: your profile → Security → Long-lived access tokens → Create token."},
		},
		Homepage: "https://www.home-assistant.io/integrations/mcp_server/", License: "Apache-2.0", Category: CatHome},
	{ID: "github", Name: "GitHub", Emoji: "🐙",
		About:     "Works with your GitHub account: repositories, files, issues, pull requests, Actions runs, releases and code search. It can make changes, so CoffeeTalk asks before each one.",
		Transport: "http", URL: "https://api.githubcopilot.com/mcp/", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs: []Input{{Key: "token", Label: "GitHub personal access token", Secret: true, Placeholder: "github_pat_…",
			Help:    "Make a fine-grained token, choose the repositories, and give it the permissions you want the model to have.",
			HelpURL: "https://github.com/settings/personal-access-tokens/new"}},
		Homepage: "https://github.com/github/github-mcp-server", License: "MIT", Category: CatAccounts},
	{ID: "cloudflare", Name: "Cloudflare", Emoji: "☁️",
		About:     "Works with your whole Cloudflare account through Cloudflare's API: DNS, Workers, Pages, R2, D1, KV, caching, security rules, analytics and more. It can make changes, so CoffeeTalk asks before each one.",
		Transport: "http", URL: "https://mcp.cloudflare.com/mcp", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs: []Input{{Key: "token", Label: "Cloudflare API token", Secret: true,
			Help:    "Create a token with the permissions you want the model to have. Leave \"Client IP address filtering\" empty; it isn't supported.",
			HelpURL: "https://dash.cloudflare.com/profile/api-tokens"}},
		Homepage: "https://github.com/cloudflare/mcp", License: "Apache-2.0", Category: CatAccounts},
	{ID: "context7", Name: "Programming docs (Context7)", Emoji: "📚",
		About:     "Looks up current documentation and examples for thousands of programming libraries, so code answers match today's versions. Free, no account needed.",
		Transport: "http", URL: "https://mcp.context7.com/mcp", Headers: map[string]string{"CONTEXT7_API_KEY": "{key}"},
		Inputs: []Input{{Key: "key", Label: "Context7 API key (optional, for higher limits)", Secret: true, Optional: true,
			HelpURL: "https://context7.com/dashboard"}},
		Homepage: "https://github.com/upstash/context7", License: "MIT", AutoApprove: true, Category: CatDocs},
	{ID: "deepwiki", Name: "Ask about GitHub projects (DeepWiki)", Emoji: "📖",
		About:     "Answers questions about any public GitHub repository from its code and docs. Free, no account.",
		Transport: "http", URL: "https://mcp.deepwiki.com/mcp",
		Homepage: "https://docs.devin.ai/work-with-devin/deepwiki-mcp", License: "Free service", AutoApprove: true, Category: CatDocs},

	// Programs that run on this computer (not on phones).
	{ID: "sqlite", Name: "SQLite database", Emoji: "🗃️",
		About:     "Reads and changes a SQLite database file: lists tables, runs queries, and keeps a notes memo of what it learned. CoffeeTalk asks before changes.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-sqlite", "--db-path", "{file}"},
		Inputs:   []Input{{Key: "file", Label: "Database file", Placeholder: `C:\Users\you\Documents\data.db`, Help: "A new file is made if it doesn't exist yet."}},
		Homepage: "https://pypi.org/project/mcp-server-sqlite/", License: "MIT", Category: CatComputer},
	{ID: "git", Name: "Git repository", Emoji: "🌿",
		About:     "Reads a Git repository on this computer: status, history, differences and branches, and can commit when you allow it.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-git", "--repository", "{folder}"},
		Inputs:   []Input{{Key: "folder", Label: "Repository folder", Placeholder: `C:\Users\you\code\project`}},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/git", License: "MIT", Category: CatComputer},
	{ID: "browser", Name: "Web browser (Playwright)", Emoji: "🧭",
		About:     "Opens a real browser on this computer to click through sites, fill in forms and read pages that need JavaScript. Downloads a browser the first time.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@playwright/mcp@latest"},
		Homepage: "https://github.com/microsoft/playwright-mcp", License: "Apache-2.0", Category: CatWeb},
	{ID: "wikipedia", Name: "Wikipedia", Emoji: "🏛️",
		About:     "Searches and reads Wikipedia articles. Free, no account.",
		Transport: "stdio", Command: "uvx", Args: []string{"wikipedia-mcp"},
		Homepage: "https://github.com/Rudra-ravi/wikipedia-mcp", License: "MIT", AutoApprove: true, Category: CatDocs},

	// --- More search and web tools ---
	{ID: "brave", Name: "Brave Search", Emoji: "🦁", Category: CatWeb, Keywords: "web search news images video",
		About:     "Searches the web, news, pictures and videos with Brave's own independent index. Needs a free Brave Search API key.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@brave/brave-search-mcp-server"}, Env: map[string]string{"BRAVE_API_KEY": "{key}"},
		Inputs:   []Input{{Key: "key", Label: "Brave Search API key", Secret: true, Help: "The free plan is enough for personal use.", HelpURL: "https://api-dashboard.search.brave.com/app/keys"}},
		Homepage: "https://github.com/brave/brave-search-mcp-server", License: "MIT", AutoApprove: true},
	{ID: "exa", Name: "Exa search", Emoji: "🔭", Category: CatWeb, Keywords: "web search research companies code",
		About:     "Search built for AI: finds web pages, research, companies and code examples, and reads them. Free to try, no account.",
		Transport: "http", URL: "https://mcp.exa.ai/mcp",
		Homepage: "https://github.com/exa-labs/exa-mcp-server", License: "MIT", AutoApprove: true},
	{ID: "tavily", Name: "Tavily search", Emoji: "🛰️", Category: CatWeb, Keywords: "web search extract crawl",
		About:     "Web search and page reading made for AI answers. Needs a free Tavily API key (1,000 searches a month).",
		Transport: "http", URL: "https://mcp.tavily.com/mcp/?tavilyApiKey={key}",
		Inputs:   []Input{{Key: "key", Label: "Tavily API key", Secret: true, Placeholder: "tvly-…", HelpURL: "https://app.tavily.com/home"}},
		Homepage: "https://github.com/tavily-ai/tavily-mcp", License: "MIT", AutoApprove: true},
	{ID: "searxng", Name: "SearXNG (your own search)", Emoji: "🕸️", Category: CatWeb, Keywords: "self-hosted private web search metasearch",
		About:     "Searches the web through your own SearXNG server, so no search company sees your questions.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "mcp-searxng"}, Env: map[string]string{"SEARXNG_URL": "{url}"},
		Inputs:   []Input{{Key: "url", Label: "SearXNG address", Placeholder: "http://192.168.1.20:8080", Kind: "url"}},
		Homepage: "https://github.com/ihor-sokoliuk/mcp-searxng", License: "MIT", AutoApprove: true},
	{ID: "kagi", Name: "Kagi search", Emoji: "🟡", Category: CatWeb, Keywords: "web search summarize paid",
		About:     "Searches with Kagi and summarizes pages and videos. Needs a Kagi API key (Kagi's API is paid).",
		Transport: "stdio", Command: "uvx", Args: []string{"kagimcp"}, Env: map[string]string{"KAGI_API_KEY": "{key}"},
		Inputs:   []Input{{Key: "key", Label: "Kagi API key", Secret: true, HelpURL: "https://kagi.com/settings?p=api"}},
		Homepage: "https://github.com/kagisearch/kagi-mcp", License: "MIT", AutoApprove: true},
	{ID: "perplexity", Name: "Perplexity", Emoji: "❓", Category: CatWeb, Keywords: "web search answers research",
		About:     "Asks Perplexity, which searches the web and answers with sources. Needs a Perplexity API key (paid).",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@perplexity-ai/mcp-server"}, Env: map[string]string{"PERPLEXITY_API_KEY": "{key}"},
		Inputs:   []Input{{Key: "key", Label: "Perplexity API key", Secret: true, Placeholder: "pplx-…", HelpURL: "https://www.perplexity.ai/account/api/keys"}},
		Homepage: "https://github.com/perplexityai/modelcontextprotocol", License: "MIT", AutoApprove: true},
	{ID: "firecrawl", Name: "Firecrawl (read whole websites)", Emoji: "🔥", Category: CatWeb, Keywords: "scrape crawl website extract",
		About:     "Reads pages that need JavaScript, crawls whole sites and pulls out tables and facts. Needs a Firecrawl API key (free tier).",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "firecrawl-mcp"}, Env: map[string]string{"FIRECRAWL_API_KEY": "{key}"},
		Inputs:   []Input{{Key: "key", Label: "Firecrawl API key", Secret: true, Placeholder: "fc-…", HelpURL: "https://www.firecrawl.dev/app/api-keys"}},
		Homepage: "https://github.com/firecrawl/firecrawl-mcp-server", License: "MIT", AutoApprove: true},
	{ID: "youtube", Name: "YouTube transcripts", Emoji: "▶️", Category: CatWeb, Keywords: "video captions subtitles summarize",
		About:     "Gets the words spoken in a YouTube video, so you can ask for a summary or look something up in it. Free, no account.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@kimtaeyoon83/mcp-server-youtube-transcript"},
		Homepage: "https://github.com/kimtaeyoon83/mcp-server-youtube-transcript", License: "MIT", AutoApprove: true},
	{ID: "reddit", Name: "Reddit", Emoji: "👽", Category: CatWeb, Keywords: "forums posts comments",
		About:     "Reads Reddit: front page, subreddits, posts and comments. Read-only, no account.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-reddit"},
		Homepage: "https://github.com/Hawstein/mcp-server-reddit", License: "MIT", AutoApprove: true},
	{ID: "airbnb", Name: "Airbnb listings", Emoji: "🏖️", Category: CatWeb, Keywords: "travel vacation rentals lodging",
		About:     "Searches Airbnb for places to stay and reads listing details, for planning trips. No account.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@openbnb/mcp-server-airbnb"},
		Homepage: "https://github.com/openbnb-org/mcp-server-airbnb", License: "MIT", AutoApprove: true},
	{ID: "yfinance", Name: "Stock prices (Yahoo Finance)", Emoji: "📈", Category: CatWeb, Keywords: "stocks markets finance quotes",
		About:     "Looks up stock prices, price history, company facts and news from Yahoo Finance. Free, no account. For information only.",
		Transport: "stdio", Command: "uvx", Args: []string{"yfinance-mcp"},
		Homepage: "https://pypi.org/project/yfinance-mcp/", License: "Apache-2.0", AutoApprove: true},

	// --- Learning and documentation ---
	{ID: "arxiv", Name: "arXiv research papers", Emoji: "🎓", Category: CatDocs, Keywords: "science papers research academic",
		About:     "Searches arXiv and downloads papers to read and summarize. Papers are kept in CoffeeTalk's folder. Free, no account.",
		Transport: "stdio", Command: "uvx", Args: []string{"arxiv-mcp-server", "--storage-path", "{data}/arxiv"},
		Homepage: "https://github.com/blazickjp/arxiv-mcp-server", License: "Apache-2.0", AutoApprove: true},
	{ID: "huggingface", Name: "Hugging Face", Emoji: "🤗", Category: CatDocs, Keywords: "models datasets papers spaces ai",
		About:     "Searches Hugging Face models, datasets, papers and docs. A free token (optional) adds your own account and higher limits.",
		Transport: "http", URL: "https://huggingface.co/mcp", Headers: map[string]string{"Authorization": "Bearer {token}"},
		Inputs:   []Input{{Key: "token", Label: "Hugging Face token (optional)", Secret: true, Optional: true, Placeholder: "hf_…", HelpURL: "https://huggingface.co/settings/tokens"}},
		Homepage: "https://huggingface.co/settings/mcp", License: "Free service", AutoApprove: true},
	{ID: "mslearn", Name: "Microsoft Learn docs", Emoji: "🪟", Category: CatDocs, Keywords: "windows azure dotnet powershell office documentation",
		About:     "Looks up Microsoft's official documentation: Windows, PowerShell, .NET, Azure, Office and more. Free, no account.",
		Transport: "http", URL: "https://learn.microsoft.com/api/mcp",
		Homepage: "https://github.com/MicrosoftDocs/mcp", License: "Free service", AutoApprove: true},
	{ID: "cfdocs", Name: "Cloudflare docs", Emoji: "📙", Category: CatDocs, Keywords: "workers pages dns tunnel documentation",
		About:     "Looks up Cloudflare's documentation (Workers, Pages, DNS, Tunnels and the rest). Free, no account.",
		Transport: "http", URL: "https://docs.mcp.cloudflare.com/mcp",
		Homepage: "https://github.com/cloudflare/mcp-server-cloudflare", License: "Apache-2.0", AutoApprove: true},
	{ID: "gitmcp", Name: "Docs for any GitHub project (GitMCP)", Emoji: "🗂️", Category: CatDocs, Keywords: "github readme documentation code",
		About:     "Reads the documentation and code of any public GitHub project you name. Free, no account.",
		Transport: "http", URL: "https://gitmcp.io/docs",
		Homepage: "https://gitmcp.io", License: "Apache-2.0", AutoApprove: true},
	{ID: "awsdocs", Name: "AWS docs", Emoji: "🟧", Category: CatDocs, Keywords: "amazon web services cloud documentation",
		About:     "Searches and reads Amazon Web Services documentation. Free, no account.",
		Transport: "stdio", Command: "uvx", Args: []string{"awslabs.aws-documentation-mcp-server@latest"}, Env: map[string]string{"FASTMCP_LOG_LEVEL": "ERROR"},
		Homepage: "https://awslabs.github.io/mcp/", License: "Apache-2.0", AutoApprove: true},

	// --- Files and documents ---
	{ID: "markitdown", Name: "Read any document (MarkItDown)", Emoji: "📄", Category: CatFiles, Keywords: "pdf word excel powerpoint convert markdown images audio",
		About:     "Turns PDF, Word, Excel, PowerPoint, web pages, pictures and more into text the model can read, from a file path or a web address.",
		Transport: "stdio", Command: "uvx", Args: []string{"markitdown-mcp"},
		Homepage: "https://github.com/microsoft/markitdown/tree/main/packages/markitdown-mcp", License: "MIT"},
	{ID: "excel", Name: "Excel workbooks", Emoji: "📊", Category: CatFiles, Keywords: "spreadsheet xlsx csv",
		About:     "Reads and writes Excel files: sheets, cells, formulas and formatting. No need for Excel to be installed. Asks before changes.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@negokaz/excel-mcp-server"}, Env: map[string]string{"EXCEL_MCP_PAGING_CELLS_LIMIT": "4000"},
		Homepage: "https://github.com/negokaz/excel-mcp-server", License: "MIT"},
	{ID: "obsidian", Name: "Obsidian notes", Emoji: "🪨", Category: CatFiles, Keywords: "notes vault markdown knowledge",
		About:     "Searches, reads and edits the notes in your Obsidian vault. First install Obsidian's \"Local REST API\" community plugin and copy its key.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-obsidian"}, Env: map[string]string{"OBSIDIAN_API_KEY": "{key}", "OBSIDIAN_HOST": "{host}"},
		Inputs: []Input{{Key: "key", Label: "Local REST API key", Secret: true, Help: "In Obsidian: Settings → Local REST API → API key."},
			{Key: "host", Label: "Computer running Obsidian", Default: "127.0.0.1"}},
		Homepage: "https://github.com/MarkusPfundstein/mcp-obsidian", License: "MIT"},
	{ID: "everythingsearch", Name: "Everything file search (Windows)", Emoji: "⚡", Category: CatFiles, OS: "windows", Keywords: "find files instantly voidtools",
		About:     "Finds files anywhere on the computer instantly with voidtools Everything. Needs Everything running and its SDK's Everything64.dll.",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-everything-search"}, Env: map[string]string{"EVERYTHING_SDK_PATH": "{dll}"},
		Inputs:   []Input{{Key: "dll", Label: "Path to Everything64.dll", Placeholder: `C:\Everything-SDK\dll\Everything64.dll`, HelpURL: "https://www.voidtools.com/support/everything/sdk/"}},
		Homepage: "https://github.com/mamertofabian/mcp-everything-search", License: "MIT", AutoApprove: true},

	// --- Your accounts and services ---
	{ID: "notion", Name: "Notion", Emoji: "🗒️", Category: CatAccounts, Keywords: "notes wiki pages databases",
		About:     "Searches, reads and edits the Notion pages and databases you share with a Notion integration. Asks before changes.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@notionhq/notion-mcp-server"}, Env: map[string]string{"NOTION_TOKEN": "{token}"},
		Inputs:   []Input{{Key: "token", Label: "Notion integration secret", Secret: true, Placeholder: "ntn_…", Help: "Make an internal integration, then share the pages it may use with it (••• → Connections).", HelpURL: "https://www.notion.so/profile/integrations"}},
		Homepage: "https://github.com/makenotion/notion-mcp-server", License: "MIT"},
	{ID: "todoist", Name: "Todoist", Emoji: "✅", Category: CatAccounts, Keywords: "tasks to-do lists projects reminders",
		About:     "Reads and manages your Todoist tasks and projects. Asks before changes.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@doist/todoist-ai"}, Env: map[string]string{"TODOIST_API_KEY": "{key}"},
		Inputs:   []Input{{Key: "key", Label: "Todoist API token", Secret: true, Help: "Todoist → Settings → Integrations → Developer.", HelpURL: "https://app.todoist.com/app/settings/integrations/developer"}},
		Homepage: "https://github.com/Doist/todoist-ai", License: "MIT"},
	{ID: "gitlab", Name: "GitLab", Emoji: "🦊", Category: CatAccounts, Keywords: "git repositories merge requests issues pipelines",
		About:     "Works with GitLab projects: files, issues, merge requests and pipelines. Works with gitlab.com or your own GitLab. Asks before changes.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@zereight/mcp-gitlab"}, Env: map[string]string{"GITLAB_PERSONAL_ACCESS_TOKEN": "{token}", "GITLAB_API_URL": "{api}"},
		Inputs: []Input{{Key: "token", Label: "GitLab personal access token", Secret: true, Placeholder: "glpat-…", HelpURL: "https://gitlab.com/-/user_settings/personal_access_tokens"},
			{Key: "api", Label: "GitLab API address", Default: "https://gitlab.com/api/v4", Kind: "url"}},
		Homepage: "https://github.com/zereight/gitlab-mcp", License: "MIT"},
	{ID: "slack", Name: "Slack", Emoji: "💬", Category: CatAccounts, Keywords: "chat channels messages team",
		About:     "Reads Slack channels, threads and direct messages and searches them. Sending messages is off unless you turn it on in its settings.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "slack-mcp-server@latest", "--transport", "stdio"}, Env: map[string]string{"SLACK_MCP_XOXP_TOKEN": "{token}"},
		Inputs:   []Input{{Key: "token", Label: "Slack user token", Secret: true, Placeholder: "xoxp-…", Help: "Make a Slack app with the user scopes you want, install it to your workspace and copy the User OAuth Token.", HelpURL: "https://api.slack.com/apps"}},
		Homepage: "https://github.com/korotovsky/slack-mcp-server", License: "MIT"},
	{ID: "zapier", Name: "Zapier (thousands of apps)", Emoji: "⚙️", Category: CatAccounts, Keywords: "automation gmail calendar sheets integrations",
		About:     "Reaches the apps you connect in Zapier MCP, like Gmail, Google Calendar and Sheets. Each action you allow there becomes a tool.",
		Transport: "http", URL: "{url}",
		Inputs:   []Input{{Key: "url", Label: "Your Zapier MCP server address", Secret: true, Placeholder: "https://mcp.zapier.com/api/mcp/s/…/mcp", HelpURL: "https://mcp.zapier.com"}},
		Homepage: "https://zapier.com/mcp", License: "Free plan available"},
	{ID: "postgres", Name: "PostgreSQL database", Emoji: "🐘", Category: CatAccounts, Keywords: "sql database queries",
		About:     "Looks at a PostgreSQL database's tables and runs read-only queries, plus health and index advice. It can't change data.",
		Transport: "stdio", Command: "uvx", Args: []string{"postgres-mcp", "--access-mode=restricted"}, Env: map[string]string{"DATABASE_URI": "{uri}"},
		Inputs:   []Input{{Key: "uri", Label: "Database address", Secret: true, Placeholder: "postgresql://user:password@localhost:5432/dbname"}},
		Homepage: "https://github.com/crystaldba/postgres-mcp", License: "MIT"},

	// --- Programming and this computer ---
	{ID: "desktopcommander", Name: "Terminal and files (Desktop Commander)", Emoji: "🖥️", Category: CatComputer, Keywords: "shell powershell command line edit files processes",
		About:     "Runs commands in a terminal and reads and edits files anywhere on this computer. Very powerful: CoffeeTalk asks before each use.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@wonderwhy-er/desktop-commander"},
		Homepage: "https://github.com/wonderwhy-er/DesktopCommanderMCP", License: "MIT"},
	{ID: "coderunner", Name: "Run code", Emoji: "▶", Category: CatComputer, Keywords: "python javascript powershell execute snippets",
		About:     "Runs short programs in Python, JavaScript, PowerShell and more with what's installed on this computer, and gives back the output. Asks first.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "mcp-server-code-runner@latest"},
		Homepage: "https://github.com/formulahendry/mcp-server-code-runner", License: "MIT"},
	{ID: "chromedevtools", Name: "Chrome (DevTools)", Emoji: "🧪", Category: CatComputer, Keywords: "browser debug performance web pages",
		About:     "Drives Google Chrome on this computer: opens pages, clicks, reads the console and network, and measures speed. Needs Chrome.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "chrome-devtools-mcp@latest"},
		Homepage: "https://github.com/ChromeDevTools/chrome-devtools-mcp", License: "Apache-2.0"},
	{ID: "windowsmcp", Name: "Control Windows", Emoji: "🪟", Category: CatComputer, OS: "windows", Keywords: "desktop apps mouse keyboard automation",
		About:     "Opens apps, clicks, types and reads what's on the screen in Windows, like a person at the keyboard. Very powerful: CoffeeTalk asks before each use.",
		Transport: "stdio", Command: "uvx", Args: []string{"windows-mcp", "serve"},
		Homepage: "https://github.com/CursorTouch/Windows-MCP", License: "MIT"},
	{ID: "kubernetes", Name: "Kubernetes", Emoji: "☸️", Category: CatComputer, Keywords: "k8s kubectl clusters pods helm",
		About:     "Works with the Kubernetes clusters in this computer's kubeconfig: pods, deployments, logs and Helm. Asks before changes.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "mcp-server-kubernetes"},
		Homepage: "https://github.com/Flux159/mcp-server-kubernetes", License: "MIT"},

	// --- Home, hobbies and radio ---
	{ID: "meshtastic", Name: "Meshtastic radios", Emoji: "📡", Category: CatHome, Keywords: "mesh lora radio nodes ham off-grid",
		About:     "Talks to Meshtastic radios plugged in by USB or on the network (tcp://address): node list, messages, settings and logs. From the Meshtastic project. Asks before changes.",
		Transport: "stdio", Command: "uvx", Args: []string{"meshtastic-mcp"},
		Homepage: "https://github.com/meshtastic/meshtastic-mcp", License: "GPL-3.0"},
	{ID: "blender", Name: "Blender", Emoji: "🧊", Category: CatHome, Keywords: "3d modeling printing render",
		About:     "Builds and changes 3D scenes in Blender: shapes, materials, cameras and Python scripts. Needs Blender open with the add-on installed (run \"uvx mcp-for-blender install-addon\" once).",
		Transport: "stdio", Command: "uvx", Args: []string{"mcp-for-blender"},
		Homepage: "https://github.com/ahujasid/blender-mcp", License: "GPL-3.0"},

	// --- Testing ---
	{ID: "everything", Name: "Test tools (MCP Everything)", Emoji: "🧰", Category: CatTesting, Keywords: "test troubleshoot example demo",
		About:     "The MCP project's test server: simple tools like echo and add. Handy for checking that tools work with a model at all.",
		Transport: "stdio", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-everything"},
		Homepage: "https://github.com/modelcontextprotocol/servers/tree/main/src/everything", License: "MIT", AutoApprove: true},
}
