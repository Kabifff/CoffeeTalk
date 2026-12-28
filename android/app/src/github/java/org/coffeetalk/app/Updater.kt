// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.provider.Settings
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import kotlin.concurrent.thread

/**
 * Keeps the CoffeeTalk phone app up to date from its GitHub Releases. It checks every six hours
 * while the app is used, downloads the new APK, checks its SHA-256, and installs it with Android's
 * own installer. Android itself also checks that the update is signed with the same key.
 *
 * The first update needs a tap on Android's "Update" button. After that, on Android 12 and newer,
 * updates can install by themselves while CoffeeTalk is in the background.
 */
object Updater {
    private const val API = "https://api.github.com/repos/Kabifff/CoffeeTalk/releases/latest"
    private const val CHANNEL = "updates"
    private const val NOTE_ID = 7
    const val ACTION_INSTALL = "org.coffeetalk.app.INSTALL_UPDATE"
    private const val ACTION_STATUS = "org.coffeetalk.app.UPDATE_STATUS"
    private val apkName = Regex("""^CoffeeTalk-.*-android\.apk$""")
    private val wearApkName = Regex("""^CoffeeTalk-.*-wear-os\.apk$""")

    data class Info(val version: String, val url: String, val sha256: String, val size: Long, val page: String)

    @Volatile var state = "idle" // idle, checking, downloading, ready, installing, error
        private set
    @Volatile var error = ""
        private set
    @Volatile var latest: Info? = null
        private set
    /** The watch app in the newest release, which the phone passes on to the watch. */
    @Volatile var latestWear: Info? = null
        private set
    @Volatile private var checkedAt = 0L
    @Volatile var progress = 0f
        private set

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("kaffeprat", Context.MODE_PRIVATE)

    /**
     * auto (install by itself), ask (download, then tell me when one is ready) or off (only when I
     * check). Automatic updates are opt-in: a new install starts at off. Phones that were already
     * updating themselves before this choice existed (they have checked before) keep doing so.
     */
    fun mode(ctx: Context): String {
        val p = prefs(ctx)
        p.getString("update.mode", null)?.let { return it }
        return if (p.getLong("update.lastCheck", 0) > 0) "auto" else "off"
    }
    fun setMode(ctx: Context, m: String) {
        if (m in setOf("auto", "ask", "off")) prefs(ctx).edit().putString("update.mode", m).apply()
    }

    fun current(ctx: Context): String =
        runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull() ?: "0"

    fun statusJson(ctx: Context): String = JSONObject()
        .put("current", current(ctx))
        .put("mode", mode(ctx))
        .put("state", state)
        .put("error", error)
        .put("progress", progress.toDouble())
        .put("available", latest?.let { newer(it.version, current(ctx)) } ?: false)
        .put("latest", latest?.version ?: "")
        .put("page", latest?.page ?: "")
        .put("lastCheck", prefs(ctx).getLong("update.lastCheck", 0))
        .toString()

    /** Called when the app opens: checks (at most every six hours) and, in auto mode, downloads. */
    fun onAppOpen(ctx: Context, force: Boolean = false, done: (() -> Unit)? = null) {
        val app = ctx.applicationContext
        if (!force && mode(app) == "off") return
        val last = prefs(app).getLong("update.lastCheck", 0)
        if (!force && latest == null && System.currentTimeMillis() - last < 6 * 3600_000L) return
        // One at a time: the screen and the start page can both ask.
        synchronized(this) {
            if (state == "checking" || state == "downloading" || state == "installing") return
            state = "checking"
        }
        thread(name = "kaffeprat-update", isDaemon = true) {
            try {
                if (force || latest == null) {
                    latest = fetch()
                    prefs(app).edit().putLong("update.lastCheck", System.currentTimeMillis()).apply()
                }
                val info = latest
                if (info != null && newer(info.version, current(app)) && (mode(app) == "auto" || mode(app) == "ask" || force)) {
                    download(app, info)
                    if (mode(app) == "ask" || !canInstallQuietly(app)) notifyReady(app, info)
                } else {
                    state = "idle"
                }
                error = ""
            } catch (e: Exception) {
                state = "error"
                error = e.message ?: "Couldn't check for updates."
            } finally {
                done?.invoke()
            }
        }
    }

    /** The newest watch app, checked again if the last look was over an hour ago. Runs off the main thread. */
    fun wearInfo(ctx: Context): Info? {
        if (latestWear == null || System.currentTimeMillis() - checkedAt > 3600_000L) {
            latest = fetch()
            prefs(ctx.applicationContext).edit().putLong("update.lastCheck", System.currentTimeMillis()).apply()
        }
        return latestWear
    }

    private fun fetch(): Info? {
        val c = (URL(API).openConnection() as HttpURLConnection).apply {
            connectTimeout = 15000; readTimeout = 30000
            setRequestProperty("Accept", "application/vnd.github+json")
            setRequestProperty("User-Agent", "CoffeeTalk-Android")
        }
        if (c.responseCode == 404) throw IllegalStateException("No releases have been published yet.")
        if (c.responseCode != 200) throw IllegalStateException("GitHub answered ${c.responseCode}.")
        val r = JSONObject(c.inputStream.use { it.readBytes().toString(Charsets.UTF_8) })
        val assets = r.optJSONArray("assets") ?: return null
        fun info(a: JSONObject) = Info(
            version = r.optString("tag_name").removePrefix("v"),
            url = a.optString("browser_download_url"),
            sha256 = a.optString("digest").removePrefix("sha256:"),
            size = a.optLong("size"),
            page = r.optString("html_url"),
        )
        var phone: Info? = null
        var wear: Info? = null
        for (i in 0 until assets.length()) {
            val a = assets.getJSONObject(i)
            val name = a.optString("name")
            if (apkName.matches(name)) phone = info(a)
            if (wearApkName.matches(name)) wear = info(a)
        }
        latestWear = wear
        checkedAt = System.currentTimeMillis()
        return phone
    }

    /**
     * Downloads a release file into [f] and checks its SHA-256 (keeping a copy that already
     * matches). Throws if it doesn't match.
     */
    fun downloadChecked(info: Info, f: File, onProgress: (Float) -> Unit = {}) {
        if (f.exists() && sha256(f) == info.sha256) return
        if (info.sha256.length != 64) throw IllegalStateException("The new version has no checksum, so it wasn't downloaded.")
        f.parentFile?.mkdirs()
        val c = (URL(info.url).openConnection() as HttpURLConnection).apply {
            connectTimeout = 15000; readTimeout = 60000; instanceFollowRedirects = true
            setRequestProperty("User-Agent", "CoffeeTalk-Android")
        }
        val total = if (c.contentLengthLong > 0) c.contentLengthLong else info.size
        c.inputStream.use { input ->
            f.outputStream().use { out ->
                val buf = ByteArray(1 shl 16)
                var done = 0L
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    out.write(buf, 0, n)
                    done += n
                    if (total > 0) onProgress(done.toFloat() / total)
                }
            }
        }
        if (sha256(f) != info.sha256) {
            f.delete()
            throw IllegalStateException("The download didn't match its checksum, so it was thrown away.")
        }
    }

    // A fixed name: the release's version comes from the network, so it isn't part of a path.
    // Whether a downloaded copy is the right one is told by its checksum.
    private fun apkFile(ctx: Context) = File(File(ctx.cacheDir, "updates"), "CoffeeTalk-update.apk")

    private fun download(ctx: Context, info: Info) {
        val f = apkFile(ctx)
        if (f.exists() && sha256(f) == info.sha256) { state = "ready"; return }
        f.parentFile?.listFiles()?.forEach { it.delete() }
        state = "downloading"
        progress = 0f
        downloadChecked(info, f) { progress = it }
        state = "ready"
    }

    fun sha256(f: File): String {
        val md = MessageDigest.getInstance("SHA-256")
        f.inputStream().use { input ->
            val buf = ByteArray(1 shl 16)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                md.update(buf, 0, n)
            }
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }

    /** True when Android can install the update without asking (Android 12+, and CoffeeTalk installed itself last time). */
    fun canInstallQuietly(ctx: Context): Boolean {
        if (Build.VERSION.SDK_INT < 31 || !ctx.packageManager.canRequestPackageInstalls()) return false
        val installer = runCatching { ctx.packageManager.getInstallSourceInfo(ctx.packageName).installingPackageName }.getOrNull()
        return installer == ctx.packageName
    }

    /** In auto mode, installs a ready update when the app goes into the background, if Android allows it without a tap. */
    fun onAppHidden(ctx: Context) {
        if (mode(ctx) == "auto" && state == "ready" && canInstallQuietly(ctx)) install(ctx)
    }

    /**
     * Installs the downloaded update. Returns false if Android first needs permission for CoffeeTalk
     * to install apps (then the settings page is opened; call again after).
     */
    fun install(ctx: Context): Boolean {
        val f = apkFile(ctx)
        if (state != "ready" || !f.exists()) return false
        if (!ctx.packageManager.canRequestPackageInstalls()) {
            ctx.startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + ctx.packageName))
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            return false
        }
        synchronized(this) {
            if (state != "ready") return true // a second tap: it's already on its way
            state = "installing"
        }
        val app = ctx.applicationContext
        // Copying the app into Android's installer takes a while, too long for the screen's own thread.
        thread(name = "kaffeprat-install", isDaemon = true) {
            runCatching { startInstall(app, f) }.onFailure { finished(false, it.message ?: "The update couldn't be installed.") }
        }
        return true
    }

    private fun startInstall(ctx: Context, f: File) {
        val pi = ctx.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(ctx.packageName)
            if (Build.VERSION.SDK_INT >= 31) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
        }
        val id = pi.createSession(params)
        try {
            pi.openSession(id).use { s ->
                s.openWrite("kaffeprat.apk", 0, f.length()).use { out ->
                    f.inputStream().use { it.copyTo(out) }
                    s.fsync(out)
                }
                val intent = Intent(ctx, UpdateReceiver::class.java).setAction(ACTION_STATUS)
                val flags = PendingIntent.FLAG_UPDATE_CURRENT or (if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0)
                s.commit(PendingIntent.getBroadcast(ctx, id, intent, flags).intentSender)
            }
        } catch (e: Exception) {
            runCatching { pi.abandonSession(id) } // don't leave a half-copied app behind
            throw e
        }
    }

    private fun notifyReady(ctx: Context, info: Info) {
        val nm = ctx.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, "Updates", NotificationManager.IMPORTANCE_DEFAULT))
        val open = Intent(ctx, MainActivity::class.java).setAction(ACTION_INSTALL).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        val pending = PendingIntent.getActivity(ctx, 0, open, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        val note = Notification.Builder(ctx, CHANNEL)
            .setSmallIcon(android.R.drawable.stat_sys_download_done)
            .setContentTitle("CoffeeTalk ${info.version} is ready")
            .setContentText("Tap to update. Your chats and settings stay as they are.")
            .setContentIntent(pending)
            .setAutoCancel(true)
            .build()
        runCatching { nm.notify(NOTE_ID, note) }
    }

    /** Compares versions like 0.2.0 and 0.2.0-dev.7 (a test build, which comes first). */
    fun newer(a: String, b: String): Boolean {
        fun parts(v: String): Pair<List<Int>, String> {
            val core = v.removePrefix("v").substringBefore('+')
            val nums = core.substringBefore('-').split('.').map { it.toIntOrNull() ?: 0 }
            return (nums + listOf(0, 0, 0)).take(3) to (if ('-' in core) core.substringAfter('-') else "")
        }
        val (an, ap) = parts(a)
        val (bn, bp) = parts(b)
        for (i in 0..2) if (an[i] != bn[i]) return an[i] > bn[i]
        if (ap == bp) return false
        if (ap.isEmpty()) return true
        if (bp.isEmpty()) return false
        val ai = ap.split('.')
        val bi = bp.split('.')
        for (i in 0 until minOf(ai.size, bi.size)) {
            val x = ai[i].toIntOrNull()
            val y = bi[i].toIntOrNull()
            if (x != null && y != null) { if (x != y) return x > y } else if (ai[i] != bi[i]) return ai[i] > bi[i]
        }
        return ai.size > bi.size
    }

    internal fun finished(ok: Boolean, message: String) {
        state = if (ok) "idle" else "ready"
        error = if (ok) "" else message
    }
}

/** Hears back from Android's installer: asks the person to confirm when Android needs it. */
class UpdateReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val confirm = if (Build.VERSION.SDK_INT >= 33) intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent::class.java)
                else intent.getParcelableExtra(Intent.EXTRA_INTENT)
                confirm?.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)?.let { runCatching { ctx.startActivity(it) } }
            }
            PackageInstaller.STATUS_SUCCESS -> Updater.finished(true, "")
            else -> Updater.finished(false, intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE) ?: "The update didn't install.")
        }
    }
}
