// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.app

import android.content.Context
import android.webkit.CookieManager
import com.google.android.gms.tasks.Tasks
import com.google.android.gms.wearable.ChannelClient
import com.google.android.gms.wearable.PutDataMapRequest
import com.google.android.gms.wearable.Wearable
import com.google.android.gms.wearable.WearableListenerService
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

/**
 * Connects the Kaffeprat watch app to your Kaffeprat computer.
 *
 * Setting up: the phone (already signed in to the computer in the app) asks the computer for an API
 * key named for the watch, then hands the address and key to the watch over the Wear OS Data Layer.
 * Relaying: when the watch can't reach the computer itself (for example over Tailscale, which has no
 * watch app), it sends its recording to the phone, and the phone passes it on.
 */
object WatchLink {
    const val CONFIG_PATH = "/kaffeprat/config"
    const val ASK_PATH = "/kaffeprat/ask"

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("kaffeprat", Context.MODE_PRIVATE)

    private fun savedServerUrls(ctx: Context): Set<String> {
        val list = runCatching { JSONArray(prefs(ctx).getString("servers", "[]")) }.getOrDefault(JSONArray())
        return (0 until list.length()).map { list.getJSONObject(it).optString("url").trimEnd('/') + "/" }.toSet()
    }

    /** Makes a watch key on the computer at [url] and sends it to the watch. Runs off the main thread. */
    fun sendToWatch(ctx: Context, name: String, url: String): JSONObject {
        val base = url.trimEnd('/') + "/"
        val cookie = CookieManager.getInstance().getCookie(base)
            ?: return JSONObject().put("ok", false).put("error", "Open this computer in the app and sign in first.")
        val key = try {
            val c = (URL(base + "api/me/keys").openConnection() as HttpURLConnection).apply {
                requestMethod = "POST"; doOutput = true; connectTimeout = 8000; readTimeout = 15000
                setRequestProperty("Content-Type", "application/json")
                setRequestProperty("X-Kaffeprat", "1")
                setRequestProperty("Cookie", cookie)
            }
            c.outputStream.use { it.write(JSONObject().put("name", "Galaxy Watch").toString().toByteArray()) }
            if (c.responseCode == 401) return JSONObject().put("ok", false).put("error", "Sign in to this computer in the app first.")
            val body = c.inputStream.use { it.readBytes().toString(Charsets.UTF_8) }
            JSONObject(body).getString("secret")
        } catch (e: Exception) {
            return JSONObject().put("ok", false).put("error", "Couldn't reach ${URL(base).host}: ${e.message}")
        }
        // Remember every computer the watch knows, so adding one doesn't forget the others.
        val known = runCatching { JSONArray(prefs(ctx).getString("watchServers", "[]")) }.getOrDefault(JSONArray())
        val merged = JSONArray()
        for (i in 0 until known.length()) if (known.getJSONObject(i).optString("url") != base) merged.put(known.getJSONObject(i))
        merged.put(JSONObject().put("name", name).put("url", base).put("token", key))
        prefs(ctx).edit().putString("watchServers", merged.toString()).apply()
        return try {
            Tasks.await(Wearable.getDataClient(ctx).putDataItem(configRequest(ctx, merged.toString())), 15, TimeUnit.SECONDS)
            val nodes = runCatching { Tasks.await(Wearable.getNodeClient(ctx).connectedNodes, 5, TimeUnit.SECONDS) }.getOrDefault(emptyList())
            if (nodes.isEmpty()) JSONObject().put("ok", true).put("note", "Saved. Your watch will get it next time it connects to this phone.")
            else JSONObject().put("ok", true).put("note", "Sent to ${nodes.joinToString { it.displayName }}.")
        } catch (e: Exception) {
            JSONObject().put("ok", false).put("error", "Couldn't reach the watch: ${e.message ?: "is Google Play services on the phone?"}")
        }
    }

    private fun configRequest(ctx: Context, servers: String) = PutDataMapRequest.create(CONFIG_PATH).apply {
        dataMap.putString("servers", servers)
        dataMap.putString("phoneVersion", Updater.current(ctx))
        dataMap.putLong("updated", System.currentTimeMillis())
    }.asPutDataRequest().setUrgent()

    /** Tells the watch this phone's app version (so it can say when its own app is out of date). */
    fun refreshWatch(ctx: Context) {
        val servers = prefs(ctx).getString("watchServers", "") ?: ""
        val v = Updater.current(ctx)
        if (servers.isEmpty() || prefs(ctx).getString("watchToldVersion", "") == v) return
        thread(name = "kaffeprat-watch-refresh", isDaemon = true) {
            runCatching {
                Tasks.await(Wearable.getDataClient(ctx).putDataItem(configRequest(ctx, servers)), 15, TimeUnit.SECONDS)
                prefs(ctx).edit().putString("watchToldVersion", v).apply()
            }
        }
    }

    /** Sends a question (text, or a WAV recording) to Kaffeprat and returns its JSON answer. */
    fun ask(url: String, token: String, chatId: String, text: String, wav: ByteArray?): String {
        val boundary = "kp" + System.nanoTime()
        val c = (URL(url.trimEnd('/') + "/api/voice/ask").openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"; doOutput = true; connectTimeout = 10000; readTimeout = 300000
            setRequestProperty("Authorization", "Bearer $token")
            setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
        }
        c.outputStream.use { o ->
            fun field(k: String, v: String) {
                o.write("--$boundary\r\nContent-Disposition: form-data; name=\"$k\"\r\n\r\n$v\r\n".toByteArray())
            }
            if (chatId.isNotEmpty()) field("chatId", chatId)
            if (text.isNotEmpty()) field("text", text)
            if (wav != null && wav.isNotEmpty()) {
                o.write("--$boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"speech.wav\"\r\nContent-Type: audio/wav\r\n\r\n".toByteArray())
                o.write(wav)
                o.write("\r\n".toByteArray())
            }
            o.write("--$boundary--\r\n".toByteArray())
        }
        val stream = if (c.responseCode in 200..299) c.inputStream else c.errorStream
        val body = stream?.use { it.readBytes().toString(Charsets.UTF_8) } ?: "{}"
        return if (c.responseCode in 200..299) body
        else JSONObject().put("error", runCatching { JSONObject(body).optString("error") }.getOrNull()?.ifEmpty { null } ?: "Kaffeprat answered ${c.responseCode}").toString()
    }

    fun readAll(input: InputStream): ByteArray {
        val out = ByteArrayOutputStream()
        val buf = ByteArray(16384)
        while (true) {
            val n = input.read(buf)
            if (n < 0) break
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    /** Handles one relayed question from the watch. */
    fun relay(ctx: Context, channel: ChannelClient.Channel) {
        val cc = Wearable.getChannelClient(ctx)
        thread(name = "kaffeprat-relay", isDaemon = true) {
            var reply = JSONObject().put("error", "The phone couldn't pass that on.").toString()
            try {
                val input = DataInputStream(Tasks.await(cc.getInputStream(channel), 15, TimeUnit.SECONDS))
                val headerLen = input.readInt()
                if (headerLen !in 1..65536) throw IllegalArgumentException("bad request")
                val header = ByteArray(headerLen).also { input.readFully(it) }
                val h = JSONObject(String(header, Charsets.UTF_8))
                val wav = readAll(input)
                val url = h.optString("url").trimEnd('/') + "/"
                // Only pass questions on to computers this phone already knows.
                val known = savedServerUrls(ctx) + runCatching {
                    val ws = JSONArray(prefs(ctx).getString("watchServers", "[]"))
                    (0 until ws.length()).map { ws.getJSONObject(it).optString("url") }
                }.getOrDefault(emptyList())
                reply = if (url !in known) JSONObject().put("error", "This phone doesn't know that computer. Set up the watch again from the phone.").toString()
                else ask(url, h.optString("token"), h.optString("chatId"), h.optString("text"), wav)
            } catch (e: Exception) {
                reply = JSONObject().put("error", "The phone couldn't reach Kaffeprat: ${e.message}").toString()
            }
            try {
                val out = Tasks.await(cc.getOutputStream(channel), 15, TimeUnit.SECONDS)
                out.write(reply.toByteArray(Charsets.UTF_8))
                out.close()
            } catch (_: Exception) {
            } finally {
                runCatching { cc.close(channel) }
            }
        }
    }
}

/** Wakes up when the watch opens a channel to ask something through the phone. */
class WatchRelayService : WearableListenerService() {
    override fun onChannelOpened(channel: ChannelClient.Channel) {
        if (channel.path == WatchLink.ASK_PATH) WatchLink.relay(this, channel)
    }
}
