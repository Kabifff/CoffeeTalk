// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.content.Context
import com.google.android.gms.wearable.Wearable
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runInterruptible
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import org.json.JSONObject
import java.io.DataOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID

/** Kaffeprat's answer to one spoken question. */
data class Reply(val chatId: String, val question: String, val answer: String, val viaPhone: Boolean)

/** Couldn't even start talking to the computer this way, so it's safe to try the other way. */
private class NotReached(message: String) : IOException(message)

/**
 * Sends a recorded question to your Kaffeprat computer, straight from the watch when it can reach it
 * (home Wi-Fi, or a Cloudflare address over LTE), or through the phone when it can't (for example
 * Tailscale, which has no watch app).
 */
object Asker {
    suspend fun ask(ctx: Context, s: Server, chatId: String, wav: ByteArray, onRoute: (viaPhone: Boolean) -> Unit): Reply {
        // Each question has a name. If the connection drops while the computer is answering (the
        // screen turned off, Wi-Fi handed over to LTE), the computer still finishes the answer and
        // the watch, or the phone passing it on, collects it by name instead of losing it.
        val askId = UUID.randomUUID().toString()
        val order = if (Saved.route(ctx, s) == "phone") listOf("phone", "direct") else listOf("direct", "phone")
        var firstProblem: NotReached? = null
        for (r in order) {
            try {
                onRoute(r == "phone")
                val json = if (r == "phone") viaPhone(ctx, s, chatId, wav, askId) else directAny(s, chatId, wav, askId)
                Saved.setRoute(ctx, s, r)
                return parse(json, r == "phone")
            } catch (e: NotReached) {
                if (firstProblem == null) firstProblem = e
            }
        }
        throw IOException(
            "Couldn't reach ${s.name}. Is the computer on, and is your phone nearby or the watch on Wi-Fi?",
            firstProblem,
        )
    }

    private fun parse(body: String, viaPhone: Boolean): Reply {
        val o = runCatching { JSONObject(body) }.getOrElse { throw IOException("Kaffeprat sent back something unexpected.") }
        o.optString("error").takeIf { it.isNotEmpty() }?.let { throw IOException(it) }
        return Reply(o.optString("chatId"), o.optString("question"), o.optString("answer"), viaPhone)
    }

    /**
     * Tries each of the computer's addresses the watch can use by itself (home Wi-Fi, Cloudflare).
     * Tailscale addresses are left to the phone: the watch has no Tailscale app.
     */
    private suspend fun directAny(s: Server, chatId: String, wav: ByteArray, askId: String): String {
        var first: NotReached? = null
        for (u in s.urls.filterNot { it.contains(".ts.net") || Regex("""^https?://100\.""").containsMatchIn(it) }) {
            try {
                return direct(s, u, chatId, wav, askId)
            } catch (e: NotReached) {
                if (first == null) first = e
            }
        }
        throw first ?: NotReached("no address the watch can reach by itself")
    }

    private suspend fun direct(s: Server, base: String, chatId: String, wav: ByteArray, askId: String): String = withContext(Dispatchers.IO) {
        val boundary = "kp" + System.nanoTime()
        val c = (URL(base + "api/voice/ask").openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"; doOutput = true; connectTimeout = 3500; readTimeout = 300_000
            setRequestProperty("Authorization", "Bearer ${s.token}")
            setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
            setRequestProperty("X-Kaffeprat-Ask", askId)
            setChunkedStreamingMode(0)
        }
        try {
            try { c.connect() } catch (e: IOException) { throw NotReached(e.message ?: "no connection") }
            try {
                send(c, boundary, chatId, wav)
            } catch (e: IOException) {
                if (e.message?.startsWith("The computer didn't accept") == true) throw e
                // Dropped part-way: the computer carries on, so collect the answer by name.
                collect(s, base, askId) ?: throw e
            }
        } finally {
            c.disconnect()
        }
    }

    /** Waits for the answer to a named question, for up to six minutes. Null if it never arrived. */
    private suspend fun collect(s: Server, base: String, askId: String): String? {
        val until = System.currentTimeMillis() + 6 * 60_000
        while (System.currentTimeMillis() < until) {
            val c = (URL(base + "api/voice/ask/" + askId).openConnection() as HttpURLConnection).apply {
                connectTimeout = 5000; readTimeout = 35_000
                setRequestProperty("Authorization", "Bearer ${s.token}")
            }
            val code = try {
                runInterruptible { c.responseCode }
            } catch (e: IOException) {
                c.disconnect()
                delay(3000) // no connection right now; try again shortly
                continue
            }
            try {
                when (code) {
                    200 -> return runInterruptible { c.inputStream.use { it.readBytes().toString(Charsets.UTF_8) } }
                    202 -> continue // still being written
                    404 -> return null // the question never arrived
                    else -> return JSONObject().put("error", "Kaffeprat answered $code").toString()
                }
            } catch (e: IOException) {
                delay(3000)
            } finally {
                c.disconnect()
            }
        }
        return null
    }

    private suspend fun send(c: HttpURLConnection, boundary: String, chatId: String, wav: ByteArray): String =
            runInterruptible {
                c.outputStream.use { o ->
                    if (chatId.isNotEmpty()) {
                        o.write("--$boundary\r\nContent-Disposition: form-data; name=\"chatId\"\r\n\r\n$chatId\r\n".toByteArray())
                    }
                    o.write("--$boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"speech.wav\"\r\nContent-Type: audio/wav\r\n\r\n".toByteArray())
                    o.write(wav)
                    o.write("\r\n--$boundary--\r\n".toByteArray())
                }
                val code = c.responseCode
                val body = (if (code in 200..299) c.inputStream else c.errorStream)?.use { it.readBytes().toString(Charsets.UTF_8) } ?: ""
                when {
                    code in 200..299 -> body
                    code == 401 -> throw IOException("The computer didn't accept the watch's key. Set up the watch again from the phone.")
                    else -> JSONObject().put("error", runCatching { JSONObject(body).optString("error") }.getOrNull()
                        ?.ifEmpty { null } ?: "Kaffeprat answered $code").toString()
                }
            }

    private suspend fun viaPhone(ctx: Context, s: Server, chatId: String, wav: ByteArray, askId: String): String {
        val nodes = try {
            Wearable.getNodeClient(ctx).connectedNodes.await()
        } catch (e: Exception) {
            throw NotReached("no phone")
        }
        val phone = nodes.firstOrNull { it.isNearby } ?: nodes.firstOrNull() ?: throw NotReached("phone not connected")
        val cc = Wearable.getChannelClient(ctx)
        val channel = try {
            cc.openChannel(phone.id, Saved.ASK_PATH).await()
        } catch (e: Exception) {
            throw NotReached("couldn't open a channel to the phone")
        }
        try {
            val header = JSONObject().put("url", s.url).put("token", s.token).put("chatId", chatId).put("text", "").put("ask", askId)
                .toString().toByteArray(Charsets.UTF_8)
            val out = cc.getOutputStream(channel).await()
            withContext(Dispatchers.IO) {
                DataOutputStream(out).use { d -> d.writeInt(header.size); d.write(header); d.write(wav) }
            }
            val input = cc.getInputStream(channel).await()
            return withTimeout(330_000) {
                suspendCancellableCoroutine { cont ->
                    cont.invokeOnCancellation { runCatching { cc.close(channel) } }
                    Thread({
                        val r = runCatching { input.use { it.readBytes().toString(Charsets.UTF_8) } }
                        if (cont.isActive) cont.resumeWith(r)
                    }, "kaffeprat-phone-reply").apply { isDaemon = true }.start()
                }
            }.ifEmpty { throw IOException("The phone didn't answer. Is Kaffeprat installed on it?") }
        } finally {
            runCatching { cc.close(channel) }
        }
    }
}
