// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowAudioRecord
import kotlin.math.PI
import kotlin.math.sin

/** The watch's recorder, with a pretend microphone. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class RecorderTest {
    @After fun reset() = ShadowAudioRecord.clearSource()

    /** A microphone that has stopped sending sound: waiting on it would never return. */
    private fun stuckMicrophone() = ShadowAudioRecord.setSource(object : ShadowAudioRecord.AudioRecordSource {
        override fun readInShortArray(audioData: ShortArray, offsetInShorts: Int, sizeInShorts: Int, isBlocking: Boolean): Int {
            if (isBlocking) Thread.sleep(Long.MAX_VALUE)
            return 0
        }
    })

    @Test fun aStuckMicrophoneGivesUp() = runBlocking {
        stuckMicrophone()
        val start = System.nanoTime()
        val e = runCatching { withTimeout(10_000) { Recorder().record(waitSeconds = 8.0) {} } }.exceptionOrNull()
        assertEquals(Recorder.MIC_SILENT, e?.message)
        assertTrue((System.nanoTime() - start) / 1_000_000 < 5_000)
    }

    @Test fun tappingStopsAStuckMicrophone() = runBlocking {
        stuckMicrophone()
        val r = Recorder()
        val got = async(Dispatchers.Default) { r.record(waitSeconds = 8.0) {} }
        delay(300)
        r.finish()
        assertNull(withTimeout(1_000) { got.await() })
    }

    @Test fun leavingStopsAStuckMicrophone() = runBlocking {
        stuckMicrophone()
        val got = async(Dispatchers.Default) { Recorder().record(waitSeconds = 8.0) {} }
        delay(300)
        got.cancel()
        withTimeout(1_000) { got.join() }
    }

    @Test fun hearsAQuestion() = runBlocking {
        // Half a second of a quiet room, a second and a bit of talking, then quiet again.
        var n = 0
        ShadowAudioRecord.setSource(object : ShadowAudioRecord.AudioRecordSource {
            override fun readInShortArray(audioData: ShortArray, offsetInShorts: Int, sizeInShorts: Int, isBlocking: Boolean): Int {
                for (i in 0 until sizeInShorts) {
                    val t = n++ / 16000.0
                    val talking = t in 0.5..1.7
                    audioData[offsetInShorts + i] = (if (talking) 8000 * sin(2 * PI * 220 * t) else 20 * sin(2 * PI * 50 * t)).toInt().toShort()
                }
                return sizeInShorts
            }
        })
        val wav = withTimeout(10_000) { Recorder().record(waitSeconds = 8.0) {} }
        assertNotNull(wav)
        assertEquals("RIFF", String(wav!!.copyOfRange(0, 4)))
        val seconds = (wav.size - 44) / 32000.0
        assertTrue("$seconds s", seconds in 1.2..3.5)
    }
}
