// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.reports

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import org.json.JSONObject
import java.io.File
import java.io.PrintWriter
import java.io.StringWriter
import java.net.HttpURLConnection
import java.net.URL
import java.security.SecureRandom
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

/**
 * Crash and bug reports for CoffeeTalk's Android apps.
 *
 * Nothing is sent without the person's say-so. A crash is saved on the phone (or watch), and the
 * next time the app opens it asks: send, don't send, or always send. Bug reports are only sent
 * when someone presses Send. Reports go to CoffeeTalk's report relay, which emails them to the
 * developer; if it can't be reached, the phone offers an email draft instead.
 *
 * A report holds the app version, the device model and Android version, what went wrong and
 * recent log lines, with keys, passwords, email and network addresses and server names taken
 * out. Never chats. This is plain Android code with no tracking or analytics library, as
 * F-Droid requires.
 */
object Reports {
    const val EMAIL = "kabifff@gmail.com"
    const val RELAY = "https://kaffeprat-reports.kabifff.workers.dev/"

    const val ASK = "ask"
    const val AUTO = "auto"
    const val OFF = "off"

    private const val PREFS = "kaffeprat-reports"
    private var platform = "android"
    private var version = "?"

    /** Extra words to hide from reports, like the names of saved computers. */
    @Volatile var hide: () -> Collection<String> = { emptyList() }

    /** Catches crashes in this app. Call once, early in Application.onCreate or Activity.onCreate. */
    fun install(ctx: Context, platform: String, version: String) {
        val app = ctx.applicationContext
        this.platform = platform
        this.version = version
        val previous = Thread.getDefaultUncaughtExceptionHandler()
        if (previous is Catcher) return
        Thread.setDefaultUncaughtExceptionHandler(Catcher(app, previous))
    }

    private class Catcher(val app: Context, val previous: Thread.UncaughtExceptionHandler?) : Thread.UncaughtExceptionHandler {
        override fun uncaughtException(t: Thread, e: Throwable) {
            runCatching {
                // Saved now, asked about next time; never sent from here.
                save(app, make("crash", summaryOf(e), "Thread: ${t.name}\n\n" + stackOf(e), appLog()))
            }
            previous?.uncaughtException(t, e)
        }
    }

    // ---- the person's choice ----

    fun mode(ctx: Context): String = prefs(ctx).getString("mode", ASK) ?: ASK

    fun setMode(ctx: Context, mode: String) {
        if (mode in listOf(ASK, AUTO, OFF)) prefs(ctx).edit().putString("mode", mode).apply()
    }

    private fun prefs(ctx: Context) = ctx.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    // ---- making and keeping reports ----

    /**
     * Notes something that went wrong (the on-phone server stopping, the page crashing). It waits
     * for a yes like a crash does, or goes by itself if the person chose "always".
     */
    fun record(ctx: Context, summary: String, details: String, log: String = "") {
        if (mode(ctx) == OFF) return
        val r = make("crash", summary, details, log)
        if (!save(ctx, r)) return
        if (mode(ctx) == AUTO) sendPendingInBackground(ctx)
    }

    /** A bug report someone wrote, ready to show them before it's sent. */
    fun bug(summary: String, details: String, contact: String, log: String): JSONObject =
        make("bug", summary.ifBlank { "Bug report" }, details, log).put("contact", contact.trim().take(254))

    fun make(kind: String, summary: String, details: String, log: String): JSONObject = JSONObject()
        .put("app", "CoffeeTalk")
        .put("kind", kind)
        .put("id", newId())
        .put("version", version)
        .put("platform", platform)
        .put("os", "Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT}), ${Build.MANUFACTURER} ${Build.MODEL}")
        .put("time", iso(Date()))
        .put("summary", oneLine(scrub(summary), 120))
        .put("details", tail(scrub(details), 60_000))
        .put("log", tail(scrub(log), 40_000))

    private fun dir(ctx: Context) = File(ctx.applicationContext.filesDir, "reports/pending").apply { mkdirs() }

    /** Saves a report to wait for a decision. The same problem twice in an hour is kept once. */
    private fun save(ctx: Context, r: JSONObject): Boolean {
        val p = prefs(ctx)
        val key = "seen:" + r.optString("summary").hashCode()
        val now = System.currentTimeMillis()
        if (now - p.getLong(key, 0) < TimeUnit.HOURS.toMillis(1)) return false
        p.edit().putLong(key, now).commit() // commit: the app may be about to close
        val list = dir(ctx).listFiles()?.sortedBy { it.name } ?: emptyList()
        list.dropLast(9).forEach { it.delete() } // keep the newest ten
        File(dir(ctx), r.getString("id") + ".json").writeText(r.toString())
        return true
    }

    /** Reports waiting for a decision, oldest first. */
    fun pending(ctx: Context): List<JSONObject> =
        (dir(ctx).listFiles()?.sortedBy { it.name } ?: emptyList()).mapNotNull { f ->
            runCatching { JSONObject(f.readText()) }.getOrElse { f.delete(); null }
        }

    fun discard(ctx: Context, id: String) {
        if (id.matches(Regex("[a-z0-9]{1,40}"))) File(dir(ctx), "$id.json").delete()
    }

    fun discardAll(ctx: Context) = dir(ctx).listFiles()?.forEach { it.delete() }

    // ---- sending ----

    /** Sends a report to the relay. Returns true if it went. Call off the main thread. */
    fun send(r: JSONObject): Boolean = try {
        val c = URL(RELAY).openConnection() as HttpURLConnection
        c.requestMethod = "POST"
        c.connectTimeout = 15_000
        c.readTimeout = 30_000
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        c.outputStream.use { it.write(r.toString().toByteArray()) }
        val ok = c.responseCode in 200..299
        c.disconnect()
        ok
    } catch (_: Exception) {
        false
    }

    /** Sends one waiting report and forgets it if it went. Call off the main thread. */
    fun sendPending(ctx: Context, id: String): Boolean {
        val r = pending(ctx).firstOrNull { it.optString("id") == id } ?: return false
        val ok = send(r)
        if (ok) discard(ctx, id)
        return ok
    }

    /** With "always send", sends what's waiting. */
    fun sendPendingInBackground(ctx: Context) {
        if (mode(ctx) != AUTO) return
        val app = ctx.applicationContext
        thread(name = "kaffeprat-reports", isDaemon = true) {
            pending(app).forEach { r -> if (send(r)) discard(app, r.optString("id")) }
        }
    }

    /** An email draft of a report, for when the relay can't be reached. */
    fun emailIntent(r: JSONObject): Intent {
        var body = text(r)
        if (body.length > 6000) body = body.take(6000) + "\n[… cut to fit in an email]"
        val subject = "[CoffeeTalk ${r.optString("kind")}] ${r.optString("version")} ${r.optString("platform")}: ${r.optString("summary")}"
        return Intent(Intent.ACTION_SENDTO, Uri.parse("mailto:$EMAIL?subject=" + Uri.encode(subject) + "&body=" + Uri.encode(body)))
    }

    /** The report as the person sees it before sending, and as the email reads. */
    fun text(r: JSONObject): String = buildString {
        append("CoffeeTalk ${r.optString("kind")} report ${r.optString("id")}\n\n")
        append("Version:  ${r.optString("version")}\n")
        append("Platform: ${r.optString("platform")}\n")
        append("System:   ${r.optString("os")}\n")
        append("When:     ${r.optString("time")}\n")
        if (r.optString("contact").isNotEmpty()) append("Reply to: ${r.optString("contact")}\n")
        append("\nSummary: ${r.optString("summary")}\n\n--- Details ---\n${r.optString("details")}\n")
        if (r.optString("log").isNotEmpty()) append("\n--- Recent log ---\n${r.optString("log")}\n")
    }

    // ---- helpers ----

    /** This app's own recent log lines (Android lets an app read its own). */
    fun appLog(lines: Int = 200): String = try {
        val p = ProcessBuilder("logcat", "-d", "-t", lines.toString(), "--pid=${android.os.Process.myPid()}")
            .redirectErrorStream(true).start()
        val out = p.inputStream.bufferedReader().readText()
        p.waitFor(3, TimeUnit.SECONDS)
        out
    } catch (_: Exception) {
        ""
    }

    fun summaryOf(e: Throwable): String {
        var root = e
        while (root.cause != null && root.cause !== root) root = root.cause!!
        val where = root.stackTrace.firstOrNull { it.className.startsWith("org.coffeetalk") } ?: root.stackTrace.firstOrNull()
        val at = where?.let { " at ${it.className.substringAfterLast('.')}.${it.methodName}:${it.lineNumber}" } ?: ""
        return "${root.javaClass.simpleName}: ${root.message ?: ""}".trim().trimEnd(':') + at
    }

    fun stackOf(e: Throwable): String = StringWriter().also { e.printStackTrace(PrintWriter(it)) }.toString()

    private val scrubbers = listOf(
        Regex("\\bkps?_[A-Za-z0-9_-]{8,}") to "[key]",
        Regex("(?i)\\bbearer\\s+[A-Za-z0-9._~+/=-]{8,}") to "Bearer [hidden]",
        Regex("(?i)\\b(password|passwd|token|secret|api[_-]?key|authorization|cookie)([\"']?\\s*[:=]\\s*[\"']?)[^\\s\"',;]+") to "$1$2[hidden]",
        Regex("[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}") to "[email]",
        Regex("(?i)([a-z0-9-]+\\.)+ts\\.net\\b") to "[tailnet-name]",
        Regex("(?i)[a-z0-9-]+\\.trycloudflare\\.com\\b") to "[tunnel-name]",
        Regex("(/home/|/Users/)[^/\\s\"']+") to "$1[you]",
    )
    private val ipv4 = Regex("\\b(?:(?:25[0-5]|2[0-4]\\d|1?\\d?\\d)\\.){3}(?:25[0-5]|2[0-4]\\d|1?\\d?\\d)\\b")

    /** Takes out keys, passwords, email and network addresses and the names of saved computers. */
    fun scrub(s: String): String {
        var out = s
        for (name in runCatching { hide() }.getOrDefault(emptyList())) {
            if (name.length >= 3 && name != "127.0.0.1" && name != "localhost") out = out.replace(name, "[server]", ignoreCase = true)
        }
        for ((re, with) in scrubbers) out = re.replace(out, with)
        return ipv4.replace(out) { if (it.value == "127.0.0.1" || it.value == "0.0.0.0") it.value else "[ip]" }
    }

    private fun oneLine(s: String, n: Int): String {
        val t = s.split(Regex("\\s+")).filter { it.isNotEmpty() }.joinToString(" ")
        return if (t.length > n) t.take(n) + "…" else t
    }

    private fun tail(s: String, n: Int) = if (s.length <= n) s else "[…]\n" + s.takeLast(n)

    private fun newId(): String {
        val b = ByteArray(6).also { SecureRandom().nextBytes(it) }
        val t = SimpleDateFormat("yyyyMMddHHmmss", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(Date())
        return t + b.joinToString("") { "%02x".format(it) }
    }

    private fun iso(d: Date) = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(d)
}
