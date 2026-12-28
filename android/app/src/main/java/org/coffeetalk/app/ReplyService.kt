// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper

/** Keeps the process receiving a user-requested chat stream in the foreground.
 * The computer owns the job even if Android stops the app or the network drops.
 * No prompt, answer, account information or microphone access is needed here.
 */
class ReplyService : Service() {
    private val handler = Handler(Looper.getMainLooper())

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val channel = "chat-replies"
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(channel, "Chat replies", NotificationManager.IMPORTANCE_LOW)
        )
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE
        )
        val note = Notification.Builder(this, channel)
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .setContentTitle("CoffeeTalk is working on a reply")
            .setContentText("Tap to return to your chat.")
            .setContentIntent(open)
            .setOnlyAlertOnce(true)
            .setOngoing(true)
            .build()
        try {
            if (Build.VERSION.SDK_INT >= 29) {
                startForeground(3, note, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
            } else {
                startForeground(3, note)
            }
        } catch (_: RuntimeException) {
            // Android may deny foreground work if the app has already been hidden.
            stopSelf(startId)
            return START_NOT_STICKY
        }
        // Safety net if the page is discarded without finishing its stream.
        handler.removeCallbacksAndMessages(null)
        handler.postDelayed({ stopSelf(startId) }, 30 * 60 * 1000L)
        return START_NOT_STICKY
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        stopSelf()
    }

    override fun onDestroy() {
        handler.removeCallbacksAndMessages(null)
        super.onDestroy()
    }
}
