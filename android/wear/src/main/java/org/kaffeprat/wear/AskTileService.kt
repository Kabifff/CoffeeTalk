// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.wear

import androidx.concurrent.futures.CallbackToFutureAdapter
import androidx.wear.protolayout.ActionBuilders
import androidx.wear.protolayout.ColorBuilders.argb
import androidx.wear.protolayout.DimensionBuilders.dp
import androidx.wear.protolayout.DimensionBuilders.expand
import androidx.wear.protolayout.DimensionBuilders.sp
import androidx.wear.protolayout.LayoutElementBuilders
import androidx.wear.protolayout.ModifiersBuilders
import androidx.wear.protolayout.ResourceBuilders
import androidx.wear.protolayout.TimelineBuilders
import androidx.wear.tiles.RequestBuilders
import androidx.wear.tiles.TileBuilders
import androidx.wear.tiles.TileService
import com.google.common.util.concurrent.ListenableFuture

/** A tile: swipe over from the watch face and tap the button to ask Kaffeprat something. */
class AskTileService : TileService() {
    override fun onTileRequest(requestParams: RequestBuilders.TileRequest): ListenableFuture<TileBuilders.Tile> {
        val open = ActionBuilders.LaunchAction.Builder()
            .setAndroidActivity(
                ActionBuilders.AndroidActivity.Builder()
                    .setPackageName(packageName)
                    .setClassName(MainActivity::class.java.name)
                    // From the tile, the app starts listening straight away.
                    .addKeyToExtraMapping(MainActivity.EXTRA_LISTEN, ActionBuilders.AndroidBooleanExtra.Builder().setValue(true).build())
                    .build(),
            ).build()
        val button = LayoutElementBuilders.Box.Builder()
            .setWidth(dp(84f)).setHeight(dp(84f))
            .setModifiers(
                ModifiersBuilders.Modifiers.Builder()
                    .setClickable(ModifiersBuilders.Clickable.Builder().setId("ask").setOnClick(open).build())
                    .setBackground(
                        ModifiersBuilders.Background.Builder()
                            .setColor(argb(0xFF10A250.toInt()))
                            .setCorner(ModifiersBuilders.Corner.Builder().setRadius(dp(42f)).build())
                            .build(),
                    )
                    .setSemantics(ModifiersBuilders.Semantics.Builder().setContentDescription("Ask Kaffeprat").build())
                    .build(),
            )
            .addContent(
                LayoutElementBuilders.Image.Builder().setResourceId("mic").setWidth(dp(38f)).setHeight(dp(38f)).build(),
            )
            .build()
        val title = LayoutElementBuilders.Text.Builder()
            .setText("Ask Kaffeprat")
            .setFontStyle(
                LayoutElementBuilders.FontStyle.Builder().setSize(sp(15f)).setColor(argb(0xFFFFFFFF.toInt())).build(),
            ).build()
        val hint = LayoutElementBuilders.Text.Builder()
            .setText("Tap and talk")
            .setFontStyle(
                LayoutElementBuilders.FontStyle.Builder().setSize(sp(12f)).setColor(argb(0xFFFFB300.toInt())).build(),
            ).build()
        val column = LayoutElementBuilders.Column.Builder()
            .setHorizontalAlignment(LayoutElementBuilders.HORIZONTAL_ALIGN_CENTER)
            .addContent(title)
            .addContent(LayoutElementBuilders.Spacer.Builder().setHeight(dp(8f)).build())
            .addContent(button)
            .addContent(LayoutElementBuilders.Spacer.Builder().setHeight(dp(8f)).build())
            .addContent(hint)
            .build()
        val root = LayoutElementBuilders.Box.Builder()
            .setWidth(expand()).setHeight(expand())
            .setHorizontalAlignment(LayoutElementBuilders.HORIZONTAL_ALIGN_CENTER)
            .setVerticalAlignment(LayoutElementBuilders.VERTICAL_ALIGN_CENTER)
            .addContent(column)
            .build()
        val tile = TileBuilders.Tile.Builder()
            .setResourcesVersion(RESOURCES)
            .setTileTimeline(TimelineBuilders.Timeline.fromLayoutElement(root))
            .build()
        return CallbackToFutureAdapter.getFuture { it.set(tile); "tile" }
    }

    override fun onTileResourcesRequest(requestParams: RequestBuilders.ResourcesRequest): ListenableFuture<ResourceBuilders.Resources> {
        val res = ResourceBuilders.Resources.Builder()
            .setVersion(RESOURCES)
            .addIdToImageMapping(
                "mic",
                ResourceBuilders.ImageResource.Builder()
                    .setAndroidResourceByResId(
                        ResourceBuilders.AndroidImageResourceByResId.Builder().setResourceId(R.drawable.ic_mic).build(),
                    ).build(),
            ).build()
        return CallbackToFutureAdapter.getFuture { it.set(res); "resources" }
    }

    private companion object {
        const val RESOURCES = "1"
    }
}
