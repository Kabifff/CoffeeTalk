# CoffeeTalk API

Everything the CoffeeTalk app does goes through this API, so scripts, home automation and other apps can do it too. All addresses below are relative to your CoffeeTalk address, like `http://192.168.1.20:11500`.

## Keys

Make a key under **Account → API keys**. Give it a name you'll recognize (like "Home Assistant"), a permission, and if you like an expiry date. Send it with every request:

```
Authorization: Bearer kp_…
```

(`X-Api-Key: kp_…` works too.)

| Permission | What the key may do |
|---|---|
| **Models only** | The OpenAI-, Anthropic- and Ollama-style model APIs below. Nothing in your account. |
| **Read only** | The model APIs, and reading anything your account can see: chats, knowledge bases, models, settings. |
| **Everything** | Everything your account can do, including admin settings if you're an admin. |

No key can manage keys, your password, two-step sign-in, signed-in devices or other people's accounts: those need a real sign-in. A key stops working when it expires or you delete it. Account → API keys shows when, from which address and from which program each key was last used.

Answers are JSON. Errors come back as `{"error": "…"}` with a status: 401 (no key, or a wrong or expired one), 403 (the key's permission doesn't allow it), 404, 400 and so on.

## Model APIs

These work with any key.

- **OpenAI style:** base URL `/v1` (`/v1/models`, `/v1/chat/completions`, `/v1/completions`, `/v1/embeddings`, `/v1/responses`). Use a model ID from `GET /v1/models`.
- **Anthropic style** (for Claude Code and similar): `/v1/messages`, `/v1/messages/count_tokens`.
- **Ollama style:** `/api/tags`, `/api/chat`, `/api/generate`, `/api/embed`, `/api/show`, `/api/ps`.

```sh
curl http://192.168.1.20:11500/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model": "qwen3-4b", "messages": [{"role": "user", "content": "Hello!"}]}'
```

## Ask in one step

`POST /api/voice/ask` asks a question and waits for the whole answer, saved as a chat like any other. Send JSON or a form:

| Field | |
|---|---|
| `text` | The question. |
| `file` | Or a WAV recording (form upload), turned into text on the computer. |
| `chatId` | Carry on this chat instead of starting one. |

```sh
curl http://192.168.1.20:11500/api/voice/ask -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" -d '{"text": "What should I plant in the shade?"}'
```

```json
{"chatId": "…", "title": "Shade plants", "question": "What should I plant in the shade?", "answer": "…", "model": "Qwen3 4B"}
```

`POST /api/voice/speak` with `{"text": "…"}` returns the text read aloud in a natural voice, as a WAV file (when the computer has one; see Settings → Voice).

## Chats

| | |
|---|---|
| `GET /api/chats` | Your chats, newest first. |
| `GET /api/search?q=…` | Search your chats. |
| `POST /api/chats` | Start one: `{"model": "…", "title": "…", "assistantId": "…", "projectId": "…", "knowledge": ["…"], "temporary": false}`, all optional. |
| `GET /api/chats/{id}` | A chat and its messages. |
| `PATCH /api/chats/{id}` | Change its `title`, `model`, `systemPrompt`, `pinned`, `projectId` or `knowledge`. |
| `DELETE /api/chats/{id}` | Delete it. |
| `POST /api/chats/{id}/messages` | Send a message and stream the reply (below). |
| `POST /api/chats/{id}/stop` | Stop a reply being written. |
| `GET /api/chats/{id}/export` | The chat as Markdown (`?format=json` for JSON). |
| `POST /api/import` | Add a chat saved as JSON or Markdown, or a whole backup: the file is the request's body. For a backup with a password, send it URL-encoded in `X-Backup-Password`. |
| `POST /api/backup` | Back up your chats, projects, assistants, knowledge bases, opening cards and memories: `{"password": "…"}`. Answers with a `url` to download it from within ten minutes. Admins can add `"folder": "D:\\Backups"` to save it on the CoffeeTalk computer instead. |

Sending a message: `{"content": "…", "images": ["data:image/png;base64,…"], "model": "…", "tools": true}`. The reply comes as [server-sent events](https://developer.mozilla.org/docs/Web/API/Server-sent_events), one JSON object per `data:` line:

| `type` | |
|---|---|
| `user` | Your message as saved. |
| `start` | The reply has started; `message` has its ID and, with a knowledge base, the `sources` it may cite. |
| `delta` | More of the reply: `text`. |
| `reasoning` | More of the model's thinking, for models that think. |
| `tool` | A tool being used or asking for an OK. |
| `status` | What's happening, like loading the model. |
| `done` | The finished reply: `message`. |
| `error` | Something went wrong: `text`. |

## Knowledge bases

| | |
|---|---|
| `GET /api/knowledge` | Your knowledge bases. |
| `POST /api/knowledge` | Make one: `{"name": "Radio manuals"}`. |
| `GET /api/knowledge/{id}` | One, with its documents. |
| `POST /api/knowledge/{id}/docs` | Add a document's text: `{"name": "manual.pdf", "text": "…"}`. Mark pages with lines like `--- Page 3 ---` so answers can say where things are. |
| `DELETE /api/knowledge/{id}/docs/{doc}` | Remove a document. |
| `GET /api/knowledge/{id}/search?q=…` | The passages a question would find. |

## Everything else

Assistants (`/api/assistants`), projects (`/api/projects`), memories (`/api/memory`), models (`/api/models`), tools (`/api/tools`), voice (`/api/voice`) and, for admins, settings (`/api/admin/settings`) work the same way: `GET` to read, `POST` to make, `PUT` or `PATCH` to change, `DELETE` to remove. The app itself is the best example: open your browser's developer tools on the Network tab and watch what it sends.
