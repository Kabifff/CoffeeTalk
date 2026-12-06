<p align="center"><img src="web/static/icon.svg" width="120" alt="Kaffeprat logo: a coffee mug whose steam is radio waves"></p>

<h1 align="center">Kaffeprat</h1>

<p align="center"><b>Free, private AI chat that runs on your own computer, and on your phone.</b><br>
No subscriptions. No ads. No usage limits. No accounts with big companies.</p>

*Kaffeprat* is Norwegian for a chat over coffee. The logo is a coffee mug whose steam is radio waves, the colors come from [stpaulmesh.com](https://stpaulmesh.com), and the accent colors are named for Saint Paul places (Como green, Mississippi blue, Winter Carnival red and more).

---

## What it does

- **Chat with free AI models** that run entirely on your hardware, with streaming replies, “thinking” view for reasoning models, picture input for models that can see, editing, retrying, search and export.
- **One-click model downloads.** A built-in catalog of free models (Qwen, Gemma, gpt-oss, Mistral, Llama, Phi, SmolLM and more) with plain-language notes on size and memory, plus search across all of Hugging Face for any GGUF model.
- **Reuse your Ollama models** without downloading them again.
- **Accounts for the whole household.** Each person sees only their own chats. Share one chat (read-only or read-and-reply), or let someone read all your chats. Admins manage accounts but can't read anyone's chats.
- **Assistants:** saved instructions, like a roast coach or a Norwegian tutor.
- **Reach your desktop from anywhere** with the Android app, three ways: home Wi-Fi, Tailscale (private network), or a Cloudflare Tunnel address such as `ai.stpaulmesh.com`.
- **Run models on the phone itself**, offline once downloaded.
- **Works with other apps:** OpenAI-compatible API (`/v1`), Anthropic-compatible API (for Claude Code), and an Ollama-compatible API, all with per-person API keys.
- **Windows app** (installer or portable), **Android app**, and it also runs on Linux and macOS as a server you open in a browser.

It uses [llama.cpp](https://github.com/ggml-org/llama.cpp), the same open-source engine inside Jan, so model support and speed keep up with the newest releases.

## Free forever

Kaffeprat has no paid version, no ads, no tip jar, no telemetry and no limits. Everything runs on hardware you own, so there's nothing to pay for. It's licensed under the [GNU AGPL-3.0](LICENSE): anyone may use, study, change and share it, and anyone who shares a changed version, including running it as an online service, must share their source code too.

## Download

Go to **[Releases](https://github.com/Kabifff/Kaffeprat/releases)** and pick:

| You have | Download |
| --- | --- |
| Windows 10 or 11 | `Kaffeprat-Setup-….exe` (installs for you only; no admin password needed) |
| Windows, no install | `Kaffeprat-Portable-…-win-x64.zip` (unzip anywhere, even a USB stick; data stays in the folder) |
| Android 9 or newer (64-bit) | `Kaffeprat-…-android.apk` |

Test builds from every change are under the **Actions** tab → newest **Build** run → **Artifacts**.

> **Windows says “Windows protected your PC”?** Kaffeprat isn't code-signed yet. Click **More info → Run anyway**.
> **Android says it's from an unknown source?** Allow your browser or Files app to install apps when it asks.

## First run (Windows)

1. Open Kaffeprat and make your account. You're the admin.
2. The engine comes with the app (Vulkan build, which works on AMD Radeon, NVIDIA and Intel graphics). You can switch to ROCm or CUDA under **Settings → Engine**.
3. Open **Models → Free models** and download one. With a 16 GB graphics card, **Qwen 3.5 9B** or **Gemma 4 12B** are great starts; **Mistral Small 3.2 24B** and **Qwen 3.8 27B** also fit.
4. Start chatting. Closing the window keeps Kaffeprat in the tray (bottom-right, near the clock) so your phone can still reach it. Choose **Quit** there to stop it and free the graphics card.

## Use it from your phone, anywhere

On the computer, open **Settings → Reach this computer from anywhere** and turn on one or more:

- **🏠 Home Wi-Fi:** easiest at home. If Windows asks about the firewall, allow private networks.
- **🛡️ Tailscale:** private and works anywhere. Install the free [Tailscale](https://tailscale.com/download) app on your phone and sign in with the same account; on the computer, click **Sign in to Tailscale** once.
- **🌐 Cloudflare Tunnel:** a normal web address that works on any phone with no VPN. *Quick link* needs no account (the address changes when Kaffeprat restarts). *My own domain* uses a free Cloudflare Tunnel token for a fixed address like `https://ai.stpaulmesh.com`. The sign-in page is public, so use strong passwords.

A QR code appears for each. Scan it with the phone's camera and the Kaffeprat app opens and saves the computer. Leave the computer on and awake.

The phone app can also **run models on the phone**: tap **Run on this phone** on its start screen, then download a phone-sized model such as Gemma 4 E2B or Qwen 3.5 4B.

## Accounts and privacy

- Chats, assistants and API keys belong to one account. Nobody else can see them, including admins.
- To share, open a chat → share button → pick people and whether they can reply. Or, under **Account → Share all my chats**, let someone read everything.
- Passwords are stored as Argon2id hashes. Repeated wrong guesses are slowed down. Each signed-in device can be signed out from **Account**.
- Kaffeprat only listens on the computer itself unless you turn on one of the remote options.
- Your data lives in `%LOCALAPPDATA%\Kaffeprat` (or the portable `data` folder): `kaffeprat.db` for chats and accounts, `models` for model files.

## Connect other apps

Make a key under **Account → API keys**, then:

- **OpenAI-style apps:** base URL `http://127.0.0.1:11500/v1`, your key, and a model ID from the Models page.
- **Ollama-style apps:** server `http://127.0.0.1:11500` (no key needed from the same computer).
- **Claude Code:** run `kaffeprat launch claude` on the Kaffeprat computer.

## Command line

```
kaffeprat                      start (window on Windows)
kaffeprat serve                start the server only
kaffeprat models               list the catalog and installed models
kaffeprat pull qwen3.5-9b      download a catalog model
kaffeprat engine               install or update llama.cpp
kaffeprat launch claude        run Claude Code on your local models
kaffeprat reset-password NAME  if someone forgets their password
```

Options: `--data FOLDER`, `--listen 127.0.0.1:11500`, `--portable`, `--tray`.

## Building from source

You need [Go](https://go.dev/dl/) (the version in `go.mod`).

```
go test ./...
go build -o kaffeprat ./cmd/kaffeprat           # Linux/macOS
GOOS=windows go build -ldflags "-H windowsgui" -o Kaffeprat.exe ./cmd/kaffeprat
```

The Android app is in `android/` (Gradle; see `.github/workflows/build.yml` for how the server and engine are packed into it). GitHub Actions builds the Windows installer, the portable zip and the APK on every push, and publishes a release when a tag like `v0.1.0` is pushed.

### Project layout

| Folder | What's there |
| --- | --- |
| `cmd/kaffeprat` | The program and its commands |
| `internal/server` | Web API, sharing rules, OpenAI/Anthropic/Ollama-compatible APIs |
| `internal/store` | SQLite database (accounts, chats, sharing, models) |
| `internal/engine` | Installs and runs llama.cpp |
| `internal/models` | Free model catalog, Hugging Face search and downloads, Ollama import |
| `internal/remote` | Home Wi-Fi, Tailscale and Cloudflare Tunnel access |
| `internal/desktop` | Windows window and tray |
| `web/static` | The interface (shared by Windows, Android and browsers) |
| `android` | The Android app |
| `windows` | Installer and portable files |

## Coming next

- Tools for the AI (MCP servers, web search) and chatting with your documents
- Voice input and read-aloud
- Automatic updates and code signing for Windows
- Signed Android release builds (set the `KP_KEYSTORE_BASE64`, `KP_KEYSTORE_PASSWORD`, `KP_KEY_ALIAS` and `KP_KEY_PASSWORD` repository secrets)

Ideas and bug reports are welcome in [Issues](https://github.com/Kabifff/Kaffeprat/issues).

## License

Copyright © 2026 Kabifff and the Kaffeprat contributors.
Kaffeprat is free software under the [GNU Affero General Public License v3.0 or later](LICENSE).
Third-party parts are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
Made in Saint Paul, Minnesota.
