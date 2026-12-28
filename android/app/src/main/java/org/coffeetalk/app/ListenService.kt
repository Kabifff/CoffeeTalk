// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.drawable.Icon
import android.media.AudioManager
import android.media.MediaMetadata
import android.media.session.MediaSession
import android.media.session.PlaybackState
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.os.SystemClock
import org.json.JSONObject

/**
 * Keeps a document playing with the screen off or another app open, with buttons on the lock screen,
 * in the notifications and on headphones. The page plays the sound (web/static/listen.js): it says
 * what's playing with the bridge's listening(), and the buttons are passed on to it.
 */
class ListenService : Service() {

    /** What the page says is playing. Times are in milliseconds; length is -1 while it isn't known. */
    data class Playing(val title: String, val on: Boolean, val at: Long, val length: Long, val speed: Float, val words: List<String>) {
        companion object {
            fun from(json: String): Playing? {
                val o = runCatching { JSONObject(json) }.getOrNull() ?: return null // "null" when the player is closed
                val words = o.optJSONArray("words")
                return Playing(o.optString("title").take(200), o.optBoolean("playing"), o.optLong("at").coerceAtLeast(0), o.optLong("length", -1),
                    o.optDouble("speed", 1.0).toFloat().coerceIn(0f, 4f),
                    WORDS.mapIndexed { i, w -> words?.optString(i)?.take(60)?.takeIf { it.isNotBlank() } ?: w })
            }
        }
    }

    private val handler = Handler(Looper.getMainLooper())
    private lateinit var session: MediaSession
    private lateinit var awake: PowerManager.WakeLock
    private val art by lazy { runCatching { picture() }.getOrNull() }

    // Headphones pulled out or switched off: be quiet rather than go on through the speaker.
    private val unplugged = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = tell("pause")
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        awake = getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "CoffeeTalk:listen")
        awake.setReferenceCounted(false)
        session = MediaSession(this, "CoffeeTalk").apply {
            setCallback(object : MediaSession.Callback() {
                override fun onPlay() = tell("play")
                override fun onPause() = tell("pause")
                override fun onStop() = tell("pause")
                override fun onRewind() = tell("back")
                override fun onFastForward() = tell("forward")
                override fun onSkipToPrevious() = tell("back")
                override fun onSkipToNext() = tell("forward")
                override fun onSeekTo(pos: Long) = tell("seek", pos)
                override fun onCustomAction(action: String, extras: Bundle?) = tell(action)
            }, handler)
            isActive = true
        }
        val filter = IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY)
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(unplugged, filter, RECEIVER_NOT_EXPORTED) else registerReceiver(unplugged, filter)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        intent?.action?.let { tell(it) }
        val first = running !== this
        running = this
        starting = false
        // Android wants the notification right after a start, even if the player was closed meanwhile.
        val shown = !first || runCatching {
            val note = notification(now ?: Playing("CoffeeTalk", false, 0, -1, 1f, WORDS))
            if (Build.VERSION.SDK_INT >= 29) startForeground(ID, note, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK) else startForeground(ID, note)
        }.isSuccess // Android may refuse if the app has just been hidden
        if (shown && now != null) show() else stopSelf()
        return START_NOT_STICKY
    }

    private fun show() {
        val p = now ?: return stopSelf()
        session.setMetadata(MediaMetadata.Builder()
            .putString(MediaMetadata.METADATA_KEY_TITLE, p.title)
            .putString(MediaMetadata.METADATA_KEY_ARTIST, "CoffeeTalk")
            .putLong(MediaMetadata.METADATA_KEY_DURATION, p.length)
            .apply { art?.let { putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, it) } }
            .build())
        session.setPlaybackState(PlaybackState.Builder()
            .setActions(PlaybackState.ACTION_PLAY or PlaybackState.ACTION_PAUSE or PlaybackState.ACTION_PLAY_PAUSE or PlaybackState.ACTION_STOP or
                PlaybackState.ACTION_REWIND or PlaybackState.ACTION_FAST_FORWARD or PlaybackState.ACTION_SEEK_TO)
            .addCustomAction(PlaybackState.CustomAction.Builder("back", p.words[3], android.R.drawable.ic_media_rew).build())
            .addCustomAction(PlaybackState.CustomAction.Builder("forward", p.words[4], android.R.drawable.ic_media_ff).build())
            .setState(if (p.on) PlaybackState.STATE_PLAYING else PlaybackState.STATE_PAUSED, p.at, if (p.on) p.speed else 0f, SystemClock.elapsedRealtime())
            .build())
        getSystemService(NotificationManager::class.java).notify(ID, notification(p))
        handler.removeCallbacksAndMessages(null)
        if (p.on) {
            awake.acquire(12 * 60 * 60 * 1000L)
        } else {
            awake.release()
            handler.postDelayed({ stopSelf() }, PAUSED_FOR) // its place is saved; the app starts it again
        }
    }

    private fun notification(p: Playing): Notification {
        val channel = "listening"
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(channel, p.words[0], NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        fun button(what: String, label: String, icon: Int) = Notification.Action.Builder(Icon.createWithResource(this, icon), label,
            PendingIntent.getService(this, 0, Intent(this, ListenService::class.java).setAction(what), PendingIntent.FLAG_IMMUTABLE)).build()
        return Notification.Builder(this, channel)
            .setSmallIcon(R.drawable.ic_listen)
            .setContentTitle(p.title)
            .setContentText("CoffeeTalk")
            .setContentIntent(open)
            .setVisibility(Notification.VISIBILITY_PUBLIC) // the buttons work on the lock screen
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setOngoing(p.on)
            .addAction(button("back", p.words[3], android.R.drawable.ic_media_rew))
            .addAction(if (p.on) button("pause", p.words[2], android.R.drawable.ic_media_pause) else button("play", p.words[1], android.R.drawable.ic_media_play))
            .addAction(button("forward", p.words[4], android.R.drawable.ic_media_ff))
            .setStyle(Notification.MediaStyle().setMediaSession(session.sessionToken).setShowActionsInCompactView(0, 1, 2))
            .build()
    }

    private fun picture(): Bitmap {
        val icon = applicationInfo.loadIcon(packageManager)
        return Bitmap.createBitmap(256, 256, Bitmap.Config.ARGB_8888).also { icon.setBounds(0, 0, 256, 256); icon.draw(Canvas(it)) }
    }

    override fun onDestroy() {
        if (running === this) running = null
        handler.removeCallbacksAndMessages(null)
        unregisterReceiver(unplugged)
        session.release()
        awake.release()
        super.onDestroy()
    }

    // All of this runs on the main thread.
    companion object {
        private const val ID = 4
        private const val PAUSED_FOR = 10 * 60 * 1000L
        private val WORDS = listOf("Listening to documents", "Play", "Pause", "Back 15 seconds", "Forward 30 seconds")

        private var now: Playing? = null
        private var running: ListenService? = null
        private var starting = false

        /** Whether something is playing, so an update shouldn't restart the app. */
        val playing get() = now?.on == true

        /** Shows what the page says is playing; null when the player is closed or the page goes. */
        fun update(context: Context, p: Playing?) {
            now = p
            val service = running
            when {
                service != null -> if (p == null) service.stopSelf() else service.show()
                starting -> {} // onStartCommand looks at now
                p != null && p.on -> starting = runCatching { context.startForegroundService(Intent(context, ListenService::class.java)) }.isSuccess
            }
        }

        private fun tell(what: String, at: Long = 0) {
            MainActivity.current?.listenButton(what, at)
        }
    }
}
