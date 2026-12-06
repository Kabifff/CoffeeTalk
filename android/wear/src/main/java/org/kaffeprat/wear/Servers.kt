// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import android.content.Context
import org.json.JSONArray

/** A Kaffeprat computer the phone has set the watch up for. */
data class Server(val name: String, val url: String, val token: String)

/** The watch's small amount of saved state. */
object Saved {
    const val CONFIG_PATH = "/kaffeprat/config"
    const val ASK_PATH = "/kaffeprat/ask"

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("kaffeprat-watch", Context.MODE_PRIVATE)

    fun servers(ctx: Context): List<Server> {
        val list = runCatching { JSONArray(prefs(ctx).getString("servers", "[]")) }.getOrDefault(JSONArray())
        return (0 until list.length()).mapNotNull { i ->
            val o = list.optJSONObject(i) ?: return@mapNotNull null
            val url = o.optString("url").trimEnd('/') + "/"
            val token = o.optString("token")
            if (!url.startsWith("http") || token.isEmpty()) null
            else Server(o.optString("name").ifEmpty { url }, url, token)
        }
    }

    /** Saves the list the phone sent. Returns true if it changed. */
    fun setServers(ctx: Context, json: String, updated: Long): Boolean {
        val p = prefs(ctx)
        if (updated in 1 until p.getLong("serversUpdated", 0)) return false
        if (p.getString("servers", "") == json) return false
        p.edit().putString("servers", json).putLong("serversUpdated", updated).apply()
        return true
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

    var Context.speakAnswers: Boolean
        get() = prefs(this).getBoolean("speak", true)
        set(v) = prefs(this).edit().putBoolean("speak", v).apply()
}
