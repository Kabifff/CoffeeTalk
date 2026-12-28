// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.content.Context
import com.google.android.gms.wearable.Wearable
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.runInterruptible
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject
import java.io.DataOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID

/** CoffeeTalk's answer to one question, spoken or typed. */
data class Reply(val chatId: String, val question: String, val answer: String, val viaPhone: Boolean, val title: String = "")

/** Couldn't even start talking to the computer this way, so it's safe to try the other way. */
private class NotReached(message: String) : IOException(message)

/**
 * Talks to your CoffeeTalk computer, straight from the watch when it can reach it (home Wi-Fi, or a
 * Cloudflare address over LTE), or through the phone when it can't (for example Tailscale, which has
 * no watch app): questions (a recording or typed text) and the conversation list and history.
 */
object Asker {
    /** Asks with a recording ([wav]) or typed [text]. */
    suspend fun ask(
        ctx: Context, s: Server, chatId: String, wav: ByteArray?, text: String = "", onRoute: (viaPhone: Boolean) -> Unit = {},
    ): Reply {
        // Each question has a name. If the connection drops while the computer is answering (the
        // screen turned off, Wi-Fi handed over to LTE), the computer still finishes the answer and
        // the watch, or the phone passing it on, collects it by name instead of losing it.
        val askId = UUID.randomUUID().toString()
        val order = if (Saved.route(ctx, s) == "phone") listOf("phone", "direct") else listOf("direct", "phone")
        var firstProblem: NotReached? = null
        for (r in order) {
            try {
                onRoute(r == "phone")
                val json = if (r == "phone") viaPhone(ctx, s, chatId, wav, text, askId) else directAny(s) { direct(s, it, chatId, wav, text, askId) }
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
        val o = runCatching { JSONObject(body) }.getOrElse { throw IOException("CoffeeTalk sent back something unexpected.") }
        o.optString("error").takeIf { it.isNotEmpty() }?.let { throw IOException(it) }
        return Reply(o.optString("chatId"), o.optString("question"), o.optString("answer"), viaPhone, o.optString("title"))
    }

    /** When natural voices last failed for a server, so the watch doesn't keep asking in vain. */
    private val speechFailed = mutableMapOf<String, Long>()

    /**
     * A sentence or two read aloud by the computer's natural voice, as a WAV file, or null when
     * it can't (no natural voice there, or the watch reaches the computer only through the phone,
     * which carries text but not sound). The watch's own voice reads instead then.
     */
    suspend fun speech(ctx: Context, s: Server, text: String): ByteArray? = withContext(Dispatchers.IO) {
        if (Saved.route(ctx, s) == "phone") return@withContext null
        val failed = synchronized(speechFailed) { speechFailed[s.url] ?: 0L }
        if (System.currentTimeMillis() - failed < 10 * 60_000) return@withContext null
        val wav = try {
            directAnyBytes(s) { base -> speechFrom(s, base, text) }
        } catch (e: CancellationException) {
            throw e // stopped by the person: the voice itself is fine
        } catch (e: Exception) {
            null
        }
        if (wav == null) synchronized(speechFailed) { speechFailed[s.url] = System.currentTimeMillis() }
        wav
    }

    private suspend fun speechFrom(s: Server, base: String, text: String): ByteArray = runInterruptible {
        val c = (URL(base + "api/voice/speak").openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"; doOutput = true; connectTimeout = 3500; readTimeout = 60_000
            setRequestProperty("Authorization", "Bearer ${s.token}")
            setRequestProperty("Content-Type", "application/json")
        }
        try {
            try {
                c.outputStream.use { it.write(JSONObject().put("text", text).toString().toByteArray(Charsets.UTF_8)) }
            } catch (e: IOException) {
                throw NotReached(e.message ?: "no connection")
            }
            if (c.responseCode != 200) throw IOException("no natural voice (${c.responseCode})")
            c.inputStream.use { it.readBytes() }.also { if (it.size < 44) throw IOException("empty sound") }
        } finally {
            c.disconnect()
        }
    }

    private suspend fun directAnyBytes(s: Server, use: suspend (base: String) -> ByteArray): ByteArray {
        var first: NotReached? = null
        for (u in s.urls.filterNot { it.contains(".ts.net") || Regex("""^https?://100\.""").containsMatchIn(it) }) {
            try {
                return use(u)
            } catch (e: NotReached) {
                if (first == null) first = e
            }
        }
        throw first ?: NotReached("no address the watch can reach by itself")
    }

    /** Your conversations, newest first (the same list as on the phone and computer). */
    suspend fun chats(ctx: Context, s: Server): List<ChatInfo> = Chats.list(read(ctx, s, "api/chats?brief=1&limit=${Chats.SHOWN}"))

    /** The last part of one conversation. */
    suspend fun conversation(ctx: Context, s: Server, id: String): Conversation =
        Chats.conversation(read(ctx, s, "api/chats/$id?brief=1&limit=${Chats.SHOWN}"))

    private suspend fun read(ctx: Context, s: Server, path: String): String {
        val order = if (Saved.route(ctx, s) == "phone") listOf("phone", "direct") else listOf("direct", "phone")
        var firstProblem: NotReached? = null
        for (r in order) {
            try {
                val body = if (r == "phone") readViaPhone(ctx, s, path) else directAny(s) { directRead(s, it, path) }
                Saved.setRoute(ctx, s, r)
                return body
            } catch (e: NotReached) {
                if (firstProblem == null) firstProblem = e
            }
        }
        throw IOException("Couldn't reach ${s.name}. Is the computer on, and is your phone nearby or the watch on Wi-Fi?", firstProblem)
    }

    private suspend fun directRead(s: Server, base: String, path: String): String = withContext(Dispatchers.IO) {
        val c = (URL(base + path).openConnection() as HttpURLConnection).apply {
            connectTimeout = 3500; readTimeout = 20_000
            setRequestProperty("Authorization", "Bearer ${s.token}")
            setRequestProperty("Accept", "application/json")
        }
        try {
            val code = try {
                runInterruptible { c.responseCode }
            } catch (e: IOException) {
                throw NotReached(e.message ?: "no connection")
            }
            runInterruptible {
                val body = (if (code in 200..299) c.inputStream else c.errorStream)?.use { it.readBytes().toString(Charsets.UTF_8) } ?: ""
                when {
                    code in 200..299 -> body
                    code == 401 -> throw IOException("The computer didn't accept the watch's key. Set up the watch again from the phone.")
                    else -> JSONObject().put("error", runCatching { JSONObject(body).optString("error") }.getOrNull()
                        ?.ifEmpty { null } ?: "CoffeeTalk answered $code").toString()
                }
            }
        } finally {
            c.disconnect()
        }
    }

    /**
     * Tries each of the computer's addresses the watch can use by itself (home Wi-Fi, Cloudflare).
     * Tailscale addresses are left to the phone: the watch has no Tailscale app.
     */
    private suspend fun directAny(s: Server, use: suspend (base: String) -> String): String {
        var first: NotReached? = null
        for (u in s.urls.filterNot { it.contains(".ts.net") || Regex("""^https?://100\.""").containsMatchIn(it) }) {
            try {
                return use(u)
            } catch (e: NotReached) {
                if (first == null) first = e
            }
        }
        throw first ?: NotReached("no address the watch can reach by itself")
    }

    private suspend fun direct(s: Server, base: String, chatId: String, wav: ByteArray?, text: String, askId: String): String = withContext(Dispatchers.IO) {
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
                send(c, boundary, chatId, wav, text)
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
                    else -> return JSONObject().put("error", "CoffeeTalk answered $code").toString()
                }
            } catch (e: IOException) {
                delay(3000)
            } finally {
                c.disconnect()
            }
        }
        return null
    }

    private suspend fun send(c: HttpURLConnection, boundary: String, chatId: String, wav: ByteArray?, text: String): String =
            runInterruptible {
                c.outputStream.use { o ->
                    fun field(k: String, v: String) =
                        o.write("--$boundary\r\nContent-Disposition: form-data; name=\"$k\"\r\n\r\n$v\r\n".toByteArray(Charsets.UTF_8))
                    if (chatId.isNotEmpty()) field("chatId", chatId)
                    if (text.isNotEmpty()) field("text", text)
                    if (wav != null && wav.isNotEmpty()) {
                        o.write("--$boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"speech.wav\"\r\nContent-Type: audio/wav\r\n\r\n".toByteArray())
                        o.write(wav)
                        o.write("\r\n".toByteArray())
                    }
                    o.write("--$boundary--\r\n".toByteArray())
                }
                val code = c.responseCode
                val body = (if (code in 200..299) c.inputStream else c.errorStream)?.use { it.readBytes().toString(Charsets.UTF_8) } ?: ""
                when {
                    code in 200..299 -> body
                    code == 401 -> throw IOException("The computer didn't accept the watch's key. Set up the watch again from the phone.")
                    else -> JSONObject().put("error", runCatching { JSONObject(body).optString("error") }.getOrNull()
                        ?.ifEmpty { null } ?: "CoffeeTalk answered $code").toString()
                }
            }

    private suspend fun viaPhone(ctx: Context, s: Server, chatId: String, wav: ByteArray?, text: String, askId: String): String {
        val header = JSONObject().put("url", s.url).put("token", s.token).put("chatId", chatId).put("text", text).put("ask", askId)
        return throughPhone(ctx, header, wav ?: ByteArray(0))
    }

    private suspend fun readViaPhone(ctx: Context, s: Server, path: String): String {
        val header = JSONObject().put("url", s.url).put("token", s.token).put("get", path).put("text", "")
        val body = throughPhone(ctx, header, ByteArray(0))
        // A phone with an older CoffeeTalk passes everything on as a question, which comes back empty.
        val oldPhone = body.trimStart().startsWith("{") &&
            runCatching { JSONObject(body).optString("error").startsWith("I didn't catch that") }.getOrDefault(false)
        if (oldPhone) throw IOException("Update CoffeeTalk on your phone to see your conversations through it.")
        return body
    }

    /** Sends [header] and [data] to the phone, which passes them on to the computer, and returns its answer. */
    private suspend fun throughPhone(ctx: Context, h: JSONObject, data: ByteArray): String {
        val nodes = try {
            Wearable.getNodeClient(ctx).connectedNodes.await()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            throw NotReached("no phone")
        }
        val phone = nodes.firstOrNull { it.isNearby } ?: nodes.firstOrNull() ?: throw NotReached("phone not connected")
        val cc = Wearable.getChannelClient(ctx)
        val channel = try {
            cc.openChannel(phone.id, Saved.ASK_PATH).await()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            throw NotReached("couldn't open a channel to the phone")
        }
        try {
            val header = h.toString().toByteArray(Charsets.UTF_8)
            val out = cc.getOutputStream(channel).await()
            withContext(Dispatchers.IO) {
                DataOutputStream(out).use { d -> d.writeInt(header.size); d.write(header); d.write(data) }
            }
            val input = cc.getInputStream(channel).await()
            // Not withTimeout: running out of time isn't being cancelled, and has to be said.
            return withTimeoutOrNull(330_000) {
                suspendCancellableCoroutine { cont ->
                    cont.invokeOnCancellation { runCatching { cc.close(channel) } }
                    Thread({
                        val r = runCatching { input.use { it.readBytes().toString(Charsets.UTF_8) } }
                        if (cont.isActive) cont.resumeWith(r)
                    }, "kaffeprat-phone-reply").apply { isDaemon = true }.start()
                }
            }?.ifEmpty { null } ?: throw IOException("The phone didn't answer. Is CoffeeTalk installed on it?")
        } finally {
            runCatching { cc.close(channel) }
        }
    }
}
