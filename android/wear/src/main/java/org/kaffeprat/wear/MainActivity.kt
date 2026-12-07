// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.Manifest
import android.app.RemoteInput
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.os.VibrationEffect
import android.os.Vibrator
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.lifecycleScope
import androidx.wear.input.RemoteInputIntentHelper
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.kaffeprat.reports.Reports
import org.kaffeprat.wear.Saved.listenOnOpen
import org.kaffeprat.wear.Saved.speakAnswers

/**
 * The watch app. It opens on its home screen: talk or type a question, your conversations (the same
 * ones as on the phone and computer), and settings. The tile, and "Listen when opened", go straight
 * to listening.
 */
class MainActivity : ComponentActivity() {
    private var ui by mutableStateOf<Ui>(Ui.Ready())
    private var level by mutableFloatStateOf(0f)
    private var server by mutableStateOf<Server?>(null)
    private var speakOn by mutableStateOf(true)
    private var home by mutableStateOf(Home())

    private val recorder = Recorder()
    private lateinit var speaker: Speaker
    private var job: Job? = null // asking: listening, thinking, talking
    private var listJob: Job? = null
    private var chatJob: Job? = null
    private var pollJob: Job? = null
    private var chatId = "" // the conversation the last question went to
    private var chatTitle = ""
    private var lastAnswerAt = 0L
    private var lastAnswer: Ui.Answer? = null
    private var userStopped = false
    private var listLoadedAt = 0L
    private var started = false
    private var retry: () -> Unit = { ask() }
    private var micFor: String? = null
    private var typingFor: String? = null

    private val askMic = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) ask(micFor) else ui = Ui.Problem("Kaffeprat needs the microphone to hear your question. You can type instead.")
    }

    // The watch's own keyboard, handwriting or dictation.
    private val keyboard = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val text = r.data?.let { RemoteInput.getResultsFromIntent(it)?.getCharSequence(TYPED) }?.toString()?.trim().orEmpty()
        val target = typingFor
        typingFor = null
        if (text.isNotEmpty() && target != null) send(text, target)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        speaker = Speaker(this)
        speakOn = speakAnswers
        home = Home(
            listenOnOpen = listenOnOpen,
            version = runCatching { packageManager.getPackageInfo(packageName, 0).versionName }.getOrNull() ?: "",
            update = Saved.watchUpdate(this),
        )
        refreshServers()
        val actions = WatchActions(
            tapOrb = ::tapOrb,
            type = ::typeHere,
            nextServer = ::nextServer,
            retry = { retry() },
            home = ::goHome,
            stopSpeaking = { userStopped = true; speaker.stop() },
            toggleVoice = {
                speakOn = !speakOn
                speakAnswers = speakOn
                if (!speakOn) { userStopped = true; speaker.stop() }
            },
            toggleListenOnOpen = {
                listenOnOpen = !listenOnOpen
                home = home.copy(listenOnOpen = listenOnOpen)
            },
            openChat = ::openChat,
            openCurrent = { if (chatId.isNotEmpty()) openChat(ChatInfo(chatId, chatTitle.ifEmpty { "Conversation" })) else goHome() },
            reload = ::reload,
            sendCrash = ::sendCrashReports,
            skipCrash = {
                Reports.discardAll(this)
                ui = if (server == null) Ui.NeedsPhone else Ui.Ready()
            },
        )
        val crashes = Reports.pending(this).size
        val askFirst = savedInstanceState == null && crashes > 0 && Reports.mode(this) == Reports.ASK
        if (askFirst) ui = Ui.CrashAsk(crashes)
        setContent { WatchApp(ui, level, server, speakOn, actions, home) }
        val listen = wantsListening(intent)
        lifecycleScope.launch {
            if (runCatching { ConfigListener.sync(this@MainActivity) }.getOrDefault(false)) refreshServers()
            if (savedInstanceState == null && !askFirst && listen) ask() else loadChats()
        }
    }

    /** From the tile (or with "Listen when opened" on), opening the app starts listening. */
    private fun wantsListening(i: Intent?) = i?.getBooleanExtra(EXTRA_LISTEN, false) == true || listenOnOpen

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        refreshServers()
        if (ui is Ui.CrashAsk) return
        if (wantsListening(intent) && job?.isActive != true) ask() else if (ui is Ui.Ready) loadChats()
    }

    override fun onStart() {
        super.onStart()
        started = true
        when (val u = ui) {
            is Ui.Ready -> if (System.currentTimeMillis() - listLoadedAt > 20_000) loadChats()
            is Ui.Chat -> loadChat(u.info, quiet = true)
            else -> {}
        }
    }

    override fun onStop() {
        super.onStop()
        started = false
        pollJob?.cancel()
        // Covering the screen or leaving the app stops listening and talking, but an answer on its way still arrives.
        if (ui is Ui.Listening || (ui as? Ui.Answer)?.speaking == true) {
            userStopped = true
            recorder.finish()
            speaker.stop()
            if (ui is Ui.Listening) job?.cancel()
        }
    }

    override fun onDestroy() {
        job?.cancel()
        speaker.shutdown()
        super.onDestroy()
    }

    private fun sendCrashReports(always: Boolean) {
        if (always) Reports.setMode(this, Reports.AUTO)
        ui = Ui.CrashAsk(Reports.pending(this).size, sending = true)
        lifecycleScope.launch {
            val ok = withContext(Dispatchers.IO) {
                Reports.pending(this@MainActivity).map { Reports.sendPending(this@MainActivity, it.optString("id")) }.all { it }
            }
            ui = when {
                server == null -> Ui.NeedsPhone
                ok -> Ui.Ready("Thanks! Report sent.")
                else -> Ui.Ready("Couldn't send it now. I'll ask again later.")
            }
            loadChats()
        }
    }

    private fun refreshServers() {
        server = Saved.current(this)
        home = home.copy(computers = Saved.servers(this).size, update = Saved.watchUpdate(this))
        if (ui is Ui.CrashAsk) return
        if (server == null) ui = Ui.NeedsPhone
        else if (ui is Ui.NeedsPhone) {
            ui = Ui.Ready()
            loadChats(force = true)
        }
    }

    private fun nextServer() {
        val all = Saved.servers(this)
        if (all.size < 2) return
        val i = all.indexOfFirst { it.url == server?.url }
        val next = all[(i + 1) % all.size]
        Saved.select(this, next)
        server = next
        chatId = ""
        home = home.copy(chats = emptyList(), problem = "")
        loadChats(force = true)
    }

    // --- the home screen's list, and conversations ---

    private fun reload() {
        when (val u = ui) {
            is Ui.NeedsPhone -> lifecycleScope.launch {
                runCatching { ConfigListener.sync(this@MainActivity) }
                refreshServers()
            }
            is Ui.Chat -> loadChat(u.info)
            else -> loadChats(force = true)
        }
    }

    /** Loads your conversations from the computer (the same list as on the phone and computer). */
    private fun loadChats(force: Boolean = false) {
        val s = server ?: return
        if (listJob?.isActive == true && !force) return
        listJob?.cancel()
        home = home.copy(loading = true)
        listJob = lifecycleScope.launch {
            try {
                val list = Asker.chats(this@MainActivity, s)
                if (s != server) return@launch
                home = home.copy(chats = list, loading = false, problem = "")
                listLoadedAt = System.currentTimeMillis()
                // While Kaffeprat is answering somewhere, keep the list up to date.
                if (list.any { it.live }) lifecycleScope.launch {
                    delay(4000)
                    if (started && ui is Ui.Ready) loadChats()
                }
            } catch (e: CancellationException) {
                throw e // whoever stopped it is loading again
            } catch (e: Exception) {
                home = home.copy(loading = false, problem = e.message ?: "Couldn't load your conversations.")
            }
        }
    }

    private fun openChat(c: ChatInfo) {
        stopAsking()
        ui = Ui.Chat(c)
        loadChat(c)
    }

    /** Loads one conversation; while an answer is being written in it, keeps it up to date. */
    private fun loadChat(c: ChatInfo, quiet: Boolean = false) {
        val s = server ?: return
        chatJob?.cancel()
        pollJob?.cancel()
        retry = { loadChat(c) }
        chatJob = lifecycleScope.launch {
            try {
                val conv = Asker.conversation(this@MainActivity, s, c.id)
                val cur = ui as? Ui.Chat ?: return@launch
                if (cur.info.id != c.id) return@launch
                ui = Ui.Chat(cur.info.copy(title = conv.chat.title), conv)
                if (conv.writing != null && started) pollJob = lifecycleScope.launch {
                    delay(2500)
                    if ((ui as? Ui.Chat)?.info?.id == c.id) loadChat(c, quiet = true)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                val cur = ui as? Ui.Chat ?: return@launch
                if (cur.info.id == c.id && !quiet) ui = cur.copy(problem = e.message ?: "Couldn't load it.")
            }
        }
    }

    /** Back to the home screen (swipe, the back button, or "Home"). */
    private fun goHome() {
        stopAsking()
        chatJob?.cancel()
        pollJob?.cancel()
        ui = Ui.Ready()
        loadChats(force = System.currentTimeMillis() - listLoadedAt > 5_000)
    }

    /** Stops listening and talking. An answer being written still arrives on the phone and computer. */
    private fun stopAsking() {
        if (ui is Ui.Thinking) return
        userStopped = true
        recorder.finish()
        speaker.stop()
        job?.cancel()
    }

    // --- asking ---

    private fun buzz() {
        runCatching { getSystemService(Vibrator::class.java)?.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_TICK)) }
    }

    private fun keepScreenOn(on: Boolean) {
        if (on) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
    }

    /**
     * Listens for a question, sends it, reads the answer aloud, then listens briefly for a follow-up.
     * [target]: a conversation to carry on, "" for a new one, or null for the last one if it was
     * less than five minutes ago.
     */
    private fun ask(target: String? = null) {
        if (job?.isActive == true) return
        val s = server ?: run { ui = Ui.NeedsPhone; return }
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            micFor = target
            askMic.launch(Manifest.permission.RECORD_AUDIO)
            return
        }
        speaker.stop()
        chatJob?.cancel()
        pollJob?.cancel()
        userStopped = false
        retry = { ask(target) }
        val from = ui
        if (target != null) chatId = target
        else if (System.currentTimeMillis() - lastAnswerAt > 5 * 60_000) chatId = ""
        job = lifecycleScope.launch {
            keepScreenOn(true)
            var followUp = false
            try {
                while (true) {
                    ui = Ui.Listening(followUp)
                    buzz()
                    val wav = recorder.record(waitSeconds = if (followUp) 5.0 else 8.0) { level = it }
                    if (wav == null) {
                        ui = when {
                            followUp -> lastAnswer ?: Ui.Ready()
                            from is Ui.Chat -> from
                            else -> Ui.Ready("I didn't hear anything.")
                        }
                        return@launch
                    }
                    buzz()
                    ui = Ui.Thinking(false)
                    val r = Asker.ask(this@MainActivity, s, chatId, wav) { viaPhone -> ui = Ui.Thinking(viaPhone) }
                    if (r.question.isBlank()) {
                        ui = Ui.Ready("I didn't catch that. Tap and try again.")
                        return@launch
                    }
                    answered(r)
                    if (userStopped || !speakOn || isGoodbye(r.question)) return@launch
                    followUp = true
                }
            } catch (e: CancellationException) {
                if (ui is Ui.Listening) ui = lastAnswer ?: Ui.Ready()
                throw e
            } catch (e: Exception) {
                ui = Ui.Problem(e.message ?: "Something went wrong.")
            } finally {
                level = 0f
                keepScreenOn(false)
            }
        }
    }

    /** Opens the keyboard; what you type goes to [target] (a conversation, or "" for a new one). */
    private fun type(target: String) {
        if (ui is Ui.Thinking) return
        if (server == null) { ui = Ui.NeedsPhone; return }
        stopAsking()
        typingFor = target
        val i = RemoteInputIntentHelper.createActionRemoteInputIntent()
        RemoteInputIntentHelper.putRemoteInputsExtra(i, listOf(RemoteInput.Builder(TYPED).setLabel("Ask Kaffeprat").build()))
        RemoteInputIntentHelper.putTitleExtra(i, "Ask Kaffeprat")
        try {
            keyboard.launch(i)
        } catch (e: Exception) {
            typingFor = null
            ui = Ui.Problem("This watch has no keyboard to type with. Tap the circle and talk instead.")
        }
    }

    private fun typeHere() = when (val u = ui) {
        is Ui.Chat -> type(u.info.id)
        is Ui.Answer -> type(chatId)
        else -> type("")
    }

    /** Sends a typed question and shows (and, with "Speak answers" on, says) the answer. */
    private fun send(text: String, target: String) {
        if (job?.isActive == true) return
        val s = server ?: run { ui = Ui.NeedsPhone; return }
        chatJob?.cancel()
        pollJob?.cancel()
        userStopped = false
        retry = { send(text, target) }
        chatId = target
        job = lifecycleScope.launch {
            keepScreenOn(true)
            try {
                ui = Ui.Thinking(false, text)
                val r = Asker.ask(this@MainActivity, s, chatId, null, text) { viaPhone -> ui = Ui.Thinking(viaPhone, text) }
                answered(r)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                ui = Ui.Problem(e.message ?: "Something went wrong.")
            } finally {
                keepScreenOn(false)
            }
        }
    }

    private suspend fun answered(r: Reply) {
        chatId = r.chatId
        chatTitle = r.title
        lastAnswerAt = System.currentTimeMillis()
        listLoadedAt = 0 // the list has changed
        val shown = Ui.Answer(r.question, r.answer, speaking = false)
        lastAnswer = shown
        if (speakOn && r.answer.isNotBlank() && !userStopped) {
            ui = shown.copy(speaking = true)
            speaker.speak(r.answer)
        }
        ui = shown
    }

    private fun isGoodbye(q: String): Boolean {
        val t = q.lowercase().replace(Regex("[^a-zæøå ]"), " ").replace(Regex("\\s+"), " ").trim()
        return listOf("goodbye", "bye", "that's all", "thats all", "that is all", "thank you that's all", "stop", "never mind",
            "nevermind", "ha det", "takk det var alt", "adios", "nothing").any { t == it || t.endsWith(" $it") || t.startsWith("$it ") }
    }

    private fun tapOrb() {
        when (val u = ui) {
            is Ui.CrashAsk, is Ui.Thinking -> {}
            is Ui.Listening -> recorder.finish()
            is Ui.Answer -> if (u.speaking) { userStopped = true; speaker.stop() } else ask(chatId)
            is Ui.Chat -> ask(u.info.id)
            is Ui.Ready -> ask("") // a new conversation; carry on an old one from its own screen
            else -> ask()
        }
    }

    companion object {
        const val EXTRA_LISTEN = "org.kaffeprat.wear.LISTEN"
        private const val TYPED = "question"
    }
}
