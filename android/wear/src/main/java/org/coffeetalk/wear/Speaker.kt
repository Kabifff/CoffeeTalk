// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.content.Context
import android.media.AudioAttributes
import android.media.MediaPlayer
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File
import kotlin.coroutines.resume

/**
 * Reads answers aloud: in the CoffeeTalk computer's natural voice when it has one and the watch
 * reaches it directly, a sentence or two at a time (the next one is fetched while this one plays),
 * otherwise with the watch's own text-to-speech voice.
 */
class Speaker(ctx: Context) {
    private val cache = ctx.applicationContext.cacheDir
    /** Gets a WAV of some text in the natural voice, or null. Set when signed in to a computer. */
    var natural: (suspend (String) -> ByteArray?)? = null
    @Volatile private var stopped = 0
    private var player: MediaPlayer? = null
    private var playing: (() -> Unit)? = null
    private val ready = CompletableDeferred<Boolean>()
    private val tts = TextToSpeech(ctx.applicationContext) { ready.complete(it == TextToSpeech.SUCCESS) }
    private var waiting: ((Unit) -> Unit)? = null
    private var lastId = ""

    init {
        tts.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
            override fun onStart(id: String) {}
            override fun onDone(id: String) { if (id == lastId) release() }
            override fun onStop(id: String, interrupted: Boolean) { release() }
            @Deprecated("Deprecated in Java") override fun onError(id: String) { release() }
            override fun onError(id: String, code: Int) { release() }
        })
    }

    @Synchronized private fun release() { waiting?.invoke(Unit); waiting = null }

    /** Speaks [text] and returns when it's finished, or straight away if the watch has no voice. */
    suspend fun speak(text: String) {
        if (text.isBlank()) return
        val said = clean(text)
        val fetch = natural
        if (fetch != null) {
            val gen = stopped
            val rest = speakNatural(sentences(said), fetch, gen) ?: return
            if (gen != stopped || rest.isEmpty()) return
            return speakDevice(rest.joinToString(" "))
        }
        speakDevice(said)
    }

    /**
     * Plays each piece in the natural voice, fetching the next while one plays. Returns the pieces
     * it couldn't get (for the watch's own voice), or null when stopped.
     */
    private suspend fun speakNatural(pieces: List<String>, fetch: suspend (String) -> ByteArray?, gen: Int): List<String>? = coroutineScope {
        if (pieces.isEmpty()) return@coroutineScope emptyList<String>()
        var next = async { fetch(pieces.first()) }
        try {
            for (i in pieces.indices) {
                val wav = next.await()
                if (gen != stopped) return@coroutineScope null
                if (wav == null) return@coroutineScope pieces.drop(i)
                if (i + 1 < pieces.size) next = async { fetch(pieces[i + 1]) }
                if (!play(wav)) return@coroutineScope pieces.drop(i)
                if (gen != stopped) return@coroutineScope null
            }
            emptyList<String>()
        } finally {
            next.cancel() // a piece fetched ahead that won't be played
        }
    }

    /** Plays a WAV file to the end (or until stopped). False if the watch couldn't play it. */
    private suspend fun play(wav: ByteArray): Boolean {
        val f = File.createTempFile("kp-voice", ".wav", cache)
        try {
            f.writeBytes(wav)
            val mp = MediaPlayer()
            val opened = runCatching {
                mp.apply {
                    setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_ASSISTANT)
                        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
                    setDataSource(f.path)
                    prepare()
                }
            }.isSuccess
            if (!opened) { mp.release(); return false }
            try {
                suspendCancellableCoroutine { cont ->
                    val done: () -> Unit = { synchronized(this) { playing = null }; if (cont.isActive) cont.resume(Unit) }
                    synchronized(this) { player = mp; playing = done }
                    mp.setOnCompletionListener { done() }
                    mp.setOnErrorListener { _, _, _ -> done(); true }
                    cont.invokeOnCancellation { runCatching { mp.stop() } }
                    mp.start()
                }
            } finally {
                synchronized(this) { if (player === mp) player = null }
                mp.release()
            }
            return true
        } finally {
            f.delete()
        }
    }

    private suspend fun speakDevice(said: String) {
        val ok = withTimeoutOrNull(5000) { ready.await() } ?: false
        if (!ok || said.isBlank()) return
        val parts = chunks(said)
        suspendCancellableCoroutine { cont ->
            synchronized(this) { waiting = { if (cont.isActive) cont.resume(Unit) } }
            cont.invokeOnCancellation { tts.stop() }
            parts.forEachIndexed { i, p ->
                val id = "kp-${System.nanoTime()}-$i"
                if (i == parts.lastIndex) lastId = id
                val queued = tts.speak(p, if (i == 0) TextToSpeech.QUEUE_FLUSH else TextToSpeech.QUEUE_ADD, null, id)
                if (queued != TextToSpeech.SUCCESS) release() // it won't call back, so don't wait for it
            }
        }
    }

    fun stop() {
        stopped++
        tts.stop()
        release()
        val (mp, done) = synchronized(this) { player to playing }
        runCatching { mp?.stop() }
        done?.invoke()
    }

    fun shutdown() { stop(); tts.shutdown() }

    companion object {
        /** Takes out markdown and links, so they aren't read out letter by letter. */
        fun clean(s: String): String = s
            .replace(Regex("```[\\s\\S]*?```"), " (code shown on screen) ")
            .replace(Regex("`([^`]*)`"), "$1")
            .replace(Regex("!?\\[([^\\]]*)]\\([^)]*\\)"), "$1")
            .replace(Regex("https?://\\S+"), "a link")
            .replace(Regex("(?m)^\\s{0,3}(#{1,6}|[-*+]|\\d+[.)])\\s+"), "")
            .replace(Regex("[*_~#>|]+"), "")
            .replace(Regex("\\s+"), " ")
            .trim()

        /**
         * Cuts text into pieces of a sentence or more (up to about 300 characters), so the first
         * one is read quickly and each is ready before the one before it ends.
         */
        fun sentences(s: String, limit: Int = 300): List<String> {
            val out = mutableListOf<String>()
            val cur = StringBuilder()
            for (m in Regex("""[^.!?…]+[.!?…]+["')\]]*\s*|[^.!?…]+$""").findAll(s)) {
                if (cur.isNotEmpty() && cur.length + m.value.length > limit) { out += cur.toString().trim(); cur.clear() }
                cur.append(m.value)
                // The first piece is kept short, so speaking starts soon.
                if (out.isEmpty() && cur.length > 60) { out += cur.toString().trim(); cur.clear() }
            }
            if (cur.isNotBlank()) out += cur.toString().trim()
            return out.flatMap { if (it.length > limit * 2) chunks(it, limit).map(String::trim) else listOf(it) }.filter { it.isNotBlank() }
        }

        private fun chunks(s: String, limit: Int = 3000): List<String> {
            if (s.length <= limit) return listOf(s)
            val out = mutableListOf<String>()
            var rest = s
            while (rest.length > limit) {
                val cut = rest.lastIndexOfAny(charArrayOf('.', '!', '?', ','), limit).takeIf { it > limit / 2 }
                    ?: rest.lastIndexOf(' ', limit).takeIf { it > limit / 2 } ?: limit
                out += rest.substring(0, cut + 1)
                rest = rest.substring(cut + 1).trimStart()
            }
            if (rest.isNotBlank()) out += rest
            return out
        }
    }
}
