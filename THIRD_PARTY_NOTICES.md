# Third-party software in CoffeeTalk

CoffeeTalk itself is licensed under the GNU Affero General Public License v3.0 or later (see `LICENSE`).
It builds on these open-source projects, each under its own license:

| Project | Used for | License |
| --- | --- | --- |
| [llama.cpp](https://github.com/ggml-org/llama.cpp) (ggml-org) | The inference engine that runs the models. Shipped with the Windows and Android builds, and downloaded from its official GitHub releases when updated. | MIT |
| [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (ggml-org) | Speech recognition. Built from its source for the Windows and Android apps. | MIT |
| [Whisper models](https://huggingface.co/ggerganov/whisper.cpp) (OpenAI, converted by ggerganov) | Speech recognition models, downloaded when an admin turns voice on | MIT |
| [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp) (leejet, not bundled: downloaded from its official GitHub release when an admin turns pictures on) | Making and changing pictures | MIT |
| [FLUX.2 klein 4B](https://huggingface.co/black-forest-labs/FLUX.2-klein-4B) (Black Forest Labs, converted by leejet and Comfy-Org) and [Qwen3 4B](https://huggingface.co/Qwen/Qwen3-4B) (Qwen, converted by Unsloth), not bundled: downloaded with it | The picture model | Apache-2.0 |
| [ONNX Runtime Web](https://github.com/microsoft/onnxruntime) (Microsoft) | Runs the wake word models in the app (where its WebAssembly is left out, CoffeeTalk's own `onnx-lite.js` runs them) | MIT |
| [openWakeWord](https://github.com/dscripka/openWakeWord) feature models (`melspectrogram.onnx`, `embedding_model.onnx`) | Turning sound into features for the wake word. The embedding model is based on Google's [speech_embedding](https://www.kaggle.com/models/google/speech-embedding) model. | Apache-2.0 |
| “Hey CoffeeTalk” wake word model (`web/static/wake/hey_coffeetalk.json`) | Made for CoffeeTalk with `tools/wakeword/train.py`, from voices made with [Piper](https://github.com/OHF-Voice/piper1-gpl) and from the [LibriSpeech](https://www.openslr.org/12) recordings (CC BY 4.0, Panayotov et al.) | CC BY 4.0 |
| [Bun](https://github.com/oven-sh/bun) | Runs Node.js tool servers (`npx …`) when Node.js isn't installed. Downloaded from Bun's GitHub releases only when needed. | MIT |
| [uv](https://github.com/astral-sh/uv) | Runs Python tool servers (`uvx …`) when uv isn't installed. Downloaded from uv's GitHub releases only when needed. | Apache-2.0 or MIT |
| Tool servers in the Tools page's ready-made list ([MCP reference servers](https://github.com/modelcontextprotocol/servers), [DuckDuckGo MCP server](https://github.com/nickclyde/duckduckgo-mcp-server)) | Downloaded from npm or PyPI when an admin adds them; not shipped with CoffeeTalk | MIT |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | The database for accounts and chats | BSD-3-Clause |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) | Argon2id password hashing | BSD-3-Clause |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) (`html`) | Reading web pages for research reports | BSD-3-Clause |
| [Tailscale](https://github.com/tailscale/tailscale) (`tsnet`) | Private remote access | BSD-3-Clause |
| [go-webview2](https://github.com/jchv/go-webview2) and [go-winloader](https://github.com/jchv/go-winloader) | The Windows app window | MIT / ISC |
| [fyne.io/systray](https://github.com/fyne-io/systray) | The Windows tray icon | Apache-2.0 |
| [marked](https://github.com/markedjs/marked) | Showing formatted replies | MIT |
| [DOMPurify](https://github.com/cure53/DOMPurify) | Keeping formatted replies safe | Apache-2.0 or MPL-2.0 |
| [qrcode-generator](https://github.com/kazuhikoarase/qrcode-generator) | Pairing QR codes | MIT |
| [Piper](https://github.com/OHF-Voice/piper1-gpl) (`piper-tts`, not bundled: uv downloads it when an admin adds a natural voice) | Natural voices | GPL-3.0 |
| [Piper voices](https://huggingface.co/rhasspy/piper-voices) (not bundled: downloaded when chosen) | Kristin, John and Cori (public domain), Dave, Talesyntese, Thorsten and Kerstin (CC0), Ald (Unlicense), Siwis (CC BY 4.0) | As listed |
| [shine-mp3](https://github.com/braheezy/shine-mp3) (braheezy, from [shine](https://github.com/toots/shine)) | Saving documents read aloud as MP3 files. A changed copy, with its license, in `internal/shine` | LGPL-2.0 |
| [PDF.js](https://github.com/mozilla/pdf.js) (Mozilla), with its character maps (Adobe), JBIG2 decoder (from PDFium) and OpenJPEG decoder | Reading PDF files, in `web/static/vendor/pdfjs` with their license files | Apache-2.0; character maps BSD-3-Clause; JBIG2 BSD-3-Clause; OpenJPEG BSD-2-Clause |
| [KaTeX](https://github.com/KaTeX/KaTeX) (Khan Academy) | Drawing math in replies, with its fonts | MIT |
| [Jost*](https://github.com/indestructible-type/Jost) (The Jost Project Authors) and [Oleo Script](https://fonts.google.com/specimen/Oleo+Script) (Soytutype) | Lettering in the app, in `web/static/vendor/fonts` and the phone app, with their license files | OFL-1.1 |
| [highlight.js](https://github.com/highlightjs/highlight.js) | Coloring code in replies | BSD-3-Clause |
| [Mermaid](https://github.com/mermaid-js/mermaid) | Drawing diagrams in replies | MIT |
| [AndroidX](https://developer.android.com/jetpack/androidx) (core, activity, webkit, Compose for Wear OS, Wear Tiles) | The Android phone and watch apps | Apache-2.0 |
| [Google Play services Wearable](https://developers.google.com/android/guides/overview) | Linking the phone and watch apps | Android SDK License (not open source; part of Android's standard watch support) |
| [Kotlin coroutines](https://github.com/Kotlin/kotlinx.coroutines) | The watch app | Apache-2.0 |
| Material Design icons (Google) | Microphone icon on the watch | Apache-2.0 |
| [cloudflared](https://github.com/cloudflare/cloudflared) | Cloudflare Tunnel; downloaded from Cloudflare's GitHub releases only if you turn the tunnel on | Apache-2.0 |
| [Go](https://go.dev) standard library | Everything else | BSD-3-Clause |

## AI models

CoffeeTalk doesn't include any AI model. Models you download come from their makers through
[Hugging Face](https://huggingface.co), and each has its own license (for example Apache-2.0, MIT,
or the Llama Community License). The Models page links to each model's page so you can read it.
