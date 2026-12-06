# Third-party software in Kaffeprat

Kaffeprat itself is licensed under the GNU Affero General Public License v3.0 or later (see `LICENSE`).
It builds on these open-source projects, each under its own license:

| Project | Used for | License |
| --- | --- | --- |
| [llama.cpp](https://github.com/ggml-org/llama.cpp) (ggml-org) | The inference engine that runs the models. Shipped with the Windows and Android builds, and downloaded from its official GitHub releases when updated. | MIT |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | The database for accounts and chats | BSD-3-Clause |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) | Argon2id password hashing | BSD-3-Clause |
| [Tailscale](https://github.com/tailscale/tailscale) (`tsnet`) | Private remote access | BSD-3-Clause |
| [go-webview2](https://github.com/jchv/go-webview2) and [go-winloader](https://github.com/jchv/go-winloader) | The Windows app window | MIT / ISC |
| [fyne.io/systray](https://github.com/fyne-io/systray) | The Windows tray icon | Apache-2.0 |
| [marked](https://github.com/markedjs/marked) | Showing formatted replies | MIT |
| [DOMPurify](https://github.com/cure53/DOMPurify) | Keeping formatted replies safe | Apache-2.0 or MPL-2.0 |
| [qrcode-generator](https://github.com/kazuhikoarase/qrcode-generator) | Pairing QR codes | MIT |
| [AndroidX](https://developer.android.com/jetpack/androidx) (core, activity, webkit) | The Android app | Apache-2.0 |
| [cloudflared](https://github.com/cloudflare/cloudflared) | Cloudflare Tunnel; downloaded from Cloudflare's GitHub releases only if you turn the tunnel on | Apache-2.0 |
| [Go](https://go.dev) standard library | Everything else | BSD-3-Clause |

## AI models

Kaffeprat doesn't include any AI model. Models you download come from their makers through
[Hugging Face](https://huggingface.co), and each has its own license (for example Apache-2.0, MIT,
or the Llama Community License). The Models page links to each model's page so you can read it.
