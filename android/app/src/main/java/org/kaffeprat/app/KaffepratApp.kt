// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.app

import android.app.Application
import android.content.Context
import android.net.Uri
import org.json.JSONArray
import org.kaffeprat.reports.Reports

/** Sets up crash reports before anything else runs (the screen, the on-phone server, the watch link). */
class KaffepratApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Reports.install(this, "android-phone", BuildConfig.VERSION_NAME)
        Reports.hide = { savedHosts(this) }
        Reports.sendPendingInBackground(this) // only if the person chose "always send"
    }

    companion object {
        /** Names of the computers saved on this phone, kept out of reports. */
        fun savedHosts(ctx: Context): List<String> {
            val prefs = ctx.getSharedPreferences("kaffeprat", Context.MODE_PRIVATE)
            val list = runCatching { JSONArray(prefs.getString("servers", "[]")) }.getOrDefault(JSONArray())
            val urls = (0 until list.length()).map { list.optJSONObject(it)?.optString("url").orEmpty() } + (prefs.getString("last", "") ?: "")
            val names = (0 until list.length()).map { list.optJSONObject(it)?.optString("name").orEmpty() }
            return (urls.mapNotNull { runCatching { Uri.parse(it).host }.getOrNull() } + names).filter { it.length >= 3 }.distinct()
        }
    }
}
