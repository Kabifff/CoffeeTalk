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

_Branch `tools-updates-and-model-search`. Filled in as each piece landed._

(in progress)

## 6. Still to do

(in progress)
