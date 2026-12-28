// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Application
import android.content.Context
import android.net.Uri
import org.json.JSONArray
import org.coffeetalk.reports.Reports

/** Sets up crash reports before anything else runs (the screen, the on-phone server, the watch link). */
class CoffeeTalkApp : Application() {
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
            val computers = (0 until list.length()).mapNotNull { list.optJSONObject(it) }
            val urls = computers.flatMap { Computers.urlsOf(it) } + (prefs.getString("last", "") ?: "")
            // Names, the account each computer is linked to, and the phone's sign-ins stay out too.
            val names = computers.flatMap { listOf(it.optString("name"), it.optString("user"), it.optString("username"), it.optString("token")) }
            return (urls.mapNotNull { runCatching { Uri.parse(it).host }.getOrNull() } + names).filter { it.length >= 3 }.distinct()
        }
    }
}
