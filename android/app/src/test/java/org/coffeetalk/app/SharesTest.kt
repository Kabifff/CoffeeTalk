// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Application
import android.content.Context
import android.content.Intent
import android.net.Uri
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import java.io.ByteArrayInputStream
import java.net.ServerSocket
import kotlin.concurrent.thread

/** What other apps can send with their Share menu. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], application = Application::class)
class SharesTest {
    private val ctx: Context = RuntimeEnvironment.getApplication()

    private fun text(s: String) = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, s)

    private fun prepare(i: Intent) = Shares.prepare(ctx, Shares.read(ctx, i)!!, "test")

    @Test fun links() {
        assertEquals("https://example.com/a?b=1", Shares.linkIn("https://example.com/a?b=1"))
        assertEquals("https://example.com/a", Shares.linkIn("Look at this: https://example.com/a."))
        assertEquals("https://example.com/a_(b)", Shares.linkIn("https://example.com/a_(b)"))
        assertEquals("https://example.com/a", Shares.linkIn("(see https://example.com/a)"))
        assertNull(Shares.linkIn("https://a.com and https://b.com"))
        assertNull(Shares.linkIn("no link here"))
    }

    @Test fun nothingToRead() {
        assertNull(Shares.read(ctx, Intent(Intent.ACTION_MAIN)))
        assertNull(Shares.read(ctx, text("  ")))
        // Another app can't have CoffeeTalk read its own files, or a path.
        for (u in listOf("file:///data/data/org.coffeetalk.app/shared_prefs/kaffeprat.xml", "content://${ctx.packageName}.files/a", "content://0@${ctx.packageName}/a")) {
            assertNull(u, Shares.read(ctx, Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_STREAM, Uri.parse(u))))
        }
    }

    @Test fun plainText() {
        val s = prepare(text("Just some words"))
        assertEquals(listOf("text"), s.items.map { it.kind })
        assertEquals("Just some words", s.items[0].text)
        Shares.done(s.id)
    }

    @Test fun files() {
        val a = Uri.parse("content://other.app/a")
        val gone = Uri.parse("content://other.app/gone")
        shadowOf(ctx.contentResolver).registerInputStream(a, ByteArrayInputStream("hello".toByteArray()))
        shadowOf(ctx.contentResolver).registerInputStreamSupplier(gone) { throw SecurityException("no") }
        val s = prepare(Intent(Intent.ACTION_SEND_MULTIPLE).setType("application/pdf").putParcelableArrayListExtra(Intent.EXTRA_STREAM, arrayListOf(a, gone)))
        assertEquals(listOf("", "read"), s.items.map { it.error })
        assertEquals("application/pdf", s.items[0].type)
        assertEquals("hello", s.items[0].file!!.readText())

        assertNotNull(Shares.open("${Shares.PATH}${s.id}/0"))
        for (p in listOf("${s.id}/1", "${s.id}/2", "${s.id}/-1", "${s.id}/x", "other/0", s.id)) assertNull(p, Shares.open(Shares.PATH + p))
        val copy = s.items[0].file!!
        Shares.done(s.id)
        assertFalse(copy.exists())
        assertNull(Shares.open("${Shares.PATH}${s.id}/0"))
        assertTrue(Shares.all().isEmpty())
    }

    @Test fun recordings() {
        val memo = Uri.parse("content://recorder.app/1")
        shadowOf(ctx.contentResolver).registerInputStream(memo, ByteArrayInputStream(ByteArray(51 * 1024 * 1024))) // more than a document may be
        val s = prepare(Intent(Intent.ACTION_SEND).setType("audio/mp4").putExtra(Intent.EXTRA_STREAM, memo))
        val item = s.items.single()
        assertEquals(listOf("file", "audio/mp4", ""), listOf(item.kind, item.type, item.error))
        assertTrue(item.name, item.name.startsWith("Recording"))
        assertEquals(51L * 1024 * 1024, item.file!!.length())
        Shares.done(s.id)
    }

    /** One answer for each path, with a connection each. */
    private fun site(answers: Map<String, String>): ServerSocket {
        val server = ServerSocket(0)
        thread(isDaemon = true) {
            while (!server.isClosed) runCatching {
                server.accept().use { c ->
                    val r = c.getInputStream().bufferedReader()
                    val path = r.readLine().split(' ')[1]
                    while (!r.readLine().isNullOrEmpty()) Unit
                    c.getOutputStream().write(("HTTP/1.1 " + (answers[path] ?: "404 Not Found\r\n\r\n")).replace("\r\n\r\n", "\r\nConnection: close\r\n\r\n").toByteArray())
                }
            }
        }
        return server
    }

    @Test fun webPages() = site(mapOf(
        "/old" to "301 Moved\r\nLocation: /page\r\n\r\n",
        "/page" to "200 OK\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Hi",
        "/loop" to "302 Found\r\nLocation: /loop\r\n\r\n",
        "/file" to "200 OK\r\nContent-Type: application/pdf\r\n\r\n%PDF",
        "/app" to "200 OK\r\nContent-Type: application/zip\r\n\r\nPK",
    )).use { web ->
        val at = "http://127.0.0.1:${web.localPort}"
        fun get(path: String) = prepare(text(at + path)).also { Shares.done(it.id) }.items.single()

        val s = prepare(text("$at/old").putExtra(Intent.EXTRA_SUBJECT, "A title"))
        val page = s.items.single()
        assertEquals(listOf("page", "A title", "$at/old", ""), listOf(page.kind, page.name, page.text, page.error))
        assertEquals("<p>Hi", page.file!!.readText())
        Shares.done(s.id)

        assertEquals("file.pdf", get("/file").name)
        for (p in listOf("/loop", "/missing", "/app")) assertEquals(p, "read", get(p).error)

        val words = prepare(text("Worth reading: $at/page"))
        assertEquals(listOf("page", "text"), words.items.map { it.kind })
        Shares.done(words.id)
    }
}
