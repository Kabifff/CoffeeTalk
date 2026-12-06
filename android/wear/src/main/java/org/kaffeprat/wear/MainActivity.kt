// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.Manifest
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
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.kaffeprat.reports.Reports
import org.kaffeprat.wear.Saved.speakAnswers

class MainActivity : ComponentActivity() {
    private var ui by mutableStateOf<Ui>(Ui.Ready())
    private var level by mutableFloatStateOf(0f)
    private var server by mutableStateOf<Server?>(null)
    private var speakOn by mutableStateOf(true)

    private val recorder = Recorder()
    private lateinit var speaker: Speaker
    private var job: Job? = null
    private var chatId = ""
    private var lastAnswerAt = 0L
    private var lastAnswer: Ui.Answer? = null
    private var userStopped = false

    private val askMic = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) ask() else ui = Ui.Problem("Kaffeprat needs the microphone to hear your question.")
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        speaker = Speaker(this)
        speakOn = speakAnswers
        refreshServers()
        val actions = WatchActions(
            tapOrb = ::tapOrb,
            nextServer = ::nextServer,
            retry = ::ask,
            stopSpeaking = { userStopped = true; speaker.stop() },
            toggleVoice = {
                speakOn = !speakOn
                speakAnswers = speakOn
                if (!speakOn) { userStopped = true; speaker.stop() }
            },
            newConversation = { chatId = ""; lastAnswer = null; ui = Ui.Ready("New conversation") },
            sendCrash = ::sendCrashReports,
            skipCrash = {
                Reports.discardAll(this)
                ui = if (server == null) Ui.NeedsPhone else Ui.Ready()
            },
        )
        val crashes = Reports.pending(this).size
        val askFirst = savedInstanceState == null && crashes > 0 && Reports.mode(this) == Reports.ASK
        if (askFirst) ui = Ui.CrashAsk(crashes)
        setContent { WatchApp(ui, level, server, speakOn, actions, Saved.watchUpdate(this)) }
        lifecycleScope.launch {
            if (runCatching { ConfigListener.sync(this@MainActivity) }.getOrDefault(false)) refreshServers()
            // Opening the app (or its tile, or a key shortcut) starts listening, unless it's asking about a crash.
            if (savedInstanceState == null && !askFirst) ask()
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        refreshServers()
        if (job?.isActive != true && ui !is Ui.CrashAsk) ask()
    }

    override fun onStop() {
        super.onStop()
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
        }
    }

    private fun refreshServers() {
        server = Saved.current(this)
        if (ui is Ui.CrashAsk) return
        if (server == null) ui = Ui.NeedsPhone
        else if (ui is Ui.NeedsPhone) ui = Ui.Ready()
    }

    private fun nextServer() {
        val all = Saved.servers(this)
        if (all.size < 2) return
        val i = all.indexOfFirst { it.url == server?.url }
        val next = all[(i + 1) % all.size]
        Saved.select(this, next)
        server = next
        chatId = ""
    }

    private fun buzz() {
        runCatching { getSystemService(Vibrator::class.java)?.vibrate(VibrationEffect.createPredefined(VibrationEffect.EFFECT_TICK)) }
    }

    private fun keepScreenOn(on: Boolean) {
        if (on) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
    }

    /** Listens for a question, sends it, reads the answer aloud, then listens briefly for a follow-up. */
    private fun ask() {
        if (job?.isActive == true) return
        val s = server ?: run { ui = Ui.NeedsPhone; return }
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            askMic.launch(Manifest.permission.RECORD_AUDIO)
            return
        }
        speaker.stop()
        userStopped = false
        job = lifecycleScope.launch {
            keepScreenOn(true)
            var followUp = false
            try {
                while (true) {
                    // A conversation carries on for five minutes after the last answer.
                    if (System.currentTimeMillis() - lastAnswerAt > 5 * 60_000) chatId = ""
                    ui = Ui.Listening(followUp)
                    buzz()
                    val wav = recorder.record(waitSeconds = if (followUp) 5.0 else 8.0) { level = it }
                    if (wav == null) {
                        ui = if (followUp) lastAnswer ?: Ui.Ready() else Ui.Ready("I didn't hear anything.")
                        return@launch
                    }
                    buzz()
                    ui = Ui.Thinking(false)
                    val r = Asker.ask(this@MainActivity, s, chatId, wav) { viaPhone -> ui = Ui.Thinking(viaPhone) }
                    if (r.question.isBlank()) {
                        ui = Ui.Ready("I didn't catch that. Tap and try again.")
                        return@launch
                    }
                    chatId = r.chatId
                    lastAnswerAt = System.currentTimeMillis()
                    val shown = Ui.Answer(r.question, r.answer, speaking = false)
                    lastAnswer = shown
                    if (speakOn && r.answer.isNotBlank()) {
                        ui = shown.copy(speaking = true)
                        speaker.speak(r.answer)
                    }
                    ui = shown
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

    private fun isGoodbye(q: String): Boolean {
        val t = q.lowercase().replace(Regex("[^a-zæøå ]"), " ").replace(Regex("\\s+"), " ").trim()
        return listOf("goodbye", "bye", "that's all", "thats all", "that is all", "thank you that's all", "stop", "never mind",
            "nevermind", "ha det", "takk det var alt", "adios", "nothing").any { t == it || t.endsWith(" $it") || t.startsWith("$it ") }
    }

    private fun tapOrb() {
        when (val u = ui) {
            is Ui.CrashAsk -> {}
            is Ui.Listening -> recorder.finish()
            is Ui.Answer -> if (u.speaking) { userStopped = true; speaker.stop() } else ask()
            is Ui.Thinking -> {}
            else -> ask()
        }
    }
}
