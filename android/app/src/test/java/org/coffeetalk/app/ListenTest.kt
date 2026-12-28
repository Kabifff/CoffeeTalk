// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Application
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What the page says is playing, for the lock screen (see listen.js). */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], application = Application::class)
class ListenTest {
    @Test fun reads() {
        val p = ListenService.Playing.from("""{"title":"Garden","playing":true,"at":61500,"length":-1,"speed":1.25,"words":["Lytting","Spill av","Pause","Tilbake","Frem"]}""")!!
        assertEquals(ListenService.Playing("Garden", true, 61500, -1, 1.25f, listOf("Lytting", "Spill av", "Pause", "Tilbake", "Frem")), p)
    }

    @Test fun closed() {
        assertNull(ListenService.Playing.from("null"))
        assertNull(ListenService.Playing.from("not json"))
    }

    /** A page that says something odd still gets a notification that works. */
    @Test fun odd() {
        val p = ListenService.Playing.from("""{"title":"${"x".repeat(5000)}","at":-5,"speed":99,"words":[" "]}""")!!
        assertEquals(200, p.title.length)
        assertEquals(0, p.at)
        assertEquals(4f, p.speed)
        assertEquals("Listening to documents", p.words[0])
        assertEquals(5, p.words.size)
    }
}
