<p align="center"><img src="web/static/icon.svg" width="120" alt="CoffeeTalk logo: a coffee mug with an atom rising from it"></p>

<h1 align="center">CoffeeTalk</h1>

<p align="center">
  <a href="https://github.com/Kabifff/CoffeeTalk/releases/latest"><img src="https://img.shields.io/github/v/release/Kabifff/CoffeeTalk?style=flat-square&label=release&color=2D6A2E" alt="Latest release"></a>
  <a href="https://github.com/Kabifff/CoffeeTalk/releases"><img src="https://img.shields.io/github/downloads/Kabifff/CoffeeTalk/total?style=flat-square&label=downloads&color=2B6F8C" alt="Downloads"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0--or--later-98600F?style=flat-square" alt="License: AGPL-3.0-or-later"></a>
  <img src="https://img.shields.io/badge/no_ads_%C2%B7_no_limits_%C2%B7_no_accounts-free_forever-5A6650?style=flat-square" alt="No ads, no limits, no accounts. Free forever">
</p>

<p align="center">
  <b>Free, private AI chat that runs on your own computer, your phone and your watch.</b><br>
  No subscriptions. No ads. No usage limits. No accounts with big companies.
</p>

<p align="center">
  <a href="https://github.com/Kabifff/CoffeeTalk/releases/latest"><img src="https://img.shields.io/badge/Download-Windows-2B6F8C?style=for-the-badge" alt="Download for Windows"></a>
  <a href="https://github.com/Kabifff/CoffeeTalk/releases/latest"><img src="https://img.shields.io/badge/Download-Android-2D6A2E?style=for-the-badge" alt="Download for Android"></a>
  <a href="https://github.com/Kabifff/CoffeeTalk/releases/latest"><img src="https://img.shields.io/badge/Download-Galaxy_Watch-98600F?style=for-the-badge" alt="Download for Galaxy Watch"></a>
</p>

<p align="center">
  <a href="#at-a-glance">At a glance</a> ·
  <a href="#download">Download</a> ·
  <a href="#features">Features</a> ·
  <a href="#roundtable-debates-and-optional-cloud-providers">Roundtable</a> ·
  <a href="#use-it-from-your-phone-anywhere">Phone</a> ·
  <a href="#talk-to-it">Voice</a> ·
  <a href="#galaxy-watch">Watch</a> ·
  <a href="#tools-mcp">Tools</a> ·
  <a href="#connect-other-apps">APIs</a> ·
  <a href="#building-from-source">Build</a> ·
  <a href="#accounts-and-privacy">Privacy</a> ·
  <a href="#license">License</a>
</p>

**A chat over coffee.** CoffeeTalk runs free AI models entirely on hardware you own: a Windows app (installer or portable), an Android app, a Galaxy Watch app, and a server for Linux and macOS you open in a browser. It uses [llama.cpp](https://github.com/ggml-org/llama.cpp), the same open-source engine inside Jan, so model support and speed keep up with the newest releases. It stays 100% local by default, and also lets you optionally connect your own Claude, ChatGPT or Gemini API keys for side-by-side AI Roundtables and Structured Debates—with a one-switch Private mode and monthly spending limits.

The look is atomic-age retro-futurism in faded print colors, the logo is a coffee mug with an atom rising from it, the accent colors are named for Saint Paul places (Como green, Mississippi blue, Winter Carnival red and more), and dark mode adds five optional palettes (Cosmic, Coffee Shop, Radio Shack, Minimal and OLED Black).

> [!NOTE]
> **Free forever.** CoffeeTalk has no paid version, no ads, no tip jar, no telemetry and no limits. Everything runs on hardware you own, so there's nothing to pay for. See [Free forever](#free-forever).

## At a glance

<table>
  <tr>
    <td width="33%" valign="top">
      <h3>💬</h3>
      <b>Free models, one click</b><br>
      <sub>A catalog of free models (Qwen, Gemma, gpt-oss, Mistral, Llama and more) plus all of Hugging Face, with notes on what fits your graphics card.</sub>
    </td>
    <td width="33%" valign="top">
      <h3>🔒</h3>
      <b>Private by design</b><br>
      <sub>Chats are encrypted with each person's own key. Not even admins can read them. Nothing leaves your devices unless you say so.</sub>
    </td>
    <td width="33%" valign="top">
      <h3>👨‍👩‍👧</h3>
      <b>The whole household</b><br>
      <sub>An account for everyone, each seeing only their own chats. Share one chat, or all of them, when you choose.</sub>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <h3>🤝</h3>
      <b>AI Roundtable &amp; Debates</b><br>
      <sub>Ask several models, assistants or cloud providers at once, compare their answers for contradictions, or run multi-round debates with a neutral summary.</sub>
    </td>
    <td valign="top">
      <h3>☁️</h3>
      <b>Optional cloud keys &amp; Private mode</b><br>
      <sub>Local by default; optionally add your own Claude, ChatGPT or Gemini keys with Private mode, context limits, smart routing and monthly caps.</sub>
    </td>
    <td valign="top">
      <h3>✨</h3>
      <b>Pip &amp; hands-free voice</b><br>
      <sub>Expressive Pip companion, EN/ES voice commands, Whisper/Headphones-only/Silent modes, Android background listening, tile, widget &amp; “Ask CoffeeTalk”.</sub>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <h3>🎤</h3>
      <b>“Hey CoffeeTalk”</b><br>
      <sub>Ask out loud and hear the answer in a natural voice. Speech recognition, the wake word and voices all run on your own devices.</sub>
    </td>
    <td valign="top">
      <h3>📱</h3>
      <b>Phone and watch, anywhere</b><br>
      <sub>Reach your computer over home Wi-Fi, Tailscale or a Cloudflare Tunnel. Chats stay in step live on every device.</sub>
    </td>
    <td valign="top">
      <h3>🛠️</h3>
      <b>Tools (MCP)</b><br>
      <sub>Web search, reading pages, files, Home Assistant, GitHub and over 50 more with one click, plus thousands in the MCP Registry.</sub>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <h3>📚</h3>
      <b>Documents with citations</b><br>
      <sub>Ask about PDFs, Word, PowerPoint and more, or keep knowledge bases whose answers cite the exact passage and page.</sub>
    </td>
    <td valign="top">
      <h3>🔌</h3>
      <b>Works with other apps</b><br>
      <sub>OpenAI-, Anthropic-, LM Studio- and Ollama-compatible APIs with per-person keys. Runs Claude Code on your local models.</sub>
    </td>
    <td valign="top">
      <h3>🌍</h3>
      <b>In your language</b><br>
      <sub>English, Español, Français, Norsk and Deutsch. CoffeeTalk follows your device, or pick one in Settings → Look and feel.</sub>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <h3>🔎</h3>
      <b>Research reports</b><br>
      <sub>Ask a big question. CoffeeTalk searches the web, reads up to 16 pages and writes a report that cites them.</sub>
    </td>
    <td valign="top">
      <h3>🎨</h3>
      <b>Make and change pictures</b><br>
      <sub>Describe a picture, or say what to change in one of your own. It's all made on your own Windows or Linux computer.</sub>
    </td>
    <td valign="top">
      <h3>📝</h3>
      <b>Meeting notes</b><br>
      <sub>Drop in a recording and get a transcript, a summary and a to-do list, with no limit on minutes.</sub>
    </td>
  </tr>
  <tr>
    <td valign="top">
      <h3>⏰</h3>
      <b>Scheduled tasks</b><br>
      <sub>Have CoffeeTalk do something by itself at a set time, like the weather and news every morning at 7.</sub>
    </td>
    <td valign="top">
      <h3>🧠</h3>
      <b>Remembers you</b><br>
      <sub>It picks up lasting facts from what you write and uses them in your other chats. See, change or delete them, or turn it off.</sub>
    </td>
    <td valign="top">
      <h3>💾</h3>
      <b>Backups in one file</b><br>
      <sub>Save everything you made, with a password if you like, or export all chats and search matches as Markdown.</sub>
    </td>
  </tr>
</table>

## Download

These links open the newest version. Under **Assets** there, pick the file for your device (the … is the version number):

| You have | Download | Notes |
|---|---|---|
| Windows 10 or 11 | **[CoffeeTalk-Setup-….exe](https://github.com/Kabifff/CoffeeTalk/releases/latest)** | About 38 MB. Installs for you only by default, so no admin password is needed; you pick the program folder, where your data goes and where temporary files go. |
| Windows, no install | **[CoffeeTalk-Portable-…-win-x64.zip](https://github.com/Kabifff/CoffeeTalk/releases/latest)** | About 57 MB. Unzip anywhere, even a USB stick; on its first start it asks where to keep its data and temporary files. |
| Android 9 or newer (64-bit) | **[CoffeeTalk-…-android.apk](https://github.com/Kabifff/CoffeeTalk/releases/latest)** | About 36 MB. Open the link on the phone, then tap the file. |
| Galaxy Watch 4 or newer (or any Wear OS 3+ watch) | **[CoffeeTalk-…-wear-os.apk](https://github.com/Kabifff/CoffeeTalk/releases/latest)** | About 21 MB, together with the phone app from the same release (see [Galaxy Watch](#galaxy-watch)). |
| Linux and macOS | [Build from source](#building-from-source) | Runs as a server you open in a browser. |
| Checksums | `SHA256SUMS.txt` on the [Releases](https://github.com/Kabifff/CoffeeTalk/releases) page | With every release's notes. |

Every version is on the **[Releases](https://github.com/Kabifff/CoffeeTalk/releases)** page. Each release has one file for each kind of device. Test builds from every change are under the **Actions** tab → newest **Build** run → **Artifacts**.

> [!TIP]
> **Windows says “Windows protected your PC”?** CoffeeTalk isn't code-signed yet. Click **More info → Run anyway**.<br>
> **Android says it's from an unknown source?** Allow your browser or Files app to install apps when it asks.

<details>
<summary><b>First run on Windows</b> · the three folders, and getting started</summary>

The installer asks three things you can leave as they are:

- **Where to install CoffeeTalk** (the program, about 200 MB). It goes in your own `AppData\Local\Programs` folder unless you choose **Install for all users** at the start, which puts it in `Program Files` (updates then show a Windows admin prompt).
- **Where to keep your data**: chats, accounts and downloaded models, which can take many gigabytes. The phone and watch apps use them from here. The usual place is a `data` folder inside the program folder; updating CoffeeTalk never touches it. Pick a roomy drive if you like, such as `D:\CoffeeTalk`. (Installed for all users, the usual place is your own `AppData\Local\CoffeeTalk` instead, since Program Files is shared with everyone on the computer and only administrators can write there.)
- **Where to keep temporary files**: downloads in progress, files being unpacked and updates waiting to install. The usual place is a `temp` folder inside your data folder, so big downloads finish on the same drive as your models. If you pick a folder that already holds other things, such as `D:\Temp`, CoffeeTalk makes a `CoffeeTalk` folder inside it and only ever touches that.

The **portable version** asks the same three things the first time it starts, and keeps your answers in `portable.txt` beside `CoffeeTalk.exe`. Paths inside the CoffeeTalk folder are kept relative to it, so a USB stick still works when it gets another drive letter.

You can change all three later under **Settings → Folders**:

- **Program:** the installed version downloads its own installer for the same version from the Releases page (checked against its checksum), closes, reinstalls itself into the new folder (moving the Start menu and desktop shortcuts) and starts again. The portable version copies itself to the new folder, starts from there and removes the old program files; if its data is in the CoffeeTalk folder, the data comes along.
- **Your data:** CoffeeTalk copies everything, restarts from the new place, and keeps the old copy until you delete it.
- **Temporary files:** CoffeeTalk restarts using the new folder. Downloads that are part-way done come along when the new folder is on the same drive. **Empty temporary files** frees the space right away.

Silent installs can set the folders too: `CoffeeTalk-Setup-….exe /VERYSILENT /DIR="D:\Programs\CoffeeTalk" /DATADIR="D:\CoffeeTalk" /TEMPDIR="E:\CoffeeTalk temp"`.

Then:

1. Open CoffeeTalk and make your account. You're the admin.
2. The engine comes with the app (Vulkan build, which works on AMD Radeon, NVIDIA and Intel graphics). You can switch to ROCm or CUDA under **Settings → Engine**.
3. Open **Models → Free models** and download one. With a 16 GB graphics card, **Qwen 3.5 9B** or **Gemma 4 12B** are great starts; **Mistral Small 3.2 24B** and **Qwen 3.8 27B** also fit.
4. Start chatting. To have CoffeeTalk ready whenever the computer is on, tick **Settings → General → Start CoffeeTalk when I sign in to Windows**. Closing the window keeps CoffeeTalk in the tray (bottom-right, near the clock) so your phone can still reach it. Choose **Quit** there to stop it and free the graphics card.

</details>

<details>
<summary><b>Getting quicker chat replies</b> · loading, tools and thinking</summary>

- **The model stays loaded** until CoffeeTalk closes, so only the first question after opening waits for it to load. To free your graphics card for games when nobody is chatting, pick **Settings → Engine → Unload a model → After 15 minutes unused** (or another time).
- **Tools stay running too.** Web search, reading pages and the other tool servers start when CoffeeTalk opens and keep running. If one stops or can't start, CoffeeTalk starts it again by itself in the background (waiting a little longer after each failure), and replies don't wait for it. Only a question asked the moment CoffeeTalk opens waits a few seconds for them. **Tools** shows how each one is doing.
- **Quick thinking by default.** CoffeeTalk asks models that think before answering to keep it short (gpt-oss thinks briefly; Qwen, Gemma and DeepSeek skip it). For harder questions, open **Chat options** and check **Use the model’s usual thinking mode**. The wrench in the message box turns tools off when you only need conversation.
- **Every reply ends in words.** If a model keeps asking for tools, after a few rounds it's told to answer with what it has. What it says to itself before using a tool ("Let me look that up") goes under **Thought it through**, and the tools it used are under **Tool details**, so the reply is just the answer.

The numbers under a reply show the time to its first words (loading the model, reading the question and any tools) and how fast the engine wrote. If words still appear slowly, check **Settings → Engine** and try a smaller model.

**Help** is built in: press **F1** (even before signing in), or click the **?** at the top of the sidebar, for a searchable guide to CoffeeTalk, its keyboard shortcuts and fixes for common problems. It opens over what you're doing, at the topic for the page you're on. On a phone, tap the **?** at the top of any page; the app's start screen has its own, about connecting the phone.

**Right-click** in the Windows app for **Cut, Copy, Paste and Select all**; Select all on an answer picks just that answer. Shift + right-click shows the built-in menu instead (with spelling suggestions).

On Android, the app shows a temporary notification while receiving a reply from your computer. Tap it to return to the chat. The microphone pauses when you leave the app. If the connection drops, the computer still finishes and saves the answer, and it's there when you come back.

</details>

## Features

Tap a group to open it.

<details>
<summary>💬&nbsp; <b>Chat</b> · streaming replies, thinking, pictures, branches, queues, Incognito mode, scheduled tasks</summary>

- **Chat with free AI models** that run entirely on your hardware, with streaming replies, a “thinking” view for reasoning models and picture input for models that can see. Edit a question and ask again, or have the model try again.
- **Find, export and keep chats:** search looks inside messages as well as titles. Rename and pin chats, save one chat as Markdown or JSON, or export all chats (or current search matches) into a single plain-text Markdown file.
- **Assistants &amp; conversational styles:** saved instructions, like a roast coach or a Norwegian tutor, each with its own model and reply settings if you like. Export and import them, including presets from LM Studio. You can also set a default conversational style (`Standard`, `Friendly`, `Concise`, `Technical`, `Creative`, `Professional`, or custom) for local CoffeeTalk models and each optional cloud provider.
- **Memory:** CoffeeTalk picks up lasting facts from what you write, such as where you live or how you like your answers, and uses them in your other chats. See, change and delete them under **Assistants → Memory**, or turn it off there. Temporary chats and chats shared with someone are left out.
- **Projects:** keep related chats together with shared instructions and files, like a folder that remembers what it's about. Every chat in a project starts with them, and can use its own default model.
- **Opening cards** with ideas to start from, different every time CoffeeTalk opens. **Customize** them: write your own, reword or turn off the included ones, pin favorites, and choose how many there are and when they change.
- **Temporary chats &amp; persistent Incognito mode:** open a one-off temporary chat, or turn on **Incognito mode** in **Settings → Cloud providers &amp; privacy** so every new chat and voice turn starts unsaved and disappears when you leave it. **Keep it** saves any chat after all.
- **Auto-delete old saved chats (opt-in):** optionally prune unpinned chats older than 30 days, 90 days or a year while keeping pinned chats safe.
- **Scheduled tasks:** have CoffeeTalk do something by itself at a set time, like a summary of the weather and news every morning at 7. Each answer is a new chat, marked until you open it. Runs on your computer while it's on and awake, with CoffeeTalk open or in the tray, and uses only tools that don't ask first. If the computer was off, it runs once when it's back, or skips it if you prefer.
- **See how full a chat is:** “Chat 34% full” above the message box shows how much of the model’s memory the chat uses, so you know when to start a new one.
- **Continue a cut-off answer:** when an answer stops part-way, a line under it says why, and **Continue** goes on from its last word.
- **Type ahead while it answers:** messages you send while a reply is being written wait in a queue and go one at a time as each reply finishes. Edit or remove them before they go.
- **Answers that look finished:** math drawn properly, colored code with a copy button, Mermaid diagrams drawn as pictures, SVG shown as a picture, and a **Preview** button that runs a web page the model wrote in a sandbox, away from your chats and sign-in.
- **Branch a chat** from any message to try a different direction without losing the original.
- **Keeps thinking while you do something else.** Switch to another app on the phone, minimize the window or close it to the tray, or let the watch screen turn off: the computer finishes the answer and saves it, and the app shows it (or the rest of it, word by word) when you come back. Only **Stop**, from any of your devices, ends an answer early. While an answer is being written, Windows is kept from going to sleep and from slowing CoffeeTalk down in the background.

</details>

<details>
<summary>🤝&nbsp; <b>AI Roundtable, debates &amp; optional cloud providers</b> · side-by-side answers, comparison, Private mode, monthly caps</summary>

- **AI Roundtable:** open **Roundtable** right from the top of the sidebar or the New chat bar to ask several local models, saved assistants or optional cloud providers the same question at once. Your chosen seats are remembered automatically, and answers stream in side by side as they finish.
- **One-click Comparison:** once at least two answers arrive, tap any assistant under **Comparison** to have it read all the answers and highlight agreements, differences and contradictions—with a reminder that assistants can agree and still be wrong.
- **Structured Debates:** pick 2 to 4 participants (assigned sides: in favor, against, a third view, and a skeptical view), 1 to 3 rounds, and a token cap. CoffeeTalk shows the request budget upfront, displays who speaks next live, and finishes with a neutral summary. Continue any Roundtable or Debate directly in a regular chat.
- **Optional bring-your-own-key cloud providers:** stays 100% local by default. Optionally connect your own **Claude**, **ChatGPT** or **Gemini** API keys in **Settings → Cloud providers &amp; privacy** (encrypted with your account key; ChatGPT sends `store: false`, Gemini keeps thinking tokens out of spoken text).
- **Private mode, context limits &amp; monthly budgets:** flip **Private mode** on to block every cloud provider everywhere. Set monthly question and estimated dollar limits (with 80% warnings on the Home screen and in Settings), cap how many prior exchanges are sent to cloud providers (0, 3, 6 or 15 exchanges, max 24,000 characters), and view a clear monthly transparency readout of how many questions went to each company versus free local models.
- **Smart explainable routing:** prefers free local models by default, stays strictly local whenever a question starts or ends with “privately”, “locally” or “offline”, and falls back locally if a cloud provider hits its limit or is unavailable.
- More in [Roundtable, debates and optional cloud providers](#roundtable-debates-and-optional-cloud-providers).

</details>

<details>
<summary>🧠&nbsp; <b>Models and the engine</b> · catalog, Hugging Face, Ollama, speed and memory options</summary>

- **One-click model downloads.** A built-in catalog of free models (Qwen, Gemma, gpt-oss, Mistral, Llama, Phi, SmolLM and more) with plain-language notes on size and memory, plus search across all of Hugging Face for any GGUF model, shown as the same cards, sorted by downloads, trending, likes or newest, filtered by what fits your graphics card, with each model's description a click away.
- **Know your models:** see what a model can do (use tools, think, see pictures), its size, quantization, layers and how long a conversation it was trained for, and read its chat template, like LM Studio's model inspector and `ollama show`. **Duplicate** a model to keep the same file with other settings (like `ollama cp`).
- **Bring your own models:** use the ones you have in Ollama without downloading them again, or add a `.gguf` file.
- **The model menu** at the top of a chat shows what each of your models is good at, the memory it needs and whether it fits your graphics card, plus any ready cloud providers when Private mode is off. Switch, load or change a model's settings from there.
- **A warning before a model that won't fit:** CoffeeTalk estimates the memory a model needs, and asks first when too little is free.
- **Uses the right graphics card.** When a computer has both graphics built into the processor and a graphics card, CoffeeTalk runs models on the card, and shows which models fit it before you download. On Windows, choose the engine that suits yours: Vulkan (almost any card), ROCm (AMD Radeon) or CUDA (NVIDIA).
- **Speed and memory options per model**, like LM Studio: flash attention, a smaller conversation memory (KV cache), a draft model for faster replies (speculative decoding), keeping the model in memory, embedding models, processor threads, batch size, mixture-of-experts layers on the processor, RoPE settings, a rolling conversation window, your own chat template, and how long each model stays loaded.
- **Fine-tune replies** per chat, assistant or model: instructions, temperature, length, top-p, top-k, min-p, repeat, presence and frequency penalties, seed and stop words.
- **Replies in JSON** (structured output, with or without a schema) and **how much to think** for models that take a thinking level, per chat.

</details>

<details>
<summary>📚&nbsp; <b>Documents and knowledge</b> · attachments, meeting notes, knowledge bases with citations, flashcards</summary>

- **Chat about documents:** attach or drop in PDF, text, Markdown, code, CSV, Word (.docx), OpenDocument and PowerPoint files, and ask about them. Scanned PDF pages go to models that can see as pictures.
- **Recordings and meeting notes:** drop in a recording of a meeting, lecture or voice note (MP3, M4A, WAV, MP4 and more) and get a transcript with times, a summary, the main points and a to-do list. Then ask about it in the same chat. It all runs on your own computer, with no limit on minutes.
- **Translate whole Word documents:** attach a Word file, press **Translate** and pick one of 40 languages. You get a Word file back that looks the same, with its headings, bold words, links, tables, pictures, footnotes and page numbers in place. Your own model does it, with no limit on files or pages.
- **Listen to documents:** have a PDF, article, report or any text read aloud in a natural voice, on the computer or on your phone with the screen off. It remembers your place, shows the words as it reads, and saves as an MP3 file. The voice runs on your own computer, with no monthly limit.
- **Share from other Android apps:** open a web page, photo, recording or PDF on the phone, tap **Share** and choose **CoffeeTalk**. It's added to a new chat, ready for your question. Up to 10 files at once. Or highlight text in any Android app and tap **Ask CoffeeTalk**.
- **Research reports:** press **Research** by the message box and ask. CoffeeTalk searches the web, reads up to 16 pages, and your own model writes a report that cites them like [1]. It takes several minutes, needs no account or key, and works with any chat model.
- **Knowledge bases with citations:** keep manuals, notes and papers in your own knowledge bases and choose one for a chat. With each question CoffeeTalk finds the best passages, and the answer cites them like [1]: tap a number to read the passage and see which file and page it came from. Searches by words, and also by meaning with a small embedding model (EmbeddingGemma, in the Free models list), which runs on the processor beside your chat model. Knowledge bases are private and encrypted like chats.
- **Flashcards and quizzes:** have your model write questions from a knowledge base or a file, then go over them as cards or take a multiple-choice quiz. The ones you miss come back until you know them, and each card shows the passage it's from. CoffeeTalk checks every question against the document and leaves out the ones that don't hold up.

</details>

<details>
<summary>👨‍👩‍👧&nbsp; <b>Accounts and sharing</b> · the whole household, encrypted chats, two-step sign-in, backups</summary>

- **Accounts for the whole household.** Each person sees only their own chats. Share one chat (read-only or read-and-reply), or let someone read all your chats. Admins manage accounts but can't read anyone's chats.
- **Encrypted chats &amp; keys:** each person's chats, assistant instructions and optional cloud API keys are locked with their own key, which their password opens.
- **Two-step sign-in** with any authenticator app. Admins can require it.
- **Signed-in devices:** see every phone, watch and browser using your account, and sign any of them out.
- **Backup, export and import:** save your chats, projects, assistants, knowledge bases, opening cards and memories in one file, with a password if you like. Bringing it back only adds what's missing. Single chats saved as JSON or Markdown can be imported too, and you can export all chats or current search matches as one plain-text Markdown file.
- More in [Accounts and privacy](#accounts-and-privacy).

</details>

<details>
<summary>🎨&nbsp; <b>Pictures</b> · make them from a description, or change your own</summary>

- **Make pictures.** Press the brush by the message box and describe what you want, square, wide or tall.
- **Change pictures.** Attach a photo, or press **Change it** under one CoffeeTalk made, and say what should be different. You can attach up to 4 pictures and say how to put them together.
- It all happens on your own computer, with FLUX.2 klein and stable-diffusion.cpp. An admin downloads them once in **Settings → Pictures** (about 5 GB), on Windows or Linux. A graphics card makes it much faster. The chat model is unloaded while a picture is being made.

</details>

<details>
<summary>🎤&nbsp; <b>Voice</b> · “Hey CoffeeTalk”, Pip companion, voice commands, reply modes, Android background listening</summary>

- **Talk to it.** Say **“Hey CoffeeTalk”** and ask out loud; it answers out loud and keeps listening for follow-ups. Speech recognition (whisper.cpp), the wake word and natural voices (Piper) all run on your own devices.
- **Pip companion:** atomic-age animated face that shows live moods while listening, thinking, speaking, resting or hitting trouble—with a **Pause Pip / Keep Pip still** reduced-motion option and the classic atomic orb always available.
- **Reply modes &amp; voice commands (English &amp; Spanish):** switch between **Out loud**, **Whisper** (quiet playback + one short sentence), **Headphones only** and **On screen only (silent)**. Say “whisper mode”, “text only”, “what time is it”, “new conversation”, “repeat that”, “ask Claude…”, “ask everyone about…”, “compare the answers”, “debate…”, or “goodbye”—plus customizable spoken nicknames with clash protection.
- **Headphone-only voice interruption &amp; live diagnostics:** interrupt spoken replies by voice when wearing headphones (stays off on loudspeakers so echo doesn't trigger false stops), pick `Strict` / `Balanced` / `Relaxed` wake presets, and check active mic source, live loudness meter, Pause/Resume and last routing decision in **Settings → Voice**.
- **Android hands-free controls:** optional background listening foreground service, Quick Settings tile, home screen widget, Bluetooth headset microphone routing and a battery-saving silence gate.
- **Natural voices:** replies can be read in voices recorded from real people instead of the robot voices most devices have, in English, Spanish, French, Norwegian and German, on the computer, phone and watch. A reply in another language gets a voice for that language. An admin downloads them in Settings → Voice (about 60 MB each, plus Piper itself the first time).
- **Dictate** a message, or have a spoken back-and-forth in **talk mode**.
- **Dictate in any Windows program:** hold a shortcut, talk, and your words appear where the cursor is, without the “um”s.
- **Fix or reword text in any Windows program:** select it, press another shortcut, and pick **Fix spelling and grammar**, **Friendlier**, **More formal** or **Shorter**. An admin turns both on in **Settings → Dictate and rewrite in other apps**.
- More in [Talk to it](#talk-to-it).

</details>

<details>
<summary>📱&nbsp; <b>Phone, watch and everywhere</b> · Android, Galaxy Watch, remote access</summary>

- **Galaxy Watch app** (Wear OS 3 and newer): talk or type a question and hear the answer, and read and carry on your conversations. Works straight over Wi-Fi or LTE, or through your phone.
- **Reach your desktop from anywhere** with the Android app, three ways: home Wi-Fi, Tailscale (private network), or a Cloudflare Tunnel address such as `ai.stpaulmesh.com`.
- **Link a phone with a square code:** scan it and the phone is signed in, with no password to type. A paired watch is set up too.
- **Live on every device:** chats stay in step as they happen, and an answer appears word by word wherever you look.
- **Run models on the phone itself**, offline once downloaded. **Switch device** in the Android app moves between the phone's own chats and your computers'.
- **Android integrations:** Quick Settings tile, home screen listening widget, optional background listening, Bluetooth headset mic and the **“Ask CoffeeTalk”** text-selection action in any Android app.
- **Windows app** (installer or portable), **Android app**, and it also runs on Linux and macOS as a server you open in a browser.

</details>

<details>
<summary>🛠️&nbsp; <b>Tools, APIs and updates</b> · MCP, other apps, one-click updates</summary>

- **Tools (MCP), like Jan:** let models search the web, read pages, check the time, work with files and more. Over 50 tool servers add with one click (search, docs, documents, your accounts, programming, Home Assistant, Meshtastic radios and more), and a search box finds thousands more in the official MCP Registry. A **troubleshooter** works out why a tool won't work and says what to do. CoffeeTalk asks before each tool runs unless you say it's fine.
- **Works with other apps:** OpenAI-compatible API (`/v1`), Anthropic-compatible API (for Claude Code), LM Studio's REST API (`/api/v0`) and an Ollama-compatible API, all with per-person API keys, and CORS for web apps if you allow it. A key can be for models only, read only or everything, and can have an end date.
- **Command line:** download, run and manage models from a terminal, or run Claude Code on them with `coffeetalk launch claude`.
- **Updates** from this page's Releases, on Windows (installer and portable) and Android: check, download and install with a click, or turn on each step to happen by itself (opt-in). The watch updates through the phone.
- **Move the folders:** the program, your data and temporary files can each go on the drive you choose, and move later.
- **Crash and bug reports** are never sent without your OK, and never include your chats.

</details>

<details>
<summary>🌅&nbsp; <b>Look, language and help</b> · themes, dark palettes, five languages, built-in Help</summary>

- **Light or dark**, or whatever your device uses, with seven accent colors named for Saint Paul places and six dark theme palettes (**Classic**, **Cosmic**, **Coffee Shop**, **Radio Shack**, **Minimal** and **OLED Black**).
- **In your language:** English, Español, Français, Norsk and Deutsch. CoffeeTalk follows your device's language, or pick one in **Settings → Look and feel**.
- **Built-in Help:** press **F1**, or the **?** in the menu or at the top of a phone's page, for a searchable guide that opens at the topic for the page you're on.
- **Keyboard shortcuts:** `Ctrl+Shift+O` starts a new chat, `Ctrl+K` searches chats, `Ctrl+Shift+C` copies the last answer and `Esc` stops one being written.

</details>

## Free forever

CoffeeTalk has no paid version, no ads, no tip jar, no telemetry and no limits. Everything runs on hardware you own, so there's nothing to pay for. It's licensed under the [GNU AGPL-3.0](LICENSE): anyone may use, study, change and share it, and anyone who shares a changed version, including running it as an online service, must share their source code too.

## Use it from your phone, anywhere

On the computer, open **Settings → Reach this computer from anywhere** and turn on one or more:

| | Way | Good for |
|---|---|---|
| 🏠 | **Home Wi-Fi** | Easiest at home. If Windows asks about the firewall, allow private networks. |
| 🛡 | **Tailscale** | Private and works anywhere. Install the free [Tailscale](https://tailscale.com/download) app on your phone and sign in with the same account; on the computer, click **Sign in to Tailscale** once. |
| 🌐 | **Cloudflare Tunnel** | A normal web address that works on any phone with no VPN. *Quick link* needs no account (the address changes when CoffeeTalk restarts). *My own domain* uses a free Cloudflare Tunnel token for a fixed address like `https://ai.stpaulmesh.com`. The sign-in page is public, so use strong passwords. |

<details>
<summary><b>Secure https with Tailscale</b> · needed for the microphone in a phone's browser</summary>

Turn on HTTPS certificates for your tailnet once: [Tailscale admin console → DNS](https://login.tailscale.com/admin/dns) → **HTTPS Certificates → Enable**. CoffeeTalk then answers at `https://<name>.<your-tailnet>.ts.net` with a real certificate, and phones already set up switch to it by themselves.

</details>

Leave the computer on and awake. Then link your phone:

1. On the computer, open **Account → Your phone and watch → Link a phone**. A square code appears, with a ten-letter code under it.
2. Scan the square with the phone's camera. The CoffeeTalk app opens, links itself to your account, and opens your chats. (Or tap **Link with a code** in the app and type the computer's address and the letters.) If a Galaxy Watch is paired with the phone, it's set up too.

That's it: **one account, made once on the computer, used everywhere.** The phone and watch don't keep chats or run models themselves; everything runs on the computer, with its models, tools and internet connection, and the history stays in the computer's data folder. The phone remembers every address the computer has (home Wi-Fi, Tailscale, Cloudflare) and uses whichever works where you are, so it works the same at home and away, with no password to type. Codes work once and run out after 10 minutes. The linked phone shows under **Account → Signed-in devices**, where you can sign it out.

**Live:** chats stay in step on every device as they happen. Start a chat on the computer and it appears in the phone's list; ask a question on the watch and the phone and computer show it, and the answer being written word by word. A green dot next to your name means the live connection is on. If a tool needs your OK, you can give it from any of them.

The phone app can also **run small models on the phone** instead, with no computer: open **This phone** on its start screen and tap **Run on this phone**, then download a phone-sized model such as Gemma 4 E2B or Qwen 3.5 4B. That's a separate account and history, kept on the phone. From a chat, **Switch device** takes you back to choose the phone or one of your computers.

## Talk to it

<table>
  <tr>
    <td width="33%" valign="top"><h3>🎤</h3><b>Dictate</b><br><sub>Tap the microphone in the message box, talk, and your words appear, ready to send.</sub></td>
    <td width="33%" valign="top"><h3>〰</h3><b>Talk mode &amp; Pip</b><br><sub>Tap the wave button for a spoken back-and-forth with the expressive Pip companion (or classic orb). Switch between Out loud, Whisper, Headphones only or Silent; tap to interrupt or say “goodbye” to finish.</sub></td>
    <td width="33%" valign="top"><h3>👂</h3><b>“Hey CoffeeTalk”</b><br><sub>Turn it on under <b>Settings → Voice</b>. On Windows it listens even closed to the tray; on Android it supports optional background listening, a Quick Settings tile, home screen widget, Bluetooth headset mic and a battery-saving silence gate.</sub></td>
  </tr>
</table>

- **Voice commands (English &amp; Spanish):** say “whisper mode”, “text only”, “speak normally”, “what time is it”, “what day is it”, “new conversation”, “repeat that”, “ask Claude…”, “ask everyone about…”, “compare the answers”, “debate…”, or “goodbye”. You can also assign custom spoken nicknames for CoffeeTalk, Claude, ChatGPT or Gemini with automatic clash protection.
- **Headphone-only voice interruption &amp; live diagnostics:** turn on voice interruption when wearing headphones (stays off on loudspeakers so playback echo won't cut replies short). Pick **Strict**, **Balanced** or **Relaxed** wake presets, watch the live loudness meter, check which microphone is active, pause or resume listening, and inspect the last heard question and routing decision under **Settings → Voice**.

How well it hears you: in tests with voices it had never heard, it woke on about 7 out of 10 first tries, and woke by mistake about once every 3½ hours of non-stop audiobook talk. It was trained only on computer-made voices, so it may need a nudge of the sensitivity slider for yours.

The first time, an admin picks a speech model under **Settings → Voice** (it downloads once):

| Model | Size | Notes |
| --- | --- | --- |
| Base (English) | 82 MB | Quick; the default on phones |
| Small (English) | 264 MB | More accurate; the default on computers |
| Small (many languages) | 264 MB | Also understands Norwegian, Spanish and about 95 others |
| Large v3 Turbo | 574 MB | Most accurate; best with a fast processor |

<details>
<summary><b>Voice privacy</b> · what stays on your device, and where natural voices work</summary>

The wake word is a small model that runs inside the app, and nothing you say leaves the device until it hears “Hey CoffeeTalk”. Your question then goes only to your own CoffeeTalk computer, where [whisper.cpp](https://github.com/ggml-org/whisper.cpp) turns it into text. No outside speech service is used. Answers are read aloud by [Piper](https://github.com/OHF-Voice/piper1-gpl) on your CoffeeTalk computer when it has a natural voice, and otherwise with the voices built into Windows, Android or the watch. Piper runs with uv, which CoffeeTalk downloads into its own folder the way it does for tool servers. Natural voices need CoffeeTalk on a Windows, Linux or Mac computer; a phone running models by itself uses its own voice. The watch gets natural voices when it reaches the computer directly (home Wi-Fi or a Cloudflare address), and uses its own voice when it goes through the phone.

</details>

## Roundtable, debates and optional cloud providers

CoffeeTalk stays 100% local by default, and includes multi-assistant tools that work with your local models, your saved assistants, and—if you choose—your own cloud API keys:

- **AI Roundtable:** open **Roundtable** from the top of the sidebar or the New chat bar to send one question to several models or assistants in parallel. Toggle seats on or off (your preferences are remembered, and newly added models join automatically), read answers side by side as they arrive, and tap any assistant under **Comparison** to highlight agreements, differences and contradictions.
- **Structured Debates:** switch to the **Structured Debate** tab to pick 2 to 4 participants (assigned sides: *in favor*, *against*, *a third view*, and *a skeptical view*), 1 to 3 rounds, and a token cap. CoffeeTalk shows the request budget upfront, highlights who speaks next live, and finishes with a neutral summary.
- **Optional BYOK cloud providers:** connect your own **Claude**, **ChatGPT** or **Gemini** API keys in **Settings → Cloud providers &amp; privacy**. Keys are encrypted with your account key and billed directly by each provider. You can test keys to discover available models, enter your own per-million-token prices, set monthly question and dollar limits (with 80% warnings on the Home screen and in Settings), cap how many prior exchanges are sent to cloud providers (0, 3, 6 or 15 exchanges, max 24,000 characters), and check a clear monthly transparency count of questions sent to companies versus free local models.
- **Private mode &amp; smart routing:** turn on **Private mode** to block all cloud calls across chats, voice mode, Roundtable and Debates. With Private mode off, voice routing prefers free local models by default, stays strictly local whenever a question starts or ends with “privately”, “locally” or “offline”, and falls back locally if a cloud provider is unavailable or over budget.

## Galaxy Watch

The watch app asks your CoffeeTalk computer questions, by voice or typed, and shows your conversations. It talks to the computer **directly** when it can (home Wi-Fi, or a Cloudflare address over the watch's own LTE) and **through your phone** when it can't (for example over Tailscale, which has no watch app).

<details>
<summary><b>Install it</b> · once, over Wi-Fi debugging</summary>

Watch apps outside the Play Store go on over Wi-Fi debugging:

1. Install the phone app from the same release first. The two must come from the same build to link up.
2. On the watch: **Settings → About watch → Software information**, tap **Software version** 5 times. Then **Settings → Developer options**: turn on **ADB debugging** and **Wireless debugging**, tap **Pair new device**, and leave that screen open. The watch and phone must be on the same Wi-Fi.
3. On the phone, in [Termux](https://f-droid.org/packages/com.termux/):
   ```
   pkg install android-tools
   termux-setup-storage
   adb pair WATCH-IP:PAIR-PORT          # type the pairing code the watch shows
   adb connect WATCH-IP:PORT            # the address on the Wireless debugging screen
   adb install ~/storage/downloads/CoffeeTalk-*-wear-os.apk
   ```
   (From a Windows PC with Google's free [platform-tools](https://developer.android.com/tools/releases/platform-tools), the same three `adb` commands work.)
4. Turn **Wireless debugging** back off on the watch when you're done.

You only do this once: after that, the watch updates through your phone (see [Updates](#updates)).

</details>

<details>
<summary><b>Set it up</b> · with your phone, or on the watch</summary>

Linking the phone sets up a paired watch by itself. On a watch that isn't set up, CoffeeTalk opens on **Sign in** with two choices:

- **With my phone:** the watch asks the phone, and the phone sends it a sign-in for every computer it's connected to.
- **On this watch:** type the computer's address (like `192.168.1.20`; the watch adds `http://` and port 11500) and a link code from **Account → Link a phone or watch** on the computer.

**With the phone app from F-Droid:** the watch app isn't on F-Droid, and F-Droid's phone app can't talk to it (F-Droid signs its apps with its own key, and the watch link needs Google Play services). The watch still works on its own: install it from this page's Releases as above (skip step 1) and choose **On this watch** to sign in. It then talks to the computer directly, and you install its updates the same way.

To add another computer later, use **Sign in to a computer** under the watch's settings. From the phone, you can also do it again (or for a watch paired later), tap **⌚** next to your computer on the phone's start screen, or **⌚ Set up my watch** under **Account** in the phone app. The phone makes a key just for the watch, on the same account (you'll see it as “Galaxy Watch” under **Account → API keys**, where you can remove it any time), and sends it over with all of the computer's addresses. The watch shows whose account it's using, like “Chris · Office PC”, and its questions and answers appear in that account's chats on the phone and computer straight away.

</details>

<details open>
<summary><b>Use it</b></summary>

Open CoffeeTalk on the watch. Scroll with your finger, the bezel or the crown:

- **Tap the circle and talk**, or **Type a question** (the watch's keyboard, handwriting or dictation). Each starts a new conversation. While it listens, tap the circle to stop early. After a spoken answer it listens a few seconds for a follow-up.
- **Conversations:** the same list as on the phone and computer, newest first. Tap one to read it and carry on with the talk or type buttons at the bottom. One being answered right now (on any device) says *Answering…* and fills in as it's written.
- **Settings:** **Speak answers** on or off, which **computer** (tap to switch, when more than one is set up), and **Sign in to a computer**.

The watch only listens when you tap the circle: opening the app never starts listening by itself.

Swipe right or press Back to go back to the start. For quicker access:

- **Tile:** swipe left from the watch face, **+ Add tile → Ask CoffeeTalk**. Tapping it opens CoffeeTalk.
- **Key shortcut:** **Settings → Advanced features → Customize keys → Double press → CoffeeTalk**. Double-press the Home key, then tap the circle and talk.

</details>

## Tools (MCP)

Tools let a model do more than talk. CoffeeTalk speaks the [Model Context Protocol](https://modelcontextprotocol.io), the same standard Jan, Claude and many other apps use, so thousands of free tool servers work with it.

1. Open **Tools** (the wrench at the bottom of the sidebar) → **Add**.
2. Pick a ready-made one. One click adds it; ones for your accounts ask for an address or token first, with a link to the page where it's made. Or search the **MCP Registry**, add your own, or paste `mcpServers` JSON.
3. Chat as usual. The wrench in the message box turns tools on or off. When a model wants to use a tool, CoffeeTalk shows what it's asking for and waits for **Allow once**, **Always allow** or **Don't allow** (unless the server is set to run without asking, which suits read-only tools like search).

<details>
<summary><b>Ready-made tool servers</b> · built in, your accounts, programs on the computer, and many more</summary>

- **Built in** (nothing to download, works on phones too): **Weather** from the National Weather Service (forecasts, hour by hour, current conditions and alerts for U.S. places, no account) and **Calculator and unit converter** (exact math, plus lengths, weights, cooking measures, temperatures, speeds, pressure, energy, data sizes and more).
- **Your accounts and devices** (web addresses, work on phones too): **Home Assistant** (turn on its *Model Context Protocol Server* integration, then give CoffeeTalk its address and a long-lived access token), **GitHub** (a fine-grained personal access token: repositories, files, issues, pull requests, Actions and releases), **Cloudflare** (an API token: the whole Cloudflare API, including DNS, Workers, Pages, R2, D1, KV, rules and analytics), **Programming docs** (Context7) and **Ask about GitHub projects** (DeepWiki).
- **Programs on the computer:** **Web search** (DuckDuckGo, no account), **Read web pages**, **Time and time zones**, **Files in a folder**, **SQLite database**, **Git repository**, **Web browser** (Playwright), **Wikipedia**, **Memory** and **Step-by-step thinking**.
- **And many more**, grouped in the Add window: Brave, Exa, Tavily, SearXNG, Kagi and Perplexity search, Firecrawl, YouTube transcripts, Reddit, Airbnb, stock prices, arXiv, Hugging Face, Microsoft Learn, Cloudflare and AWS docs, GitMCP, MarkItDown (read PDF, Word, Excel, PowerPoint and more), Excel, Obsidian, Everything file search, Notion, Todoist, GitLab, Slack, Zapier, PostgreSQL, Desktop Commander, Run code, Chrome DevTools, Control Windows, Kubernetes, **Meshtastic radios**, Blender, and a test server. Type in the search box to find one.

The same search box also looks through the **MCP Registry** (registry.modelcontextprotocol.io), the official list of thousands of tool servers, and sets up the one you pick the same way (asking for any keys it needs). Anyone can publish there, so check a server's page first.

Or add your own (a program like `npx …`/`uvx …`, or a web address), or paste the `mcpServers` JSON from Claude Desktop, Jan, Cursor or a tool's instructions.

</details>

<details>
<summary><b>Tools not working?</b> · the troubleshooter, and things to know</summary>

Press **🩺 Troubleshoot** (at the top of Tool servers, or on one server's card). It checks whether each server is on, whether its program or package can be found or downloaded, whether its web address answers and accepts your key, starts a test copy and reads its messages, and checks that your model knows how to use tools, then says what to do about anything wrong. **Copy the results** to share them when asking for help.

- Tools that can change things (GitHub, Cloudflare, Home Assistant, SQLite, Git) ask before each use unless you change that. A token only gives the model what you allowed the token to do, so make GitHub and Cloudflare tokens with just the permissions you want. Tokens are kept on the CoffeeTalk computer and only sent to that service.
- Tool servers are set up by admins. Each one is **admins only** unless you tick **Everyone with an account can use it**. Think about what a tool can reach (files, accounts) before sharing it.
- Most tool servers start with `npx` (Node.js) or `uvx` (Python). If those aren't installed, CoffeeTalk downloads [Bun](https://bun.sh) or [uv](https://docs.astral.sh/uv/) into its own folder the first time, the same way Jan does.
- Tools work best with models trained for them: Qwen 3.5, gpt-oss, Mistral Small 3.2 and Gemma 4 do well. Models that can't use tools just answer without them.
- On the phone (when running models on the phone itself) only tool servers with a web address work. In voice chats and on the watch, only tools that run without asking are used.

</details>

## Updates

Updates come from this page's [Releases](https://github.com/Kabifff/CoffeeTalk/releases). Nothing happens by itself until you say so: the first time an admin opens CoffeeTalk it asks whether to keep itself up to date. Only official releases are offered, never test builds. Android also checks that every update is signed with the same key as the app you have.

### Moving from 0.7.0 or older on a phone or watch

The Android apps have a new ID, so Android sees them as new apps: version 0.7.0 and older can't update to them. Do this once, on the phone and the watch together. After that, updates work as before.

1. **If you chat with models on the phone itself:** in the old app, make a backup with **Settings → Backup and import → Download to this device**. Removing the old app deletes the chats kept on the phone. Chats on your computer aren't affected.
2. Install the new phone app from [Releases](https://github.com/Kabifff/CoffeeTalk/releases/latest). It goes in beside the old one.
3. Link your computers again in the new app. If you made a backup, bring it back with **Settings → Backup and import → Choose a file…**, and check that your chats are there. Downloaded models aren't in the backup, so download those again.
4. Remove the old app from the phone.
5. On the watch, remove the old app, install the new one ([Galaxy Watch](#galaxy-watch)), and set it up again from the phone.

<details>
<summary><b>How updates work on each device</b> · Windows, Android, Galaxy Watch, Linux and macOS</summary>

- **Windows (installer or portable):** **Settings → Updates** has **Check for updates**, **Download**, **Download and install** and **Install now**, and three opt-in switches: **check by itself** (every few hours), **download by itself** and **install by itself** (when nobody has chatted for 10 minutes). Each download is checked against the checksum published with the release. CoffeeTalk restarts on its own and comes back the way it was (window or tray). Your chats, accounts and models aren't touched. Copies that had chosen a setting before keep it.
- **Android phone (from F-Droid):** F-Droid updates it, so the start screen just shows the version you have.
- **Android phone (from this page):** the **Updates** card on the start screen has **Check now** and **Update now**, and a choice: only when I check (the usual for new installs), check and download by itself, or check, download and install by itself. The first update shows Android's **Update** button (and may ask you to allow CoffeeTalk to install apps). After that, on Android 12 and newer, updates install by themselves when you leave the app if you chose that.
- **Galaxy Watch:** when the phone has a newer version, the watch shows **Update to …** at the bottom of its home screen. Tap it: the phone gets the watch app from the same release, checks its checksum and sends it over, and the watch installs it after you confirm. The first time, the watch asks you to allow CoffeeTalk to install apps. No computer or Wi-Fi debugging is needed. Some watches hide that setting; on those, install the new watch file the same way as the first time.
- **Linux and macOS** (running the server yourself): CoffeeTalk tells you when there's a new version.

</details>

## Accounts and privacy

- Chats, assistants, memories and API keys belong to one account. Nobody else can see them, including admins.
- To share, open a chat → share button → pick people and whether they can reply. Or, under **Account → Share all my chats**, let someone read everything.
- CoffeeTalk only listens on the computer itself unless you turn on one of the remote options.

<details>
<summary><b>Backups and importing chats</b> · one file with everything you made</summary>

- **Settings → Backup and import → Back up now** saves your chats, projects, assistants, knowledge bases, flashcards, opening cards and memories in one file, in a folder you choose on the CoffeeTalk computer. If CoffeeTalk's data isn't on the drive Windows is on, a folder on the data's drive is suggested. **Download to this device** saves it on the phone or computer you're using.
- **Export as Markdown:** export all chats (under **Settings → Backup and import**) or just your current search matches (from the sidebar) into a single readable `.md` file. Markdown files are plain text and aren't encrypted.
- Give a backup a password to encrypt it. Without one it's an ordinary zip that anyone who gets it can read. A forgotten backup password can't be recovered.
- **Bring back** adds what's missing and never changes or removes what you have, so it's safe to do twice. It works on another computer too.
- A single chat saved as JSON or Markdown (**Chat options**) can be imported the same way. JSON keeps everything; Markdown has only the text. To get an older version of a chat back, take its file out of the `chats` folder in the zip and import that: it comes in beside the one you have.
- Not in a backup: scheduled tasks (their answers are, as chats), sound made from documents, downloaded models, accounts and passwords, who chats are shared with, tool servers, and the computer's settings. Each person backs up their own chats.

</details>

<details>
<summary><b>Encryption and passwords</b></summary>

- Chats are encrypted on disk with each person's own key, which only their password (or one of their signed-in devices) can open. Titles, messages, thinking, pictures, tool calls, memories, documents read aloud, assistant instructions and optional cloud API keys are all encrypted, so a copied database file or a backup shows nobody's conversations or keys, not even to an admin. Shared chats work as before: each reader gets their own copy of that chat's key. Existing chats are encrypted the first time their owner signs in with their password after updating.
- Keep your password safe. If it's lost, an admin can set a new one, but chats only you could open can't be recovered (unless you've used CoffeeTalk since it was last started, in which case nothing is lost).
- Passwords are stored as Argon2id hashes. After 8 wrong tries in 15 minutes from one address, or against one account, CoffeeTalk stops accepting tries from it for 15 minutes. Each signed-in device can be signed out from **Account**, which also lists recent sign-in attempts; admins see everyone's under **Settings → Accounts**.

</details>

<details>
<summary><b>Two-step sign-in</b> · with any authenticator app</summary>

Under **Account → Two-step sign-in**, scan a QR code with any authenticator app (Google Authenticator, Microsoft Authenticator, 2FAS, 1Password…). Signing in then asks for the 6-digit code it shows, or one of ten one-time recovery codes if the phone is lost. Admins can require it for admins or for everyone under **Settings → Accounts**; people without it set it up as they next sign in. It's well worth it with a Cloudflare Tunnel, which puts the sign-in page on the internet. Phones and watches connected with a link code, and API keys, don't need the code. If someone loses both their phone and recovery codes, an admin can reset it under **Settings → Accounts**, or run `coffeetalk reset-two-step NAME` on the computer.

</details>

<details>
<summary><b>Where your data lives, and uninstalling</b></summary>

- Your data lives in the `data` folder inside the program folder unless you chose another (see **Settings → Folders**; copies installed before 0.2.3 use `%LOCALAPPDATA%\CoffeeTalk` and can be moved with **Move it there**): `coffeetalk.db` for chats and accounts, `models` for model files. Temporary files go in a `temp` folder inside it unless you chose another.
- **Uninstalling removes everything** CoffeeTalk keeps on the computer: chats, accounts, settings, downloaded models, engines, temporary files, an old copy left by moving the data folder, its registry key and its firewall rules. Only CoffeeTalk's own files are deleted: anything else you put in those folders stays, and so do model files it used from where they already were (from Ollama, or your own). Copy anything you want to keep before uninstalling.

</details>

<details>
<summary><b>Crash and bug reports</b> · never sent without your OK</summary>

CoffeeTalk can send crash and bug reports to its developer ([kabifff@gmail.com](mailto:kabifff@gmail.com)) so problems get fixed. Nothing is ever sent without your OK:

- **Crashes** are saved on your device. Next time, CoffeeTalk asks whether to send the report: **Send**, **Don't send**, or **Always send** from now on. Admins can change this under **Settings → Crash and bug reports** (on the phone: the **Crash and bug reports** card on the start screen): ask each time (the default), send by themselves, or never.
- **Bug reports** are written by you (**Settings → Crash and bug reports → Report a bug**, or **Report a problem** on the phone's start screen) and shown in full before you press **Send**.
- A report has the CoffeeTalk version, the kind of device and system, what went wrong and recent log lines. Keys, passwords, email and network addresses, Tailscale and Cloudflare names, saved computer names and your user name in folder paths are taken out first. **Never your chats, questions or answers.** You can read every report before it goes.
- Reports go over HTTPS to a tiny relay (`tools/report-relay`, a Cloudflare Worker) that emails them and keeps nothing. If it can't be reached, CoffeeTalk offers an email draft you send yourself.
- No analytics or tracking libraries are used (no Firebase, Crashlytics or Google Play services for reports). It's all CoffeeTalk's own open-source code.

</details>

## Connect other apps

Make a key under **Account → API keys**. Give it a name (so you know which program uses it), a permission and, if you like, an end date:

| Permission | What it can do |
|---|---|
| **Models only** | Chat with your models through the OpenAI- and Ollama-style APIs, nothing else. The safe choice for most apps. |
| **Read only** | Also read chats, knowledge bases and settings. |
| **Everything** | Anything your account can do in the app: chats, knowledge bases, projects, assistants, voice, models and (for admins) settings and tools. |

No key can manage keys, passwords, two-step sign-in, devices or accounts. Each key shows when and from where it was last used, by which program, and how many requests it has made; you can rename it, change its permission or end date, or delete it at any time. The full reference is in the app under **Account → API keys → API reference**.

| App style | Connect to |
|---|---|
| **OpenAI-style apps** | Base URL `http://127.0.0.1:11500/v1`, your key, and a model ID from the Models page. |
| **Ollama-style apps** | Server `http://127.0.0.1:11500` (no key needed from the same computer). Chat, generate, embeddings, JSON output (`format`), `think` and `show` (with capabilities, template and model info) work, `keep_alive: 0` unloads a model, and admins can `pull` (catalog names or `hf.co/owner/repo:QUANT`), `copy` and `delete` models. |
| **LM Studio-style apps** | `http://127.0.0.1:11500/api/v0` (`models`, `chat/completions`, `completions`, `embeddings`), with your key. |
| **Web apps in a browser** | Turn on **Settings → General → Web pages on other sites using the model APIs (CORS)** for just the sites you list (or any site). Your chats and settings stay closed to other sites either way. |
| **Claude Code** | Run `coffeetalk launch claude` on the CoffeeTalk computer. |

<details>
<summary><b>Command line</b></summary>

```
coffeetalk                      start (window on Windows)
coffeetalk serve                start the server only
coffeetalk models               list the catalog and installed models
coffeetalk pull qwen3.5-9b      download a catalog model
coffeetalk engine               install or update llama.cpp
coffeetalk launch claude        run Claude Code on your local models
coffeetalk run qwen3.5-9b       chat in the terminal (add a question to answer just that), like ollama run
coffeetalk ps                   which models are loaded
coffeetalk stop qwen3.5-9b      unload a model
coffeetalk show qwen3.5-9b      size, context length, abilities and license
coffeetalk cp qwen3.5-9b "Qwen long memory"   another entry for the same file, with its own settings
coffeetalk rm qwen3.5-9b        remove a model
coffeetalk reset-password NAME  if someone forgets their password
coffeetalk reset-two-step NAME  if someone loses their phone and recovery codes
```

Options: `--data FOLDER`, `--temp FOLDER`, `--listen 127.0.0.1:11500`, `--portable`, `--tray`, `--whisper-server PATH`. The environment variables `COFFEETALK_HOME` and `COFFEETALK_TEMP` do the same as `--data` and `--temp`; folders set either way can't be changed from Settings.

</details>

## Building from source

You need [Go](https://go.dev/dl/) (the version in `go.mod`).

```
go test ./...
go build -o coffeetalk ./cmd/coffeetalk           # Linux/macOS
GOOS=windows go build -ldflags "-H windowsgui" -o CoffeeTalk.exe ./cmd/coffeetalk
```

The Android phone app is in `android/app` and the watch app in `android/wear` (Gradle). The programs the phone app runs (the CoffeeTalk server, llama.cpp and whisper.cpp) are built from source by `android/native/build-native.sh`, at the llama.cpp and whisper.cpp versions pinned in `android/native/versions.env`; it needs Go, CMake and the Android NDK. Then build the app with Gradle in `android/`:

```
android/native/build-native.sh
cd android
./gradlew assembleDebug                       # the GitHub edition
./gradlew assembleRelease -Pkp.fdroid=true    # the F-Droid edition (unsigned: F-Droid signs it)
```

GitHub Actions builds the Windows installer, the portable zip and both APKs on every push, and checks that the F-Droid edition builds without Google Play services. To publish a release, open **Actions → Build → Run workflow** and type a version such as `0.2.1` (or run `gh workflow run build.yml --repo Kabifff/CoffeeTalk -f release=0.2.1`). Once everything is built, the workflow tags a commit with that version in `android/version.properties`, so every release tag holds its own version number. Installed copies then update themselves.

### F-Droid

The phone app has an F-Droid edition, built with `-Pkp.fdroid=true` from the recipe in `store/fdroid/org.coffeetalk.app.yml`. It's the same app without the two parts F-Droid doesn't allow: the watch link (it needs Google Play services, so the Wear OS app isn't on F-Droid) and self-updates (F-Droid delivers updates). Everything it runs is built from source. F-Droid's build leaves out the prebuilt WebAssembly in `web/static/vendor`; without it, the wake word runs on `web/static/onnx-lite.js` (a small model runner in plain JavaScript, with the same results) and PDF.js reads JPEG 2000 and JBIG2 pictures with its JavaScript decoders, so the F-Droid edition does everything the phone app does, apart from the watch. See `store/RELEASING.md` for submitting to F-Droid.

The “Hey CoffeeTalk” wake word was trained with `tools/wakeword/train.py` (see the notes at the top of that file).

### Project layout

| Folder | What's there |
| --- | --- |
| `cmd/coffeetalk` | The program and its commands |
| `internal/server` | Web API, sharing rules, Roundtable/Debate SSE, OpenAI/Anthropic/Ollama-compatible APIs |
| `internal/cloud` | Optional BYOK Claude/ChatGPT/Gemini client, monthly limits, smart routing, Roundtable & Debate prompts |
| `internal/store` | SQLite database (accounts, chats, sharing, models, encrypted cloud config) |
| `internal/engine` | Installs and runs llama.cpp |
| `internal/models` | Free model catalog, Hugging Face search and downloads, Ollama import |
| `internal/pictures` | Making and changing pictures with stable-diffusion.cpp |
| `internal/research` | Web search and page reading for research reports |
| `internal/schedule` | When scheduled tasks run |
| `internal/remote` | Home Wi-Fi, Tailscale and Cloudflare Tunnel access |
| `internal/anywhere` | Dictating and rewriting in other Windows programs |
| `internal/voice` | Speech recognition with whisper.cpp, and natural voices with Piper |
| `internal/listen` | Reading documents aloud: the text, and MP3 files |
| `internal/mcp` | MCP tool servers (programs and web addresses) |
| `internal/update` | Checking for, downloading and installing updates |
| `internal/report` | Crash and bug reports |
| `internal/storage` | Moving the program, data and temporary files folders |
| `internal/desktop` | Windows window and tray |
| `web/static` | The interface (shared by Windows, Android and browsers), including Pip, voice commands and Roundtable |
| `android/app` | The Android phone app |
| `android/wear` | The Wear OS watch app |
| `android/reports` | Crash and bug reports for both Android apps |
| `tools/wakeword` | How the wake word model is trained |
| `tools/report-relay` | The small service that emails crash and bug reports |
| `windows` | Installer and portable files |

## Coming next

- PDF documents
- The Android and watch apps' own screens in more languages
- More wake words, and a wake word on the watch
- Code signing for Windows, so it doesn't say "Windows protected your PC"

Ideas and bug reports are welcome in [Issues](https://github.com/Kabifff/CoffeeTalk/issues).

## License

Copyright © 2026 Kabifff and the CoffeeTalk contributors.
CoffeeTalk is free software under the [GNU Affero General Public License v3.0 or later](LICENSE).
Third-party parts are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

<p align="center"><sub>Made in Saint Paul, Minnesota. ☕</sub></p>
