// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.app

import android.Manifest
import android.annotation.SuppressLint
import android.app.ActivityManager
import android.app.AlertDialog
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.JavascriptInterface
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.widget.CheckBox
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebResourceErrorCompat
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewClientCompat
import org.json.JSONArray
import org.json.JSONObject
import org.kaffeprat.reports.Reports
import kotlin.concurrent.thread

/**
 * The Kaffeprat app is a window onto a Kaffeprat server: the one on your computer (reached over
 * home Wi-Fi, Tailscale or a Cloudflare address) or the one running on this phone.
 * The start screen (assets/start.html) picks which.
 */
class MainActivity : ComponentActivity() {

    private lateinit var web: WebView
    private val startUrl = "https://appassets.androidplatform.net/assets/start.html"
    private val assetLoader by lazy {
        WebViewAssetLoader.Builder()
            .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()
    }

    /** The page now showing; the bridge only answers the app's own start page. */
    @Volatile private var currentUrl = ""
    private var fileCallback: ValueCallback<Array<Uri>>? = null
    private val prefs by lazy { getSharedPreferences("kaffeprat", MODE_PRIVATE) }

    private lateinit var voice: Voice
    private val askMic = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) web.evaluateJavascript("window.kaffepratMicGranted && kaffepratMicGranted()", null)
    }

    private val pickImages = registerForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        fileCallback?.onReceiveValue(uris.toTypedArray())
        fileCallback = null
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        val root = FrameLayout(this).apply { setBackgroundColor(Color.parseColor("#10A250")) }
        web = WebView(this)
        root.addView(web, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        setContentView(root)
        // Keep the page clear of the status bar, navigation bar and keyboard.
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val b = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime() or WindowInsetsCompat.Type.displayCutout())
            v.setPadding(b.left, b.top, b.right, b.bottom)
            WindowInsetsCompat.CONSUMED
        }

        voice = Voice(this) { js -> runOnUiThread { if (!isDestroyed) web.evaluateJavascript(js, null) } }
        CookieManager.getInstance().setAcceptCookie(true)
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            setSupportMultipleWindows(false)
            userAgentString = "$userAgentString KaffepratAndroid/${BuildConfig.VERSION_NAME}"
        }
        web.addJavascriptInterface(Bridge(), "KaffepratApp")
        web.webViewClient = Client()
        web.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(view: WebView?, callback: ValueCallback<Array<Uri>>?, params: FileChooserParams?): Boolean {
                fileCallback?.onReceiveValue(null)
                fileCallback = callback
                pickImages.launch("image/*")
                return true
            }
        }

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (currentUrl.startsWith(startUrl)) { finish(); return }
                web.evaluateJavascript("window.kaffepratBack ? window.kaffepratBack() : false") { r ->
                    if (r != "true") loadStart()
                }
            }
        })

        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }

        Updater.onAppOpen(this)
        WatchLink.refreshWatch(applicationContext)
        if (savedInstanceState == null) askAboutCrashes()
        if (intent?.action == Updater.ACTION_INSTALL) installUpdate()
        if (!handleLink(intent)) {
            val last = prefs.getString("last", "") ?: ""
            val auto = prefs.getBoolean("auto", true)
            when {
                auto && last == "local" -> loadStart("?local=1")
                auto && last.isNotEmpty() -> web.loadUrl(last)
                else -> loadStart()
            }
        }
    }

    override fun onPause() {
        super.onPause()
        voice.pause() // Android doesn't allow the microphone in the background
    }

    override fun onResume() {
        super.onResume()
        voice.resume()
        // Back from Android's "install unknown apps" setting: carry on with the update.
        if (updateAfterPermission && packageManager.canRequestPackageInstalls()) {
            updateAfterPermission = false
            installUpdate()
        }
    }

    override fun onStop() {
        super.onStop()
        Updater.onAppHidden(this)
    }

    private var updateAfterPermission = false
    @Volatile private var draftBug: JSONObject? = null

    /** Installs the update now (downloading it first if needed). */
    private fun installUpdate() {
        if (Updater.state == "ready") {
            if (!Updater.install(this)) updateAfterPermission = true
            return
        }
        Updater.onAppOpen(this, force = true) {
            runOnUiThread { if (Updater.state == "ready" && !Updater.install(this)) updateAfterPermission = true }
        }
    }

    override fun onDestroy() {
        voice.close()
        super.onDestroy()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (intent.action == Updater.ACTION_INSTALL) installUpdate()
        handleLink(intent)
    }

    /** kaffeprat://connect?url=https://… comes from the QR code shown on the computer. */
    private fun handleLink(intent: Intent?): Boolean {
        val data = intent?.data ?: return false
        if (data.scheme != "kaffeprat" || data.host != "connect") return false
        val url = data.getQueryParameter("url") ?: return false
        if (!url.startsWith("http://") && !url.startsWith("https://")) return false
        addServer(Uri.parse(url).host ?: "My computer", url)
        loadStart("?added=" + Uri.encode(url))
        return true
    }

    private fun loadStart(query: String = "") = web.loadUrl(startUrl + query)

    // ---- crash reports: nothing is sent without a yes ----

    private fun dp(n: Int) = (n * resources.displayMetrics.density).toInt()

    /** After a crash, asks once whether to send the report (unless the person chose always or never). */
    private fun askAboutCrashes() {
        if (askedThisRun || Reports.mode(this) != Reports.ASK) return
        val waiting = Reports.pending(this).filter { it.optString("kind") == "crash" }
        if (waiting.isEmpty()) return
        askedThisRun = true
        val always = CheckBox(this).apply { text = "Always send crash reports without asking" }
        val box = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(22), dp(4), dp(22), 0)
            addView(always)
        }
        AlertDialog.Builder(this)
            .setTitle(if (waiting.size == 1) "Kaffeprat ran into a problem" else "Kaffeprat ran into ${waiting.size} problems")
            .setMessage(
                "Send a report to Kaffeprat's developer so it can be fixed?\n\n" +
                    "It has the app version, your phone model, what went wrong and recent app log lines, with " +
                    "addresses, keys and computer names taken out. Never your chats.",
            )
            .setView(box)
            .setPositiveButton("Send") { _, _ ->
                if (always.isChecked) Reports.setMode(this, Reports.AUTO)
                sendReports(waiting.map { it.optString("id") })
            }
            .setNegativeButton("Don't send") { _, _ -> waiting.forEach { Reports.discard(this, it.optString("id")) } }
            .setNeutralButton("See report") { _, _ -> showReport(waiting.last()) { sendReports(waiting.map { it.optString("id") }) } }
            .show()
    }

    /** Shows exactly what would be sent. */
    private fun showReport(r: JSONObject, send: () -> Unit) {
        val text = TextView(this).apply {
            this.text = Reports.text(r)
            setTextIsSelectable(true)
            textSize = 12f
            typeface = android.graphics.Typeface.MONOSPACE
            setPadding(dp(18), dp(8), dp(18), dp(8))
        }
        AlertDialog.Builder(this)
            .setTitle("The report")
            .setView(ScrollView(this).apply { addView(text) })
            .setPositiveButton("Send") { _, _ -> send() }
            .setNegativeButton("Don't send") { _, _ -> Reports.discard(this, r.optString("id")) }
            .show()
    }

    private fun sendReports(ids: List<String>) {
        thread(name = "kaffeprat-send-report") {
            val failed = ids.filterNot { Reports.sendPending(this, it) }
            runOnUiThread {
                if (isDestroyed) return@runOnUiThread
                if (failed.isEmpty()) {
                    Toast.makeText(this, "Thanks! The report was sent.", Toast.LENGTH_SHORT).show()
                } else {
                    val r = Reports.pending(this).firstOrNull { it.optString("id") in failed } ?: return@runOnUiThread
                    offerEmail(r) { failed.forEach { Reports.discard(this, it) } }
                }
            }
        }
    }

    /** When the report service can't be reached: an email draft the person sends themselves. */
    private fun offerEmail(r: JSONObject, after: () -> Unit = {}) {
        AlertDialog.Builder(this)
            .setTitle("Couldn't send the report")
            .setMessage("Kaffeprat's report service couldn't be reached. Send it as an email to ${Reports.EMAIL} instead? You'll see the email before it goes.")
            .setPositiveButton("Write email") { _, _ ->
                runCatching { startActivity(Reports.emailIntent(r)) }
                    .onFailure { Toast.makeText(this, "No email app found.", Toast.LENGTH_LONG).show() }
                after()
            }
            .setNegativeButton("Not now", null)
            .show()
    }

    companion object {
        /** The crash question is asked once each time the app starts. */
        @Volatile private var askedThisRun = false
    }

    private fun servers(): JSONArray = runCatching { JSONArray(prefs.getString("servers", "[]")) }.getOrDefault(JSONArray())

    private fun addServer(name: String, url: String) {
        val list = servers()
        val clean = url.trimEnd('/') + "/"
        for (i in 0 until list.length()) if (list.getJSONObject(i).optString("url") == clean) return
        list.put(JSONObject().put("name", name).put("url", clean))
        prefs.edit().putString("servers", list.toString()).apply()
    }

    private inner class Client : WebViewClientCompat() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
            assetLoader.shouldInterceptRequest(request.url)

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val url = request.url
            if (url.scheme == "kaffeprat") {
                handleLink(Intent(Intent.ACTION_VIEW, url)); return true
            }
            // Links to other websites open in the phone's browser.
            val current = Uri.parse(currentUrl)
            if (request.isForMainFrame && url.host != current.host && url.host != "appassets.androidplatform.net") {
                runCatching { startActivity(Intent(Intent.ACTION_VIEW, url)) }
                return true
            }
            return false
        }

        override fun onPageStarted(view: WebView, url: String, favicon: android.graphics.Bitmap?) {
            currentUrl = url
        }

        /** The page's renderer crashed or was stopped to free memory: note it, and start the screen again. */
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            if (detail.didCrash()) {
                val webview = WebView.getCurrentWebViewPackage()?.versionName ?: "?"
                val page = runCatching { Uri.parse(currentUrl).path }.getOrNull() ?: ""
                thread {
                    Reports.record(applicationContext, "The app's page crashed (Android System WebView $webview)",
                        "The WebView renderer crashed while showing $page.", Reports.appLog())
                }
            }
            (view.parent as? ViewGroup)?.removeView(view)
            view.destroy()
            recreate()
            return true
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceErrorCompat) {
            if (request.isForMainFrame && !request.url.toString().startsWith(startUrl)) {
                loadStart("?error=" + Uri.encode("Couldn't reach " + (request.url.host ?: "the server") + ". Is the computer on, with Kaffeprat running?"))
            }
        }
    }

    /** Called from the start page, and (for the microphone and speech) from your own Kaffeprat pages. */
    private inner class Bridge {
        private fun allowed() = currentUrl.startsWith(startUrl)

        /** Your own Kaffeprat: the start page, the server on this phone, or a computer you saved. */
        private fun trusted(): Boolean {
            if (allowed()) return true
            val host = runCatching { Uri.parse(currentUrl).host }.getOrNull() ?: return false
            if (host == "127.0.0.1" || host == "localhost") return true
            val list = servers()
            for (i in 0 until list.length()) if (Uri.parse(list.getJSONObject(i).optString("url")).host == host) return true
            return prefs.getString("last", "")?.let { Uri.parse(it).host == host } == true
        }

        @JavascriptInterface fun micStart(): Boolean {
            if (!trusted()) return false
            if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
                runOnUiThread { askMic.launch(Manifest.permission.RECORD_AUDIO) }
                return false
            }
            return voice.start()
        }

        @JavascriptInterface fun micStop() = voice.stop()

        @JavascriptInterface fun speak(text: String, id: String, rate: Float) { if (trusted()) voice.speak(text, id, rate) }

        @JavascriptInterface fun stopSpeaking() = voice.stopSpeaking()

        @JavascriptInterface fun sendToWatch(name: String, url: String): String {
            if (!allowed()) return "{}"
            return WatchLink.sendToWatch(this@MainActivity, name, url).toString()
        }

        @JavascriptInterface fun getServers(): String = if (allowed()) servers().toString() else "[]"

        @JavascriptInterface fun saveServers(json: String) {
            if (!allowed()) return
            runCatching { JSONArray(json) }.onSuccess { prefs.edit().putString("servers", it.toString()).apply() }
        }

        @JavascriptInterface fun addServer(name: String, url: String) { if (allowed()) this@MainActivity.addServer(name, url) }

        @JavascriptInterface fun connect(url: String) {
            if (!allowed() || !(url.startsWith("http://") || url.startsWith("https://"))) return
            prefs.edit().putString("last", if (url == LocalServerService.URL_LOCAL) "local" else url).apply()
            runOnUiThread { web.loadUrl(url) }
        }

        @JavascriptInterface fun startLocal() {
            if (!allowed()) return
            prefs.edit().putString("last", "local").apply()
            LocalServerService.start(this@MainActivity)
        }

        @JavascriptInterface fun stopLocal() { if (allowed()) LocalServerService.stop(this@MainActivity) }

        @JavascriptInterface fun localStatus(): String {
            if (!allowed()) return "{}"
            return JSONObject()
                .put("running", LocalServerService.isRunning())
                .put("ready", LocalServerService.isRunning() && LocalServerService.isReady())
                .put("error", LocalServerService.lastError)
                .put("url", LocalServerService.URL_LOCAL)
                .toString()
        }

        @JavascriptInterface fun localLog(): String = if (allowed()) LocalServerService.logText() else ""

        @JavascriptInterface fun deviceInfo(): String {
            val am = getSystemService(ActivityManager::class.java)
            val mi = ActivityManager.MemoryInfo().also { am.getMemoryInfo(it) }
            return JSONObject()
                .put("ramGB", Math.round(mi.totalMem / 1e9 * 10) / 10.0)
                .put("model", Build.MANUFACTURER + " " + Build.MODEL)
                .put("version", BuildConfig.VERSION_NAME)
                .put("hasEngine", java.io.File(applicationInfo.nativeLibraryDir, "libllama_server.so").exists())
                .put("autoConnect", prefs.getBoolean("auto", true))
                .toString()
        }

        @JavascriptInterface fun setAutoConnect(on: Boolean) { if (allowed()) prefs.edit().putBoolean("auto", on).apply() }

        @JavascriptInterface fun updateStatus(): String = if (allowed()) Updater.statusJson(this@MainActivity) else "{}"
        @JavascriptInterface fun setUpdateMode(mode: String) { if (allowed()) Updater.setMode(this@MainActivity, mode) }
        @JavascriptInterface fun checkUpdate() { if (allowed()) Updater.onAppOpen(this@MainActivity, force = true) }
        @JavascriptInterface fun installUpdate() { if (allowed()) runOnUiThread { this@MainActivity.installUpdate() } }

        // Crash and bug reports (the start page's "Crash and bug reports" card).
        @JavascriptInterface fun reportStatus(): String {
            if (!allowed()) return "{}"
            val list = JSONArray()
            Reports.pending(this@MainActivity).forEach {
                list.put(JSONObject().put("id", it.optString("id")).put("kind", it.optString("kind"))
                    .put("summary", it.optString("summary")).put("time", it.optString("time")))
            }
            return JSONObject().put("mode", Reports.mode(this@MainActivity)).put("pending", list).put("email", Reports.EMAIL).toString()
        }

        @JavascriptInterface fun setReportMode(mode: String) { if (allowed()) Reports.setMode(this@MainActivity, mode) }

        @JavascriptInterface fun reportText(id: String): String =
            if (allowed()) Reports.pending(this@MainActivity).firstOrNull { it.optString("id") == id }?.let { Reports.text(it) } ?: "" else ""

        @JavascriptInterface fun discardReport(id: String) { if (allowed()) Reports.discard(this@MainActivity, id) }

        @JavascriptInterface fun sendReport(id: String) {
            if (!allowed()) return
            thread { done("kaffepratReportSent", id, Reports.sendPending(this@MainActivity, id)) }
        }

        @JavascriptInterface fun emailReport(id: String) {
            if (!allowed()) return
            val r = Reports.pending(this@MainActivity).firstOrNull { it.optString("id") == id } ?: return
            runOnUiThread { runCatching { startActivity(Reports.emailIntent(r)) }; Reports.discard(this@MainActivity, id) }
        }

        /** Makes a bug report from the form, for the person to read before sending. */
        @JavascriptInterface fun bugReport(summary: String, details: String, contact: String, withLog: Boolean): String {
            if (!allowed()) return "{}"
            val log = if (withLog) {
                "--- App ---\n" + Reports.appLog(150) + "\n--- On-phone server ---\n" + LocalServerService.logText().takeLast(20_000)
            } else ""
            val r = Reports.bug(summary, details, contact, log)
            draftBug = r
            return JSONObject().put("id", r.optString("id")).put("text", Reports.text(r)).toString()
        }

        @JavascriptInterface fun sendBug(id: String) {
            val r = draftBug?.takeIf { allowed() && it.optString("id") == id } ?: return
            thread { done("kaffepratBugSent", id, Reports.send(r)) }
        }

        @JavascriptInterface fun emailBug(id: String) {
            val r = draftBug?.takeIf { allowed() && it.optString("id") == id } ?: return
            runOnUiThread { runCatching { startActivity(Reports.emailIntent(r)) } }
        }

        private fun done(fn: String, id: String, ok: Boolean) = runOnUiThread {
            if (!isDestroyed) web.evaluateJavascript("window.$fn && $fn(${JSONObject.quote(id)}, $ok)", null)
        }

        @JavascriptInterface fun openExternal(url: String) {
            if (url.startsWith("https://")) runCatching { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
        }
    }
}

