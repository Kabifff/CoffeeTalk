// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.annotation.SuppressLint
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import kotlin.math.abs
import kotlin.math.log10
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sqrt

/**
 * Records one spoken question from the watch microphone: waits for you to start talking, and stops
 * when you pause. Returns 16 kHz mono WAV, which is what CoffeeTalk's speech recognition wants.
 */
class Recorder {
    @Volatile private var finishNow = false

    /** Stops listening: sends what was said so far, or nothing if you hadn't started talking. */
    fun finish() { finishNow = true }

    @SuppressLint("MissingPermission") // The activity checks the permission before recording.
    suspend fun record(waitSeconds: Double, maxSeconds: Double = 20.0, onLevel: (Float) -> Unit): ByteArray? =
        withContext(Dispatchers.IO) {
            finishNow = false
            val rate = 16000
            val frame = 512 // 32 ms
            val minBuf = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
            val rec = AudioRecord(
                MediaRecorder.AudioSource.VOICE_RECOGNITION, rate,
                AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, max(minBuf, rate * 2),
            )
            if (rec.state != AudioRecord.STATE_INITIALIZED) {
                rec.release()
                throw IllegalStateException("The microphone is busy. Try again in a moment.")
            }
            val out = ByteArrayOutputStream()
            val preroll = ArrayDeque<ShortArray>()
            val buf = ShortArray(frame)
            var frames = 0
            var noise = -55.0 // the room's background noise, in dB
            var peak = -100.0 // how loud the speaking is, in dB
            var prev = -100.0
            var speaking = false
            var loud = 0
            var quiet = 0
            var speechFrames = 0
            val framesPerSecond = rate.toDouble() / frame
            fun write(s: ShortArray) {
                for (v in s) { out.write(v.toInt() and 0xff); out.write((v.toInt() shr 8) and 0xff) }
            }
            // Fills [buf] with the next frame. Reads without waiting on the microphone, so stopping,
            // leaving the app and the time limits always work, even when it stops sending sound
            // (which would otherwise leave the watch stuck on "Listening…"). False: stopped first.
            suspend fun nextFrame(): Boolean {
                var got = 0
                var lastData = System.nanoTime()
                while (got < frame) {
                    ensureActive()
                    if (finishNow) return false
                    val n = rec.read(buf, got, frame - got, AudioRecord.READ_NON_BLOCKING)
                    when {
                        n > 0 -> { got += n; lastData = System.nanoTime() }
                        n < 0 -> throw IllegalStateException("The microphone stopped working.")
                        System.nanoTime() - lastData > SILENT_MIC_NANOS -> throw IllegalStateException(MIC_SILENT)
                        else -> delay(8)
                    }
                }
                return true
            }
            try {
                rec.startRecording()
                if (rec.recordingState != AudioRecord.RECORDSTATE_RECORDING) {
                    throw IllegalStateException("The microphone is busy. Try again in a moment.")
                }
                while (true) {
                    if (!nextFrame()) {
                        if (!speaking) return@withContext null
                        break // send what was said so far
                    }
                    frames++
                    var sum = 0.0
                    for (v in buf) { val f = v / 32768.0; sum += f * f }
                    val d = 20 * log10(sqrt(sum / frame) + 1e-9)
                    onLevel(((d + 60) / 45).coerceIn(0.0, 1.0).toFloat())

                    val copy = buf.copyOf()
                    if (!speaking) {
                        // The room's noise: follows it down quickly and up slowly. The first frames
                        // (the microphone starting up) don't count.
                        if (frames > 3) noise = if (d < noise) d else noise * 0.97 + d * 0.03
                        preroll.addLast(copy)
                        if (preroll.size > 10) preroll.removeFirst()
                        // Talking: clearly above the room's noise for about a tenth of a second.
                        // Watch microphones are quiet, so this goes by the room, not a fixed level.
                        loud = if (frames > 3 && d > max(noise + 10, -58.0)) loud + 1 else 0
                        if (loud >= 3) {
                            speaking = true
                            preroll.forEach(::write)
                            preroll.clear()
                            speechFrames = loud
                            peak = min(prev, d)
                        } else if (finishNow || frames / framesPerSecond > waitSeconds) {
                            return@withContext null
                        }
                        prev = d
                    } else {
                        write(copy)
                        speechFrames++
                        peak = max(peak, min(prev, d)) // two frames together, so one click doesn't set it
                        prev = d
                        // Done talking: close to the room's noise again, or far below how loud you
                        // were (when the room got louder after you stopped), for over a second.
                        quiet = if (d < maxOf(noise + 6, peak - 22, -66.0)) quiet + 1 else 0
                        val total = speechFrames / framesPerSecond
                        if (finishNow || total > maxSeconds || (quiet / framesPerSecond > 1.1 && total > 0.5)) break
                    }
                }
            } finally {
                runCatching { rec.stop() }
                rec.release()
                onLevel(0f)
            }
            wav(out.toByteArray(), rate)
        }

    companion object {
        /** No sound at all from the microphone for this long means it isn't working. */
        const val SILENT_MIC_NANOS = 3_000_000_000L
        const val MIC_SILENT = "The microphone isn't sending any sound. Try again, or restart the watch if it keeps happening."
    }

    private fun wav(raw: ByteArray, rate: Int): ByteArray {
        val pcm = louder(raw)
        val h = ByteArrayOutputStream(44 + pcm.size)
        fun i32(v: Int) { for (s in 0..24 step 8) h.write((v shr s) and 0xff) }
        fun i16(v: Int) { h.write(v and 0xff); h.write((v shr 8) and 0xff) }
        h.write("RIFF".toByteArray()); i32(36 + pcm.size); h.write("WAVE".toByteArray())
        h.write("fmt ".toByteArray()); i32(16); i16(1); i16(1); i32(rate); i32(rate * 2); i16(2); i16(16)
        h.write("data".toByteArray()); i32(pcm.size); h.write(pcm)
        return h.toByteArray()
    }

    /**
     * Watch microphones are quiet: brings the loudest part up to about -1 dB (at most 10 times
     * louder), so speech recognition gets clear audio to work with.
     */
    private fun louder(pcm: ByteArray): ByteArray {
        var top = 0
        for (i in 0 until pcm.size / 2) {
            val v = (pcm[2 * i].toInt() and 0xff) or (pcm[2 * i + 1].toInt() shl 8)
            top = max(top, abs(v))
        }
        if (top == 0) return pcm
        val gain = min(10.0, 0.9 * 32767 / top)
        if (gain <= 1.05) return pcm
        val out = ByteArray(pcm.size)
        for (i in 0 until pcm.size / 2) {
            val v = (pcm[2 * i].toInt() and 0xff) or (pcm[2 * i + 1].toInt() shl 8)
            val w = (v * gain).toInt().coerceIn(-32768, 32767)
            out[2 * i] = (w and 0xff).toByte()
            out[2 * i + 1] = ((w shr 8) and 0xff).toByte()
        }
        return out
    }
}
