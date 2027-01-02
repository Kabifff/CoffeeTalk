// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.Manifest
import android.app.Activity
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.view.View
import android.widget.RemoteViews

/**
 * Starts hands-free listening from the Quick Settings tile or Home Screen widget.
 * Android requires a visible activity to open the microphone; this non-exported activity forwards
 * straight into CoffeeTalk and finishes immediately.
 */
class StartListeningActivity : Activity() {
    override fun onResume() {
        super.onResume()
        val hasMic = checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
        if (hasMic) {
            VoiceListeningService.start(this)
        }
        startActivity(
            Intent(this, MainActivity::class.java)
                .setAction(ACTION_START_VOICE)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP),
        )
        finish()
    }

    companion object {
        const val ACTION_START_VOICE = "org.coffeetalk.app.START_VOICE"

        fun pending(context: Context): PendingIntent = PendingIntent.getActivity(
            context, 20,
            Intent(context, StartListeningActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_IMMUTABLE,
        )
    }
}

/** Quick Settings tile: reflects active/paused listening state and toggles listening on tap. */
class ListeningTile : TileService() {
    override fun onStartListening() {
        qsTile?.apply {
            state = if (VoiceListeningService.running && !VoiceListeningService.paused) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
            if (Build.VERSION.SDK_INT >= 29) {
                subtitle = when {
                    VoiceListeningService.paused -> "Paused"
                    VoiceListeningService.running -> "On"
                    else -> "Off"
                }
            }
            updateTile()
        }
    }

    override fun onClick() {
        if (VoiceListeningService.running) {
            VoiceListeningService.stop(this)
            MainActivity.current?.onVoiceServiceControl("stop")
            return
        }
        unlockAndRun {
            if (Build.VERSION.SDK_INT >= 34) {
                startActivityAndCollapse(StartListeningActivity.pending(this))
            } else {
                @Suppress("DEPRECATION", "StartActivityAndCollapseDeprecated")
                startActivityAndCollapse(Intent(this, StartListeningActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
        }
    }
}

/** Home screen widget showing listening state and Start/Stop + Pause/Resume controls. Never displays chats. */
class ListeningWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        ids.forEach { manager.updateAppWidget(it, buildViews(context)) }
    }

    private fun buildViews(context: Context): RemoteViews =
        RemoteViews(context.packageName, R.layout.widget_listening).apply {
            val running = VoiceListeningService.running
            val paused = VoiceListeningService.paused
            setTextViewText(R.id.widget_state, if (paused) "Paused" else if (running) "Listening" else "Not listening")
            setOnClickPendingIntent(
                R.id.widget_root,
                PendingIntent.getActivity(context, 21, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE),
            )
            setTextViewText(R.id.widget_toggle, if (running) "Stop" else "Start")
            setOnClickPendingIntent(
                R.id.widget_toggle,
                if (running) VoiceListeningService.controlPending(context, 22, VoiceListeningService.ACTION_STOP)
                else StartListeningActivity.pending(context),
            )
            setViewVisibility(R.id.widget_pause, if (running) View.VISIBLE else View.GONE)
            setTextViewText(R.id.widget_pause, if (paused) "Resume" else "Pause")
            setOnClickPendingIntent(
                R.id.widget_pause,
                VoiceListeningService.controlPending(
                    context, 23,
                    if (paused) VoiceListeningService.ACTION_RESUME else VoiceListeningService.ACTION_PAUSE,
                ),
            )
        }

    companion object {
        /** Refreshes the home screen widget and Quick Settings tile on state changes. */
        fun refresh(context: Context) {
            val app = context.applicationContext
            val manager = AppWidgetManager.getInstance(app) ?: return
            val ids = manager.getAppWidgetIds(ComponentName(app, ListeningWidget::class.java))
            if (ids.isNotEmpty()) ListeningWidget().onUpdate(app, manager, ids)
            runCatching { TileService.requestListeningState(app, ComponentName(app, ListeningTile::class.java)) }
        }
    }
}
