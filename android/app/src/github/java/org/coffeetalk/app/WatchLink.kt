// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.Context
import android.net.Uri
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
import java.io.DataOutputStream
import java.io.File
import java.io.InputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

/**
 * Connects the CoffeeTalk watch app to your CoffeeTalk computer.
 *
 * Setting up: the phone (linked to the computer, or signed in to it in the app) asks the computer for
 * an API key for the watch, on the same account, then hands the computer's addresses and the key to
 * the watch over the Wear OS Data Layer.
 * Relaying: when the watch can't reach the computer itself (for example over Tailscale, which has no
 * watch app), it sends its recording to the phone, and the phone passes it on.
 */
object WatchLink {
    const val CONFIG_PATH = "/kaffeprat/config"
    const val ASK_PATH = "/kaffeprat/ask"
    const val SETUP_PATH = "/kaffeprat/setup"
    const val UPDATE_PATH = "/kaffeprat/watch-update"

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("kaffeprat", Context.MODE_PRIVATE)

    private fun savedServerUrls(ctx: Context): Set<String> {
        val list = Computers.list(ctx)
        return (0 until list.length()).flatMap { Computers.urlsOf(list.getJSONObject(it)) }.toSet()
    }

    /** Whether a Wear OS watch is connected to this phone right now. Runs off the main thread. */
    fun hasWatch(ctx: Context): Boolean = runCatching {
        Tasks.await(Wearable.getNodeClient(ctx).connectedNodes, 5, TimeUnit.SECONDS).isNotEmpty()
    }.getOrDefault(false)

    /** Makes a watch key on the computer at [url] and sends it to the watch. Runs off the main thread. */
    fun sendToWatch(ctx: Context, name: String, url: String): JSONObject {
        val base = url.trimEnd('/') + "/"
        // A linked computer: the phone's own sign-in makes the key. Otherwise the app's browser sign-in.
        val computer = Computers.get(ctx, Computers.indexOf(ctx, base))
        val token = computer?.optString("token") ?: ""
        val cookie = CookieManager.getInstance().getCookie(base)
        if (token.isEmpty() && cookie == null) return JSONObject().put("ok", false).put("error", "Open this computer in the app and sign in first.")
        var user = computer?.optString("user") ?: ""
        val key = try {
            val c = (URL(base + "api/me/keys").openConnection() as HttpURLConnection).apply {
                requestMethod = "POST"; doOutput = true; connectTimeout = 8000; readTimeout = 15000
                setRequestProperty("Content-Type", "application/json")
                setRequestProperty("X-Kaffeprat", "1")
                if (token.isNotEmpty()) setRequestProperty("Authorization", "Bearer $token") else setRequestProperty("Cookie", cookie)
            }
            c.outputStream.use { it.write(JSONObject().put("name", "Galaxy Watch").toString().toByteArray()) }
            if (c.responseCode == 401) return JSONObject().put("ok", false).put("error", "Sign in to this computer in the app first.")
            val body = c.inputStream.use { it.readBytes().toString(Charsets.UTF_8) }
            JSONObject(body).getString("secret")
        } catch (e: Exception) {
            return JSONObject().put("ok", false).put("error", "Couldn't reach ${URL(base).host}: ${e.message}")
        }
        if (user.isEmpty()) user = runCatching {
            Computers.http("GET", base + "api/me", token = key, timeout = 5000).json().optString("displayName")
        }.getOrDefault("")
        // Every address the phone knows for this computer, so the watch can try home Wi-Fi and
        // Cloudflare by itself and use the phone for the rest.
        val urls = JSONArray((listOf(base) + (computer?.let { Computers.urlsOf(it) } ?: emptyList())).distinct())
        // Remember every computer the watch knows, so adding one doesn't forget the others.
        val known = runCatching { JSONArray(prefs(ctx).getString("watchServers", "[]")) }.getOrDefault(JSONArray())
        val merged = JSONArray()
        for (i in 0 until known.length()) {
            val k = known.getJSONObject(i)
            if (k.optString("url") != base && k.optString("name") != name) merged.put(k)
        }
        merged.put(JSONObject().put("name", name).put("url", base).put("urls", urls).put("token", key).put("user", user))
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

    /**
     * Sends a question (text, or a WAV recording) to CoffeeTalk and returns its JSON answer. [askId] names it: if the connection drops while the
     * answer is being written (the phone changes networks, the screen turns off), the computer
     * still finishes it, and the phone collects it by name.
     */
    fun ask(url: String, token: String, chatId: String, text: String, wav: ByteArray?, askId: String = ""): String {
        val base = url.trimEnd('/') + "/"
        val c = (URL(base + "api/voice/ask").openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"; doOutput = true; connectTimeout = 10000; readTimeout = 300000
            setRequestProperty("Authorization", "Bearer $token")
            if (askId.isNotEmpty()) setRequestProperty("X-Kaffeprat-Ask", askId)
        }
        return try {
            send(c, chatId, text, wav)
        } catch (e: IOException) {
            if (askId.isEmpty()) throw e
            collect(base, token, askId) ?: throw e
        } finally {
            c.disconnect()
        }
    }

    /** Waits for the answer to a named question, for up to six minutes. Null if it never arrived. */
    fun collect(base: String, token: String, askId: String): String? {
        val until = System.currentTimeMillis() + 6 * 60_000
        while (System.currentTimeMillis() < until) {
            val a = try {
                Computers.http("GET", base + "api/voice/ask/" + Uri.encode(askId), token = token, timeout = 8000,
                    readTimeout = 35_000) // the computer waits up to 25 seconds for the answer before saying "not yet"
            } catch (e: IOException) {
                Thread.sleep(3000) // no connection right now; try again shortly
                continue
            }
            when (a.code) {
                200 -> return a.body
                202 -> continue // still being written
                404 -> return null
                else -> return JSONObject().put("error", a.error()).toString()
            }
        }
        return null
    }

    private fun send(c: HttpURLConnection, chatId: String, text: String, wav: ByteArray?): String {
        val boundary = "kp" + System.nanoTime()
        c.setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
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
        else JSONObject().put("error", runCatching { JSONObject(body).optString("error") }.getOrNull()?.ifEmpty { null } ?: "CoffeeTalk answered ${c.responseCode}").toString()
    }

    /** What the watch may read through the phone: its short conversation list and one conversation. */
    private val WATCH_READS = Regex("""api/chats(/[A-Za-z0-9_-]{1,64})?\?brief=1(&limit=\d{1,3})?""")

    private fun read(base: String, token: String, path: String): String {
        val a = Computers.http("GET", base.trimEnd('/') + "/" + path, token = token, timeout = 10000)
        return if (a.code in 200..299) a.body else JSONObject().put("error", a.error()).toString()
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

    /** Handles one relayed question (or conversation read) from the watch. */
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
                val get = h.optString("get")
                reply = when {
                    url !in known -> JSONObject().put("error", "This phone doesn't know that computer. Set up the watch again from the phone.").toString()
                    // The watch's conversation list and history: only these reads are passed on.
                    get.isNotEmpty() && !WATCH_READS.matches(get) -> JSONObject().put("error", "The phone won't pass that on.").toString()
                    else -> {
                        // Whichever of the computer's addresses works from here (Tailscale when away from home).
                        val target = runCatching { Computers.bestUrlFor(ctx, url) }.getOrNull() ?: url
                        if (get.isNotEmpty()) read(target, h.optString("token"), get)
                        else ask(target, h.optString("token"), h.optString("chatId"), h.optString("text"), wav, h.optString("ask"))
                    }
                }
            } catch (e: Exception) {
                reply = JSONObject().put("error", "The phone couldn't reach CoffeeTalk: ${e.message}").toString()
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

    /**
     * The watch asked to be set up ("Sign in with phone" on the watch): makes a watch key on every
     * computer this phone is signed in to and sends them over, then tells the watch how it went.
     */
    fun setupFromWatch(ctx: Context, channel: ChannelClient.Channel) {
        val cc = Wearable.getChannelClient(ctx)
        thread(name = "kaffeprat-watch-setup", isDaemon = true) {
            val reply = try {
                val list = Computers.list(ctx)
                var sent = 0
                var problem = ""
                for (i in 0 until list.length()) {
                    val o = list.getJSONObject(i)
                    val url = o.optString("url")
                    if (url.isEmpty()) continue
                    val r = sendToWatch(ctx, o.optString("name").ifEmpty { URL(url).host }, url)
                    if (r.optBoolean("ok")) sent++ else if (problem.isEmpty()) problem = r.optString("error")
                }
                when {
                    sent > 0 -> JSONObject().put("ok", true).put("count", sent)
                    list.length() == 0 -> JSONObject().put("ok", false)
                        .put("error", "CoffeeTalk on your phone isn't connected to a computer yet. Add one in the phone app first.")
                    else -> JSONObject().put("ok", false).put("error", problem.ifEmpty { "The phone couldn't set up the watch." })
                }
            } catch (e: Exception) {
                JSONObject().put("ok", false).put("error", "The phone couldn't set up the watch: ${e.message}")
            }
            try {
                val out = Tasks.await(cc.getOutputStream(channel), 15, TimeUnit.SECONDS)
                out.write(reply.toString().toByteArray(Charsets.UTF_8))
                out.close()
            } catch (_: Exception) {
            } finally {
                runCatching { cc.close(channel) }
            }
        }
    }
}

/**
 * Watch updates: installing the watch app the first time takes a computer or a sideloading app,
 * but after that the watch gets new versions through the phone. The watch asks, saying its version;
 * the phone gets the watch app from the same GitHub release it updates itself from, checks its
 * SHA-256, and sends it over: a JSON header, then the APK. The watch installs it with Android's
 * own installer, which checks it's signed with the same key.
 */
object WatchUpdates {
    fun send(ctx: Context, channel: ChannelClient.Channel) {
        val cc = Wearable.getChannelClient(ctx)
        thread(name = "kaffeprat-watch-update", isDaemon = true) {
            try {
                val input = DataInputStream(Tasks.await(cc.getInputStream(channel), 15, TimeUnit.SECONDS))
                val len = input.readInt()
                if (len !in 1..4096) throw IllegalArgumentException("bad request")
                val watchVersion = JSONObject(String(ByteArray(len).also { input.readFully(it) }, Charsets.UTF_8)).optString("version")
                var apk: File? = null
                val header = try {
                    val info = Updater.wearInfo(ctx)
                    when {
                        info == null -> JSONObject().put("ok", false).put("error", "The newest CoffeeTalk release has no watch app.")
                        !Updater.newer(info.version, watchVersion) -> JSONObject().put("ok", false).put("current", true).put("version", info.version)
                        else -> {
                            // A fixed name (the version comes from the network); the checksum tells whether a copy is current.
                            val f = File(File(ctx.cacheDir, "watch-updates"), "CoffeeTalk-wear-os.apk")
                            Updater.downloadChecked(info, f)
                            apk = f
                            JSONObject().put("ok", true).put("version", info.version).put("sha256", info.sha256).put("size", f.length())
                        }
                    }
                } catch (e: Exception) {
                    JSONObject().put("ok", false).put("error", "The phone couldn't get the watch app: ${e.message}")
                }
                val out = DataOutputStream(Tasks.await(cc.getOutputStream(channel), 15, TimeUnit.SECONDS))
                out.use { o ->
                    val h = header.toString().toByteArray(Charsets.UTF_8)
                    o.writeInt(h.size)
                    o.write(h)
                    apk?.inputStream()?.use { it.copyTo(o, 1 shl 16) }
                }
            } catch (_: Exception) {
            } finally {
                runCatching { cc.close(channel) }
            }
        }
    }
}

/** Wakes up when the watch opens a channel to ask something through the phone, to be set up, or for an update. */
class WatchRelayService : WearableListenerService() {
    override fun onChannelOpened(channel: ChannelClient.Channel) {
        when (channel.path) {
            WatchLink.ASK_PATH -> WatchLink.relay(this, channel)
            WatchLink.SETUP_PATH -> WatchLink.setupFromWatch(this, channel)
            WatchLink.UPDATE_PATH -> WatchUpdates.send(this, channel)
        }
    }
}
