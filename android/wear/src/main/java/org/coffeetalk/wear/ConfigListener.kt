// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.content.Context
import android.net.Uri
import com.google.android.gms.wearable.DataEvent
import com.google.android.gms.wearable.DataEventBuffer
import com.google.android.gms.wearable.DataItem
import com.google.android.gms.wearable.DataMapItem
import com.google.android.gms.wearable.PutDataRequest
import com.google.android.gms.wearable.Wearable
import com.google.android.gms.wearable.WearableListenerService
import kotlinx.coroutines.tasks.await

/** Saves the computer addresses and keys the phone sends over. */
class ConfigListener : WearableListenerService() {
    override fun onDataChanged(events: DataEventBuffer) {
        for (e in events) {
            if (e.type == DataEvent.TYPE_CHANGED && e.dataItem.uri.path == Saved.CONFIG_PATH) apply(this, e.dataItem)
        }
    }

    companion object {
        fun apply(ctx: Context, item: DataItem): Boolean {
            val map = DataMapItem.fromDataItem(item).dataMap
            map.getString("phoneVersion")?.let { Saved.setPhoneVersion(ctx, it) }
            val json = map.getString("servers") ?: return false
            return Saved.setServers(ctx, json, map.getLong("updated"))
        }

        /** Picks up a setup the phone sent while the watch app wasn't listening (for example, before it was installed). */
        suspend fun sync(ctx: Context): Boolean {
            val uri = Uri.Builder().scheme(PutDataRequest.WEAR_URI_SCHEME).path(Saved.CONFIG_PATH).build()
            val buffer = Wearable.getDataClient(ctx).getDataItems(uri).await()
            try {
                val newest = buffer.maxByOrNull { DataMapItem.fromDataItem(it).dataMap.getLong("updated") } ?: return false
                return apply(ctx, newest)
            } finally {
                buffer.release()
            }
        }
    }
}
