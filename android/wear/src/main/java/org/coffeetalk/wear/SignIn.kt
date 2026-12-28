// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.content.Context
import com.google.android.gms.wearable.Wearable
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runInterruptible
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL

/**
 * Signing the watch in to a CoffeeTalk computer, two ways:
 * - with the phone: the watch asks the phone, and the phone sends a watch key for every computer it's signed in to;
 * - on the watch: type the computer's address and a link code from CoffeeTalk on the computer
 *   (Account → Link a phone or watch). The watch trades the code for a sign-in, makes its own
 *   long-lived watch key with it, then signs that short sign-in out again.
 */
object SignIn {
    const val DEFAULT_PORT = 11500

    /**
     * The address as typed, made usable: "192.168.1.20" → "http://192.168.1.20:11500/",
     * "https://kp.example.com" stays as it is. Null if it can't be an address.
     */
    fun address(typed: String): String? {
        var t = typed.trim().replace(" ", "").trimEnd('/')
        if (t.isEmpty()) return null
        val hadScheme = t.startsWith("http://", true) || t.startsWith("https://", true)
        if (!hadScheme) t = "http://$t"
        val u = runCatching { URI(t) }.getOrNull() ?: return null
        val host = u.host?.lowercase() ?: return null
        if (host.isEmpty()) return null
        val port = when {
            u.port > 0 -> ":${u.port}"
            hadScheme -> "" // a full address, like a Cloudflare one: its own default port
            else -> ":$DEFAULT_PORT"
        }
        val path = (u.rawPath ?: "").trimEnd('/')
        return "${u.scheme.lowercase()}://$host$port$path/"
    }

    /** A link code as typed: letters only, any case, with or without the dash. */
    fun code(typed: String): String = typed.filter { it.isLetterOrDigit() }.uppercase()

    /** Signs in to the computer at [base] with a link [code], and returns it ready to save. */
    suspend fun withCode(base: String, code: String): Server = withContext(Dispatchers.IO) {
        val linked = call("POST", base + "api/link", JSONObject().put("code", code).put("device", "Watch"))
        val session = linked.getString("token")
        try {
            val key = call("POST", base + "api/me/keys", JSONObject().put("name", "Watch"), session).getString("secret")
            val urls = mutableListOf(base)
            linked.optJSONArray("addresses")?.let { a ->
                for (i in 0 until a.length()) a.optJSONObject(i)?.optString("url")?.takeIf { it.startsWith("http") }
                    ?.let { urls.add(it.trimEnd('/') + "/") }
            }
            val user = linked.optJSONObject("user")
            Server(
                name = linked.optString("computer").ifEmpty { URL(base).host },
                url = base,
                token = key,
                urls = urls.distinct(),
                user = user?.optString("displayName")?.ifEmpty { null } ?: user?.optString("username") ?: "",
            )
        } finally {
            // The watch key is what the watch keeps; the short sign-in isn't needed any more.
            runCatching { call("POST", base + "api/logout", JSONObject(), session) }
        }
    }

    private suspend fun call(method: String, url: String, body: JSONObject, token: String = ""): JSONObject {
        val c = (URL(url).openConnection() as HttpURLConnection).apply {
            requestMethod = method; doOutput = true; connectTimeout = 6000; readTimeout = 15_000
            setRequestProperty("Content-Type", "application/json")
            setRequestProperty("Accept", "application/json")
            setRequestProperty("X-Kaffeprat", "1")
            if (token.isNotEmpty()) setRequestProperty("Authorization", "Bearer $token")
        }
        try {
            val code = try {
                runInterruptible {
                    c.outputStream.use { it.write(body.toString().toByteArray(Charsets.UTF_8)) }
                    c.responseCode
                }
            } catch (e: IOException) {
                throw IOException("Couldn't reach ${URL(url).host}. Check the address, and that the watch is on the same Wi-Fi.")
            }
            val text = runInterruptible {
                (if (code in 200..299) c.inputStream else c.errorStream)?.use { it.readBytes().toString(Charsets.UTF_8) } ?: ""
            }
            val json = runCatching { JSONObject(text) }.getOrNull()
            if (code !in 200..299) {
                val msg = json?.optString("error")?.ifEmpty { null } ?: "CoffeeTalk answered $code"
                throw IOException(msg.replaceFirstChar { it.uppercase() } + ".")
            }
            return json ?: throw IOException("That address answered, but it isn't CoffeeTalk.")
        } finally {
            c.disconnect()
        }
    }

    /**
     * Asks the phone to set the watch up with every computer it's signed in to. Returns how many
     * it sent; they arrive as the usual setup from the phone.
     */
    suspend fun fromPhone(ctx: Context): Int {
        val nodes = runCatching { Wearable.getNodeClient(ctx).connectedNodes.await() }.getOrDefault(emptyList())
        val phone = nodes.firstOrNull { it.isNearby } ?: nodes.firstOrNull()
            ?: throw IOException("The watch isn't connected to your phone right now.")
        val cc = Wearable.getChannelClient(ctx)
        val channel = try {
            cc.openChannel(phone.id, Saved.SETUP_PATH).await()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            throw IOException("Couldn't talk to CoffeeTalk on your phone. Is it installed there?")
        }
        try {
            val input = cc.getInputStream(channel).await()
            // Read on a thread of its own: a channel's stream doesn't notice being interrupted.
            val text = withTimeoutOrNull(60_000) {
                suspendCancellableCoroutine { cont ->
                    cont.invokeOnCancellation { runCatching { cc.close(channel) } }
                    Thread({
                        val r = runCatching { input.use { it.readBytes().toString(Charsets.UTF_8) } }
                        if (cont.isActive) cont.resumeWith(r)
                    }, "kaffeprat-phone-setup").apply { isDaemon = true }.start()
                }
            }
            if (text.isNullOrBlank()) throw IOException("Your phone didn't answer. Update CoffeeTalk on your phone, then try again.")
            val r = JSONObject(text)
            if (!r.optBoolean("ok")) throw IOException(r.optString("error").ifEmpty { "Your phone couldn't set up the watch." })
            return r.optInt("count", 1)
        } finally {
            runCatching { cc.close(channel) }
        }
    }
}
