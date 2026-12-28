// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import java.io.IOException

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class ChatsTest {
    @Test fun shortList() {
        val list = Chats.list("""[{"id":"a1","title":"Roast notes","updatedAt":1700000000,"live":true},{"id":"b2","title":"","ownerName":"Courtney"}]""")
        assertEquals(2, list.size)
        assertEquals(ChatInfo("a1", "Roast notes", 1700000000, live = true), list[0])
        assertEquals("Conversation", list[1].title)
        assertEquals("Courtney", list[1].owner)
    }

    @Test fun fullListFromAnOlderComputer() {
        val many = (1..45).joinToString(",") { """{"id":"c$it","ownerId":1,"ownerName":"Chris","title":"Chat $it","systemPrompt":"long","updatedAt":$it}""" }
        val list = Chats.list("[$many]")
        assertEquals(Chats.SHOWN, list.size)
        assertEquals("", list[0].owner) // can't tell whose it is, so says nothing
    }

    @Test fun errorsSayWhatWentWrong() {
        val e = runCatching { Chats.list("""{"error":"please sign in"}""") }.exceptionOrNull()
        assertTrue(e is IOException)
        assertEquals("please sign in", e?.message)
    }

    @Test fun conversation() {
        val c = Chats.conversation(
            """{"chat":{"id":"a1","title":"Roast notes"},"more":true,"live":{"content":"Longer: about","status":"writing"},
               "messages":[{"role":"user","content":"how long?"},{"role":"assistant","content":"Three to seven days."},
               {"role":"system","content":"hidden"},{"role":"assistant","content":"","parts":[{"type":"tool"},{"type":"text","text":"Found it."}]},
               {"role":"user","content":"","images":["data:image/png;base64,xx"]},{"role":"assistant","content":""}]}""",
        )
        assertEquals("Roast notes", c.chat.title)
        assertEquals(
            listOf(Turn("user", "how long?"), Turn("assistant", "Three to seven days."), Turn("assistant", "Found it."), Turn("user", "(a picture)")),
            c.turns,
        )
        assertEquals("Longer: about", c.writing)
        assertTrue(c.more)
    }

    @Test fun finishedConversation() {
        val c = Chats.conversation("""{"chat":{"id":"a1","title":"x"},"messages":[]}""")
        assertNull(c.writing)
        assertFalse(c.more)
        assertTrue(c.turns.isEmpty())
    }

    @Test fun ages() {
        val now = 1_750_000_000_000L
        assertEquals("now", Chats.ago(now / 1000 - 20, now))
        assertEquals("5 min", Chats.ago(now / 1000 - 300, now))
        assertEquals("3 h", Chats.ago(now / 1000 - 3 * 3600, now))
        assertEquals("", Chats.ago(0, now))
    }
}
