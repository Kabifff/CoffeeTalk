// What CoffeeTalk's Help says. SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
//
// Only the words live here; app.js (openHelp) shows and searches them. Each paragraph or list item
// is one string, so it can be translated whole in i18n-strings.js. In a string, **bold**, `code`
// and [text](address) work; an address is a page of CoffeeTalk (#/models/free), another help topic
// (help:voice) or a website. web/tests/help.test.js checks that every link leads somewhere.
'use strict';
(() => {
  const ul = (...items) => ({ ul: items.filter(Boolean) });
  const ol = (...items) => ({ ol: items.filter(Boolean) });
  const keys = (...rows) => ({ keys: rows });

  // c says who is reading, and where:
  //   admin     signed in as an admin
  //   mobile    CoffeeTalk itself runs on a phone (models on the phone, no computer)
  //   portable  the portable Windows version
  function topics(c) {
    const pc = !c.mobile;
    const s = (title, body, words) => ({ title, body: body.filter(Boolean), words: words || '' });
    const list = [
      { id: 'start', icon: 'bolt', title: 'Getting started', sections: [
        s('What CoffeeTalk is', [
          pc ? 'CoffeeTalk is free, private AI chat that runs on a computer you own. The AI models, your chats and your account all stay on that computer. The phone and watch apps use it from wherever you are.'
            : 'CoffeeTalk is free, private AI chat. Here, small AI models run on this phone, with no computer and no internet once they’re downloaded. This account and its chats are kept on the phone, separate from any computer’s.',
          'Nothing you write goes to an outside AI service. The internet is used only for things you choose, like downloading a model or letting a tool search the web.']),
        s('Your first chat', [
          ol(pc ? 'Open [Models → Free models](#/models/free) and download one. The list shows which ones fit your graphics card. With a 16 GB card, Qwen 3.5 9B and Gemma 4 12B are good first choices.'
            : 'Open [Models → Free models](#/models/free) and download a small one, such as Gemma 4 E2B or Qwen 3.5 4B.',
          'Press **New chat**.',
          'Type a question and press **Send**. The first answer waits while the model loads; after that, answers start sooner.'),
          c.admin ? '' : 'Only an admin can download models. If the list is empty, ask the person who set CoffeeTalk up.'], 'first run setup begin'),
        s('Finding your way around', [
          ul('**The menu** on the left has New chat, your chats and projects, and a search box. On a phone, open it with ☰.',
            '**[Models](#/models)**: download models and change their settings.',
            '**[Assistants](#/assistants)**: saved instructions, and your knowledge bases.',
            pc && '**[Scheduled tasks](#/tasks)**, above your chats: things CoffeeTalk does by itself at set times.',
            '**[Tools](#/tools)**: let models search the web, read pages and more.',
            '**[Settings](#/settings)**: looks, language, voice, and for admins the engine, phone access, accounts, updates and folders.',
            '**[Account](#/account)**: your password, sharing, linked phones and API keys.')], 'menu sidebar navigation'),
        pc && s('Closing and quitting', [
          'Closing the Windows window keeps CoffeeTalk running in the tray, near the clock, so your phone and watch can still reach it. Click the tray icon to open the window again.',
          'To stop it completely and free the graphics card, right-click the tray icon and choose **Quit CoffeeTalk**.',
          c.admin && 'To have it ready whenever the computer is on, turn on **Start CoffeeTalk when I sign in to Windows** in [Settings → General](#/settings/general).'], 'exit tray background startup boot'),
      ] },

      { id: 'signin', icon: 'lock', title: 'Signing in', sections: [
        s('The first account', ['The first time CoffeeTalk opens, you make an account on the computer itself. That account is the admin: it can download models, change settings and add other people.'], 'create setup admin'),
        pc && s('Signing in from a phone', ['You don’t need to type a password. On the computer, open [Account → Your phone and watch](#/account/your-phone) and press **Link a phone or watch**, then scan the square with the phone’s camera. See [Phone and watch](help:phone).'], 'link qr code'),
        s('Forgotten password', [
          'There’s no email reset, because CoffeeTalk has no online service. An admin can set a new password for someone in [Settings → Accounts](#/settings/accounts).',
          'If the only admin forgot theirs, run `coffeetalk reset-password NAME` on the computer where CoffeeTalk runs.',
          'Chats are encrypted with your password. After a reset, chats that only you could open may be lost for good, unless you’ve used CoffeeTalk since it was last started.'], 'reset forgot lost locked out'),
        s('Too many tries', ['After 8 wrong passwords in 15 minutes, CoffeeTalk stops accepting tries for 15 minutes. Wait, then try again.'], 'blocked wrong password'),
        s('Two-step sign-in', [
          'If CoffeeTalk asks for a 6-digit code, open the authenticator app you set up and type the code it shows. If you lost that phone, choose **Use a recovery code instead**.',
          'With neither, an admin can reset it in [Settings → Accounts](#/settings/accounts), or run `coffeetalk reset-two-step NAME` on the computer.'], '2fa authenticator code recovery'),
      ] },

      { id: 'chat', icon: 'send', title: 'Chatting', sections: [
        s('Sending and stopping', [
          ul('**Send** with the arrow button, or with Enter on a keyboard. Shift+Enter starts a new line.',
            '**Stop** an answer with the square button, or with Esc. What was written so far is kept. This also works while a model is still loading.',
            '**Type ahead**: a message you send while an answer is being written waits its turn. You can edit or remove it until then.',
            'Answers keep being written if you close the window or switch to another app. Only Stop ends one early.')], 'queue enter cancel'),
        s('Buttons under a message', [
          ul('**Edit and resend** changes a question of yours and asks again.',
            '**Try again** asks the model for a different answer.',
            '**Copy** copies the message.',
            '**Branch from here** starts a new chat with everything up to that point, and leaves this one as it is.'),
          'With a mouse, the buttons show when you point at a message. The numbers under an answer show how long it took to start and how fast it was written.'], 'regenerate retry redo fork tokens speed'),
        s('Opening cards', [
          'The cards on the New chat page are ideas to start with, and different ones show every time CoffeeTalk opens. Press **Other cards** for more.',
          ul('**Customize**, below the cards or in [Settings → Opening cards](#/settings/opening), sets when they change, how many there are, and whether pressing one sends it or puts it in the message box.',
            '**New card** adds your own. You can also reword the included ones, turn any of them off, or a whole topic at once.',
            'The pin keeps a card always in view.'),
          'Your cards are the same on all your devices.'], 'suggestions ideas prompts welcome home screen shuffle'),
        s('Attaching pictures and documents', [
          'Press the picture button by the message box to attach a file, paste one, or drop one onto the message box.',
          ul('**Pictures** need a model that can see. Those are marked 🖼 or “sees pictures”.',
            '**Documents**: PDF, Word (.docx), PowerPoint (.pptx), OpenDocument, text, Markdown, CSV and code.',
            'Scanned PDF pages have no text in them, so they go to models that can see as pictures.',
            'For a long document, give the model a larger **Memory for conversation** in its settings.',
            'A Word document can be [translated whole](help:translate), with its layout kept.',
            pc && 'If the button in the Android app offers only pictures, update the app.'),
          '**On an Android phone**, tap Share in another app and choose CoffeeTalk to put a web page, photos, documents or a [recording](help:recordings) in a new chat, up to 10 files at once. Then write your question and send it. From a page you have to sign in to, only the link is added.',
          pc && 'To make a picture, or change one, see [Making pictures](help:pictures).',
          'To ask about the same documents often, use a [knowledge base](help:knowledge).'], 'attach upload file image photo pdf share web page'),
        s('Finding, naming and deleting chats', [
          ul('Search with the box at the top of the menu. It looks inside messages as well as titles.',
            'Open **⋯ Chat options** in a chat to rename it, pin it, move it to a project, save it as Markdown or JSON, or delete it. You can [bring a saved chat back](help:backup) later.',
            'Deleting a chat can’t be undone.')], 'rename pin export search history remove'),
        s('Chat options', [
          'The **⋯** button at the top of a chat changes how the model replies in that chat only:',
          ul('**Instructions for the AI**: tell it who to be or how to answer.',
            '**Use the model’s usual thinking mode**: slower, but better for hard questions. CoffeeTalk keeps thinking short unless you turn this on.',
            '**Creativity (temperature)**: lower is more focused, higher is more varied.',
            '**Longest reply**, and more sampling settings for fine-tuning.',
            '**Reply format**: ordinary writing, or JSON for use in other programs. Tools are off while replies are held to JSON.'),
          'Leave a box empty to use the model’s own setting.'], 'temperature system prompt reasoning json schema top-p'),
        s('Research reports', [
          'For a question worth more than a quick answer, press the **Research** button (a magnifying glass with lines) by the message box, then ask. CoffeeTalk searches the web, reads up to 16 pages while the model takes notes, looks for what’s still missing, and writes a report.',
          ul('Press a number such as [2] in the report to see what the model noted from that page, and to open it. The pages it cites are also listed at the end.',
            'It takes several minutes, or longer when the model runs on the processor. After 12 minutes of reading, it writes with what it has.',
            'You can close the app meanwhile. **Stop** ends it without a report.',
            'The button is for one question at a time. You can ask about the report afterwards as in any chat, or press **Research** again to look further.'),
          'It works with every chat model, but bigger ones write better reports. They can still misread a page, so check what matters at the source. PDF files and pages that need signing in are left out.',
          'Your question goes to the search engine as a few short searches, and the pages are opened from ' + (pc ? 'the computer that runs CoffeeTalk' : 'this phone') + '. It uses DuckDuckGo, or Wikipedia when that’s busy. If you have the Brave, Exa, Tavily or SearXNG [tool](help:tools) and tools are on, it searches with that instead.'], 'deep research web search internet report sources citations'),
        s('How full a chat is', [
          'The model reads the whole chat again for every reply, so long chats and documents fill its memory. **Chat 34% full** above the message box shows how much is used, in orange from 75% and red from 90%. It shows while the model is loaded and has replied in the chat. Press it for details.',
          'To make room, start a new chat' + (c.admin ? ', or make **Memory for conversation** larger in the model’s settings.' : ', or ask an admin to give the model more memory for conversations.')], 'context window tokens memory limit percent'),
        s('Continue a cut-off answer', [
          'When an answer stops part-way, a line under it says why. Press **Continue** and the model goes on from its last word, in the same message. The button is only on the newest answer.',
          'If the chat has filled the model’s memory completely, make room first, as above.'], 'incomplete truncated finish longest reply limit'),
        s('Temporary chats', ['On the New chat page, press the ghost button. A temporary chat isn’t listed or searchable, and it’s deleted when you leave it, or after six hours. **Keep it** saves it after all.'], 'incognito private ghost'),
        s('What CoffeeTalk remembers', [
          'CoffeeTalk picks up lasting facts from what you write, such as where you live, your hobbies or how you like your answers, and uses them in your other chats. You can also tell it: “Remember that I use metric units.” A line under the answer shows what it remembered or changed.',
          'See, change, add or delete memories under [Assistants → Memory](#/assistants/memory). The switch there turns memory off and keeps the list. Deleting a chat doesn’t delete what was remembered from it.',
          'The model looks for things to remember a few seconds after it answers, and stops if you send another message. Small models sometimes miss things or get them wrong, so look at the list now and then.',
          'Temporary chats, chats you share with someone, and documents you attach are left out. Only you can see your memories, and other apps that use CoffeeTalk’s models don’t get them.',
          pc && 'Scheduled tasks use your memories too, but don’t add any. Research reports don’t use them, so they don’t end up in web searches.'], 'memory remember forget facts personal about me automatic'),
        s('Tables, code, math and diagrams', ['Code has a copy button, and math and diagrams are drawn as pictures. When a model writes a web page, **Preview** runs it safely apart from your chats.'], 'mermaid svg html latex preview'),
        s('Check important answers', ['Models can be wrong and still sound sure. They also don’t know about recent events unless a [tool](help:tools) looks them up. Check anything that matters.'], 'hallucination accuracy mistakes'),
      ] },

      pc && { id: 'pictures', icon: 'brush', title: 'Making pictures', sections: [
        s('Before you start', [
          c.admin ? 'CoffeeTalk needs a picture model, a 5 GB download, one time only. Get it in [Settings → Pictures](#/settings/pictures). It goes on the drive that CoffeeTalk’s data folder is on. Everyone with an account can then make pictures, also from the phone app.'
            : 'If there’s a brush by the message box, you can make pictures. If not, ask an admin to turn it on in Settings → Pictures.',
          'It works on Windows and Linux computers. A graphics card helps a lot: without one, pictures are smaller and each can take many minutes.'], 'setup install download flux stable diffusion image generator'),
        s('Make a picture', [
          ol('Press the brush by the message box.',
            'Choose a shape: square, wide or tall.',
            'Describe the picture and send. Say what’s in it, where it is, the light, and the style, such as a photo, a watercolor or a cartoon.'),
          '**Try again** under a picture makes another one from the same words. **Save** puts it in your downloads.',
          'The brush stays on until you press it again, or open another chat.'], 'create draw image art generate photo save'),
        s('Change a picture', [
          'Press **Change it** under a picture CoffeeTalk made. For one of your own, turn on the brush and attach it. Then say what should be different, such as “make it winter” or “remove the car”, and send.',
          'You can attach up to 4 pictures and say how to put them together. The rest of a picture can change a little too.'], 'edit image photo modify combine'),
        s('Why the chat model stops for a while', ['The picture model and the chat model each need most of the graphics card, so they take turns. A picture waits until answers being written are finished. The chat model loads again with your next question.'], 'unload graphics card memory waiting'),
        s('Pictures and privacy', ['Pictures are made on the computer that runs CoffeeTalk, and are kept in the chat like messages. Pictures can come out wrong, especially hands, text and faces. Ask first before you change a photo of someone else.'], 'private mistakes'),
      ] },

      { id: 'models', icon: 'models', title: 'Models', sections: [
        s('Choosing a model', [
          'Bigger models are more capable but slower, and need more memory. For good speed the whole model should fit on the graphics card.',
          ul('**Fits your graphics card**: runs at full speed.',
            '**Partly on the graphics card**: works, but more slowly.',
            '**Too big for your graphics card**: mostly runs on the processor, which is slow.'),
          'Labels such as “coding”, “sees pictures” and “uses tools” show what each model is good at.'], 'which best size vram gpu fit'),
        s('Getting models', [
          ul('**[Free models](#/models/free)**: a hand-picked list. Start here.',
            '**[Search Hugging Face](#/models/hub)**: thousands more, in the GGUF format. Press **Choose a size**; Q4_K_M is a good balance of size and quality.',
            '**[Bring your own](#/models/import)**: use models you already have from Ollama without downloading them again, or add a .gguf file.'),
          c.admin ? '' : 'Only an admin can add models.'], 'download gguf ollama import quantization'),
        s('Switching and loading', [
          'Press the model’s name at the top of a chat to see your models and what each one needs. Choosing one uses it for the chat, and sending a message loads it. **Load this LLM** loads it straight away.',
          'The green dot marks a model that’s loaded and ready. A large model on a slow disk can take a few minutes to load. It keeps loading if you switch to another app.',
          c.admin && 'A model stays loaded until CoffeeTalk closes. Press **Unload** above the message box or on the [Models](#/models) page to free its memory now, or choose a time under **Unload a model** in [Settings → Engine](#/settings/engine).'], 'load unload memory change select'),
        s('“Not enough free memory”', [
          'Before a model loads, CoffeeTalk estimates how much of the computer’s memory it needs. If too little is free, it warns you, because loading could take many minutes and slow everything down.',
          ul('**Cancel** leaves the model alone. A message you were sending stays in the box.',
            '**Check again** looks once more, after you’ve closed programs you aren’t using.',
            '**Load anyway** loads it all the same.'),
          c.admin ? 'A smaller model helps, and so does a smaller **Memory for conversation** in the model’s settings.' : 'A smaller model helps too.',
          '“Too big for this computer” means it needs more memory than the computer has at all. The numbers are estimates, and don’t count what games use on the graphics card.'], 'warning ram too big computer fit'),
        c.admin && s('Settings for each model', [
          'Press **Settings** beside a model, on the [Models](#/models) page or in the menu at the top of a chat.',
          ul('**Memory for conversation**: how much of a chat the model can remember. More uses more memory.',
            '**Layers on the graphics card**: leave empty for automatic. A lower number helps a model that won’t fit.',
            '**Replies**: instructions, creativity and thinking used in every chat with this model, unless the chat says otherwise.',
            '**Speed and memory** and **Advanced**: for fine-tuning. The automatic choices suit most people.',
            '**Duplicate** makes a second entry with its own settings. It uses the same file, so it takes no extra space.')], 'context window layers kv cache flash attention default instructions'),
        c.admin && pc && s('The engine', ['The engine is llama.cpp, the program that runs the models. It comes with the Windows app. In [Settings → Engine](#/settings/engine) you can update it or switch its type: Vulkan works on almost any card, ROCm is for AMD Radeon and CUDA is for NVIDIA.'], 'llama.cpp vulkan rocm cuda amd nvidia radeon'),
      ] },

      { id: 'assistants', icon: 'bot', title: 'Assistants and projects', sections: [
        s('Assistants', [
          'An assistant is a set of saved instructions, like a Norwegian tutor or a roast coach. Make one under [Assistants](#/assistants), then press **Chat** to start a chat with it.',
          'You can give an assistant its own model and reply settings. **Export** saves one as a file and **Import** adds it elsewhere, including presets from LM Studio.'], 'preset persona custom instructions'),
        s('Projects', [
          'A project keeps related chats together. Every chat in it starts with the project’s instructions and files. Press **New project** in the menu, or the + beside Projects.',
          'To move a chat into a project, open **⋯ Chat options** in the chat and choose it under **Project**.',
          'Every message sends the project’s files to the model, so keep them short. For long documents use a knowledge base instead. Deleting a project keeps its chats.'], 'folder group organize'),
      ] },

      { id: 'knowledge', icon: 'book', title: 'Knowledge bases', sections: [
        s('What they’re for', ['A knowledge base holds your own manuals, notes and papers. With each question, CoffeeTalk finds the passages that fit best and gives them to the model, which cites them in its answer.'], 'rag documents'),
        s('Making and using one', [
          ol('Open [Assistants → Knowledge bases](#/assistants/knowledge) and press **New knowledge base**.',
            'Add files: PDF, Word, PowerPoint, OpenDocument, text, Markdown, CSV or code.',
            'In a chat, press the **book button** by the message box and choose it.',
            'Ask a question. Press a number such as [1] in the answer to read the passage and see which file it came from.'),
          'Scanned pages can’t be searched, because CoffeeTalk can’t read text in pictures there.'], 'add files sources citations'),
        s('Better searching', ['By default it finds passages that use the words in your question. To also find ones that mean the same thing in other words, choose an embedding model under **Search by meaning with** in the knowledge base. EmbeddingGemma, in [Free models](#/models/free), is made for this.'], 'embedding semantic meaning'),
        s('Who can see them', ['Only you. Knowledge bases are encrypted like your chats.'], 'private'),
      ] },

      { id: 'flashcards', icon: 'cards', title: 'Flashcards and quizzes', sections: [
        s('Making them', [
          'CoffeeTalk can write questions from your documents, to help you learn what’s in them.',
          ol('Open [Flashcards](#/study), above your chats, and press **New flashcards**.',
            'Choose a [knowledge base](help:knowledge), or files on this device. Files are kept as a new knowledge base.',
            'Choose how many cards you want, and press **Make them**. You can also say what the questions should be about.'),
          'It takes a few minutes. You can leave the page meanwhile, or start on the cards that are ready. There may be fewer than you asked for, because questions that don’t hold up when checked against the document are left out.'], 'study learn exam school flash cards test create'),
        s('Going over cards', ['**Go over cards** shows a question. Think of the answer, press **Show the answer**, and say whether you knew it. A card you missed comes up again until you know it, and then the next day. One you know comes back after 1 day, then 3, 7, 14, 30, 60 and 120 days. The number beside Flashcards in the menu is how many are waiting.'], 'spaced repetition review missed anki memorize'),
        s('Quizzes', ['**Quiz** asks up to 10 questions with answers to choose from. The ones you get wrong come back when you go over your cards.'], 'multiple choice test score'),
        s('When a card is wrong', ['The model can make mistakes. The book button shows the passage a card is from. Press the pencil to fix a card or the trash can to delete it. You can write your own cards too. Bigger models write better questions.'], 'mistake edit fix incorrect source'),
      ] },
      pc && { id: 'anywhere', icon: 'edit', title: 'Dictating and rewriting in other apps', sections: [
        s('Before you start', [
          c.admin ? 'This works in the CoffeeTalk app for Windows, on the computer itself. Turn it on in [Settings → Dictate and rewrite in other apps](#/settings/dictate). Dictating needs a speech model from [Settings → Voice](#/settings/voice), and rewriting needs a chat model.'
            : 'This works in the CoffeeTalk app for Windows, on the computer itself. An admin turns it on in Settings.',
          'CoffeeTalk has to be running. It’s enough that it’s in the tray, by the clock.'], 'setup turn on windows program shortcut hotkey'),
        s('Dictate in any app', [
          ol('Click where the text should go: an email, a document, a chat.',
            'Hold **Ctrl+Alt+D** and talk. Let go when you’re done.',
            'Your words appear where the cursor is.'),
          'For something longer, press the shortcut quickly instead of holding it. CoffeeTalk listens until you press it again, for up to 5 minutes. **Esc** stops without writing anything.',
          'Say “new paragraph” to start one. That, and leaving out “um”, needs a chat model that’s already loaded.'], 'speech to text talk type voice typing wispr'),
        s('Fix or reword text in any app', [
          ol('Select the text.', 'Press **Ctrl+Alt+R**.', 'Pick **Fix spelling and grammar**, **Friendlier**, **More formal** or **Shorter**, with the mouse, or by pressing F, R, M or S.'),
          'The new text takes the place of the old. **Ctrl+Z** brings the old text back in most programs. Read it before you send it: a small model can get things wrong.',
          'Bold, links and other formatting inside the selection are lost. If no model is loaded, the first time takes as long as loading one.'], 'grammar spelling correct rewrite friendlier formal shorter grammarly'),
        s('If the words don’t appear', [
          ul('**You moved to another window**, or clicked elsewhere while it worked: the text is copied instead. Press Ctrl+V where you want it.',
            '**It was written in the wrong place**: right-click CoffeeTalk’s icon by the clock and choose **Copy what I last dictated**.',
            '**The program runs as administrator**: Windows doesn’t let other programs type there.',
            '**Terminal windows**: dictating works, on one line. Rewriting doesn’t.',
            '**Another program uses the shortcut**, or it types a letter on your keyboard: pick another one in Settings.')], 'not working nothing happens clipboard lost'),
        s('What’s kept', ['Nothing is saved, and nothing leaves this computer. What you last dictated stays in memory until CoffeeTalk closes. The clipboard is used for a moment, and what you had copied is put back.'], 'privacy clipboard history'),
      ] },

      { id: 'recordings', icon: 'wave', title: 'Recordings and meeting notes', sections: [
        s('Turning a recording into notes', ['CoffeeTalk can write down a meeting, a lecture or a voice note, then add a summary, the main points and a to-do list. There’s no limit on minutes.',
          ol('Drop the recording onto the message box, or press the picture button and choose it. On an Android phone you can also tap Share in your recorder app and choose CoffeeTalk.',
            'Press **Write notes**, or **Only the transcript** for just the words.',
            'Keep CoffeeTalk open until it says the whole recording is sent. After that you can close it, and the work goes on.'),
          'You get a new chat with the transcript at the top. Press the recording’s name to open and copy it, or in a web browser or the Windows app to save it as text. Then ask anything about it in the same chat, such as “What did we decide about the budget?”',
          'It needs a speech model, which an admin downloads once in [Settings → Voice](#/settings/voice).'], 'meeting transcript transcribe summary to-do minutes lecture interview audio video voice memo mp3 m4a otter'),
        s('Better transcripts', [
          ul('A larger speech model hears names and quiet voices better, and takes longer.',
            'For other languages than English, choose a speech model that isn’t English only.',
            'Put the phone or microphone near the people talking.'),
          'The transcript doesn’t say who is speaking. Small models can miss a task or get one wrong, so check the to-do list against the transcript. **Try again** writes the notes again, with another model if you pick one first.'], 'accuracy wrong words speaker names'),
        s('Which files work', ['Sound and video files that a web browser can play: MP3, M4A, WAV, AAC, OGG, Opus, FLAC, WebM, MP4 and MOV. MP3, M4A, MP4, MOV, AAC and WAV can be hours long. The other kinds have to be under 45 minutes.',
          'The sound is written down by CoffeeTalk itself, on ' + (pc ? 'the computer that runs it' : 'this phone') + ', and then deleted. Only the text is kept, in your chat.'], 'format length size private video'),
      ] },

      { id: 'translate', icon: 'globe', title: 'Translating documents', sections: [
        s('Translating a Word document', ['CoffeeTalk can translate a whole Word file and give it back looking the same, with its headings, bold words, links, tables, pictures, footnotes and page numbers in place.',
          ol('Attach a Word document (.docx) to a message, and press **Translate** beside its name.',
            'Choose the language. You can also say what to keep in mind, such as “write informally” or a word that should stay as it is.',
            'You get a new chat that shows how far along it is. When it’s done, press **Save** by the new document. The one you started with isn’t changed.'),
          'You can close CoffeeTalk’s page meanwhile. **Stop** gives you the document with the part that was done.'], 'translation language docx deepl spanish french german norwegian file layout'),
        s('Better translations', [
          ul('Larger models translate better, above all into smaller languages. Pick one before you start, or pick one and press **Try again**.',
            'Have someone who knows the language read it before you use it for something important.',
            'A translation is often longer than the original, so check where pages and tables end.')], 'quality wrong accuracy bigger model'),
        s('What it can’t translate', [
          ul('Words inside pictures, charts and diagrams stay as they are.',
            'Old Word files (.doc) and ones locked with a password: open them in Word and save them as .docx without a password.',
            'PDF files: open one in Word, which can turn it into a Word document, and translate that. Its layout may change.'),
          'To ask about what a document says, attach it to a message as usual.'], 'pdf doc password chart picture'),
      ] },

      pc && { id: 'listen', icon: 'headphones', title: 'Listening to documents', sections: [
        s('Hearing a document', ['CoffeeTalk can read a PDF, an article, a report or any text aloud, in a natural voice made on the CoffeeTalk computer.',
          ol('Open [Listen](#/listen), above your chats, and press **Add something**.',
            'Choose a file, or paste a web address or some text, and press **Read it aloud**.',
            'It starts playing after a few seconds, while the rest is still being made.'),
          'In a chat, press the headphones on an attached document or under a reply to hear it. On an Android phone, tap Share on a page or PDF in another app, choose CoffeeTalk, and press the headphones.',
          c.admin ? 'It needs a natural voice, which you download once in [Settings → Voice](#/settings/voice).' : 'It needs a natural voice, which an admin downloads once in Settings → Voice.'], 'read aloud audiobook pdf article web page text to speech tts podcast narrate'),
        s('While you listen', [ul('The player stays at the bottom while you use the rest of CoffeeTalk. It has a speed, a sleep timer, and buttons to go back 15 seconds or forward 30.',
          'Press the name to see the words, with the paragraph being read marked. Press any paragraph to play from there.',
          'CoffeeTalk remembers your place, on every device you’re signed in on.',
          'In the Android app it keeps playing with the screen off, with buttons on the lock screen.')], 'player speed faster sleep timer background lock screen headphones resume'),
        s('Saving a sound file', ['When it’s finished, press **Save as a sound file** for an MP3, which plays in any music app, in the car or without a connection. An hour is about 28 MB. In the Android app it’s saved in Downloads.'], 'mp3 download export offline car'),
        s('What it leaves out', ['Pictures, page numbers, repeated headers, code and long web addresses are skipped. Scanned pages have no text to read, and pages you have to sign in to can’t be opened. For those, save the page as a PDF and add that.'], 'scanned skipped missing'),
      ] },
      { id: 'voice', icon: 'mic', title: 'Talking to CoffeeTalk', sections: [
        s('Before you start', ['CoffeeTalk needs a speech model to understand you. An admin downloads one, once, in [Settings → Voice](#/settings/voice). To speak another language than English, choose one that isn’t English only.'], 'whisper speech recognition setup language'),
        s('Three ways to talk', [
          ul('**Dictate**: press the microphone by the message box and talk. Your words appear in the box for you to check and send.' + (pc ? ' You can also [dictate in other Windows programs](help:anywhere).' : ''),
            '**Voice conversation**: press the wave button. CoffeeTalk answers out loud, then listens again. Tap the circle to interrupt, and say “goodbye” or press ✕ to finish.',
            '**“Hey CoffeeTalk”**: turn it on in [Settings → Voice](#/settings/voice), then just say it. In the Windows app it listens even when the window is closed to the tray. In the Android app it listens while the app is on screen.')], 'microphone dictation wake word hands free'),
        s('If it mishears you', ['Move **Wake word sensitivity** right if “Hey CoffeeTalk” misses you, or left if it wakes by mistake. If words come out wrong, choose a larger speech model.'], 'sensitivity accuracy'),
        s('Voices for replies', [pc ? 'An admin can download natural voices in [Settings → Voice](#/settings/voice). They’re used on the computer, phone and watch. Without one, replies use the voice built into the device.'
          : 'Replies use the phone’s own text-to-speech voice, which you can change in Android’s settings.'], 'piper natural speak aloud text to speech'),
        s('Voice and privacy', ['Speech is turned into text by CoffeeTalk itself, never by an outside service. Before it hears “Hey CoffeeTalk”, nothing you say leaves the device.'], 'recording private'),
        s('Voice commands, Pip and reply modes', [
          ul('**Reply modes**: choose **Out loud**, **Whisper** (quiet voice and a single short sentence), **Headphones only**, or **On screen only** in [Settings → Voice](#/settings/voice) or right inside a voice chat.',
            '**Voice commands** (English or Spanish): say “whisper mode”, “text only”, “speak normally”, “what time is it”, “what day is it”, “new conversation”, “repeat that”, “ask everyone about…”, “compare the answers”, “debate…”, or “goodbye”.',
            '**Custom spoken names**: set optional nicknames for CoffeeTalk, Claude, ChatGPT, or Gemini in [Settings → Voice](#/settings/voice) with clash protection.',
            '**Voice diagnostics**: see which microphone is active, watch the live loudness meter, pause or resume listening, and review the last heard question and routing choice in [Settings → Voice](#/settings/voice).',
            '**Pip companion**: shows live moods while listening, thinking, and speaking. Choose **Keep Pip still** (or tap **Pause Pip**) to reduce motion, or switch back to the classic orb.',
            '**Interrupting with headphones**: turn on **Interrupt replies by voice (headphones only)** in [Settings → Voice](#/settings/voice). It stays off on loudspeakers so playback echo doesn’t drown you out.',
            '**Android background listening**: enable background listening, Bluetooth headset microphone, and the battery-saving silence gate in [Settings → Voice](#/settings/voice), or control listening from the Quick Settings tile and home screen widget.')], 'pip whisper headphones silent barge in interrupt bluetooth tile widget commands alias diagnostics'),
        s('The microphone isn’t available', ['Web browsers allow the microphone only on https addresses, or on the computer that runs CoffeeTalk. Use the Windows or Android app, or connect with an https address from Tailscale or Cloudflare.'], 'browser https permission blocked'),
      ] },

      { id: 'roundtable', icon: 'roundtable', title: 'Roundtable, debates and cloud providers', sections: [
        s('AI Roundtable and answer comparison', [
          'Open [Roundtable](#/roundtable) from the top of the menu or the New chat bar to send one question to several local models, saved assistants, or optional cloud providers at once. Your selected seats are remembered automatically, and answers appear side by side as they finish.',
          'Once at least two answers arrive, tap any assistant under **Comparison** to have it read all the answers and point out differences and contradictions. Assistants can agree and still be wrong, so verify what matters.'], 'roundtable compare multiple models side by side'),
        s('Structured debates', [
          'Switch to the **Structured Debate** tab in [Roundtable](#/roundtable) to pick 2 to 4 participants (assigned sides: in favor, against, a third view, and a skeptical view), 1 to 3 rounds, and a token cap.',
          'CoffeeTalk shows the exact request budget upfront, highlights who speaks next as the debate unfolds, and finishes with a neutral summary.'], 'debate rounds sides neutral summary'),
        s('Optional cloud providers, Private mode and limits', [
          'CoffeeTalk stays local by default. If you want to use your own API keys for Claude, ChatGPT, or Gemini alongside local models, add them in [Settings → Cloud providers & privacy](#/settings/cloud-providers). Keys are encrypted with your account key and never shared.',
          ul('**Private mode** blocks every cloud provider across chats, voice mode, Roundtable, and Debates so nothing leaves your hardware.',
            '**Incognito mode** starts every new chat and voice conversation as a temporary chat that disappears when you leave it.',
            '**Conversation history limit** caps how many prior exchanges are sent to cloud providers (0, 3, 6, or 15 exchanges, up to 24,000 characters) to control API costs.',
            '**Auto-delete saved chats** can optionally prune old unpinned chats after 30, 90, or 365 days while keeping pinned chats safe.',
            '**Conversational styles** let you pick a style preset (or custom instructions) for local CoffeeTalk models as well as each cloud provider.',
            '**Monthly limits** cap cloud questions and estimated spend (using prices you enter yourself) and warn at 80% on the Home screen and in Settings. Local models are always free and never counted.')], 'claude chatgpt gemini api key private mode budget cost routing incognito retention context style persona'),
      ] },

      { id: 'tools', icon: 'tool', title: 'Tools', sections: [
        s('What tools do', ['Tools let a model do more than talk: search the web, read pages, check the weather, do exact math, work with files, or control things like Home Assistant. They work best with models marked “uses tools”.'], 'mcp internet search web'),
        c.admin ? s('Adding tools', [
          ol('Open [Tools](#/tools) and press **Add**.',
            'Search the list and press **Add** on the one you want. Some ask for a key first, with a link to where it’s made.',
            'Start a chat. The wrench by the message box turns tools on or off.'),
          'The same search looks in the MCP Registry, which lists thousands more. Anyone can publish there, so check a tool’s page first. You can also add your own server or paste a config from another app.',
          'A new tool is for admins only until you tick **Everyone with an account can use it**. Think about what it can reach, such as files and accounts, before you share it.',
          c.mobile && 'On a phone, only the built-in tools and tools with a web address work.'], 'mcp server registry install config share')
          : s('Getting tools', ['An admin adds tools and chooses which ones everyone can use. The ones you have are listed under [Tools](#/tools). The wrench by the message box turns them on or off.'], 'mcp server'),
        s('Giving permission', [
          'When a model wants to use a tool, CoffeeTalk shows what it’s asking for and waits:',
          ul('**Allow once**: just this time.',
            '**Always allow**: don’t ask again for this tool. To undo it, press **Forget my “Always allow” choices** on the [Tools](#/tools) page.',
            '**Don’t allow**: the model carries on without it.'),
          'You can answer on any of your devices. In voice conversations and on the watch, only tools that run without asking are used.'], 'approve approval allow ask'),
        c.admin && s('A tool isn’t working', ['Press **Troubleshoot** on the [Tools](#/tools) page. It checks each tool and your model, then says what to do. **Copy the results** is handy when asking for help.'], 'error problem starting doctor'),
      ] },

      pc && { id: 'phone', icon: 'phone', title: 'Phone and watch', sections: [
        s('1. Let the phone reach the computer', [
          'An admin turns on at least one of these in [Settings → Reach this computer from anywhere](#/settings/reach):',
          ul('**Home Wi-Fi**: the simplest. It works while the phone is on the same network. If Windows asks about the firewall, allow private networks.',
            '**Tailscale**: private, and works anywhere. Install the free Tailscale app on the phone too, and sign in with the same Tailscale account.',
            '**Cloudflare Tunnel**: a web address that works anywhere with nothing else to install. Anyone can open its sign-in page, so use strong passwords and [two-step sign-in](help:privacy).')], 'remote access wifi lan tailscale cloudflare vpn away'),
        s('2. Link the phone', [
          ol('Install the CoffeeTalk app on the phone.',
            'On the computer, open [Account → Your phone and watch](#/account/your-phone) and press **Link a phone or watch**.',
            'Scan the square with the phone’s camera. Or, in the app, tap **Link with a code** and type the address and letters shown.'),
          'A code works once and runs out after 10 minutes. Leave the computer on and awake whenever you want to use it from the phone.'], 'qr pair connect android scan'),
        s('One set of chats everywhere', ['Chats are kept on the computer and stay in step on every device. A green dot beside your name in the menu means the live connection is on.'], 'sync live history'),
        s('The phone can’t connect', [
          ul('Check that the computer is on and awake, with CoffeeTalk running. Look for its icon near the clock.',
            'On home Wi-Fi, check that the phone is on the same network. Guest networks often block devices from seeing each other.',
            'Away from home, use Tailscale or Cloudflare. Home Wi-Fi addresses only work at home. With Tailscale, check that it’s turned on in the phone.',
            'If the computer’s address has changed, link the phone again with a new code.',
            'If Windows blocked it, allow CoffeeTalk on private networks in Windows Firewall.')], 'not reachable offline trouble firewall network'),
        s('Galaxy Watch', [
          'Linking a phone sets up a paired watch too. Later, press **⌚ Set up my watch** under [Account](#/account/your-phone) in the phone app.',
          'Tap the circle on the watch and talk, or type a question. Your conversations are there too.',
          'The watch app has to be installed separately the first time. The [full guide](https://github.com/Kabifff/CoffeeTalk#galaxy-watch) has the steps. The F-Droid phone app can’t set up a watch, so sign in on the watch itself.'], 'wear os smartwatch samsung'),
        s('Models on the phone itself', ['The Android app can also run small models with no computer. On its start screen, open **This phone** and tap **Run on this phone**. That has its own account and chats, kept on the phone. From a chat, **Switch device** takes you back to choose the phone or a computer.'], 'offline local'),
        s('Lost a phone?', ['Open [Account → Signed-in devices](#/account/signed-in) on another device and sign the phone out.'], 'stolen sign out device'),
      ] },

      pc && { id: 'tasks', icon: 'clock', title: 'Scheduled tasks', sections: [
        s('Making one', [
          'A scheduled task is something CoffeeTalk does by itself at a set time, like a summary of the weather and news every morning at 7. Each answer is a new chat.',
          ol('Open [Scheduled tasks](#/tasks), above your chats, and press **New task**.',
            'Write what it should do, as you would in a chat. It can’t ask you anything back, so say everything it needs, like the name of your town.',
            'Choose when it runs, and press **Save**.',
            'Press **Run now** to see whether you like the answer.'),
          'New answers are marked in your chats until you open them. You can carry on the chat like any other.'], 'schedule automatic every day morning reminder timer recurring'),
        s('What it needs', [
          ul('**The computer on and awake**, with CoffeeTalk open or in the tray. CoffeeTalk doesn’t wake the computer up.',
            c.admin && 'After a restart, CoffeeTalk has to be started. **Start CoffeeTalk when I sign in to Windows** in [Settings → General](#/settings/general) does that by itself.',
            'You have to stay signed in on the computer, or open CoffeeTalk on any device once after it starts. Your tasks are encrypted, so it can’t read them before that.')], 'sleep off tray restart wake locked'),
        s('When a time is missed', ['It runs once, as soon as it can, however many times were missed. To skip missed times instead, turn that off under **More options**. A task also waits for a chat that’s going on.'], 'late catch up skipped off'),
        s('Tools in scheduled tasks', ['Looking up the weather or the news needs [tools](help:tools). A task only uses tools that run without asking, because you may not be there to allow one. **New task** shows which those are. Pressing **Always allow** on a tool in a chat lets your tasks use it too.'], 'web search weather news permission allow'),
        s('Keeping old answers', ['A task keeps its newest 30 answers and deletes older ones, unless you choose another number under **More options**. Answers you pinned, shared or wrote more in are always kept. Deleting a task keeps its answers.'], 'delete history'),
      ] },

      { id: 'privacy', icon: 'user', title: 'Accounts, sharing and privacy', sections: [
        s('Who can see your chats', [
          'Only you. Chats are encrypted with a key that your password opens, and not even an admin can read them.',
          'Keep your password safe. If it’s lost, an admin can set a new one, but chats that only you could open may be gone.'], 'encryption private admin'),
        s('Sharing chats', [
          ul('**One chat**: press the share button at the top of the chat, then pick people and whether they can add messages.',
            '**All your chats**: tick people under [Account → Share all my chats](#/account/share). They can read every chat, now and later, but not change them.'),
          'You can stop sharing in the same places.'], 'family household collaborate'),
        c.admin && s('Adding people', ['Open [Settings → Accounts](#/settings/accounts) and press **Add account**. Everyone gets their own chats and assistants. You can also set new passwords, make someone an admin and see recent sign-in attempts there.'], 'user family member account create'),
        s('Two-step sign-in', ['This asks for a code from an authenticator app as well as your password. Turn it on in [Account → Two-step sign-in](#/account/two-step), and keep the recovery codes somewhere safe. It’s well worth it if CoffeeTalk can be reached from the internet.'], '2fa security authenticator'),
        s('Signing devices out', ['[Account → Signed-in devices](#/account/signed-in) lists every phone, watch and browser using your account. Press **Sign out** beside any you don’t know. Changing your password signs out the others.'], 'session logout'),
      ] },

      { id: 'look', icon: 'sun', title: 'Looks and language', sections: [
        s('Opening and closing parts of Settings', ['Press a title in [Settings](#/settings) to close that part or open it again. **Open all** and **Close all** are at the top. Each device remembers which parts you closed.'], 'collapse expand fold hide sections'),
        s('Theme and color', ['Choose light, dark or the device’s own setting, pick a dark theme palette (Classic, Cosmic, Coffee Shop, Radio Shack, Minimal, or OLED Black), and choose an accent color in [Settings → Look and feel](#/settings/look).'], 'dark mode appearance palette cosmic oled'),
        s('Language', ['CoffeeTalk’s menus come in English, Español, Français, Norsk and Deutsch. Change it in [Settings → Look and feel](#/settings/look). Models can answer in many more languages: just ask in the one you want.'], 'translate spanish french norwegian german'),
      ] },

      { id: 'backup', icon: 'down', title: 'Backup and import', sections: [
        s('Making a backup', [
          'Open [Settings → Backup and import](#/settings/backup). A backup is one file with your chats, projects, assistants, knowledge bases, flashcards, opening cards and memories.',
          ul(c.admin && pc && '**Back up now** saves it in a folder on the CoffeeTalk computer. Another drive is safest, in case this one breaks.',
            '**Download to this device** saves it on the device you’re using. In the Android app it goes to Downloads.',
            '**Export all chats (.md)** saves all chats (or current search matches from the sidebar) into one plain-text Markdown file. Markdown files aren’t encrypted.'),
          'You can give a backup a **password**. Without one, anyone who gets the file can read your chats. If you forget the password, nobody can open the backup.',
          'Backups are made only when you press the button, and old ones stay until you delete them.'], 'save copy export markdown'),
        s('Bringing a backup back', [
          c.admin && pc ? 'Press **Bring back** beside a saved backup, or **Choose a file…** to pick one. This works on another computer too.' : 'Press **Choose a file…** and pick the backup. This works on another device with CoffeeTalk too.',
          'It only adds what’s missing. The chats you have now aren’t changed or removed.'], 'restore recover move new computer'),
        s('Importing one chat', ['**Choose a file…** also takes a chat saved as JSON or Markdown from **⋯ Chat options**. If you still have that chat but it has changed since, the saved one comes in beside it. Markdown holds only the text, so use JSON to keep pictures.'], 'json markdown restore'),
        s('What isn’t in a backup', ['Scheduled tasks, sound made from your documents, downloaded models, accounts and passwords, who your chats are shared with, tool servers and CoffeeTalk’s settings. Each person backs up their own chats.'], 'missing included'),
      ] },

      c.admin && pc && { id: 'updates', icon: 'refresh', title: 'Updates and folders', sections: [
        s('Updating', [
          'Open [Settings → Updates](#/settings/updates) and press **Check for updates**. Nothing updates by itself unless you turn it on there; you can choose separately whether to check, download and install automatically.',
          'Your chats, accounts and models stay as they are. The Android app has its own Updates card on its start screen, and the F-Droid version is updated by F-Droid.'], 'new version upgrade automatic'),
        s('Where things are kept', [
          c.portable ? 'This is the portable version. It keeps its folder choices in `portable.txt` beside `CoffeeTalk.exe`, so it can run from a USB stick. To move it to another computer, quit CoffeeTalk and copy the whole folder, plus the data folder if you keep that somewhere else.'
            : 'CoffeeTalk has a program folder, a data folder for chats, accounts and models, and one for temporary files.',
          '[Settings → Folders](#/settings/folders) shows them and can move each one. Moving your data copies it and keeps the old copy until you delete it.'], 'data directory location move drive disk space usb'),
        s('Copying everything', ['A [backup](help:backup) holds one person’s chats. To keep everyone’s accounts, chats and settings, quit CoffeeTalk from the tray, then copy the data folder shown in [Settings → Folders](#/settings/folders) to another drive. The `models` folder inside it can be downloaded again.'], 'whole computer database'),
        s('Freeing up space', [
          ul('Delete models you don’t use on the [Models](#/models) page. They’re by far the largest files.',
            'Press **Empty temporary files** in [Settings → Folders](#/settings/folders).')], 'disk full storage delete'),
        !c.portable && s('Uninstalling', ['Uninstalling removes everything CoffeeTalk keeps on the computer, including chats and downloaded models. Copy anything you want to keep first.'], 'remove'),
      ] },

      { id: 'apps', icon: 'key', title: 'Using other apps with CoffeeTalk', sections: [
        s('Make a key', ['Other programs can use your models. Make a key for each one in [Account → API keys](#/account/api-keys). **Models only** is the safe choice for most programs. A key is shown once, so copy it straight away.'], 'api token'),
        s('Connect the program', [
          ul('**OpenAI-style apps**: use CoffeeTalk’s address with `/v1` at the end, such as `http://127.0.0.1:11500/v1`, and your key.',
            '**Ollama-style apps**: use `http://127.0.0.1:11500`. On the same computer they need no key, unless an admin turned that off.',
            '**LM Studio-style apps**: use `http://127.0.0.1:11500/api/v0` and your key.',
            '**Claude Code**: run `coffeetalk launch claude` on the CoffeeTalk computer.'),
          'The [API reference](#/account/api) has the details.'], 'openai ollama lm studio claude code base url endpoint'),
        pc && s('Command line', [
          keys(['coffeetalk models', 'List models'], ['coffeetalk pull NAME', 'Download a model'], ['coffeetalk run NAME', 'Chat in the terminal'],
            ['coffeetalk ps', 'Show loaded models'], ['coffeetalk stop NAME', 'Unload a model'], ['coffeetalk serve', 'Run without a window'])], 'terminal cli commands'),
      ] },

      { id: 'trouble', icon: 'help', title: 'Fixing problems', sections: [
        s('Answers are slow', [
          ul('The first answer waits for the model to load. Later ones start sooner.',
            'Use a model that fits your graphics card, or a smaller one.',
            'Turn off the wrench when you don’t need tools, and leave the thinking mode off in **⋯ Chat options**.',
            pc && 'Close games and other programs that use the graphics card.',
            pc && c.admin && 'Check in [Settings → Engine](#/settings/engine) that your graphics card says **Runs models**.')], 'speed lag performance waiting'),
        s('A model won’t load', [
          ul('It may be too big for the memory you have. Close other programs, or try a smaller one. See [“Not enough free memory”](help:models).',
            c.admin && 'In the model’s settings, make **Memory for conversation** smaller, or lower **Layers on the graphics card**.',
            c.admin && 'Open **Engine output** in the model’s settings to see what went wrong.',
            c.admin && pc && 'Update the engine in [Settings → Engine](#/settings/engine). New models often need a new engine.',
            'If loading makes no progress for five minutes, CoffeeTalk stops it and shows what the engine said.')], 'error crash stuck memory failed'),
        s('The model forgets or stops partway', [
          'Press **Continue** under the answer to go on with it. The line beside it says why it stopped.',
          ul('**It reached the longest reply**: empty **Longest reply** in **⋯ Chat options**' + (c.admin ? ', and check it in the model’s settings.' : '.'),
            '**The chat has filled the model’s memory**: start a new chat' + (c.admin ? ', or make **Memory for conversation** larger in the model’s settings.' : '.'))], 'cut off truncated context limit incomplete full'),
        s('The answers are poor', ['Ask more exactly, and say what form you want the answer in. Try a larger model, or turn on **Use the model’s usual thinking mode** in **⋯ Chat options** for hard questions.'], 'wrong bad quality'),
        s('It says a picture can’t be read', ['Choose a model that can see pictures, marked 🖼.'], 'image vision'),
        s('A download stopped', ['Press **Try again** beside it on the [Models](#/models) page. Check that the drive has room and that the internet works. Some models on Hugging Face need you to accept a license there first, and then a Hugging Face token in [Settings → General](#/settings/general).'], 'failed paused resume token gated'),
        s('Tools, voice or a phone not working', [pc ? 'See [Tools](help:tools), [Talking to CoffeeTalk](help:voice) or [Phone and watch](help:phone).' : 'See [Tools](help:tools) or [Talking to CoffeeTalk](help:voice).'], 'microphone connect'),
        pc && s('“Windows protected your PC”', ['CoffeeTalk isn’t code-signed yet, so Windows may warn about it. If you got it from CoffeeTalk’s own Releases page, choose **More info → Run anyway**.'], 'smartscreen unknown publisher install'),
        s('“Can’t reach CoffeeTalk”', [pc ? 'CoffeeTalk isn’t running, or the computer is asleep or off the network. Start CoffeeTalk on the computer, then press **Try again**.' : 'Go back to the app’s start screen and start CoffeeTalk on this phone again.'], 'connection lost offline'),
        s('Report a problem', ['Open [Settings → Crash and bug reports](#/settings/crash) and press **Report a bug**. You see exactly what will be sent before it goes. Reports never include your chats.'], 'bug crash feedback contact support'),
      ] },

      { id: 'keys', icon: 'edit', title: 'Keyboard shortcuts', sections: [
        s('Anywhere', [keys(['F1', 'Open or close Help'], ['Ctrl+Shift+O', 'New chat'], ['Ctrl+K', 'Search chats'], ['Esc', 'Close a window, or stop the answer being written'])], 'hotkey'),
        s('In a chat', [keys(['Enter', 'Send'], ['Shift+Enter', 'New line'], ['Ctrl+Shift+C', 'Copy the last answer'])], 'hotkey'),
        s('With the mouse', ['In the Windows app, right-click for Cut, Copy, Paste and Select all. Shift + right-click shows the built-in menu, which has spelling suggestions.'], 'right-click spelling'),
      ] },

      { id: 'about', icon: 'file', title: 'About CoffeeTalk', sections: [
        s('Free and open source', [
          'CoffeeTalk is named for a chat over coffee. It runs free local AI models, speech recognition, natural voices, document chat, MCP tools and encrypted household accounts on hardware you own, with no ads, no subscriptions, no telemetry and no usage limits.',
          'It also includes [AI Roundtable and Structured Debates](#/roundtable), hands-free voice with the Pip companion (English and Spanish commands, reply modes and live diagnostics), dark theme palettes, and optional bring-your-own-key Claude, ChatGPT and Gemini providers protected by Private mode, context limits and monthly spending caps.',
          'Anyone may use, study, change and share CoffeeTalk under the GNU AGPL-3.0 license.'], 'license cost price version roundtable debate cloud pip'),
        s('More help', [
          ul('[Full guide](https://github.com/Kabifff/CoffeeTalk#readme)',
            '[What’s new in each version](https://github.com/Kabifff/CoffeeTalk/releases)',
            '[Questions and problems on GitHub](https://github.com/Kabifff/CoffeeTalk/issues)')], 'website github readme changelog'),
      ] },
    ];
    return list.filter(Boolean).map((t) => ({ ...t, sections: t.sections.filter(Boolean) }));
  }

  // The topic that fits the page someone is on when they ask for help.
  function topicFor(hash, signedIn) {
    if (!signedIn) return 'signin';
    const pages = [['#/c/', 'chat'], ['#/p/', 'assistants'], ['#/models', 'models'], ['#/assistants/knowledge', 'knowledge'], ['#/assistants/memory', 'chat'], ['#/assistants', 'assistants'], ['#/tools', 'tools'], ['#/tasks', 'tasks'], ['#/study', 'flashcards'], ['#/listen', 'listen'], ['#/roundtable', 'roundtable'],
      ['#/settings/voice', 'voice'], ['#/settings/cloud-providers', 'roundtable'], ['#/settings/updates', 'updates'], ['#/settings/folders', 'updates'], ['#/settings/backup', 'backup'], ['#/settings/pictures', 'pictures'], ['#/settings/dictate', 'anywhere'], ['#/settings/opening', 'chat'], ['#/settings/memory', 'chat'], ['#/settings/reach', 'phone'], ['#/settings', 'look'],
      ['#/account/api', 'apps'], ['#/account/your-phone', 'phone'], ['#/account', 'privacy']];
    const hit = pages.find(([p]) => (hash || '').startsWith(p));
    return hit ? hit[1] : 'start';
  }

  // All the words in a section, for searching.
  function sectionText(sec) {
    const words = (b) => (typeof b === 'string' ? b : [].concat(b.ul || [], b.ol || [], (b.keys || []).flat()).join(' '));
    return [sec.title, sec.words, ...sec.body.map(words)].join(' ').replace(/\]\([^)]*\)/g, '').replace(/[*`[]/g, '');
  }
  // Sections that have every word typed, the ones with it in their title first.
  function search(list, query, translate = (x) => x) {
    const want = query.toLowerCase().split(/\s+/).filter(Boolean);
    if (!want.length) return [];
    const hits = [], inTopic = [];
    for (const t of list) {
      for (const sec of t.sections) {
        const title = (sec.title + ' ' + translate(sec.title) + ' ' + sec.words).toLowerCase();
        const text = (sectionText(sec) + ' ' + translate(sec.title)).toLowerCase();
        const topic = (t.title + ' ' + translate(t.title)).toLowerCase();
        if (want.every((w) => text.includes(w))) hits.push({ topic: t, section: sec, score: want.filter((w) => title.includes(w)).length });
        else if (want.every((w) => (text + ' ' + topic).includes(w))) inTopic.push({ topic: t, section: sec, score: 0 });
      }
    }
    // Only when nothing says it all by itself, sections whose topic's name fills in the rest.
    return hits.length ? hits.sort((a, b) => b.score - a.score) : inTopic;
  }

  const api = { topics, topicFor, search };
  if (typeof module !== 'undefined') module.exports = api; else window.KPHelp = api;
})();
