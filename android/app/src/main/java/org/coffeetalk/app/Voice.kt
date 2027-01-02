// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.annotation.SuppressLint
import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.util.Base64
import org.json.JSONObject
import kotlin.concurrent.thread

/**
 * The phone's microphone and voice for the CoffeeTalk page.
 *
 * Streams 16 kHz mono 80 ms PCM pieces to the page (since plain HTTP LAN/Tailscale pages can't
 * call getUserMedia). Includes automatic recovery with backoff when another app takes the mic,
 * silence/mic-steal detection, optional Bluetooth headset routing, battery-saving silence gate,
 * and volume-aware Android TTS with audio focus and a watchdog timer.
 */
class Voice(private val ctx: Context, private val toPage: (String) -> Unit) {

    @Volatile private var recorder: AudioRecord? = null
    @Volatile private var wanted = false
    @Volatile private var runningLoop = false
    @Volatile private var headsetEnabled = false
    @Volatile private var batteryGateEnabled = false
    @Volatile private var lastSilenced = false
    @Volatile private var reopenRequested = false

    private val gate = SpeechGate(chunkMs = 80, preRollMs = 640, holdMs = 1_800)
    private val headset = HeadsetMicrophone(ctx) {
        reopenRequested = true
        recorder?.let { runCatching { it.stop() } }
    }

    private val audioManager by lazy { ctx.getSystemService(AudioManager::class.java) }
    private val mainHandler = Handler(Looper.getMainLooper())
    private var focusRequest: AudioFocusRequest? = null

    private var tts: TextToSpeech? = null
    @Volatile private var ttsReady = false
    private var ttsFailed = false // guarded by pending
    private val pending = ArrayDeque<SpokenItem>()
    private val watchdogs = mutableMapOf<String, Runnable>()

    private data class SpokenItem(val text: String, val id: String, val rate: Float, val volume: Float)

    init {
        tts = TextToSpeech(ctx) { status ->
            if (status == TextToSpeech.SUCCESS) {
                tts?.setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_ASSISTANT)
                        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                        .build(),
                )
                tts?.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
                    override fun onStart(id: String?) {}
                    override fun onDone(id: String?) = done(id)
                    @Deprecated("Deprecated in Java") override fun onError(id: String?) = done(id)
                    override fun onError(id: String?, errorCode: Int) = done(id)
                })
                synchronized(pending) {
                    ttsReady = true
                    while (pending.isNotEmpty()) {
                        val item = pending.removeFirst()
                        speak(item.text, item.id, item.rate, item.volume)
                    }
                }
            } else {
                synchronized(pending) {
                    ttsFailed = true
                    while (pending.isNotEmpty()) done(pending.removeFirst().id)
                }
            }
        }
    }

    private fun done(id: String?) {
        if (id != null) {
            synchronized(watchdogs) {
                watchdogs.remove(id)?.let { mainHandler.removeCallbacks(it) }
                if (watchdogs.isEmpty()) abandonFocus()
            }
            toPage("window.KPVoice && KPVoice._ttsDone(${JSONObject.quote(id)})")
        }
    }

    private fun requestFocus() {
        val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
            .setAudioAttributes(
                AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_ASSISTANT)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                    .build(),
            )
            .build()
        focusRequest = req
        runCatching { audioManager.requestAudioFocus(req) }
    }

    private fun abandonFocus() {
        focusRequest?.let { runCatching { audioManager.abandonAudioFocusRequest(it) } }
        focusRequest = null
    }

    fun setHeadsetMic(on: Boolean) {
        if (headsetEnabled == on) return
        headsetEnabled = on
        if (wanted) {
            if (on) headset.start() else headset.stop()
            reopenRequested = true
            recorder?.let { runCatching { it.stop() } }
        }
    }

    fun setBatteryGate(on: Boolean) {
        batteryGateEnabled = on
        gate.reset()
    }

    fun headphonesConnected(): Boolean = HeadsetMicrophone.headphonesConnected(ctx)

    /** Starts sending microphone audio to the page, with automatic recovery if the mic is lost. */
    @SuppressLint("MissingPermission")
    fun start(): Boolean {
        wanted = true
        if (headsetEnabled) headset.start()
        if (runningLoop) return true
        val initial = openRecorder() ?: return false
        runningLoop = true
        thread(name = "kaffeprat-mic", isDaemon = true) {
            var current: AudioRecord? = initial
            var failures = 0
            while (wanted) {
                var rec = current
                current = null
                if (rec == null) {
                    val waitMs = retryDelay(failures)
                    failures++
                    runCatching { Thread.sleep(waitMs) }
                    if (!wanted) break
                    rec = openRecorder()
                }
                if (rec == null) continue
                recorder = rec
                reopenRequested = false
                gate.reset()
                emitMicStatus(false, routedName(rec))

                val buf = ShortArray(1280)
                var zeroReads = 0
                var lastCheck = System.currentTimeMillis()
                while (wanted && recorder === rec && !reopenRequested) {
                    var got = 0
                    while (got < buf.size && wanted && recorder === rec && !reopenRequested) {
                        val n = rec.read(buf, got, buf.size - got)
                        if (n < 0) {
                            got = -1
                            break
                        }
                        if (n == 0) {
                            if (++zeroReads > 50) { got = -1; break }
                            continue
                        }
                        zeroReads = 0
                        got += n
                    }
                    if (got < buf.size) break
                    failures = 0

                    val now = System.currentTimeMillis()
                    if (Build.VERSION.SDK_INT >= 29 && now - lastCheck >= 250) {
                        lastCheck = now
                        val silenced = runCatching { rec.activeRecordingConfiguration?.isClientSilenced == true }.getOrDefault(false)
                        if (silenced != lastSilenced) {
                            lastSilenced = silenced
                            VoiceListeningService.updateStatus(ctx, isSilenced = silenced)
                            emitMicStatus(silenced, routedName(rec))
                        }
                    }

                    val bytes = ByteArray(2560)
                    for (i in buf.indices) {
                        bytes[2 * i] = (buf[i].toInt() and 0xff).toByte()
                        bytes[2 * i + 1] = (buf[i].toInt() shr 8 and 0xff).toByte()
                    }
                    if (batteryGateEnabled) {
                        val chunks = gate.pass(bytes, SpeechGate.rms(buf))
                        for (c in chunks) sendFrame(c)
                    } else {
                        sendFrame(bytes)
                    }
                }

                if (recorder === rec) recorder = null
                runCatching { rec.stop() }
                runCatching { rec.release() }
                if (reopenRequested) failures = 0
            }
            runningLoop = false
            lastSilenced = false
            headset.stop()
        }
        return true
    }

    @SuppressLint("MissingPermission")
    private fun openRecorder(): AudioRecord? {
        val rate = 16000
        val min = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
        val rec = try {
            AudioRecord(
                MediaRecorder.AudioSource.VOICE_RECOGNITION,
                rate,
                AudioFormat.CHANNEL_IN_MONO,
                AudioFormat.ENCODING_PCM_16BIT,
                maxOf(min, 1280 * 2 * 4),
            )
        } catch (_: Exception) {
            return null
        }
        if (rec.state != AudioRecord.STATE_INITIALIZED) {
            rec.release()
            return null
        }
        if (headsetEnabled) {
            headset.input()?.let { runCatching { rec.setPreferredDevice(it) } }
        }
        if (runCatching { rec.startRecording() }.isFailure || rec.recordingState != AudioRecord.RECORDSTATE_RECORDING) {
            rec.release()
            return null
        }
        return rec
    }

    private fun routedName(rec: AudioRecord): String =
        runCatching { rec.routedDevice?.productName?.toString() }.getOrNull()?.takeIf { it.isNotBlank() } ?: "Phone microphone"

    private fun sendFrame(bytes: ByteArray) {
        val b64 = Base64.encodeToString(bytes, Base64.NO_WRAP)
        toPage("window.KPVoice && KPVoice._onNativeFrame('$b64')")
    }

    private fun emitMicStatus(silenced: Boolean, device: String) {
        val json = JSONObject()
            .put("silenced", silenced)
            .put("device", device)
            .put("paused", VoiceListeningService.paused)
            .put("background", VoiceListeningService.running)
            .toString()
        toPage("window.KPVoice && KPVoice._onMicStatus($json)")
    }

    fun stop() {
        wanted = false
        val rec = recorder
        recorder = null
        rec?.let { runCatching { it.stop() } }
        headset.stop()
    }

    /** Releases the microphone completely so Android's mic privacy dot turns off. */
    fun pause() {
        val wasWanted = wanted
        stop()
        wanted = wasWanted
    }

    fun resume() {
        if (wanted && !runningLoop) start()
    }

    fun speak(text: String, id: String, rate: Float, volume: Float = 1.0f) {
        val vol = volume.coerceIn(0.05f, 1.0f)
        synchronized(pending) {
            if (ttsFailed) return done(id)
            if (!ttsReady) {
                pending.addLast(SpokenItem(text, id, rate, vol))
                return
            }
        }
        requestFocus()
        tts?.setSpeechRate(rate.coerceIn(0.5f, 2f))
        val params = Bundle().apply {
            putFloat(TextToSpeech.Engine.KEY_PARAM_VOLUME, vol)
        }
        val watchdog = Runnable { done(id) }
        val timeoutMs = 15_000L + text.length.toLong() * 200L
        synchronized(watchdogs) {
            watchdogs[id] = watchdog
            mainHandler.postDelayed(watchdog, timeoutMs)
        }
        if (tts?.speak(text, TextToSpeech.QUEUE_ADD, params, id) != TextToSpeech.SUCCESS) done(id)
    }

    fun stopSpeaking() {
        synchronized(pending) { while (pending.isNotEmpty()) done(pending.removeFirst().id) }
        synchronized(watchdogs) {
            watchdogs.values.forEach { mainHandler.removeCallbacks(it) }
            watchdogs.clear()
        }
        abandonFocus()
        tts?.stop()
    }

    fun close() {
        stop()
        stopSpeaking()
        tts?.shutdown()
    }

    companion object {
        /** Exponential backoff when reopening a lost microphone: 500 ms -> 1 s -> 2 s -> 4 s -> 8 s. */
        fun retryDelay(failures: Int): Long = (500L shl failures.coerceIn(0, 4)).coerceAtMost(8_000L)
    }
}
