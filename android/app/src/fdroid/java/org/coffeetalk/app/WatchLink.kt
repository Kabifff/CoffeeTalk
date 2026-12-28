// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.Context
import org.json.JSONObject

/**
 * The F-Droid edition has no watch link: the CoffeeTalk watch app talks to the phone through Google
 * Play services, which F-Droid apps can't use. This takes the place of the GitHub edition's
 * WatchLink (src/github), so the rest of the app needn't know which edition it is.
 */
object WatchLink {
    @Suppress("UNUSED_PARAMETER") fun hasWatch(ctx: Context): Boolean = false

    @Suppress("UNUSED_PARAMETER") fun refreshWatch(ctx: Context) {}

    @Suppress("UNUSED_PARAMETER")
    fun sendToWatch(ctx: Context, name: String, url: String): JSONObject = JSONObject()
        .put("ok", false)
        .put("error", "This edition of CoffeeTalk (from F-Droid) can't set up the watch, because the watch link needs Google Play services. Sign in on the watch instead: on CoffeeTalk on the watch, choose On this watch and type a link code from Account → Link a phone or watch on the computer.")
}
