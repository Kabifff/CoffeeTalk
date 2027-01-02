// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import kotlin.math.sqrt

/**
 * Adaptive noise-floor silence gate for battery-saving wake-word listening.
 *
 * Skips forwarding silent 80 ms PCM frames across the WebView bridge, keeps a short pre-roll
 * buffer so first syllables aren't clipped, and stays open briefly after speech stops.
 */
class SpeechGate(chunkMs: Int = 80, preRollMs: Int = 640, holdMs: Int = 1_800) {
    private val preRoll = (preRollMs / chunkMs).coerceAtLeast(1)
    private val hold = (holdMs / chunkMs).coerceAtLeast(1)
    private val waiting = ArrayDeque<ByteArray>()
    private var floor = START
    private var left = 0

    val open: Boolean get() = left > 0

    /** [loudness] is the 16-bit PCM RMS of the chunk (0..32768). Returns chunks to pass on, oldest first. */
    fun pass(chunk: ByteArray, loudness: Double): List<ByteArray> {
        val speech = loudness > maxOf(floor * 2.2, QUIETEST)
        // Drop quickly in quiet rooms and rise slowly during speech so talking doesn't raise the floor.
        floor = if (loudness < floor) floor * 0.7 + loudness * 0.3 else floor * 0.995 + loudness * 0.005
        if (speech) {
            val first = left == 0
            left = hold
            if (first) {
                val all = waiting.toList() + chunk
                waiting.clear()
                return all
            }
            return listOf(chunk)
        }
        if (left > 0) {
            left--
            return listOf(chunk)
        }
        waiting.addLast(chunk)
        while (waiting.size > preRoll) waiting.removeFirst()
        return emptyList()
    }

    fun reset() {
        waiting.clear()
        floor = START
        left = 0
    }

    companion object {
        private const val START = 200.0
        private const val QUIETEST = 60.0

        fun rms(samples: ShortArray, count: Int = samples.size): Double {
            if (count <= 0) return 0.0
            var sum = 0.0
            for (i in 0 until count) {
                val v = samples[i].toDouble()
                sum += v * v
            }
            return sqrt(sum / count)
        }
    }
}
