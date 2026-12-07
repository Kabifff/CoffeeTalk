// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.content.Context
import com.google.android.gms.wearable.Wearable
import kotlinx.coroutines.Dispatchers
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
        val order = if (Saved.route(ctx, s) == "phone") listOf("phone", "direct") else listOf("direct", "phone")
        var firstProblem: NotReached? = null
        for (r in order) {
            try {
                onRoute(r == "phone")
                val json = if (r == "phone") viaPhone(ctx, s, chatId, wav) else directAny(s, chatId, wav)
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
    private suspend fun directAny(s: Server, chatId: String, wav: ByteArray): String {
        var first: NotReached? = null
        for (u in s.urls.filterNot { it.contains(".ts.net") || Regex("""^https?://100\.""").containsMatchIn(it) }) {
            try {
                return direct(s, u, chatId, wav)
            } catch (e: NotReached) {
                if (first == null) first = e
            }
        }
        throw first ?: NotReached("no address the watch can reach by itself")
    }

    private suspend fun direct(s: Server, base: String, chatId: String, wav: ByteArray): String = withContext(Dispatchers.IO) {
        val boundary = "kp" + System.nanoTime()
        val c = (URL(base + "api/voice/ask").openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"; doOutput = true; connectTimeout = 3500; readTimeout = 300_000
            setRequestProperty("Authorization", "Bearer ${s.token}")
            setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
            setChunkedStreamingMode(0)
        }
        try {
            try { c.connect() } catch (e: IOException) { throw NotReached(e.message ?: "no connection") }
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
        } finally {
            c.disconnect()
        }
    }

    private suspend fun viaPhone(ctx: Context, s: Server, chatId: String, wav: ByteArray): String {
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
            val header = JSONObject().put("url", s.url).put("token", s.token).put("chatId", chatId).put("text", "")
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
