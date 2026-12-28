// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Addresses and link codes typed on the watch. */
class SignInTest {
    @Test fun addresses() {
        assertEquals("http://192.168.1.20:11500/", SignIn.address("192.168.1.20"))
        assertEquals("http://192.168.1.20:11500/", SignIn.address(" 192.168.1.20/ "))
        assertEquals("http://192.168.1.20:8080/", SignIn.address("192.168.1.20:8080"))
        assertEquals("http://office-pc:11500/", SignIn.address("Office-PC"))
        assertEquals("https://kp.example.com/", SignIn.address("https://kp.example.com"))
        assertEquals("http://pc.local:11500/", SignIn.address("http://pc.local:11500/"))
        assertNull(SignIn.address(""))
        assertNull(SignIn.address("   "))
    }

    @Test fun codes() {
        assertEquals("ABCDEFGHJK", SignIn.code("abcde-fghjk"))
        assertEquals("ABCDEFGHJK", SignIn.code(" ABCDE FGHJK "))
    }
}
