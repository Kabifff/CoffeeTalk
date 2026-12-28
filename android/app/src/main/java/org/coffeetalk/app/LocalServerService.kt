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
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import kotlin.concurrent.thread
import org.coffeetalk.reports.Reports

/**
 * Runs CoffeeTalk's own server (and through it, the llama.cpp engine) on this phone.
 * The programs ship inside the app as libcoffeetalk.so, libllama_server.so and libwhisper_server.so.
 * The server only listens on 127.0.0.1, so nothing outside the phone can reach it.
 */
class LocalServerService : Service() {

    companion object {
        const val PORT = 11500
        const val URL_LOCAL = "http://127.0.0.1:$PORT/"
        private const val CHANNEL = "local-server"
        private const val NOTE_ID = 1

        @Volatile var process: Process? = null
        @Volatile var lastError: String = ""
        private val log = ArrayDeque<String>()

        fun logText(): String = synchronized(log) { log.joinToString("\n") }

        private fun addLog(line: String) = synchronized(log) {
            log.addLast(line)
            while (log.size > 200) log.removeFirst()
        }

        fun isRunning(): Boolean = process?.isAlive == true

        /** True once the server answers. Call off the main thread. */
        fun isReady(): Boolean = try {
            val c = URL(URL_LOCAL + "api/status").openConnection() as HttpURLConnection
            c.connectTimeout = 800
            c.readTimeout = 1500
            val ok = c.responseCode == 200
            c.disconnect()
            ok
        } catch (_: Exception) {
            false
        }

        fun start(ctx: Context) {
            val i = Intent(ctx, LocalServerService::class.java)
            if (Build.VERSION.SDK_INT >= 26) ctx.startForegroundService(i) else ctx.startService(i)
        }

        fun stop(ctx: Context) {
            ctx.stopService(Intent(ctx, LocalServerService::class.java))
        }
    }

    private var wakeLock: PowerManager.WakeLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        startAsForeground()
        if (!isRunning()) launch()
        return START_STICKY
    }

    private fun startAsForeground() {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= 26) {
            nm.createNotificationChannel(NotificationChannel(CHANNEL, "On-phone AI", NotificationManager.IMPORTANCE_LOW))
        }
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE
        )
        val note: Notification = Notification.Builder(this, CHANNEL)
            .setContentTitle("CoffeeTalk is running on this phone")
            .setContentText("Your AI models run here, privately. Stop it from the app's start screen.")
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .setContentIntent(open)
            .setOngoing(true)
            .build()
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(NOTE_ID, note, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTE_ID, note)
        }
    }

    private fun launch() {
        lastError = ""
        val libDir = applicationInfo.nativeLibraryDir
        val server = File(libDir, "libcoffeetalk.so")
        val engine = File(libDir, "libllama_server.so")
        val whisper = File(libDir, "libwhisper_server.so")
        if (!server.exists()) {
            lastError = "This build of the app doesn't include the on-phone server."
            stopSelf()
            return
        }
        val data = File(filesDir, "kaffeprat").apply { mkdirs() }
        val cmd = mutableListOf(
            server.path, "--data", data.path, "--listen", "127.0.0.1:$PORT", "--mobile",
        )
        if (engine.exists()) cmd += listOf("--llama-server", engine.path)
        if (whisper.exists()) cmd += listOf("--whisper-server", whisper.path)
        cmd += "serve"
        val pb = ProcessBuilder(cmd).redirectErrorStream(true).directory(data)
        pb.environment().apply {
            put("HOME", filesDir.path)
            put("TMPDIR", cacheDir.path)
            put("LD_LIBRARY_PATH", libDir)
            put("SSL_CERT_DIR", "/system/etc/security/cacerts")
        }
        try {
            val p = pb.start()
            process = p
            thread(name = "kaffeprat-log", isDaemon = true) {
                p.inputStream.bufferedReader().forEachLine { addLog(it) }
                val code = runCatching { p.waitFor() }.getOrDefault(-1)
                if (process === p) {
                    lastError = "The on-phone server stopped (code $code)."
                    process = null
                    // 2 is a Go crash, which the server reports itself next time it starts; 128 and
                    // up means Android stopped it (often to free memory), which isn't a bug.
                    if (code in 1..127 && code != 2) {
                        Reports.record(applicationContext, "The on-phone server stopped by itself (code $code)",
                            "The CoffeeTalk server running on this phone stopped without being asked to.", logText())
                    }
                    stopSelf()
                }
            }
        } catch (e: Exception) {
            lastError = "Couldn't start the on-phone server: ${e.message}"
            stopSelf()
            return
        }
        // Keep the CPU awake while a reply is being written with the screen off.
        val pm = getSystemService(PowerManager::class.java)
        wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "CoffeeTalk:server").apply {
            setReferenceCounted(false)
            acquire(6 * 60 * 60 * 1000L)
        }
    }

    override fun onDestroy() {
        val p = process
        process = null
        p?.destroy() // polite stop; the server unloads models and exits
        thread(isDaemon = true) {
            Thread.sleep(3000)
            if (p?.isAlive == true) p.destroyForcibly()
        }
        wakeLock?.let { if (it.isHeld) it.release() }
        super.onDestroy()
    }
}
