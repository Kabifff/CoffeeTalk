// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.Intent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class VoiceExtrasTest {

    @Test
    fun speechGateSkipsSilenceReplaysPreRollAndHolds() {
        val gate = SpeechGate(chunkMs = 80, preRollMs = 240, holdMs = 160) // preRoll=3, hold=2
        val quiet = ByteArray(16) { 1 }
        val loud = ByteArray(16) { 9 }

        // Quiet room frames are buffered, not forwarded.
        assertTrue(gate.pass(quiet, 20.0).isEmpty())
        assertTrue(gate.pass(quiet, 20.0).isEmpty())
        assertFalse(gate.open)

        // Sudden speech flushes pre-roll + current frame and opens the gate.
        val burst = gate.pass(loud, 800.0)
        assertEquals(3, burst.size)
        assertTrue(gate.open)

        // Hold stays open for 2 quiet chunks after speech, then closes.
        assertEquals(1, gate.pass(quiet, 20.0).size)
        assertEquals(1, gate.pass(quiet, 20.0).size)
        assertTrue(gate.pass(quiet, 20.0).isEmpty())
        assertFalse(gate.open)
    }

    @Test
    fun retryDelayBacksOffAndCapsAtEightSeconds() {
        assertEquals(500L, Voice.retryDelay(0))
        assertEquals(1_000L, Voice.retryDelay(1))
        assertEquals(2_000L, Voice.retryDelay(2))
        assertEquals(4_000L, Voice.retryDelay(3))
        assertEquals(8_000L, Voice.retryDelay(4))
        assertEquals(8_000L, Voice.retryDelay(10))
    }

    @Test
    fun sharesReadsProcessTextIntent() {
        val ctx = RuntimeEnvironment.getApplication()
        val intent = Intent(Intent.ACTION_PROCESS_TEXT).apply {
            type = "text/plain"
            putExtra(Intent.EXTRA_PROCESS_TEXT, "  Explain Rayleigh scattering  ")
        }
        val sent = Shares.read(ctx, intent)
        assertNotNull(sent)
        assertEquals("Explain Rayleigh scattering", sent!!.text)
        assertTrue(sent.files.isEmpty())

        val blank = Intent(Intent.ACTION_PROCESS_TEXT).putExtra(Intent.EXTRA_PROCESS_TEXT, "   ")
        assertNull(Shares.read(ctx, blank))
    }
}
