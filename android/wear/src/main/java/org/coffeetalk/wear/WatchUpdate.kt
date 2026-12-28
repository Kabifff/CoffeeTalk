// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.wear

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.provider.Settings
import com.google.android.gms.wearable.Wearable
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import org.json.JSONObject
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.File
import java.io.IOException
import java.security.MessageDigest

/**
 * Updates the watch app through the phone. The first install takes a computer or a sideloading
 * app, but after that the phone, which keeps itself up to date from CoffeeTalk's releases, hands
 * the new watch app over the Wear OS connection, and Android's installer on the watch puts it in
 * place after a tap to confirm. Android checks the update is signed with the same key.
 */
object WatchUpdate {
    const val PATH = "/kaffeprat/watch-update"

    /** What happened, for the home screen. */
    @Volatile var status = ""
        private set
    @Volatile var listener: (() -> Unit)? = null

    fun setStatus(s: String) {
        status = s
        listener?.invoke()
    }

    /**
     * False when the watch first needs the person to let CoffeeTalk install apps: the settings page
     * for that opens. [ctx] is the activity.
     */
    fun canInstall(ctx: Context): Boolean {
        if (ctx.packageManager.canRequestPackageInstalls()) return true
        val opened = runCatching {
            ctx.startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + ctx.packageName)))
        }.isSuccess
        setStatus(
            if (opened) "Allow CoffeeTalk to install apps, then go back and tap Update again."
            else "This watch hides the setting that lets CoffeeTalk install apps. Install the update the same way as the first time.",
        )
        return false
    }

    /** Gets the newest watch app from the phone and starts installing it. */
    suspend fun fromPhone(ctx: Context) {
        val mine = runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull() ?: ""
        setStatus("Getting the update from your phone…")
        val nodes = runCatching { Wearable.getNodeClient(ctx).connectedNodes.await() }.getOrDefault(emptyList())
        val phone = nodes.firstOrNull { it.isNearby } ?: nodes.firstOrNull()
            ?: throw IOException("The watch isn't connected to your phone right now.")
        val cc = Wearable.getChannelClient(ctx)
        val channel = try {
            cc.openChannel(phone.id, PATH).await()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            throw IOException("Couldn't talk to CoffeeTalk on your phone. Is it installed there?")
        }
        val apk = File(File(ctx.cacheDir, "updates"), "CoffeeTalk-wear-os.apk")
        try {
            val out = cc.getOutputStream(channel).await()
            withContext(Dispatchers.IO) {
                val h = JSONObject().put("version", mine).toString().toByteArray(Charsets.UTF_8)
                DataOutputStream(out).let { it.writeInt(h.size); it.write(h); it.flush() }
            }
            val input = cc.getInputStream(channel).await()
            // The phone may first download the watch app, and Bluetooth is slow: allow 10 minutes.
            val header = withTimeoutOrNull(600_000) {
                suspendCancellableCoroutine<JSONObject> { cont ->
                    cont.invokeOnCancellation { runCatching { cc.close(channel) } }
                    Thread({
                        val r = runCatching { receive(DataInputStream(input), apk) }
                        if (cont.isActive) cont.resumeWith(r)
                    }, "kaffeprat-watch-update").apply { isDaemon = true }.start()
                }
            } ?: throw IOException("The update took too long to arrive. Keep the phone nearby and try again.")
            if (!header.optBoolean("ok")) {
                if (header.optBoolean("current")) { setStatus("The watch app is up to date."); return }
                throw IOException(header.optString("error").ifEmpty { "Update CoffeeTalk on your phone, then try again." })
            }
        } finally {
            runCatching { cc.close(channel) }
        }
        setStatus("Installing…")
        withContext(Dispatchers.IO) { install(ctx, apk) }
    }

    /** Reads the phone's answer: a JSON header, then (if it's sending one) the APK, checked against its SHA-256. */
    private fun receive(input: DataInputStream, apk: File): JSONObject {
        val len = try { input.readInt() } catch (e: IOException) {
            throw IOException("Your phone didn't answer. Update CoffeeTalk on your phone, then try again.")
        }
        if (len !in 1..65536) throw IOException("Your phone sent something unexpected.")
        val header = JSONObject(String(ByteArray(len).also { input.readFully(it) }, Charsets.UTF_8))
        if (!header.optBoolean("ok")) return header
        val size = header.optLong("size")
        apk.parentFile?.mkdirs()
        val md = MessageDigest.getInstance("SHA-256")
        var got = 0L
        apk.outputStream().use { out ->
            val buf = ByteArray(1 shl 16)
            var lastShown = -1
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                out.write(buf, 0, n)
                md.update(buf, 0, n)
                got += n
                val pct = if (size > 0) (100 * got / size).toInt() else 0
                if (pct / 10 != lastShown) { lastShown = pct / 10; setStatus("Getting the update from your phone… $pct%") }
            }
        }
        val sum = md.digest().joinToString("") { "%02x".format(it) }
        if (got != size || sum != header.optString("sha256")) {
            apk.delete()
            throw IOException("The update didn't arrive whole. Try again.")
        }
        return header
    }

    private fun install(ctx: Context, apk: File) {
        val pi = ctx.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(ctx.packageName)
            if (Build.VERSION.SDK_INT >= 31) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
        }
        val id = pi.createSession(params)
        try {
            pi.openSession(id).use { s ->
                s.openWrite("CoffeeTalk-wear-os.apk", 0, apk.length()).use { out ->
                    apk.inputStream().use { it.copyTo(out) }
                    s.fsync(out)
                }
                val intent = Intent(ctx, WatchUpdateReceiver::class.java).setAction("org.coffeetalk.wear.UPDATE_STATUS")
                val flags = PendingIntent.FLAG_UPDATE_CURRENT or (if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0)
                s.commit(PendingIntent.getBroadcast(ctx, id, intent, flags).intentSender)
            }
        } catch (e: Exception) {
            runCatching { pi.abandonSession(id) } // don't leave a half-copied app behind
            throw e
        }
    }
}

/** Hears back from Android's installer: shows its confirmation when it asks for one. */
class WatchUpdateReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val confirm = if (Build.VERSION.SDK_INT >= 33) intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent::class.java)
                else intent.getParcelableExtra(Intent.EXTRA_INTENT)
                confirm?.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)?.let { runCatching { ctx.startActivity(it) } }
                WatchUpdate.setStatus("Confirm the update on the watch.")
            }
            PackageInstaller.STATUS_SUCCESS -> WatchUpdate.setStatus("Updated.")
            PackageInstaller.STATUS_FAILURE_ABORTED -> WatchUpdate.setStatus("The update was cancelled.")
            else -> WatchUpdate.setStatus(intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE) ?: "The update didn't install.")
        }
        File(File(ctx.cacheDir, "updates"), "CoffeeTalk-wear-os.apk").takeIf {
            intent.getIntExtra(PackageInstaller.EXTRA_STATUS, -1) != PackageInstaller.STATUS_PENDING_USER_ACTION
        }?.delete()
    }
}
