# CoffeeTalk — development handoff

Paste this whole file into another assistant to carry on building CoffeeTalk. It explains the
project, how it's put together, the rules the code follows, what was changed most recently, and
what's still to do.

Repository: https://github.com/Kabifff/CoffeeTalk (AGPL-3.0-or-later). Owner: Kabifff (Chris,
Saint Paul, MN). The app was called Kaffeprat before; Android package names still say
`org.kaffeprat.*` and some JS globals say `kaffeprat…`. Leave those as they are (changing a
package name breaks updates for installed phones).

---

## 1. What CoffeeTalk is

Free, private AI chat that runs on your own hardware: a Go server (`cmd/coffeetalk`) that runs
llama.cpp models, serves a web interface (`web/static`), and is wrapped as a Windows app
(installer + portable), an Android app (`android/app`, a WebView around the same interface plus a
start screen) and a Wear OS app (`android/wear`). Accounts, encrypted chats, assistants,
knowledge bases with citations, projects, voice (whisper.cpp, Piper, "Hey CoffeeTalk" wake
word), MCP tools, OpenAI/Anthropic/Ollama-compatible APIs with per-person API keys, remote access
(home Wi-Fi, Tailscale, Cloudflare Tunnel), crash reports, self-updates. See README.md for the
full user-facing description.

Goals the owner has set (keep to them):
- Free forever: no paid tier, ads, tip jar, telemetry or usage limits; nothing that could be
  monetised.
- Bright, saturated look in the colours of stpaulmesh.com; accent colours named after Saint Paul
  places.
- Everything runs on the desktop (its models, tools, internet); phone and watch are clients.
- Plain, friendly language in the interface (no jargon where a plain phrase works).
- No AI attribution anywhere: no "Co-Authored-By"/session links in commit messages, no AI
  mentions in the app or on the owner's websites.

## 2. Layout

| Folder | What's there |
| --- | --- |
| `cmd/coffeetalk` | `main.go` (commands, startup), `launch.go` (`coffeetalk launch claude`), Windows firewall/guard helpers |
| `internal/server` | HTTP API. `server.go` has every route. `api_*.go` per area; `compat.go` + `ollama_extra.go` are the OpenAI/Anthropic/Ollama-compatible APIs |
| `internal/store` | SQLite (accounts, chats, models, settings). Chats are encrypted per person (`vault.go`) |
| `internal/engine` | Installs and runs llama.cpp (`llama-server`), one process per loaded model. `ModelSettings` → command-line flags in `start()` |
| `internal/models` | Free model catalog (`catalog.json`), Hugging Face search/files/downloads, Ollama import |
| `internal/mcp` | MCP client (stdio, Streamable HTTP, SSE), built-in tools (weather, calculator), one-click presets (`presets.go`), Bun/uv runtime downloads (`runtimes.go`) |
| `internal/update` | Checks GitHub Releases, downloads, verifies SHA-256, installs (Windows installer/portable) |
| `internal/remote`, `voice`, `report`, `storage`, `desktop`, `proc`, `auth`, `config`, `download` | as named |
| `web/static` | The whole interface: `app.js` (one big IIFE, hyperscript helper `h()`), `styles.css`, `i18n.js` + `i18n-strings.js`, `voice.js` |
| `android/app`, `android/wear`, `android/reports` | Kotlin apps |
| `windows` | Inno Setup script, portable files |
| `.github/workflows/build.yml` | CI: gofmt, vet (Linux + Windows), tests, `node --check` of the scripts, builds, releases |

## 3. Rules the code follows

- **Go:** `gofmt`, `go vet ./...` and `GOOS=windows go vet ./...` must be clean; `go test ./...`
  must pass. Each file starts with the SPDX AGPL header and copyright line.
- **Interface strings** are written in English and translated by `i18n.js` (it swaps text as it
  appears on screen). Text with values goes through `tr('… {0} …', v)`. New strings work in English
  straight away; add a row `'English': ['Español', 'Français', 'Norsk', 'Deutsch']` to
  `i18n-strings.js` to translate them. Names, model text and code use classes in the `SKIP` list.
- **UI helpers in app.js:** `h(tag, attrs, ...kids)`, `api(method, path, body)`, `safe(fn)` (shows
  errors as a toast), `dialog(...)`, `confirmDialog`, `field(label, input, hint)`, `toast(msg, kind)`,
  `every(ms, fn)` (repeats while the page is shown), `fmtBytes`, `fitPill(bytes)` (does it fit
  the graphics card), `icon(name)`.
- **Admin vs user:** routes use `s.user(...)`, `s.admin(...)`, `s.apiUser(...)` (API keys too).
  Tool servers, engine, updates and settings are admin-only.
- **Settings** are key/value strings in the store: `s.St.GetSetting(key, def)` / `SetSetting`.
- **Releases:** Actions → Build → Run workflow with a version (e.g. `0.2.6`). Pushing to `main`
  only makes test builds; it never publishes a release.

## 4. Build and test

```
go test ./...
go vet ./... && GOOS=windows go vet ./...
test -z "$(gofmt -l cmd internal web)"
for f in web/static/app.js web/static/voice.js web/static/audio-worklet.js android/app/src/main/assets/start.js; do node --check "$f"; done
node web/tests/math.test.js
go build -o coffeetalk ./cmd/coffeetalk && ./coffeetalk serve --data /tmp/ct --listen 127.0.0.1:11500
```

---

## 5. Changes in this round (December 2026)

Branch `tools-updates-and-model-search` (pull request into `main`). Each item lists the files.

### 5.1 Hugging Face search looks like the Free models page
- `web/static/app.js` → `hubSearch()`, `modelCard()`: results are `.card.model-card` tiles in a
  `.grid`, like `freeModels()`: maker, name, tag pills (phone-friendly / desktop / big, sees
  pictures, coding, reasoning, tools, embedding, uncensored), "fits your graphics card" pill,
  a line about it (base model, context length), facts (approx. download size and memory, size in
  weights, downloads, likes, updated), license link, **About this model** (shows the repo's
  README), and a full-width **Choose a size** button (opens the existing `pickFiles()`).
- Sort (Most downloaded, Trending, Most liked, Recently updated) and filter chips (All, Phones &
  laptops, Desktop graphics cards, Fits my graphics card, Sees pictures, Coding, Reasoning),
  like LM Studio's search.
- `internal/models/models.go`: `SearchHub(ctx, q, sort)` asks Hugging Face for `expand[]=`
  author, downloads, likes, lastModified, gated, pipeline_tag, tags, cardData, gguf and returns a
  richer `HubModel`. `hubTags()` infers tags; `hubParams()` takes the size from the repo name
  ("35B", "8x7B", "300M") because Hugging Face's `gguf.total` counts only one file (often an
  mmproj), and falls back to it when ≥100M. Approx. Q4 size = params × 0.6 bytes.
  `HubReadme()` fetches `README.md` (front matter stripped, 256 KB cap).
- `internal/server/api_models.go`: `/api/hub/search?q=&sort=` marks repos already downloaded
  (`installed`); new `GET /api/hub/readme?repo=`.

### 5.2 Updates: check, download, install, and opt-in automatic updates
- `internal/update/update.go`: three settings `update.autoCheck`, `update.autoDownload`,
  `update.autoInstall` ("1"/"0"), all **off until an admin turns them on** (opt-in). Later steps
  need earlier ones (`SetAuto` enforces it; `Auto()` also guards hand-edited values). Copies
  that saved the older single `update.mode` keep that choice (auto → all three, ask → check only,
  off → none). `Mode()`/`SetMode()` still work for older clients. `Status` has `autoCheck`,
  `autoDownload`, `autoInstall`, `autoChosen`. `tick()` follows the three steps.
- `internal/server/api_update.go`: `PUT /api/update` takes `{autoCheck, autoDownload,
  autoInstall}` (or the old `{mode}`); new `POST /api/update/download` (download and verify
  only). `POST /api/update/install` still downloads if needed, then installs.
- `web/static/app.js` → `drawUpdates()`: **Check for updates**, **Download**, **Download and
  install**, **Install now** (when downloaded), plus three opt-in checkboxes. `updateNotice()`
  asks admins once (per browser) "Keep CoffeeTalk up to date?" while no choice has been made, and
  reminds them when a version is available or downloaded but not set to install by itself.
- Android phone (`Updater.kt`, `start.html`, `start.js`): the phone's own update setting is
  opt-in for new installs ("Only when I check" by default); phones that had already checked
  before keep updating themselves. Labels: Only when I check / Check and download by itself, ask
  before installing / Check, download and install by itself. (Not compiled here — no Android SDK
  in the build environment; CI builds it.)
- Test: `TestAutomaticUpdatesAreOptIn`.

### 5.3 Tools: many more one-click installs, a registry directory, a troubleshooter
- `internal/mcp/presets.go`: presets now have `Category`, `Keywords` and `OS`, and there are 52
  (was 17). Categories: Built in; Search and the web; Learning and docs; Files and documents; Your
  accounts and services; Programming and this computer; Home, hobbies and radio; Testing. New:
  Brave Search, Exa, Tavily, SearXNG, Kagi, Perplexity, Firecrawl, YouTube transcripts, Reddit,
  Airbnb, Yahoo Finance, arXiv, Hugging Face, Microsoft Learn, Cloudflare docs, GitMCP, AWS docs,
  MarkItDown (any document → text), Excel, Obsidian, Everything search (Windows), Notion, Todoist,
  GitLab, Slack, Zapier, PostgreSQL (read-only), Desktop Commander, Run code, Chrome DevTools,
  Control Windows (Windows), Kubernetes, **Meshtastic radios** (official `meshtastic-mcp`),
  Blender, and the MCP "Everything" test server. Every npm/PyPI package name was checked against
  the registries in December 2026, and the hosted addresses (Exa, Hugging Face, Microsoft Learn,
  Cloudflare docs, GitMCP) answered an MCP `initialize`.
- `internal/mcp/registry.go`: `SearchRegistry(ctx, q, cursor)` searches the official MCP Registry
  (`registry.modelcontextprotocol.io/v0/servers?search=&version=latest`), caches pages 30 min,
  skips deprecated entries, and `FromRegistry()` turns each into one or more `Preset`s: remotes
  (Streamable HTTP/SSE with `{variables}` and headers) → `http`; npm → `npx -y pkg@ver`; PyPI →
  `uvx pkg@ver`; NuGet → `dnx pkg@ver --yes`; OCI → `docker run -i --rm -e …`; package arguments
  and environment variables become inputs (secret ones as password boxes). `mcpb` and packages
  that run as their own web server get a note instead.
- `internal/mcp/doctor.go`: `Diagnose(ctx, id)` / `DiagnoseConfig(ctx, cfg)` return `Check`s
  (ok/info/warn/fail, detail, fix): turned on; can run on this device; unfilled `{placeholders}`;
  program found on PATH, or CoffeeTalk's own Bun/uv already downloaded, or GitHub reachable to
  download it; Docker installed and running; `dnx` present; npm/PyPI package exists; for web
  servers DNS, connect, TLS, and the HTTP answer to `initialize` (401/403 → key not accepted,
  404 → wrong path, 405 → old SSE server, 5xx); whether it's running and its tools; otherwise a
  separate test start with its log, read by `explain()` for common causes (npm 404, uv can't
  resolve, wrong Python, missing module, port in use, bad key, missing `ENV_VAR`, connection
  refused, certificates, permissions, timeouts, Docker, serial ports). Also "admins only" and
  "asks first (so voice/watch skip it)" notes.
- `internal/server/api_tools.go`: `GET /api/mcp/registry?q=&cursor=`, `POST
  /api/mcp/{id}/diagnose`, `POST /api/mcp/diagnose` (all servers in parallel, plus general checks:
  any servers on/shared, and whether the model for new chats can call tools, read from its GGUF
  chat template, suggesting installed models that can). `/api/mcp` also returns `categories`
  and `os`.
- `internal/models/gguf.go`: `ReadGGUF(path)` reads a GGUF header (all value types, arrays
  skipped) and the tensor list (exact weight count, summed over `-0000N-of-0000M` parts):
  architecture, name, size label, file type (Q4_K_M…), license, context length, layers, heads,
  experts, chat template, and `TemplateAbilities()` → tools / thinking. Tests in
  `gguf_test.go`.
- `web/static/app.js`: `addToolServer()` is now a wide window with a search box over the presets
  (name, about, category, keywords) grouped by category, and live MCP Registry results below
  (debounced, "More from the registry" paging, a choice between ways to run it when there are
  several). Empty optional inputs drop the env vars/args/headers that use them.
  `troubleshootTools(server?)` shows the checks with ✅ℹ️⚠️❌, the tool's own messages, **Copy
  the results** and **Restart it**; buttons: 🩺 **Troubleshoot** in the Tool servers header and
  on every server card (highlighted when it has a problem). Styles at the end of `styles.css`.
- Tests: `doctor_test.go` (package names, `explain`, address checks against a test server,
  placeholders, a built-in server starting, registry conversion) and the preset test now
  requires a valid category.

## 6. Still to do

(in progress)
