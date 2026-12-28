// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.Context
import android.net.Uri
import android.os.Build
import android.webkit.CookieManager
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Callable
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.regex.Pattern

/**
 * The CoffeeTalk computers this phone uses. Everything runs on the computer: its models, tools and
 * internet connection, and the chats are kept there. The phone only remembers how to reach it.
 *
 * A computer linked with a code (Account → Your phone and watch on the computer) has a sign-in of
 * its own for this phone, and every address it can be reached at: home Wi-Fi, Tailscale and
 * Cloudflare. The phone uses whichever works where it is, signed in to the same account each time,
 * so nobody types a password on the phone.
 *
 * Each computer is a JSON object in the "servers" list: name, url (the address used last), urls
 * (all of them), token (the phone's sign-in, for linked computers) and user (who it's signed in as).
 */
object Computers {
    private const val COOKIE = "kp_session"

    /** A plain web address: http or https, a name or number, perhaps a port. No sign-in or odd characters in it. */
    private val ADDRESS = Pattern.compile("https?://(\\[[0-9a-f:.]+(%[0-9a-z._~-]+)?]|[^\\s/?#@:\\\\\\[\\]]+)(:[0-9]{1,5})?/[^\\s\\\\]*", Pattern.CASE_INSENSITIVE)

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("kaffeprat", Context.MODE_PRIVATE)

    fun list(ctx: Context): JSONArray =
        runCatching { JSONArray(prefs(ctx).getString("servers", "[]")) }.getOrDefault(JSONArray())

    private fun save(ctx: Context, list: JSONArray) = prefs(ctx).edit().putString("servers", list.toString()).commit()

    /** Changes the saved list in one step, so two changes at once can't undo each other. */
    @Synchronized
    private fun <T> change(ctx: Context, fn: (JSONArray) -> T): T {
        val list = list(ctx)
        val r = fn(list)
        save(ctx, list)
        return r
    }

    fun clean(url: String) = url.trim().trimEnd('/') + "/"

    /** Every address of a computer, nearest first. */
    fun urlsOf(o: JSONObject): List<String> {
        val out = mutableListOf<String>()
        o.optJSONArray("urls")?.let { a -> for (i in 0 until a.length()) a.optString(i).takeIf { it.startsWith("http") }?.let { out.add(clean(it)) } }
        o.optString("url").takeIf { it.startsWith("http") }?.let { if (clean(it) !in out) out.add(clean(it)) }
        return out.distinct()
    }

    /** The list for the start page: no sign-in tokens, just whether each computer is linked. */
    fun forPage(ctx: Context): JSONArray {
        val list = list(ctx)
        val out = JSONArray()
        for (i in 0 until list.length()) {
            val o = list.getJSONObject(i)
            out.put(JSONObject().put("name", o.optString("name")).put("url", o.optString("url"))
                .put("urls", JSONArray(urlsOf(o))).put("user", o.optString("user"))
                .put("linked", o.optString("token").isNotEmpty()))
        }
        return out
    }

    fun remove(ctx: Context, index: Int) {
        change(ctx) { list ->
            if (index in 0 until list.length()) list.remove(index)
            Unit
        }
    }

    /** Adds a computer by address alone (signing in happens in its own page). */
    fun add(ctx: Context, name: String, url: String) {
        change(ctx) { list ->
            val u = clean(url)
            if ((0 until list.length()).none { u in urlsOf(list.getJSONObject(it)) }) {
                list.put(JSONObject().put("name", name).put("url", u).put("urls", JSONArray(listOf(u))))
            }
            Unit
        }
    }

    /** The saved computer that has this address, or -1. */
    fun indexOf(ctx: Context, url: String): Int {
        val host = runCatching { Uri.parse(url).host }.getOrNull() ?: return -1
        val list = list(ctx)
        for (i in 0 until list.length()) {
            if (urlsOf(list.getJSONObject(i)).any { Uri.parse(it).host == host }) return i
        }
        return -1
    }

    fun get(ctx: Context, index: Int): JSONObject? = list(ctx).optJSONObject(index)

    class Answer(val code: Int, val body: String) {
        fun json(): JSONObject = runCatching { JSONObject(body) }.getOrDefault(JSONObject())
        fun error(): String = json().optString("error").ifEmpty { "CoffeeTalk answered $code" }
    }

    /** One request to a CoffeeTalk computer. Throws IOException when it can't be reached at all. */
    fun http(method: String, url: String, body: JSONObject? = null, token: String = "", timeout: Int = 6000, readTimeout: Int = timeout + 6000): Answer {
        if (!ADDRESS.matcher(url).matches()) throw IOException("That isn't a web address")
        val c = (URL(url).openConnection() as HttpURLConnection).apply {
            requestMethod = method
            connectTimeout = timeout
            this.readTimeout = readTimeout
            setRequestProperty("X-Kaffeprat", "1")
            setRequestProperty("Accept", "application/json")
            if (token.isNotEmpty()) setRequestProperty("Authorization", "Bearer $token")
            if (body != null) {
                doOutput = true
                setRequestProperty("Content-Type", "application/json")
            }
        }
        try {
            if (body != null) c.outputStream.use { it.write(body.toString().toByteArray()) }
            val code = c.responseCode
            val text = (if (code in 200..299) c.inputStream else c.errorStream)?.use { it.readBytes().toString(Charsets.UTF_8) } ?: ""
            return Answer(code, text)
        } finally {
            c.disconnect()
        }
    }

    /**
     * Trades a link code for this phone's own sign-in, trying each address in turn, and saves the
     * computer. Returns its place in the list. Throws IOException with a message to show.
     */
    fun link(ctx: Context, urls: List<String>, code: String, nameHint: String): Int {
        var problem = "Couldn't reach the computer. Is it on, with CoffeeTalk running, and can this phone reach it (same Wi-Fi, or Tailscale on)?"
        for (u in urls.map { clean(it) }.distinct()) {
            val a = try {
                http("POST", u + "api/link", JSONObject().put("code", code).put("device", Build.MANUFACTURER.replaceFirstChar { it.uppercase() } + " " + Build.MODEL))
            } catch (e: IOException) {
                continue // not reachable at this address; try the next
            }
            if (a.code != 200) {
                problem = a.error().replaceFirstChar { it.uppercase() } + "."
                if (a.code == 401 || a.code == 403 || a.code == 429) break // the code itself was refused
                continue
            }
            val o = a.json()
            val token = o.optString("token")
            if (token.isEmpty()) continue
            val addresses = mutableListOf<String>()
            o.optJSONArray("addresses")?.let { arr -> for (i in 0 until arr.length()) arr.optJSONObject(i)?.optString("url")?.takeIf { it.startsWith("http") }?.let { addresses.add(clean(it)) } }
            if (u !in addresses) addresses.add(0, u) // the one that just worked comes first
            val user = o.optJSONObject("user")
            val entry = JSONObject()
                .put("name", o.optString("computer").ifEmpty { nameHint.ifEmpty { Uri.parse(u).host ?: "My computer" } })
                .put("url", u)
                .put("urls", JSONArray(addresses))
                .put("token", token)
                .put("user", user?.optString("displayName") ?: "")
                .put("username", user?.optString("username") ?: "")
            // Replace this computer if it's already here (same name or a shared address).
            val at = change(ctx) { list ->
                var at = -1
                for (i in 0 until list.length()) {
                    val x = list.getJSONObject(i)
                    if (x.optString("name") == entry.optString("name") || urlsOf(x).any { it in addresses }) { at = i; break }
                }
                if (at >= 0) list.put(at, entry) else { list.put(entry); at = list.length() - 1 }
                at
            }
            addresses.forEach { signIn(it, token) }
            return at
        }
        throw IOException(problem)
    }

    /** Gives the app's browser this phone's sign-in for one of the computer's addresses. */
    fun signIn(url: String, token: String) {
        if (token.isEmpty()) return
        val secure = url.startsWith("https://")
        val cm = CookieManager.getInstance()
        cm.setCookie(url, "$COOKIE=$token; Path=/; Max-Age=${60L * 86400}; HttpOnly" + if (secure) "; Secure" else "")
        cm.flush()
    }

    private fun answers(url: String): Boolean = try {
        val a = http("GET", url + "api/status", timeout = 2500)
        a.code == 200 && a.json().optString("name") == "CoffeeTalk"
    } catch (_: Exception) {
        false
    }

    /**
     * Finds an address of computer [index] that answers from where the phone is now (home Wi-Fi
     * first, then Tailscale, then Cloudflare), signs the app's browser in there, and refreshes the
     * computer's details (a Cloudflare quick address changes when CoffeeTalk restarts). Returns the
     * address, or null when none answers. Runs off the main thread.
     */
    fun pick(ctx: Context, index: Int): String? {
        val o = get(ctx, index) ?: return null
        val urls = urlsOf(o)
        if (urls.isEmpty()) return null
        val pool = Executors.newFixedThreadPool(urls.size.coerceAtMost(6))
        val tries = urls.map { u -> pool.submit(Callable { answers(u) }) }
        pool.shutdown()
        val deadline = System.currentTimeMillis() + 6000
        var found: String? = null
        for ((i, f) in tries.withIndex()) {
            val ok = runCatching { f.get((deadline - System.currentTimeMillis()).coerceAtLeast(1), TimeUnit.MILLISECONDS) }.getOrDefault(false)
            if (ok) { found = urls[i]; break }
        }
        pool.shutdownNow()
        val url = found ?: return null
        val token = o.optString("token")
        var fresh: List<String>? = null
        var user: JSONObject? = null
        var signedOut = false
        if (token.isNotEmpty()) {
            val info = runCatching { http("GET", url + "api/link/info", token = token, timeout = 4000) }.getOrNull()
            if (info != null && info.code == 200) {
                val j = info.json()
                val got = mutableListOf<String>()
                j.optJSONArray("addresses")?.let { arr -> for (i in 0 until arr.length()) arr.optJSONObject(i)?.optString("url")?.takeIf { it.startsWith("http") }?.let { got.add(clean(it)) } }
                if (url !in got) got.add(0, url)
                fresh = got.distinct()
                user = j.optJSONObject("user")
            } else if (info != null && info.code == 401) {
                // Signed out from the computer (Account → Signed-in devices): sign in with a password
                // in the page, or link again.
                signedOut = true
            }
            if (!signedOut) signIn(url, token)
        }
        // Save what was learned, unless the computer was changed (re-linked, removed) meanwhile.
        change(ctx) { list ->
            val x = list.optJSONObject(index)
            if (x != null && x.optString("token") == token && x.optString("name") == o.optString("name")) {
                x.put("url", url)
                fresh?.let { x.put("urls", JSONArray(it)) }
                user?.let { x.put("user", it.optString("displayName")).put("username", it.optString("username")) }
                if (signedOut) x.put("token", "")
            }
            Unit
        }
        return url
    }

    /** The best address now for the computer that has [url] (for questions the watch passes on). */
    fun bestUrlFor(ctx: Context, url: String): String? {
        val i = indexOf(ctx, url)
        return if (i < 0) null else pick(ctx, i)
    }
}
