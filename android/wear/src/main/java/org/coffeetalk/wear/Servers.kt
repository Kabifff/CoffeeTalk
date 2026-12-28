// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

/**
 * A CoffeeTalk computer the phone has set the watch up for: its addresses (home Wi-Fi, Tailscale,
 * Cloudflare), the watch's key, and whose account that key is for.
 */
data class Server(
    val name: String,
    val url: String,
    val token: String,
    val urls: List<String> = listOf(url),
    val user: String = "",
) {
    /** "Chris · Office PC", or just the computer's name. */
    val label: String get() = if (user.isNotEmpty()) "$user · $name" else name
}

/** The watch's small amount of saved state. */
object Saved {
    const val CONFIG_PATH = "/kaffeprat/config"
    const val ASK_PATH = "/kaffeprat/ask"
    const val SETUP_PATH = "/kaffeprat/setup"

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("kaffeprat-watch", Context.MODE_PRIVATE)

    fun servers(ctx: Context): List<Server> {
        val list = runCatching { JSONArray(prefs(ctx).getString("servers", "[]")) }.getOrDefault(JSONArray())
        return (0 until list.length()).mapNotNull { i ->
            val o = list.optJSONObject(i) ?: return@mapNotNull null
            val url = o.optString("url").trimEnd('/') + "/"
            val token = o.optString("token")
            val urls = mutableListOf(url)
            o.optJSONArray("urls")?.let { a ->
                for (j in 0 until a.length()) a.optString(j).takeIf { it.startsWith("http") }?.let { urls.add(it.trimEnd('/') + "/") }
            }
            if (!url.startsWith("http") || token.isEmpty()) null
            else Server(o.optString("name").ifEmpty { url }, url, token, urls.distinct(), o.optString("user"))
        }
    }

    /**
     * Saves the list the phone sent. Computers signed in to on the watch itself (marked "own") are
     * kept unless the phone's list has them too. Returns true if it changed.
     */
    fun setServers(ctx: Context, json: String, updated: Long): Boolean {
        val p = prefs(ctx)
        if (updated in 1 until p.getLong("serversUpdated", 0)) return false
        if (p.getString("phoneServers", "") == json) return false
        val merged = runCatching { JSONArray(json) }.getOrDefault(JSONArray())
        val fromPhone = (0 until merged.length()).mapNotNull { merged.optJSONObject(it)?.optString("url")?.trimEnd('/') }.toSet()
        val mine = runCatching { JSONArray(p.getString("servers", "[]")) }.getOrDefault(JSONArray())
        for (i in 0 until mine.length()) {
            val o = mine.optJSONObject(i) ?: continue
            if (o.optBoolean("own") && o.optString("url").trimEnd('/') !in fromPhone) merged.put(o)
        }
        p.edit().putString("servers", merged.toString()).putString("phoneServers", json).putLong("serversUpdated", updated).apply()
        return true
    }

    /** Adds (or replaces) a computer signed in to on the watch itself, and makes it the current one. */
    fun addOwn(ctx: Context, s: Server) {
        val p = prefs(ctx)
        val list = runCatching { JSONArray(p.getString("servers", "[]")) }.getOrDefault(JSONArray())
        val kept = JSONArray()
        for (i in 0 until list.length()) {
            val o = list.optJSONObject(i) ?: continue
            if (o.optString("url").trimEnd('/') != s.url.trimEnd('/')) kept.put(o)
        }
        kept.put(
            JSONObject().put("name", s.name).put("url", s.url).put("token", s.token).put("user", s.user)
                .put("urls", JSONArray(s.urls)).put("own", true),
        )
        p.edit().putString("servers", kept.toString()).putString("current", s.url).apply()
    }

    fun current(ctx: Context): Server? {
        val all = servers(ctx)
        val pick = prefs(ctx).getString("current", "")
        return all.firstOrNull { it.url == pick } ?: all.lastOrNull()
    }

    fun select(ctx: Context, s: Server) = prefs(ctx).edit().putString("current", s.url).apply()

    /** "direct" or "phone": whichever way reached this computer last time, tried first next time. */
    fun route(ctx: Context, s: Server): String = prefs(ctx).getString("route:" + s.url, "direct") ?: "direct"
    fun setRoute(ctx: Context, s: Server, r: String) = prefs(ctx).edit().putString("route:" + s.url, r).apply()

    fun setPhoneVersion(ctx: Context, v: String) = prefs(ctx).edit().putString("phoneVersion", v).apply()

    /** "0.2.1" when the phone has a newer CoffeeTalk than this watch, otherwise "". */
    fun watchUpdate(ctx: Context): String {
        val phone = prefs(ctx).getString("phoneVersion", "") ?: ""
        val mine = runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull() ?: ""
        return if (phone.isNotEmpty() && newer(phone, mine)) phone else ""
    }

    /** Compares versions like 0.2.0 and 0.2.0-dev.7 (a test build, which comes first). */
    fun newer(a: String, b: String): Boolean {
        fun parts(v: String): Pair<List<Int>, String> {
            val core = v.removePrefix("v").substringBefore('+')
            val nums = core.substringBefore('-').split('.').map { it.toIntOrNull() ?: 0 }
            return (nums + listOf(0, 0, 0)).take(3) to (if ('-' in core) core.substringAfter('-') else "")
        }
        val (an, ap) = parts(a)
        val (bn, bp) = parts(b)
        for (i in 0..2) if (an[i] != bn[i]) return an[i] > bn[i]
        if (ap == bp) return false
        if (ap.isEmpty()) return true
        if (bp.isEmpty()) return false
        val ai = ap.split('.')
        val bi = bp.split('.')
        for (i in 0 until minOf(ai.size, bi.size)) {
            val x = ai[i].toIntOrNull()
            val y = bi[i].toIntOrNull()
            if (x != null && y != null) { if (x != y) return x > y } else if (ai[i] != bi[i]) return ai[i] > bi[i]
        }
        return ai.size > bi.size
    }

    var Context.speakAnswers: Boolean
        get() = prefs(this).getBoolean("speak", true)
        set(v) = prefs(this).edit().putBoolean("speak", v).apply()
}
