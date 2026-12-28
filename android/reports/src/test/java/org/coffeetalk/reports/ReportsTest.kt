// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.reports

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ReportsTest {
    @Test fun scrubHidesPrivateThings() {
        Reports.hide = { listOf("chris-desktop.lan") }
        val s = Reports.scrub(
            "Failed to connect to chris-desktop.lan/192.168.1.20:11434 password=hunter2 from chris@example.com " +
                "via kaffeprat.tail1234.ts.net and https://quiet-river.trycloudflare.com key kp_abcdefghijkl, server 127.0.0.1:11500",
        )
        assertFalse(s, s.contains("chris"))
        assertFalse(s, s.contains("192.168"))
        assertFalse(s, s.contains("hunter2"))
        assertFalse(s, s.contains("tail1234"))
        assertFalse(s, s.contains("quiet-river"))
        assertFalse(s, s.contains("kp_abcdefghijkl"))
        assertTrue(s, s.contains("127.0.0.1:11500"))
        Reports.hide = { emptyList() }
    }

    @Test fun summaryNamesTheRootCause() {
        val e = RuntimeException("outer", IllegalStateException("socket closed"))
        val s = Reports.summaryOf(e)
        assertTrue(s, s.startsWith("IllegalStateException: socket closed"))
        assertTrue(Reports.summaryOf(NullPointerException()).startsWith("NullPointerException"))
    }
}
