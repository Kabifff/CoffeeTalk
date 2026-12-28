// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.annotation.SuppressLint
import android.content.Context
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Bundle
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.util.Base64
import kotlin.concurrent.thread

/**
 * The phone's microphone and voice for the CoffeeTalk page.
 *
 * Web pages served over plain http (home Wi-Fi, Tailscale) aren't allowed to use the microphone,
 * so the app records here and hands the page 16 kHz audio in 80 ms pieces. Replies are spoken with
 * the phone's own text-to-speech voice (Settings → Text-to-speech on the phone).
 */
class Voice(private val ctx: Context, private val toPage: (String) -> Unit) {

    @Volatile private var recorder: AudioRecord? = null
    @Volatile private var wanted = false
    private var tts: TextToSpeech? = null
    @Volatile private var ttsReady = false
    private var ttsFailed = false // no voice on this phone; guarded by pending
    private val pending = ArrayDeque<Triple<String, String, Float>>()

    init {
        tts = TextToSpeech(ctx) { status ->
            if (status == TextToSpeech.SUCCESS) {
                tts?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(id: String?) {}
                    override fun onDone(id: String?) = done(id)
                    @Deprecated("Deprecated in Java") override fun onError(id: String?) = done(id)
                    override fun onError(id: String?, errorCode: Int) = done(id)
                })
                synchronized(pending) {
                    ttsReady = true
                    while (pending.isNotEmpty()) pending.removeFirst().let { speak(it.first, it.second, it.third) }
                }
            } else {
                // The page waits for each sentence to be read: tell it they're over.
                synchronized(pending) {
                    ttsFailed = true
                    while (pending.isNotEmpty()) done(pending.removeFirst().second)
                }
            }
        }
    }

    private fun done(id: String?) {
        if (id != null) toPage("window.KPVoice && KPVoice._ttsDone(${org.json.JSONObject.quote(id)})")
    }

    /** Starts sending microphone audio to the page. Returns false if it couldn't start. */
    @SuppressLint("MissingPermission")
    fun start(): Boolean {
        wanted = true
        if (recorder != null) return true
        val rate = 16000
        val min = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
        val rec = try {
            AudioRecord(MediaRecorder.AudioSource.VOICE_RECOGNITION, rate, AudioFormat.CHANNEL_IN_MONO,
                AudioFormat.ENCODING_PCM_16BIT, maxOf(min, 1280 * 2 * 4))
        } catch (e: Exception) { return false }
        if (rec.state != AudioRecord.STATE_INITIALIZED) { rec.release(); return false }
        // Another app may be using the microphone.
        if (runCatching { rec.startRecording() }.isFailure || rec.recordingState != AudioRecord.RECORDSTATE_RECORDING) {
            rec.release()
            return false
        }
        recorder = rec
        thread(name = "kaffeprat-mic", isDaemon = true) {
            val buf = ShortArray(1280)
            val bytes = ByteArray(2560)
            while (recorder === rec) {
                var got = 0
                while (got < buf.size && recorder === rec) {
                    val n = rec.read(buf, got, buf.size - got)
                    if (n <= 0) break
                    got += n
                }
                if (got < buf.size) break
                for (i in buf.indices) {
                    bytes[2 * i] = (buf[i].toInt() and 0xff).toByte()
                    bytes[2 * i + 1] = (buf[i].toInt() shr 8 and 0xff).toByte()
                }
                val b64 = Base64.encodeToString(bytes, Base64.NO_WRAP)
                toPage("window.KPVoice && KPVoice._onNativeFrame('$b64')")
            }
            if (recorder === rec) recorder = null // it stopped by itself; it can be started again
            runCatching { rec.stop() }
            rec.release()
        }
        return true
    }

    fun stop() {
        wanted = false
        recorder = null
    }

    /** Pauses the microphone while the app is in the background, and resumes it afterwards. */
    fun pause() { val w = wanted; recorder = null; wanted = w }
    fun resume() { if (wanted && recorder == null) start() }

    fun speak(text: String, id: String, rate: Float) {
        synchronized(pending) {
            if (ttsFailed) return done(id)
            if (!ttsReady) { pending.addLast(Triple(text, id, rate)); return }
        }
        tts?.setSpeechRate(rate.coerceIn(0.5f, 2f))
        if (tts?.speak(text, TextToSpeech.QUEUE_ADD, Bundle(), id) != TextToSpeech.SUCCESS) done(id)
    }

    fun stopSpeaking() {
        synchronized(pending) { while (pending.isNotEmpty()) done(pending.removeFirst().second) }
        tts?.stop()
    }

    fun close() {
        stop()
        tts?.shutdown()
    }
}
