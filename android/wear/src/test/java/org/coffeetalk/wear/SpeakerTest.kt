// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SpeakerTest {
    @Test
    fun answersAreReadASentenceOrTwoAtATime() {
        val text = "Yes. The battery lasts about three days on the solar panel when the node reports every fifteen minutes. " +
            "In winter, expect half that! To pair it, hold the button for five seconds… Then type the code in the app"
        val pieces = Speaker.sentences(text)
        // The first piece is short, so speaking starts soon.
        assertEquals("Yes. The battery lasts about three days on the solar panel when the node reports every fifteen minutes.", pieces[0])
        assertEquals(text.replace(Regex("\\s+"), " "), pieces.joinToString(" "))
        assertTrue(pieces.all { it.length <= 300 })
        assertEquals(listOf("No sentence end here"), Speaker.sentences("No sentence end here"))
        assertEquals(emptyList<String>(), Speaker.sentences("..."))
    }

    @Test
    fun longSentencesAreCut() {
        val long = List(200) { "word" }.joinToString(" ") + "."
        val pieces = Speaker.sentences(long)
        assertTrue(pieces.size > 1)
        assertEquals(long, pieces.joinToString(" "))
    }
}
