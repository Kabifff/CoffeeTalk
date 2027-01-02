// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.drawable.Icon
import android.os.Build
import android.os.IBinder

/**
 * Keeps CoffeeTalk's microphone alive in the background when the user enables background listening,
 * with lock-screen-accessible Pause / Resume, Skip / Cancel, and Stop controls.
 * Never displays questions or answers in the notification.
 */
class VoiceListeningService : Service() {

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                running = false
                paused = false
                voiceMode = "idle"
                MainActivity.current?.onVoiceServiceControl("stop")
                ListeningWidget.refresh(this)
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_PAUSE -> {
                paused = true
                MainActivity.current?.onVoiceServiceControl("pause")
            }
            ACTION_RESUME -> {
                paused = false
                MainActivity.current?.onVoiceServiceControl("resume")
            }
            ACTION_SKIP -> {
                MainActivity.current?.onVoiceServiceControl("skip")
            }
            ACTION_CANCEL -> {
                MainActivity.current?.onVoiceServiceControl("cancel")
            }
            else -> {
                running = true
            }
        }
        val note = buildNotification()
        val ok = runCatching {
            if (Build.VERSION.SDK_INT >= 30) {
                startForeground(ID, note, ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE)
            } else {
                startForeground(ID, note)
            }
        }.isSuccess
        if (!ok) {
            running = false
            paused = false
            stopSelf()
        }
        ListeningWidget.refresh(this)
        return START_NOT_STICKY
    }

    private fun buildNotification(): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL, "Hands-free listening", NotificationManager.IMPORTANCE_LOW)
                .apply { setShowBadge(false) },
        )
        val open = PendingIntent.getActivity(
            this, 30,
            Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE,
        )
        fun action(req: Int, act: String, label: String, iconRes: Int): Notification.Action =
            Notification.Action.Builder(
                Icon.createWithResource(this, iconRes),
                label,
                PendingIntent.getService(
                    this, req,
                    Intent(this, VoiceListeningService::class.java).setAction(act),
                    PendingIntent.FLAG_IMMUTABLE,
                ),
            ).build()

        val text = when {
            paused -> "Paused (microphone off)"
            silenced -> "Another app is using the microphone"
            voiceMode == "speaking" -> "Speaking reply…"
            voiceMode == "thinking" -> "Thinking…"
            else -> "Listening for “Hey CoffeeTalk”"
        }

        val builder = Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_listen)
            .setContentTitle("CoffeeTalk")
            .setContentText(text)
            .setContentIntent(open)
            .setVisibility(Notification.VISIBILITY_PUBLIC)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setOngoing(true)

        if (voiceMode == "speaking") {
            builder.addAction(action(31, ACTION_SKIP, "Skip reply", android.R.drawable.ic_media_next))
        } else if (voiceMode == "thinking") {
            builder.addAction(action(32, ACTION_CANCEL, "Cancel", android.R.drawable.ic_menu_close_clear_cancel))
        }
        if (paused) {
            builder.addAction(action(33, ACTION_RESUME, "Resume", android.R.drawable.ic_media_play))
        } else {
            builder.addAction(action(34, ACTION_PAUSE, "Pause", android.R.drawable.ic_media_pause))
        }
        builder.addAction(action(35, ACTION_STOP, "Stop", android.R.drawable.ic_menu_close_clear_cancel))
        return builder.build()
    }

    override fun onDestroy() {
        running = false
        paused = false
        silenced = false
        voiceMode = "idle"
        ListeningWidget.refresh(this)
        super.onDestroy()
    }

    companion object {
        private const val ID = 5
        private const val CHANNEL = "voice_listening"
        const val ACTION_STOP = "org.coffeetalk.app.VOICE_STOP"
        const val ACTION_PAUSE = "org.coffeetalk.app.VOICE_PAUSE"
        const val ACTION_RESUME = "org.coffeetalk.app.VOICE_RESUME"
        const val ACTION_SKIP = "org.coffeetalk.app.VOICE_SKIP"
        const val ACTION_CANCEL = "org.coffeetalk.app.VOICE_CANCEL"

        @Volatile var running = false
        @Volatile var paused = false
        @Volatile var silenced = false
        @Volatile var voiceMode = "idle"

        fun start(context: Context): Boolean {
            val ok = runCatching { context.startForegroundService(Intent(context, VoiceListeningService::class.java)) }.isSuccess
            if (ok) {
                running = true
                paused = false
                ListeningWidget.refresh(context)
            }
            return ok
        }

        fun stop(context: Context) {
            running = false
            paused = false
            silenced = false
            voiceMode = "idle"
            context.stopService(Intent(context, VoiceListeningService::class.java))
            ListeningWidget.refresh(context)
        }

        fun updateStatus(context: Context, mode: String? = null, isSilenced: Boolean? = null) {
            if (mode != null) voiceMode = mode
            if (isSilenced != null) silenced = isSilenced
            if (running) {
                runCatching { context.startService(Intent(context, VoiceListeningService::class.java)) }
            }
        }

        fun controlPending(context: Context, req: Int, action: String): PendingIntent =
            PendingIntent.getService(
                context, req,
                Intent(context, VoiceListeningService::class.java).setAction(action),
                PendingIntent.FLAG_IMMUTABLE,
            )
    }
}
