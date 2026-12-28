// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.Context
import org.json.JSONObject

/**
 * The F-Droid edition doesn't update itself: F-Droid delivers its updates. This takes the place of
 * the GitHub edition's updater (src/github), so the start screen says that instead of offering updates.
 */
object Updater {
    const val ACTION_INSTALL = "org.coffeetalk.app.INSTALL_UPDATE"
    const val state = "idle"

    fun current(ctx: Context): String =
        runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull() ?: "0"

    fun statusJson(ctx: Context): String = JSONObject()
        .put("current", current(ctx))
        .put("mode", "off")
        .put("state", state)
        .put("store", "F-Droid")
        .toString()

    @Suppress("UNUSED_PARAMETER") fun setMode(ctx: Context, m: String) {}
    @Suppress("UNUSED_PARAMETER") fun onAppOpen(ctx: Context, force: Boolean = false, done: (() -> Unit)? = null) { done?.invoke() }
    @Suppress("UNUSED_PARAMETER") fun onAppHidden(ctx: Context) {}
    @Suppress("UNUSED_PARAMETER") fun install(ctx: Context): Boolean = false
}
