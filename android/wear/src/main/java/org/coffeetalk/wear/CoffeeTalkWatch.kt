// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.app.Application
import android.net.Uri
import org.coffeetalk.reports.Reports

/** Sets up crash reports before anything else runs on the watch. */
class CoffeeTalkWatch : Application() {
    override fun onCreate() {
        super.onCreate()
        val version = runCatching { packageManager.getPackageInfo(packageName, 0).versionName }.getOrNull() ?: "?"
        Reports.install(this, "wear-os", version)
        Reports.hide = {
            Saved.servers(this).flatMap { s ->
                s.urls.mapNotNull { runCatching { Uri.parse(it).host }.getOrNull() } + listOf(s.name, s.token, s.user)
            }
                .filter { it.length >= 3 }
        }
        Reports.sendPendingInBackground(this) // only if the person chose "always send"
    }
}
