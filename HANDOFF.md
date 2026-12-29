# CoffeeTalk — development handoff

Paste this whole file into another assistant to carry on building CoffeeTalk. It explains the
project, how it's put together, the rules the code follows, what was changed most recently, and
what's still to do.

Repository: https://github.com/Kabifff/CoffeeTalk (AGPL-3.0-or-later). Owner: Kabifff (Chris,
Saint Paul, MN). The phone and watch apps' ID is `org.coffeetalk.app`. Never change it, and keep it
the same in both: another ID is another app to Android, so installed copies can't update to it, and the
phone and watch only link when their IDs match. The Kotlin packages are `org.coffeetalk.*`.

Some JS globals, request headers, link and watch paths, encryption labels, saved-settings names and the
report relay's address still use the app's first name (see `internal/config/legacy.go`). Leave those as
they are: phones, watches and computers on different versions use them to talk to each other, and saved
chats can't be opened without the encryption labels. Don't use that name for files, in documentation or
for anything new, unless the owner asks for it.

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
- Atomic-age, retro-futuristic look: colourful, but in faded print colours, as if everything had
  gone nuclear powered (see 5.5j). It replaced the bright stpaulmesh.com colours in December 2026.
  Accent colours are still named after Saint Paul places. All artwork is our own: nothing copied
  from the Fallout games or any other brand.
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
| `internal/research` | Web search and page reading for research reports |
| `internal/update` | Checks GitHub Releases, downloads, verifies SHA-256, installs (Windows installer/portable) |
| `internal/docx` | Puts a Word document into other words with its layout kept |
| `internal/listen` | Turns a document's text into paragraphs to read aloud, and sound into MP3 files |
| `internal/shine` | The MP3 encoder: a copy of shine-mp3 (LGPL-2.0), changed as `doc.go` says |
| `internal/pictures` | Installs and runs stable-diffusion.cpp (`sd-server`) for making and changing pictures |
| `internal/anywhere` | Dictating and rewriting in other Windows programs: shortcuts, microphone, clipboard, keys |
| `internal/remote`, `voice`, `report`, `storage`, `desktop`, `proc`, `auth`, `config`, `download` | as named |
| `web/static` | The whole interface: `app.js` (one big IIFE, hyperscript helper `h()`), `styles.css`, `i18n.js` + `i18n-strings.js`, `help.js` (what Help says), `cards.js` (the opening cards), `study.js` (flashcards and quizzes), `listen.js` (listening to documents), `voice.js` |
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
  only makes test builds; it never publishes a release. A release sets its version in
  `android/version.properties` in a commit that only its tag holds, not `main`
  (`.github/scripts/tag-release.sh`); F-Droid builds from the tags.
- **Release files:** one each for the Windows installer, the portable zip, the phone and the watch, plus
  `SHA256SUMS.txt`; the build stops if there's anything else. Keep the version number in their names: the
  updaters in installed copies only look for names that have it.
- **F-Droid edition** (`-Pkp.fdroid=true`, recipe in `store/fdroid/`): keep anything that uses Google
  Play services or installs updates in `android/app/src/github` and `android/app/github.gradle`,
  with a stand-in of the same name in `android/app/src/fdroid`. The programs in the APK are built
  from source by `android/native/build-native.sh` (versions in `android/native/versions.env`);
  don't add prebuilt binaries. The F-Droid build deletes the `.wasm` files in `web/static/vendor`,
  so the interface must keep working without them: the wake word falls back to
  `web/static/onnx-lite.js` (only the operations its two models use; add any new ones a changed
  model needs, and keep `web/tests/onnx-lite.test.js` passing), and PDF.js to its
  `*_nowasm_fallback.js` decoders. See `store/RELEASING.md`.

## 4. Build and test

```
go test ./...
go vet ./... && GOOS=windows go vet ./...
test -z "$(gofmt -l cmd internal web)"
for f in web/static/app.js web/static/help.js web/static/cards.js web/static/share.js web/static/recording.js web/static/study.js web/static/listen.js web/static/voice.js web/static/audio-worklet.js android/app/src/main/assets/start.js; do node --check "$f"; done
node web/tests/math.test.js
node web/tests/help.test.js
node web/tests/cards.test.js
node web/tests/study.test.js
node web/tests/listen.test.js
go build -o coffeetalk ./cmd/coffeetalk && ./coffeetalk --data /tmp/ct --listen 127.0.0.1:11500 serve   # options go before the command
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

### 5.4 Ollama and LM Studio features added
- **Model inspector** (`GET /api/models/{id}/info`, `modelInfo()` in app.js, "ⓘ" on each row of
  My models and "About the model" in its settings): family, size, weights, quantization, file
  size, trained context, layers, heads, experts, uses tools / thinks / sees pictures, license,
  parts, tokenizer, chat template. My models rows show **uses tools** / **thinks** badges and
  size label, quantization and context (`installedModels()` uses `models.CachedInfo`, which
  remembers `ReadGGUF` per path until the file changes).
- **Ollama `/api/show`** now returns real `details` (family, parameter size, quantization),
  `model_info` (architecture, parameter count, context/embedding length, block/expert counts),
  `template`, `license`, a generated `modelfile`/`parameters`, and `capabilities` from the file
  (completion/embedding, tools, thinking, vision) — `compat.go`.
- **LM Studio's load options** (`engine.ModelSettings` → `tuningArgs()` in engine.go, flags not
  added when already in "Extra llama.cpp options"): processor threads (`-t`), batch size (`-b`),
  RoPE base/scale, mixture-of-experts layers on the processor (`--n-cpu-moe N` / `--cpu-moe`),
  conversation memory off the graphics card (`-nkvo`), no memory-mapping (`--no-mmap` where the
  engine has no `-lm`), rolling window (`--context-shift`), chat template override (written to
  `<engine dir>/templates/<model>.jinja`, `--chat-template-file`), and **per-model unload time**
  (`idleMinutes`; 0 = Settings → Engine, −1 = never; `Runner.idle`, `reaper()`). UI: "Advanced
  (like LM Studio)" in the model settings dialog. Test: `TestTuningArgs`.
- **Duplicate a model** (`ollama cp`): `models.Manager.Copy()` makes another entry with the same
  file and its own settings; `Delete()` keeps a file while another entry uses it (`pathShared`).
  `POST /api/models/{id}/copy`, Ollama `POST /api/copy`, **Duplicate** button. Test:
  `copy_test.go`.
- **Chat options** (`chatMenu()` in app.js; `buildRequest()`/`chatFormat()` in api_chat.go):
  **Reply format** ordinary / JSON / JSON following a schema (→ `response_format`; tools are
  turned off for such chats), **How much to think** (low/medium/high → `chat_template_kwargs:
  {enable_thinking, reasoning_effort}`) when thinking is on, and presence / frequency penalty
  fields (also in assistants, which share `samplingFields()`). Test: `format_test.go`.
- **LM Studio REST API** (`lmstudio.go`): `GET /api/v0/models`, `GET /api/v0/models/{model}`
  (type llm/vlm/embeddings, publisher, arch, quantization, state, max_context_length,
  capabilities) and `POST /api/v0/chat/completions|completions|embeddings` (proxied like `/v1`).
  Models-only API keys may use `/api/v0/` (`isModelAPI` in api_keys.go).
- **Commands** (`cmd/coffeetalk/cli.go`, help text in main.go): `run <model> [text]`
  (interactive chat with /bye and /clear, thinking shown dim; uses the local Ollama-style API),
  `ps`, `stop`/`unload`, `show`/`info`, `cp`/`copy`, `rm`/`remove`/`delete`. `run`, `ps` and
  `stop` need CoffeeTalk running; `show`, `cp`, `rm` work on the database directly.
- **CORS** (`cors()` in server.go, setting `api.cors`: empty, `*`, or one origin per line):
  only for the model APIs (`isModelAPI`), answers preflights, never for CoffeeTalk's own routes
  (whose CSRF protection relies on other sites never getting CORS), no credentials. UI in
  Settings → General.
- **Start with Windows** (`internal/desktop/startup_windows.go`: HKCU `…\CurrentVersion\Run`
  value `CoffeeTalk` = `"<exe>" --tray`; stub elsewhere), `PUT /api/admin/start-at-login`,
  `canStartAtLogin`/`startAtLogin` in `/api/admin/settings`, removed again by
  `uninstallCleanup`. UI in Settings → General.
- **Assistant presets** (`exportAssistant()`, `importAssistants()`, `presetToAssistant()` in
  app.js): export writes LM Studio's preset format (`operation.fields` with
  `llm.prediction.systemPrompt`, temperature, top-k/p, min-p, repeat penalty, max tokens, stop
  strings, seed) plus a `coffeetalk` block for a lossless round trip; import reads either, a
  list, several files or pasted JSON.

### 5.4b Starting and loading without waiting for the engine's checks
- Never make `Status()` (`/api/engine`) wait for the engine: the page asks for it before it draws
  anything, and `llama-server --list-devices` wakes the graphics driver, which can take many seconds.
- `internal/engine/devices.go`: the device list and whether the engine has `-lm` are kept in the
  settings (`engine.savedDevices`, `engine.savedLoadMode`), tied to the engine's files and the
  computer (`engineKey`). `WarmUp()` asks for the devices again in the background on every start.
  If a load used the saved cards and they turn out to have changed, `start()` starts it again.
- `/api/engine?wait=1` answers once the cards are known; `checkingDevices` says they're being asked.
- Tests: `internal/engine/startup_test.go`.

### 5.5 Loading a model keeps going when the phone app is in the background
- Pressing **Load** on the phone and switching to another app used to stop the load on the
  computer (the request's context ended, so `Ensure` lost its last waiter and cancelled it), and
  it started over when the phone came back. `handleLoadModel` (`internal/server/api_models.go`)
  now loads with `context.WithoutCancel(r.Context())`, like replies (`jobs.go`): only Stop/Unload,
  choosing another model, or CoffeeTalk closing ends a load (choosing another waits if a
  reply needs the first: 5.5a).
- `web/static/app.js` → `loadModel()` / `followLoad()`: both Load buttons share them. When the
  answer is cut off but the computer is still loading, the page follows the load in the model
  list and says "… is ready" instead of showing a connection error.
- Test: `TestLoadCarriesOnWhenThePageGoesAway` (the fake engine loads a `slow…` model file for a
  few seconds).
- The Windows app has the same need: while its page counts as hidden (the window minimized, say),
  `pollModels()` used to stop asking, so the percentage stood still as if the load had stopped.
  It now goes on asking while a model is loading, and `catchUp()` asks at once when the page is back.
- `proc.StayAwake()` (`internal/proc/awake.go`) keeps Windows from going to sleep while a reply is
  written or a model loads; it counts who is asking. Test: `awake_test.go`.

### 5.5a Replies go on whatever is on screen
- The computer always finished replies, but `app.js` had one `state.streaming` for the whole page. After
  leaving a chat and coming back, its reply stood still, and other chats looked busy. Now `replies`
  holds each reply this page asked for, by chat, and `writingHere()` is about the open chat only.
- `sendMessage()` goes on reading while another screen is open and draws only when `here()`. `drawChat()`
  puts the reply back with `reply.show()`. Compare chats by ID: `state.chat` is a new object after each load.
- `adopted` is a set of chats whose reply is followed through `/api/events` instead (a dropped
  connection, a recording, a document). `fetchChat()` asks again if news came in meanwhile.
- Queued messages also go while their chat isn't open (`sendQueuedAway()`). Dots in the chat list show
  where a reply is being written, and a reply waiting to be allowed a tool says so on any screen.
- Leaving a temporary chat still stops its reply and deletes it.
- **Another model**: with one model loaded at a time, a message to another model, or Load, used to close the
  model that was writing. `Manager.EnsureReply()` marks a model as needed for a reply, and `ensure()`
  waits for it (`Loading.Waiting`, "Waiting for another reply to be finished…"). Of the models chosen
  with Load meanwhile, only the newest is loaded. Unload and Stop still work at once.
- Tests: `TestSwitchWaitsForAReply`, `TestLoadForAReplyIsKept`, `TestReplyGoesOnWhileAnotherModelIsWanted`.

### 5.5b The model menu
- `web/static/app.js` → `modelPicker()` / `openModelMenu()`: the menu at the top of a chat is a
  button that opens a `<dialog class="model-menu">` (under the button on a computer, a sheet at the
  bottom on a phone). Each model shows what it's good at, the memory it needs, whether it fits the
  graphics card, and **Load this LLM**, which picks it and loads it.
- The menu button and the line above the message box both show `currentModelId()`, and
  `drawModelState()` redraws them together: call it after anything that changes the chosen model.
  `setChatModel()` shows the new model first and saves it after; `sendMessage()` waits for that save.
- When another model is loaded than the chosen one, the line says so and offers to load the chosen one.
- `/api/events` sends `{"type":"models"}` within half a second of a model starting to load, being
  loaded or unloaded, for any reason (`modelsState()` in `sync.go`). How far a load has got is still
  polled every 2 seconds.
- `internal/models/traits.go`: `TraitsOf()` gives `about`, `tags` and `needBytes` in `/api/models`,
  from the free models list or the model's name and file. `needBytes` is an estimate for a
  conversation of up to 8,192 tokens, and never less than the free models list says.
- Tests: `TestTraitsOf`, `TestModelsSync`.

### 5.5b2 Settings for every installed model
- `modelSettings()` in app.js opens from **Settings** on each model in the model menu, as well as
  from My models (admins only). A link in the menu leads to My models, which also lists embedding
  models.
- **Replies** in that dialog are the model's own defaults: `ModelSettings.Prompt` (instructions) and
  `ModelSettings.Reply` (the same keys as a chat's params, except `format`). `buildRequest()` uses
  them where the chat says nothing. Instructions go chat (or assistant), then model, then the
  computer-wide `chat.systemPrompt`; a project's are added after. The APIs for other apps don't use them.
- Chat options show the model's values in the empty boxes, and save `thinking` only when it
  differs from the model's. Chats saved before this may hold `thinking: false`, which still wins.
- Only settings that change how the engine starts unload the model (`ModelSettings.SameLoad()`).
- Tests: `TestModelReplyDefaults`, `TestModelSettingsReload`.

### 5.5b3 Warning before a model that won't fit in memory
- `Manager.Fit()` (`internal/engine/memory.go`, `GET /api/models/{id}/fit`) estimates what a model takes
  on the graphics cards and in the computer's memory, and compares the second with what's free now.
  Models it would replace count as gone. When it can't tell, it says the model fits.
- The cards count in full, less 1.5 GB each: how much of them other programs use isn't checked,
  because asking the engine can take many seconds.
- `okToLoad()` in app.js asks before the Load buttons, sending, editing or trying again load a model:
  Cancel (a message stays in the box), Check again, or Load anyway. "Don't warn me about this model again" is
  kept in the browser. Voice, the watch and other apps' API requests load without asking.
- `proc.Memory()` is the smaller of free memory and what Windows can still promise (its commit limit).
- Tests: `memory_test.go` in `internal/engine` and `internal/proc`, `TestModelFit`. Not tried on
  Windows with a real graphics card.

### 5.5c Answering "Let the model use this tool?"
- `askApproval()` in `internal/server/api_tools.go` lists a call as waiting before the question goes
  out. The other way round, a quick answer got "that tool isn't waiting anymore" and was lost.
- The first answer counts and later ones get a 404. "Always allow" is saved before the answer is
  accepted. If an answer doesn't arrive, the buttons work again.
- Test: `TestToolAnswerStraightAway`.

### 5.5d Backups and importing chats
- `internal/server/api_backup.go`, `backupfile.go`, `internal/store/backup.go`, and `drawBackup()` in
  app.js (Settings → Backup and import). A backup is one person's chats, projects, assistants,
  knowledge bases, flashcards, opening cards and memories: a zip with one JSON file each, chats as `export?format=json` writes them. With a
  password the whole zip is encrypted (`.ctbackup`; the format is described in `backupfile.go`).
- Not in it: scheduled tasks, sound made from documents (5.5q), models, accounts, sharing, tool servers, settings. Say so wherever backups are described.
- Admins save to a folder on the computer (`backup.folder`), where only their own backups are
  listed. The suggested folder is on the data's drive, and there's none when that's the drive Windows
  is on: backups shouldn't fill that drive up without someone choosing it. Others, and phones running
  their own models, download. The password waits in memory (`downloadTickets`), never in a link.
- `POST /api/import` takes a backup, or a chat as JSON or Markdown, by looking at the file. It only
  adds: things keep their IDs, and what's already there is left alone. A single chat that has changed
  since comes in as a copy. An ID that belongs to someone else here gets another, always the same one.
- Import files are untrusted: `importMessages()` drops roles, pictures and authors that don't fit.
  A new column on chats or messages must be added to `ImportChat()` too, or backups lose it.
- Moving folders and installing updates wait for a backup, and the other way round (`backups`).
- The Android app saves downloads with `saveDownload()`; before, "Save as JSON" did nothing there.
- Tests: `backup_test.go`.

### 5.5e Share to CoffeeTalk on Android
- CoffeeTalk is in Android's Share menu for web pages, pictures, documents, recordings and
  text (the `SEND`/`SEND_MULTIPLE` filter in `AndroidManifest.xml`; up to 10 files). It opens the
  last computer used and puts what was shared in a new chat, or in the message box when something is already
  waiting there. The person still writes and sends the message.
- `Shares.kt` copies and reads it at once, then keeps it until a page takes it: `shareReady()` from
  the page → the app hands the page `{id, items}` → the page fetches each item from `Shares.PATH` (answered
  by the app, never asked of the computer) → `shareDone(id)`. The start screen shows what's waiting.
- The phone reads shared web pages itself, so there's no address-fetching route on the computer to
  misuse. `web/static/share.js` picks the words out of the HTML. Pages that need signing in, or are
  drawn by scripts, give too few words, and only the link is added.
- Pictures are made smaller on the phone, which also turns HEIC into JPEG.
- The computer has to have this version too; with an older one the app says to update it.
- Test: `./gradlew :app:testDebugUnitTest` (`SharesTest`).

### 5.5f How full a chat is, and Continue
- Every reply keeps how much of the model's memory it used (`ctxUsed` of `ctxSize` tokens, from
  llama-server's `timings`: `cache_n + prompt_n + predicted_n`) and why it ends part-way
  (`cut`: `limit` or `full`, from `finish_reason: "length"`). New columns in `messages`.
- `Runner.Context` is the size the engine really chose (`/props` → `n_ctx`), read once after loading,
  and `ctxSize` in `/api/models` while the model is loaded.
- The line above the message box shows "Chat 34% full" (`fullness()` in app.js; orange from 75%, red
  from 90%). It's the newest reply by the chosen model, with its thinking and tool results, which
  aren't sent again, so it can go down. A chat has no number until its next reply after this update.
- **Continue** (`internal/server/continue.go`): `POST /api/chats/{id}/messages` with
  `{"continue": true}` sends the chat ending with the unfinished reply, and llama-server writes on
  from its last word into the same message. No tools, thinking or JSON format while continuing. Tool
  results are sent again, unless the memory was full. Pages get the reply again from its first word,
  so `dropMessage()` takes the old one away at `start`.
- A chat that no longer fits gets a plain explanation (`tooLongError`) instead of the engine's words.
- Tests: `continue_test.go`. Also tried with llama-server and small Qwen and Gemma models on a
  processor, not on Windows with a graphics card.

### 5.5g Help
- `web/static/help.js` holds the words, by topic and section, for each kind of reader (admin or not,
  models on the phone, portable). Update it when a feature or a button's name changes.
- `openHelp()` in app.js shows them in a window over the current page: F1 (again to close, also
  before signing in and over other windows), the ? in the menu, and on narrow screens the ? in
  `topbar()`. It opens at the topic for the page (`topicFor()`). `#/help/<topic>` still works.
- Addresses like `#/settings/updates` or `#/account/two-step` go to that part of the page
  (`goToSection()`, by the start of the section's title), and open it if it's closed.
- Every part of Settings opens and closes (`settingsPart()`; the closed ones are in this device's
  `kp_closedSettings`). Add one that asks the server with `part()` in `showSettings()`: it says Loading…,
  and tries again until `draw()` has filled the box. Keep "what did I draw last" on the box
  (`box._drawn`), never in a variable outside: the box is new and empty each time Settings opens.
- `internal/remote`: never hold `Manager.mu` while Tailscale starts or stops. `GET /api/remote` needs it, and
  Tailscale can wait forever for someone to sign in (`tsnet`'s `ListenTLS` does). Test: `TestSettingsAnswerWhileTailscaleWaits`.
- The Android start screen has its own short help in `start.html`. The back button asks
  the page there too (see `MainActivity.kt`), and closes the app only when that says false.
- Test: `node web/tests/help.test.js` (every link leads somewhere, and searching finds things).

### 5.5h Research reports
- The Research button by the message box sends `{"research": true}` to `POST /api/chats/{id}/messages`, and
  `researchReply()` (`internal/server/research.go`) answers: the model plans 3 to 5 searches, takes notes on
  one page at a time, names what's missing (up to 3 more searches), then writes the report from the notes.
  The Go code runs the steps, not the model through tool calls, so small models and ones without tools work.
- Limits are constants at the top of the file: 16 pages, 3 per website, 40 opened. After `researchTime`
  (12 minutes) it stops reading and writes with what it has. Everything is cut to fit `Runner.Context`.
- `internal/research`: `Search()` reads DuckDuckGo's pages without scripts (no key; ads left out) and falls back to
  Wikipedia. When someone has the Brave, Exa, Tavily or SearXNG tool and it may run without asking, that is used
  first. `Read()` fetches a page and picks out its words; PDF files are skipped.
- `Read()` must only reach the public internet: `publicOnly()` checks every connection after the name lookup, so
  search results and redirects can't lead into the home network, Tailscale or this computer. It uses no proxy for the
  same reason, so it doesn't work on networks where a proxy is the only way out.
- Pages are kept as the reply's `sources` with a `url`; `text` is the model's notes and `where` the page's date. The list
  of cited pages at the end is part of the reply's words, added by `sourceList()` when the report is finished, also
  after Continue. What it did is the reply's `reasoning`. A report doesn't set `ctxUsed`, because its notes
  aren't sent again.
- Any account can use it, also without tools shared with it. Voice and the watch don't offer it.
- Tests: `research_test.go` in `internal/research` and `internal/server`.

### 5.5i Scheduled tasks
- A prompt that runs by itself at set times: `internal/schedule` (when), `internal/store/tasks.go`
  (names and prompts are encrypted with the owner's key), `internal/server/api_tasks.go` (running them,
  `/api/tasks`), and `showTasks()` / `editTask()` in app.js (`#/tasks`, above the chats in the menu).
- `RunTasks()` looks every 10 seconds. Runs go one at a time, and wait for replies being written,
  backups, a folder move, and up to 10 minutes for a conversation that's going on (the task may need
  another model). `next_at` moves on before a run starts, so a run that crashes isn't repeated.
- The computer isn't woken from sleep. Missed times become one late run, or none if the task says so.
- A task can't be read until its owner's keys are open. The Windows app's window opens them, hidden in
  the tray too, as long as someone is signed in there; otherwise the first contact from any device does.
- Each run is a new chat (`chats.task_id`, and `chats.unread` until its owner opens it). A task keeps
  its newest `keep` chats; pinned, shared and continued ones are never deleted. A run that wrote
  nothing leaves no chat, and its error shows on the task.
- `replyOpts.Unattended`: only tools that run without asking, up to a minute's wait for tool servers
  that are starting, and `unattendedPrompt` with the date and time.
- `/api/events` sends `{"type":"tasks"}` when the list changes and `{"type":"task"}` when a run ends;
  `taskFinished()` shows it with the web page's `Notification` when the window isn't in front.
- Not on phones running their own models: Android stops CoffeeTalk in the background.
- Tests: `schedule_test.go`, `tasks_test.go`. Not tried on Windows: the hidden window, notifications
  there, sleep, and a real graphics card.

### 5.5j The atomic-age look
- `web/static/styles.css` starts with every color, font and pattern as a variable, for light (old
  paper) and dark. Use those rather than new color values. `--stripes`, `--bands`, `--formica` and
  `--star` are the printed trim, the menu's countertop pattern and the starburst by section titles.
  Writing on an accent color uses `--on-accent` (dark writing in the dark theme), not white.
- Text keeps at least 4.5:1 contrast in both themes and with every accent color in `ACCENTS`
  (`app.js`). Check that when changing a color.
- Colors people picked before are stored in their old bright form. `faded()` in `app.js` shows
  their faded match; `COLORS` is what can be picked now.
- Fonts are in the app, so nothing is fetched: Jost (headings, buttons) and Oleo Script (the
  name and greetings), in `web/static/vendor/fonts`. Reading text stays in the system font.
- `web/static/atomic-pot.svg` is the picture on the welcome and new chat pages. The phone's start
  screen can't use the computer's files, so `android/app/src/main/assets` has its own copies of it,
  `icon.svg` and the fonts, and `start.css` repeats the colors.
- The icon is `web/static/icon.svg`. The PNGs in `assets/icons`, `web/static`, `fastlane` and both
  Android apps' `mipmap-*`, and the two `coffeetalk.ico` files, are drawn from it and from
  `assets/icons/icon-foreground.svg` and `icon-monochrome.svg`; redraw them all when it changes.

### 5.5k Opening cards
- The cards on the New chat page. `web/static/cards.js` has the 32 included ideas in 8 topics and
  `deal()`, which picks what to show: pinned ones first, then others by chance, none that were there
  last time while there are enough. An idea's id must never change; choices are saved by it. New
  ideas need rows in `i18n-strings.js` (the test checks).
- What a person changes (when they change, how many, what pressing one does, their own cards, reworded
  ones, ones turned off, pins) is one encrypted row per person: `internal/store/cards.go`,
  `GET/PUT/DELETE /api/me/cards` (`null` until something is changed). Other devices hear through a
  `cards` event. Backups include them.
- Which cards are on screen is kept in each browser (`kp_cards_<user id>`).
- "Every time CoffeeTalk opens" means the page loading, the window coming back from the tray (`show()`
  in `desktop_windows.go` tells the page), or coming back after more than 5 minutes away
  (`catchUp()`).
- `cardsDialog()` in app.js saves each change as it's made. Card colors are names of the variables in
  `styles.css`, so they follow the look.
- Tests: `cards_test.go` in `internal/store` and `internal/server`, `web/tests/cards.test.js`. Not
  tried in the Windows app (including the tray) or the Android app.

### 5.5l Memory across chats
- `internal/server/memory.go` and `internal/store/memories.go`; the page is `showMemory()` in app.js
  (Assistants → Memory), with the same switch in Settings → Memory. On unless the person turns it off.
- About 4 seconds after a reply, while no chat needs a model, the model that answered (never loaded for
  this) lists lasting facts in the person's new messages. Each fact then gets a second question: is it
  new, known, or does it replace a line? Keep the two apart: small models that see the list while
  looking for facts repeat it. The prompts have examples because small models find nothing without them.
- `startReplying()` marks the model as needed. Any code that writes a reply must call it: it stops the
  reading, which starts again afterwards.
- The model never deletes a memory. When it could, a small one dropped things nobody asked it to.
- Only the person's own words count: not replies (except the question a reply ends with), attached
  documents, or other people's messages. Temporary chats and chats shared with chosen people neither
  use nor add to memory. The APIs for other apps don't either.
- `withMemory()` adds the memories to a chat's instructions, about a tenth of the model's context at
  most, newest first. Facts learned in the same chat are left out, so its instructions stay the same
  and the engine doesn't read the whole chat again.
- Scheduled tasks use memories but add none: a prompt that runs every day would bring back what the
  person deleted. Research reports don't use them, so nothing personal ends up in web searches, but
  the request itself is read for facts like any message.
- Up to 100 per person and 300 characters each, encrypted with the person's key, in backups. An admin's
  password reset deletes them, like the chats.
- Tests: `memory_test.go`. Also tried with llama-server and Qwen 3.5 4B and Qwen3 1.7B on a processor,
  not on Windows with a graphics card. The 1.7B one misses facts and sometimes replaces the wrong one.

### 5.5m Making and changing pictures
- `internal/pictures` runs stable-diffusion.cpp's `sd-server` with FLUX.2 klein 4B, which both makes
  pictures and changes attached ones. `internal/server/api_pictures.go` has the routes and
  `drawReply()`. In app.js: `setPicture()` (the brush), `madePicture()`, `drawPictures()` (Settings).
- An admin downloads it in Settings → Pictures: about 5 GB, to `picture-engine` and `picture-models` in
  the data folder. The release, addresses and checksums are pinned at the top of `pictures.go`. Its web
  API changes between releases, so try a newer one for real before changing them.
- The Vulkan build is used for every graphics card, and falls back to the processor by itself. Then
  pictures are 512 instead of 1024 pixels wide. Windows and Linux on x64 only.
- Pictures and chat models take turns on the graphics card. `Make()` holds `turn` for the whole picture
  and calls `engine.FreeCard()`, which waits for answers being written, then unloads the chat models
  (not embedding models). A chat model that's loading calls `BeforeLoad` (`MakeRoom()`), which waits
  for the picture and ends `sd-server`. `held` keeps the two from waiting for each other.
- `sd-server` listens on this computer only, wants a random key, and stops after 5 minutes unused.
  Stop asks it to cancel, and ends it when it hasn't after 3 seconds.
- `POST /api/chats/{id}/messages` with `"picture": {"shape": "wide"}` gets a picture; the message's
  images are the ones to change. The reply has `images` and no words, so anything that reads replies
  has to allow for empty `content`. `buildRequest()` puts a short note in its place, and gives the
  picture to models that can see with the next question.
- The prompt isn't stored inside the pictures (`embed_image_metadata`).
- What a picture should show isn't read for memory, and a scheduled task can't make pictures. A picture
  unloads the chat model, so facts still waiting to be read from the messages just before are skipped.
- Chat models can't ask for a picture themselves; a tool for that would be the next step.
- Tests: `pictures_test.go` in both packages, with a stand-in engine (`picturestest`). Tried for
  real with the published Linux build on a processor, not on Windows or with a graphics card.
  Windows needs the Visual C++ Redistributable for it; when that's missing, the message says so.

### 5.5n Recordings and meeting notes
- Dropping, attaching or sharing a sound or video file asks what to do (`askRecording()` in app.js):
  **Write notes** or **Only the transcript**. The transcript becomes a message in a new chat, as
  `<document name="…" type="recording">` with `[4:05]` times, and the notes are the reply.
- The page opens the file (`web/static/recording.js`), so no ffmpeg is needed. WAV, MP3, AAC and
  MP4/M4A/MOV are cut up without decoding the whole file, so hours fit in a phone's memory; the rest
  is opened whole, up to 45 minutes. It sends 16 kHz WAV pieces of about two minutes, cut at quiet
  spots.
- Server: `POST /api/chats/{id}/recording` starts, `PUT /api/recordings/{id}/{n}?start=` adds a
  piece, `POST /api/recordings/{id}/end` says how many there were (`api_recording.go`). Pieces wait
  in the temporary folder, encrypted with a key kept in memory, and are deleted once written down.
  After the last one the page can close: it's a job like a reply, with Stop and live progress on
  every device. Quitting CoffeeTalk ends it, keeping the text so far.
- Notes (`notes.go`): the model is asked for the summary and main points first and for the to-do list
  on its own after, as small models miss most tasks when asked for everything at once. The transcript
  comes before the question, so the engine reads it only once. One too long is read a part at a time
  first. `notesRequest`, the sentence under the transcript, is what makes a reply notes, so Try again
  works; don't change it without keeping the old one. The headings are asked for in English.
- Later questions about a transcript that doesn't fit get only its best-matching passages
  (`fitTranscripts`).
- Not done: recording inside the app, and telling speakers apart (needs another model).
- Tests: `recording_test.go`, `SharesTest`. Also tried with whisper.cpp and small Qwen and Gemma
  models on a Linux processor, with 15 kinds of sound and video file and a real two-hour meeting. Not
  tried in the Windows app, with a graphics card, or on a real phone.

### 5.5o Dictating and rewriting in other Windows programs
- `internal/anywhere` has the Windows side and `internal/server/anywhere.go` the models (`AnywhereBrain`). Off until an
  admin turns it on in Settings → Dictate and rewrite in other apps (`drawAnywhere()`, `/api/anywhere`). Only the running
  Windows app with a window or tray has it: `srv.OtherApps` is nil elsewhere, and the setting isn't shown.
- Shortcuts use `RegisterHotKey`, not a keyboard hook: CoffeeTalk never sees other keys, and virus scanners don't
  mind. So a shortcut can't be only Ctrl or Win. Esc is taken only while there's something to stop.
- One thread (`loop`) has the shortcuts, the menu and the panel; everything else goes to it with `do()`. Jobs run one
  at a time on another, so someone can dictate the next sentence while the last one is written down.
- Text goes in and out with Ctrl+C and Ctrl+V. The old clipboard is put back (`keptFormats`), 1.2 seconds after pasting:
  sooner, and a slow program pastes the old one. What passes through is kept out of Windows' clipboard history.
- In terminals Ctrl+C stops programs and a pasted new line runs a command. So there, dictated text is typed on one line and
  rewriting is refused. Editors with a terminal inside get Ctrl+Insert (`hasTerminal`).
- Before new text replaces old, the selection is copied again and must be the same. If it isn't, or another window is
  in front, or the program runs as administrator, the text is left on the clipboard and the panel says so.
- Dictation is tidied only by a chat model that's loaded already, within 15 seconds, and only if the result is still what
  was said (`sameWords`): small models like to answer dictated questions. Rewriting loads a model if none is.
- Nothing is saved. The last dictation is kept in memory for the tray's "Copy what I last dictated".
- The panel and the menu are in English only.
- Tests: `anywhere_test.go` in both packages, and `anywhere_windows_test.go`, which presses real keys in a Windows text
  box in the Windows build job.

### 5.5p Translating Word documents
- An attached .docx has a **Translate** button (`translateDialog()` in app.js). The document goes into a new
  chat, and the reply has the translated one. PDFs and other kinds of file can't be translated.
- `internal/docx` takes the document apart. Everything that isn't translated goes back byte for byte: it
  keeps tags as they were written, because `encoding/xml` changes namespaces and Word is strict about them.
  A `Passage` is a line of a paragraph, between tabs and line breaks, with `<1>marks</1>` where the look changes and `<2/>`
  for a footnote number or a field. `Set()` refuses words that don't have every mark once. Marks may change order.
- Translated: the text, headers, footers, footnotes, comments, text boxes, and links' and contents' words. Not:
  pictures, charts, SmartArt, deleted text in tracked changes, and what fields show (page numbers, dates, citations).
- Languages written from right to left also turn paragraphs and tables around (`Language.RTL`). The language
  in the document's styles is changed, or Word would underline every word.
- `internal/server/translate.go` asks for one passage at a time, with the last few and their translations before it. When
  the model loses the marks twice, the pieces between them are translated one by one. What it doesn't
  manage stays in the original language, and the reply says how many passages that is.
- `translateRequest`, the message with the document, is what makes a reply a translation, so Try again works;
  don't change it without keeping the old one. `languages` in `api_translate.go` and `LANGS` in app.js are the same list.
- Files belong to messages (`internal/store/files.go`, table `message_files`), encrypted with the chat's key,
  and go when the message does. They're in backups, JSON exports and branches. `Data` is only filled in when asked for.
- Chat models can't see such a document later in the chat; `unseenFile` tells them so.
- Tests: `docx_test.go`, `translate_test.go`. `DOCX_IN=a.docx DOCX_OUT=b.docx go test -run TestRealFile ./internal/docx`
  puts a real file through it in capitals. Tried on Linux with Gemma 3 4B on the processor: a two-page guide into Spanish and
  Arabic, opened in LibreOffice. Small models sometimes choose odd words. Not tried: Word itself, the Windows app, a real
  graphics card or phone, and long documents.

### 5.5q Listening to documents
- The **Listen** page (`#/listen`, `web/static/listen.js`) and the headphones on attached documents and
  under replies have a PDF, Word file, web page, report or any text read aloud. The player stays at
  the bottom of every page, remembers the place across devices, and has a speed and a sleep timer.
  `#/listen/<id>` shows the words, with the paragraph being read marked; pressing one plays from there.
- Before this, voices only read replies inside voice chats (Piper, `internal/voice/speech.go`).
- `internal/listen/script.go` makes the text fit for reading: it joins a PDF's lines, and leaves out
  page numbers, repeated headers, code, citation numbers, long addresses and a report's list of sources.
- `MakeAudio()` (`api_audio.go`) makes the sound one part at a time: about 12 seconds first, then a
  minute each, so it plays soon after it's added. The document with the least left goes first. It
  carries on after a restart, once the owner has signed in (the text and sound are encrypted with
  their key), and waits while the data folder is being moved. Text is up to 1,000,000 characters.
- Parts are MP3 files of whole frames (64 kbit/s, mono, about 28 MB an hour) in `<data>/audio/<id>/<n>`,
  so the saved file is a name tag and the parts one after another. The encoder is our own copy, because
  Chrome refuses what the original makes (`internal/shine/doc.go`).
- `POST /api/audio` with `{url}` reads a web page on the computer with `internal/research`, so it only
  reaches the public internet, never the home network.
- Android: `ListenService.kt` keeps the page's sound going with the screen off and shows the buttons on
  the lock screen. The page tells it what's playing (`KaffepratApp.listening`), and it passes buttons back
  (`coffeetalkListen`). It stops 10 minutes after a pause. The page fetches 12 parts ahead, for tunnels.
- Not on phones running their own models: Piper needs a computer, so the page and buttons are hidden.
- Not done: EPUB books, scanned pages, and choosing another voice for something already made.
- Tests: `internal/listen`, `audio_test.go`, `web/tests/listen.test.js`, `ListenTest`. Also tried with
  a real voice on Linux in Chrome, and on an Android 16 emulator with the screen off. Not tried in the
  Windows app or on a real phone.

### 5.5r Flashcards and quizzes
- The **Flashcards** page (`#/study`, `web/static/study.js`) and `internal/server/api_study.go`,
  `internal/server/study.go`, `internal/store/study.go`. Decks are made from a knowledge base; files picked
  in **New flashcards** become one first, so more cards can be made later and a chat can use them too.
- `writeCards()` goes through the passages one by one (`studyPassages()`: spread over the documents, or
  the best match for a topic) and saves each card as it's written. It's a job in `jobs.go`, so it goes on when
  the page goes away, and Stop or deleting the deck ends it. How far it has got is only in memory.
- Small models get questions wrong, so a card is kept only if its answer is in the passage (`goodCard()`)
  and the model picks that same answer when asked its own question with the answers mixed up
  (`checkPrompt`). The parts of a card are written in the order of their names (Go sorts a map's keys), so
  `fact` comes before `question`: keep that when renaming them.
- The parts of a card can't have double quotes in them (`cardString`), and the model gets the passage
  without them (`plainQuotes`): Gemma 3 4B ended its strings with a curly quote, which doesn't end them, and
  filled the rest of the answer with spaces.
- One card serves both ways: on its own, or in a quiz when it has two or more wrong answers. Known cards
  come back after 1, 3, 7, 14, 30, 60 and 120 days at 4 in the morning, missed ones at once
  (`NextStudy()`). Knowing a card before it's due changes nothing.
- What decks and cards say is encrypted with the account key; when they come back isn't. They're in backups.
- `/api/events` sends `study` when cards change, with `kind` `done` or `failed` when a deck is finished.
- Tests: `study_test.go` in `internal/server` and `internal/store`, `web/tests/study.test.js` (also that every
  string in `study.js` is translated).

### 5.6 Home Wi-Fi gives phones the real network address
- A computer with WSL, Hyper-V or a VPN has several private addresses, and the first one in number
  order (often a virtual 172.x one no phone can reach) was the one in the Home Wi-Fi code. Now
  `internal/remote/lan.go` ranks them by adapter name and by the route to the internet: phones get
  only real network addresses, the main one first. CoffeeTalk still listens on the virtual ones.
- `watchLAN` checks the network every 15 seconds, so CoffeeTalk also listens when it started in
  the tray before the Wi-Fi connected; before, that waited until someone opened the settings.
- A phone added with the old Home Wi-Fi code has the wrong address saved and must scan a new one.
- Tests: `internal/remote/lan_test.go`. Not tried on Windows with a real phone.

### 5.7 Checked
`gofmt`, `go vet` (Linux and Windows), `go test ./...`, `node --check` of the scripts and the
math test all pass. A local server was run and the pages were looked at in a browser: model
search cards, Add tools (categories, search, registry), the update opt-in question; the new
endpoints and CORS were tried with curl. Not tried for real: installing a Windows update, the
Windows registry value, the Android changes (no SDK here; CI builds them), and actually
starting each new third-party tool server.

## 6. Still to do

### 6.1 Follow-ups for this round
- **Translations:** new interface text is English only. Add rows to `web/static/i18n-strings.js`
  for the new strings (Add tools, troubleshooter, updates card, model info, chat options,
  General settings, assistant import/export) in Español, Français, Norsk, Deutsch.
- **Help in other languages:** topic names are translated, the paragraphs in `help.js` aren't yet.
  Each paragraph or list item is one string, so it can be a row in `i18n-strings.js`.
- **Android phone start screen** (`start.html`/`start.js`): could get Download / Install buttons
  like the desktop card; it now has the opt-in choice only.
- Tavily's preset puts the key in the address (`?tavilyApiKey=`), as Tavily documents; if they
  accept `Authorization: Bearer`, switch to a header so the key isn't in the URL.
- The troubleshooter could also **try a tool with the model** ("Ask the model to use it") and
  report whether a tool call came back.
- Registry: show icons (`icons` in server.json), remember the last results for offline use, and
  support `mcpb` bundles.

### 6.2 Ollama / LM Studio features not done yet
Roughly in order of value. File pointers are where the work would go.
1. **OAuth sign-in for web tool servers** (MCP authorization: OAuth 2.1 + PKCE + dynamic client
   registration). Many registry remotes and services (Notion's hosted server, Linear, Atlassian,
   Sentry, Slack's official server) need it. `internal/mcp/http.go` gets a 401 with
   `WWW-Authenticate: resource_metadata=…`; add a flow that opens the browser and stores tokens
   per server (encrypted like chats).
2. *(Done: see 5.5f.)* Context usage meter.
3. *(Done: see 5.5f.)* Continue a cut-off reply.
4. **Developer logs** (LM Studio's Developer tab, `lms log stream`): a ring buffer of API
   requests (time, path, model, key name, status, duration, tokens) in a middleware around
   `/v1`, `/api/v0`, Ollama paths; an admin page and `coffeetalk log`.
5. **Ollama `/api/create`** from a Modelfile (`FROM`, `PARAMETER num_ctx …`, `SYSTEM`,
   `TEMPLATE`): map to `Models.Copy` + settings + an assistant for the system prompt; Ollama Go
   templates can't be used as Jinja, so ignore `TEMPLATE` or translate simple ones.
6. **Make a smaller copy** (quantize, like `ollama create --quantize`): ship `llama-quantize`
   from the llama.cpp release with the engine (`internal/engine`), and add a button in model
   settings that writes a new GGUF and registers it.
7. *(Done: see 5.5b3.)* Load guardrails.
8. **`keep_alive` durations** on the Ollama API (only `0` is handled now): map "10m", "-1" etc. to
   the runner's `idle` (`compat.go`, `engine.Runner.idle`).
9. **Import chats from other apps** (LM Studio conversation JSON, Open WebUI exports): CoffeeTalk's own
   work (see 5.5d). Turn theirs into a `savedChat` in `importFile()`.
10. **Port and network settings in the UI** (LM Studio's server port, "serve on local network"):
    today the port is `--listen`; remote access has the network switches.
11. **Draft model suggestions** for speculative decoding: list installed models of the same
    architecture and smaller size (`GGUFInfo.Arch`) first in the "Draft model" box.
12. **`coffeetalk load <model> [--context N --gpu …]`** (like `lms load`) and `coffeetalk pull`
    accepting `hf.co/owner/repo:QUANT` like the Ollama API's pull does.
13. *(Done: see 5.5b2.)* Per-model default instructions and sampling.
14. **MCP resources and prompts** (only tools are used today) and MCP elicitation.
15. Intentionally not planned: Ollama's cloud models and anything paid (the app is free and
    local by design); LM Studio's MLX engine (Mac only; CoffeeTalk uses llama.cpp).
