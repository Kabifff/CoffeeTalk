// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.kaffeprat.wear

import android.content.Context
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.coroutines.resume

/** Reads answers aloud with the watch's own text-to-speech voice. */
class Speaker(ctx: Context) {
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
        val ok = withTimeoutOrNull(5000) { ready.await() } ?: false
        if (!ok || text.isBlank()) return
        val parts = chunks(clean(text))
        suspendCancellableCoroutine { cont ->
            synchronized(this) { waiting = { if (cont.isActive) cont.resume(Unit) } }
            cont.invokeOnCancellation { tts.stop() }
            parts.forEachIndexed { i, p ->
                val id = "kp-${System.nanoTime()}-$i"
                if (i == parts.lastIndex) lastId = id
                tts.speak(p, if (i == 0) TextToSpeech.QUEUE_FLUSH else TextToSpeech.QUEUE_ADD, null, id)
            }
        }
    }

    fun stop() { tts.stop(); release() }

    fun shutdown() { tts.stop(); tts.shutdown() }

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

        private fun chunks(s: String, limit: Int = 3000): List<String> {
            if (s.length <= limit) return listOf(s)
            val out = mutableListOf<String>()
            var rest = s
            while (rest.length > limit) {
                val cut = rest.lastIndexOfAny(charArrayOf('.', '!', '?', ','), limit).takeIf { it > limit / 2 } ?: limit
                out += rest.substring(0, cut + 1)
                rest = rest.substring(cut + 1).trimStart()
            }
            if (rest.isNotBlank()) out += rest
            return out
        }
    }
}
