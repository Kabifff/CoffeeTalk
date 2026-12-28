// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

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
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.coffeetalk.reports.Reports
import org.coffeetalk.wear.Saved.speakAnswers

/**
 * The watch app. It always opens on its home screen: tap the circle to talk, or type a question;
 * your conversations (the same ones as on the phone and computer), and settings. It only listens
 * when you tap. Not signed in yet: sign in with the phone, or on the watch with a link code.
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
    private var signInAddress = ""
    private var signInJob: Job? = null

    private val askMic = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) ask(micFor) else ui = Ui.Problem("CoffeeTalk needs the microphone to hear your question. You can type instead.")
    }

    // The watch's own keyboard, handwriting or dictation.
    private val keyboard = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val text = r.data?.let { RemoteInput.getResultsFromIntent(it)?.getCharSequence(TYPED) }?.toString()?.trim().orEmpty()
        val target = typingFor
        typingFor = null
        if (text.isNotEmpty() && target != null) send(text, target)
    }

    // Signing in on the watch: first the computer's address, then the link code.
    private val addressInput = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val typed = r.data?.let { RemoteInput.getResultsFromIntent(it)?.getCharSequence(ADDRESS) }?.toString().orEmpty()
        if (typed.isBlank()) return@registerForActivityResult
        val addr = SignIn.address(typed)
        if (addr == null) {
            ui = signInScreen(problem = "\"$typed\" isn't an address. Try something like 192.168.1.20.")
            return@registerForActivityResult
        }
        signInAddress = addr
        askFor(codeInput, CODE, "Link code", "Link code from the computer")
    }
    private val codeInput = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val typed = r.data?.let { RemoteInput.getResultsFromIntent(it)?.getCharSequence(CODE) }?.toString().orEmpty()
        val code = SignIn.code(typed)
        if (code.isNotEmpty() && signInAddress.isNotEmpty()) signInWithCode(signInAddress, code)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        speaker = Speaker(this)
        // The computer's natural voice, when it has one and the watch reaches it by itself.
        speaker.natural = { text -> server?.let { Asker.speech(this, it, text) } }
        speakOn = speakAnswers
        home = Home(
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
            signInWithPhone = ::signInWithPhone,
            signInOnWatch = ::signInOnWatch,
            addComputer = { stopAsking(); ui = signInScreen() },
            openChat = ::openChat,
            openCurrent = { if (chatId.isNotEmpty()) openChat(ChatInfo(chatId, chatTitle.ifEmpty { "Conversation" })) else goHome() },
            reload = ::reload,
            sendCrash = ::sendCrashReports,
            skipCrash = {
                Reports.discardAll(this)
                ui = if (server == null) signInScreen() else Ui.Ready()
            },
            updateWatch = ::updateWatch,
        )
        WatchUpdate.listener = { runOnUiThread { home = home.copy(updateStatus = WatchUpdate.status) } }
        home = home.copy(updateStatus = WatchUpdate.status)
        val crashes = Reports.pending(this).size
        val askFirst = savedInstanceState == null && crashes > 0 && Reports.mode(this) == Reports.ASK
        if (askFirst) ui = Ui.CrashAsk(crashes)
        setContent { WatchApp(ui, level, server, speakOn, actions, home) }
        // Opening the app never starts listening by itself: that's what the circle is for.
        lifecycleScope.launch {
            if (runCatching { ConfigListener.sync(this@MainActivity) }.getOrDefault(false)) refreshServers()
            loadChats()
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        refreshServers()
        if (ui is Ui.Ready) loadChats()
    }

    override fun onStart() {
        super.onStart()
        started = true
        when (val u = ui) {
            is Ui.Ready -> if (System.currentTimeMillis() - listLoadedAt > 20_000) loadChats()
            is Ui.Chat -> loadChat(u.info, quiet = true)
            // Leaving the app stops listening, so coming back never opens on the microphone.
            is Ui.Listening -> goHome()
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
        WatchUpdate.listener = null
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
                server == null -> signInScreen()
                ok -> Ui.Ready("Thanks! Report sent.")
                else -> Ui.Ready("Couldn't send it now. I'll ask again later.")
            }
            loadChats()
        }
    }

    /** Gets the newest watch app from the phone and installs it (after a tap to confirm). */
    private fun updateWatch() {
        if (!WatchUpdate.canInstall(this)) return
        home = home.copy(updating = true)
        lifecycleScope.launch {
            try {
                WatchUpdate.fromPhone(this@MainActivity)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                WatchUpdate.setStatus(e.message ?: "The update didn't work.")
            } finally {
                home = home.copy(updating = false)
            }
        }
    }

    private fun refreshServers() {
        server = Saved.current(this)
        home = home.copy(computers = Saved.servers(this).size, update = Saved.watchUpdate(this))
        if (ui is Ui.CrashAsk) return
        if (server == null) {
            if (ui !is Ui.SignIn) ui = signInScreen()
        } else if (ui is Ui.SignIn && (ui as Ui.SignIn).let { !it.canCancel && it.busy.isEmpty() }) {
            ui = Ui.Ready()
            loadChats(force = true)
        }
    }

    // --- signing in ---

    /** The sign-in screen; with a computer already set up it can be closed again. */
    private fun signInScreen(busy: String = "", problem: String = "") =
        Ui.SignIn(busy, problem, canCancel = Saved.current(this) != null)

    /** Asks the phone to send its sign-in for every computer it's connected to. */
    private fun signInWithPhone() {
        if (signInJob?.isActive == true) return
        signInJob = lifecycleScope.launch {
            ui = signInScreen(busy = "Asking your phone…")
            try {
                val before = Saved.servers(this@MainActivity).map { it.url to it.token }
                SignIn.fromPhone(this@MainActivity)
                // The phone sends the computers over the usual way; wait for them to arrive.
                ui = signInScreen(busy = "Getting the sign-in from your phone…")
                var got = false
                for (i in 0 until 20) {
                    runCatching { ConfigListener.sync(this@MainActivity) }
                    val now = Saved.servers(this@MainActivity).map { it.url to it.token }
                    if (now.isNotEmpty() && now != before) { got = true; break }
                    delay(1000)
                }
                if (!got) throw java.io.IOException("Your phone sent it, but it hasn't arrived yet. Try again in a moment.")
                signedIn()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                ui = signInScreen(problem = e.message ?: "Couldn't sign in with your phone.")
            }
        }
    }

    /** Signs in on the watch: asks for the computer's address, then for a link code. */
    private fun signInOnWatch() {
        if (signInJob?.isActive == true) return
        val known = Saved.servers(this).map { it.url.removePrefix("http://").trimEnd('/') }
        askFor(addressInput, ADDRESS, "Computer address", "Computer address, like 192.168.1.20", known)
    }

    private fun signInWithCode(address: String, code: String) {
        if (signInJob?.isActive == true) return
        signInJob = lifecycleScope.launch {
            ui = signInScreen(busy = "Signing in to ${runCatching { java.net.URL(address).host }.getOrDefault(address)}…")
            try {
                val s = SignIn.withCode(address, code)
                Saved.addOwn(this@MainActivity, s)
                signedIn()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                ui = signInScreen(problem = e.message ?: "Couldn't sign in.")
            }
        }
    }

    private fun signedIn() {
        server = Saved.current(this)
        home = home.copy(computers = Saved.servers(this).size, chats = emptyList(), problem = "")
        chatId = ""
        ui = Ui.Ready("Signed in${server?.let { " to " + it.name } ?: ""}. Tap to talk.")
        loadChats(force = true)
    }

    /** Opens the watch's keyboard (or handwriting, or dictation) for one line of text. */
    private fun askFor(
        launcher: androidx.activity.result.ActivityResultLauncher<Intent>,
        key: String, title: String, label: String, choices: List<String> = emptyList(),
    ) {
        val i = RemoteInputIntentHelper.createActionRemoteInputIntent()
        val input = RemoteInput.Builder(key).setLabel(label)
        if (choices.isNotEmpty()) input.setChoices(choices.toTypedArray())
        RemoteInputIntentHelper.putRemoteInputsExtra(i, listOf(input.build()))
        RemoteInputIntentHelper.putTitleExtra(i, title)
        try {
            launcher.launch(i)
        } catch (e: Exception) {
            ui = signInScreen(problem = "This watch has no keyboard. Sign in with your phone instead.")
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
            is Ui.SignIn -> lifecycleScope.launch {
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
                // While CoffeeTalk is answering somewhere, keep the list up to date.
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

    /** Back to the home screen (swipe, the back button, or "Home"), from anywhere, even while listening or thinking. */
    private fun goHome() {
        val wasAsking = job?.isActive == true
        stopAsking()
        chatJob?.cancel()
        pollJob?.cancel()
        ui = Ui.Ready()
        // A question you just left is still being answered on the computer: show it in the list.
        loadChats(force = wasAsking || System.currentTimeMillis() - listLoadedAt > 5_000)
    }

    /**
     * Stops listening, waiting and talking. An answer being written still finishes on the computer
     * and shows up in your conversations (and on the phone).
     */
    private fun stopAsking() {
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
        val s = server ?: run { ui = signInScreen(); return }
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
                if (current() && ui is Ui.Listening) ui = lastAnswer ?: Ui.Ready()
                throw e
            } catch (e: Exception) {
                ui = Ui.Problem(e.message ?: "Something went wrong.")
            } finally {
                if (current()) {
                    level = 0f
                    keepScreenOn(false)
                }
            }
        }
    }

    /**
     * Whether the question this coroutine is asking is still the latest one. One you left can take a
     * moment to wind down (a slow connection), and mustn't change the screen of the next one.
     */
    private suspend fun current() = job === currentCoroutineContext().job

    /** Opens the keyboard; what you type goes to [target] (a conversation, or "" for a new one). */
    private fun type(target: String) {
        if (ui is Ui.Thinking) return
        if (server == null) { ui = signInScreen(); return }
        stopAsking()
        typingFor = target
        val i = RemoteInputIntentHelper.createActionRemoteInputIntent()
        RemoteInputIntentHelper.putRemoteInputsExtra(i, listOf(RemoteInput.Builder(TYPED).setLabel("Ask CoffeeTalk").build()))
        RemoteInputIntentHelper.putTitleExtra(i, "Ask CoffeeTalk")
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
        val s = server ?: run { ui = signInScreen(); return }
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
                if (current()) keepScreenOn(false)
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
            is Ui.CrashAsk, is Ui.Thinking, is Ui.SignIn -> {}
            is Ui.Listening -> recorder.finish()
            is Ui.Answer -> if (u.speaking) { userStopped = true; speaker.stop() } else ask(chatId)
            is Ui.Chat -> ask(u.info.id)
            is Ui.Ready -> ask("") // a new conversation; carry on an old one from its own screen
            else -> ask()
        }
    }

    companion object {
        private const val TYPED = "question"
        private const val ADDRESS = "address"
        private const val CODE = "code"
    }
}
