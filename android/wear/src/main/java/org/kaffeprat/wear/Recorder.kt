// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.annotation.SuppressLint
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sqrt

/**
 * Records one spoken question from the watch microphone: waits for you to start talking, and stops
 * when you pause. Returns 16 kHz mono WAV, which is what Kaffeprat's speech recognition wants.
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
            var noise = 0.0
            var speaking = false
            var loud = 0
            var quiet = 0
            var speechFrames = 0
            val framesPerSecond = rate.toDouble() / frame
            fun write(s: ShortArray) {
                for (v in s) { out.write(v.toInt() and 0xff); out.write((v.toInt() shr 8) and 0xff) }
            }
            try {
                rec.startRecording()
                while (true) {
                    ensureActive()
                    var got = 0
                    while (got < frame) {
                        val n = rec.read(buf, got, frame - got)
                        if (n <= 0) throw IllegalStateException("The microphone stopped working.")
                        got += n
                    }
                    frames++
                    var sum = 0.0
                    for (v in buf) { val f = v / 32768.0; sum += f * f }
                    val rms = sqrt(sum / frame)
                    // Learn the room's background noise from the first quarter second, then keep adjusting slowly.
                    if (frames <= 8) noise = if (frames == 1) rms else noise + (rms - noise) / frames
                    val threshold = max(noise * 2.8, 0.012)
                    if (!speaking && frames > 8 && rms < threshold) noise = noise * 0.97 + rms * 0.03
                    onLevel(min(1.0, sqrt(rms / (threshold * 4))).toFloat())

                    val copy = buf.copyOf()
                    if (!speaking) {
                        preroll.addLast(copy)
                        if (preroll.size > 10) preroll.removeFirst()
                        loud = if (frames > 4 && rms > threshold) loud + 1 else 0
                        if (loud >= 3) {
                            speaking = true
                            preroll.forEach(::write)
                            preroll.clear()
                            speechFrames = loud
                        } else if (finishNow || frames / framesPerSecond > waitSeconds) {
                            return@withContext null
                        }
                    } else {
                        write(copy)
                        speechFrames++
                        quiet = if (rms < threshold * 0.8) quiet + 1 else 0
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

    private fun wav(pcm: ByteArray, rate: Int): ByteArray {
        val h = ByteArrayOutputStream(44 + pcm.size)
        fun i32(v: Int) { for (s in 0..24 step 8) h.write((v shr s) and 0xff) }
        fun i16(v: Int) { h.write(v and 0xff); h.write((v shr 8) and 0xff) }
        h.write("RIFF".toByteArray()); i32(36 + pcm.size); h.write("WAVE".toByteArray())
        h.write("fmt ".toByteArray()); i32(16); i16(1); i16(1); i32(rate); i32(rate * 2); i16(2); i16(16)
        h.write("data".toByteArray()); i32(pcm.size); h.write(pcm)
        return h.toByteArray()
    }
}
