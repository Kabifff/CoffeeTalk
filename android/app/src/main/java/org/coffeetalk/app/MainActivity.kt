// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.Manifest
import android.annotation.SuppressLint
import android.app.ActivityManager
import android.app.AlertDialog
import android.app.DownloadManager
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.os.PowerManager
import android.provider.Settings
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.URLUtil
import android.webkit.JavascriptInterface
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.widget.CheckBox
import android.widget.Button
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
import org.coffeetalk.reports.Reports
import kotlin.concurrent.thread

/**
 * The CoffeeTalk app is a window onto a CoffeeTalk server: the one on your computer (reached over
 * home Wi-Fi, Tailscale or a Cloudflare address, signed in to the same account as the computer,
 * with chats kept on the computer and kept in step live) or the one running on this phone.
 * The start screen (assets/start.html) picks which.
 */
class MainActivity : ComponentActivity() {

    private lateinit var switchDevice: Button
    private var connectionRequest = 0
    private lateinit var web: WebView
    private val startUrl = "https://appassets.androidplatform.net/assets/start.html"
    private val assetLoader by lazy {
        WebViewAssetLoader.Builder()
            .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()
    }

    /** The page now showing; the bridge only answers the app's own start page. */
    @Volatile private var currentUrl = ""
    private var replying = false
    private var fileCallback: ValueCallback<Array<Uri>>? = null
    private val prefs by lazy { getSharedPreferences("kaffeprat", MODE_PRIVATE) }

    private lateinit var voice: Voice
    private val askMic = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) web.evaluateJavascript("window.kaffepratMicGranted && kaffepratMicGranted()", null)
    }

    private val pickFiles = registerForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        fileCallback?.onReceiveValue(uris.toTypedArray())
        fileCallback = null
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.parseColor("#2F6B69"))
        }
        switchDevice = Button(this).apply {
            isAllCaps = false
            visibility = View.GONE
            setOnClickListener { loadStart() }
        }
        root.addView(switchDevice)
        web = WebView(this)
        root.addView(web, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        setContentView(root)
        // Keep the page clear of the status bar, navigation bar and keyboard.
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val b = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime() or WindowInsetsCompat.Type.displayCutout())
            v.setPadding(b.left, b.top, b.right, b.bottom)
            WindowInsetsCompat.CONSUMED
        }

        current = this
        voice = Voice(this) { js -> runOnUiThread { if (!isDestroyed) web.evaluateJavascript(js, null) } }
        CookieManager.getInstance().setAcceptCookie(true)
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            setSupportMultipleWindows(false)
            // Replies read in a natural voice play as audio from the page, also when a voice chat
            // started with "Hey CoffeeTalk" rather than a tap.
            mediaPlaybackRequiresUserGesture = false
            userAgentString = "$userAgentString KaffepratAndroid/${BuildConfig.VERSION_NAME}"
        }
        web.addJavascriptInterface(Bridge(), "KaffepratApp")
        web.webViewClient = Client()
        web.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(view: WebView?, callback: ValueCallback<Array<Uri>>?, params: FileChooserParams?): Boolean {
                fileCallback?.onReceiveValue(null)
                fileCallback = callback
                // Android can't filter by ".ctbackup" and the like, so those show every file.
                val pictures = params?.acceptTypes.orEmpty().all { it.isEmpty() || it.startsWith("image/") }
                pickFiles.launch(if (pictures) "image/*" else "*/*")
                return true
            }
        }
        web.setDownloadListener { url, userAgent, disposition, type, _ -> saveDownload(url, userAgent, disposition, type) }

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                val onStart = currentUrl.startsWith(startUrl)
                web.evaluateJavascript("window.kaffepratBack ? window.kaffepratBack() : false") { r ->
                    if (r != "true") { if (onStart) finish() else loadStart() }
                }
            }
        })

        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }

        Updater.onAppOpen(this)
        WatchLink.refreshWatch(applicationContext)
        if (savedInstanceState == null) askAboutCrashes()
        if (savedInstanceState == null && intent?.action == Updater.ACTION_INSTALL) installUpdate()
        // Only the first time: a link's code works once, and the screen can be made again later.
        if (savedInstanceState == null) handleShare(intent)
        if (savedInstanceState != null || !handleLink(intent)) openLast()
        if (savedInstanceState == null && intent?.action == StartListeningActivity.ACTION_START_VOICE) {
            onVoiceServiceControl("start")
        }
    }

    /** Opens the last computer used (or this phone), or the start screen to pick one. */
    private fun openLast() {
        val last = prefs.getString("last", "") ?: ""
        val auto = prefs.getBoolean("auto", true)
        val computer = if (last.startsWith("http")) Computers.indexOf(this, last) else -1
        when {
            auto && last == "local" -> loadStart("?local=1")
            auto && computer >= 0 -> openComputer(computer)
            auto && last.isNotEmpty() -> web.loadUrl(last)
            else -> loadStart()
        }
    }

    override fun onPause() {
        super.onPause()
        // Keep the microphone open in the background only when the foreground listening service is active.
        if (!VoiceListeningService.running || VoiceListeningService.paused) voice.pause()
    }

    override fun onResume() {
        super.onResume()
        if (!VoiceListeningService.paused) voice.resume()
        // Back from another app: the page reconnects and catches up on anything the computer did
        // meanwhile, like finishing a reply (Android doesn't always tell the page itself).
        web.evaluateJavascript("window.kaffepratResumed && kaffepratResumed()", null)
        // Back from Android's "install unknown apps" setting: carry on with the update.
        if (updateAfterPermission && packageManager.canRequestPackageInstalls()) {
            updateAfterPermission = false
            installUpdate()
        }
    }

    override fun onStop() {
        super.onStop()
        web.evaluateJavascript("window.kaffepratPaused && kaffepratPaused()", null)
        // A quiet update would kill the process in the middle of a reply, listening, or audio playback.
        if (!replying && !ListenService.playing && !VoiceListeningService.running) Updater.onAppHidden(this)
    }

    /** Handles Start / Pause / Resume / Skip / Cancel / Stop from the notification, Quick Settings tile, or widget. */
    fun onVoiceServiceControl(action: String) = runOnUiThread {
        if (isDestroyed) return@runOnUiThread
        when (action) {
            "pause" -> voice.pause()
            "resume" -> voice.resume()
            "stop" -> voice.stop()
        }
        web.evaluateJavascript("window.KPVoice && KPVoice._onVoiceControl(${JSONObject.quote(action)})", null)
    }

    /** Saves a file the page offers (a backup, an exported chat) in Downloads, signed in like the page. */
    private fun saveDownload(url: String, userAgent: String?, disposition: String?, type: String?) {
        if (!url.startsWith("http://") && !url.startsWith("https://")) return
        val name = URLUtil.guessFileName(url, disposition, type)
        runCatching {
            val request = DownloadManager.Request(Uri.parse(url))
                .setTitle(name)
                .setMimeType(type)
                .addRequestHeader("User-Agent", userAgent ?: "")
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
            CookieManager.getInstance().getCookie(url)?.let { request.addRequestHeader("Cookie", it) }
            if (Build.VERSION.SDK_INT >= 29) {
                request.setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name)
            } else { // Android 9 wants a permission for the shared folder
                request.setDestinationInExternalFilesDir(this, Environment.DIRECTORY_DOWNLOADS, name)
            }
            getSystemService(DownloadManager::class.java).enqueue(request)
        }.onSuccess {
            Toast.makeText(this, "Saving $name", Toast.LENGTH_LONG).show()
        }.onFailure {
            Toast.makeText(this, "Couldn't save $name", Toast.LENGTH_LONG).show()
        }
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

    private fun setReplyActive(active: Boolean) {
        if (replying == active) return
        replying = active
        // The on-phone engine already has its own foreground service.
        val service = Intent(this, ReplyService::class.java)
        if (!active) {
            stopService(service)
        } else if (!currentUrl.startsWith(LocalServerService.URL_LOCAL)) {
            // The user may have switched apps just as the message was sent.
            runCatching { startForegroundService(service) }
        }
    }

    /** A button on the lock screen, a notification or headphones, for the page's player. */
    fun listenButton(what: String, at: Long) {
        if (what !in setOf("play", "pause", "back", "forward", "seek")) return
        web.evaluateJavascript("window.coffeetalkListen && coffeetalkListen('$what', $at)", null)
    }

    override fun onDestroy() {
        if (current === this || current == null) {
            ListenService.update(this, null)
            VoiceListeningService.stop(this)
        }
        if (current === this) current = null
        setReplyActive(false)
        voice.close()
        (web.parent as? ViewGroup)?.removeView(web)
        web.destroy()
        super.onDestroy()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (intent.action == Updater.ACTION_INSTALL) installUpdate()
        if (intent.action == StartListeningActivity.ACTION_START_VOICE) onVoiceServiceControl("start")
        if (handleShare(intent) && currentUrl.startsWith(startUrl)) openLast()
        handleLink(intent)
    }

    // ---- the Share menu and text selection: see Shares.kt ----

    /** Something sent from another app's Share or text-selection menu: read it, then hand it to the page. */
    private fun handleShare(intent: Intent?): Boolean {
        // Opened again from the recent apps list, Android repeats the old share.
        if (intent == null || intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) return false
        if (intent.action != Intent.ACTION_SEND && intent.action != Intent.ACTION_SEND_MULTIPLE && intent.action != Intent.ACTION_PROCESS_TEXT) return false
        val sent = Shares.read(this, intent)
        if (sent == null) {
            Toast.makeText(this, "CoffeeTalk can't use what was shared.", Toast.LENGTH_LONG).show()
            return false
        }
        val link = sent.files.isEmpty() && Shares.linkIn(sent.text) != null
        Toast.makeText(this, when {
            sent.files.size > Shares.MAX_FILES -> "Adding the first ${Shares.MAX_FILES} files to a chat…"
            link -> "Reading the page…"
            else -> "Adding it to a chat…"
        }, Toast.LENGTH_SHORT).show()
        val agent = WebSettings.getDefaultUserAgent(this)
        thread(name = "kaffeprat-share") {
            Shares.prepare(applicationContext, sent, agent)
            runOnUiThread { current?.takeIf { !it.isDestroyed }?.giveShares() }
        }
        return true
    }

    /**
     * Gives what was shared to the page now showing. It goes to the page itself, not through the
     * bridge, as pages a model wrote (shown in a frame) can reach the bridge too. A page that isn't
     * ready (still loading, or not signed in) asks with shareReady() when it is.
     */
    private fun giveShares() {
        if (!trusted()) return
        Shares.all().forEach { web.evaluateJavascript("window.kaffepratShared && kaffepratShared(${it.toJson()})", null) }
        checkTakesShares()
    }

    /**
     * The page comes from the computer, whose CoffeeTalk may be older than this app and know nothing
     * of shares: say so. (#app is on CoffeeTalk's page, not on an error page or Cloudflare's sign-in.)
     */
    private fun checkTakesShares() {
        val page = currentUrl
        if (isDestroyed || page.startsWith(startUrl) || Shares.all().isEmpty() || !trusted()) return
        web.evaluateJavascript("document.readyState === 'complete' && !!document.getElementById('app') && !window.kaffepratShared") { r ->
            if (r != "true" || isDestroyed || currentUrl != page) return@evaluateJavascript
            Shares.all().forEach { Shares.done(it.id) }
            Toast.makeText(this, "Update CoffeeTalk on the computer to share things to it.", Toast.LENGTH_LONG).show()
        }
    }

    /**
     * kaffeprat://connect?name=…&url=…&url=…&code=… comes from the QR code on the computer
     * (Account → Your phone and watch). With a code, the phone links to that account and opens it;
     * without one (an older QR code), the computer is just saved and asks for a password.
     */
    private fun handleLink(intent: Intent?): Boolean {
        val data = intent?.data ?: return false
        if (data.scheme != "kaffeprat" || data.host != "connect") return false
        val urls = data.getQueryParameters("url").filter { it.startsWith("http://") || it.startsWith("https://") }
        if (urls.isEmpty()) return false
        val code = data.getQueryParameter("code") ?: ""
        val name = data.getQueryParameter("name") ?: ""
        if (code.isNotEmpty()) {
            linkAndOpen(urls, code, name)
            return true
        }
        addServer(name.ifEmpty { Uri.parse(urls[0]).host ?: "My computer" }, urls[0])
        loadStart("?added=" + Uri.encode(urls[0]))
        return true
    }

    private fun loadStart(query: String = "") = web.loadUrl(startUrl + query)

    /** Links this phone with a code from the computer, sets up the watch if there is one, and opens it. */
    private fun linkAndOpen(urls: List<String>, code: String, name: String) {
        loadStart("?linking=" + Uri.encode(name.ifEmpty { "your computer" }))
        val request = ++connectionRequest
        thread(name = "kaffeprat-link") {
            val result = runCatching { Computers.link(applicationContext, urls, code, name) }
            runOnUiThread {
                if (isDestroyed || request != connectionRequest) return@runOnUiThread
                result.onSuccess { i ->
                    val c = Computers.get(this, i)
                    val who = c?.optString("user")?.takeIf { it.isNotEmpty() }
                    Toast.makeText(this, "Linked" + (who?.let { " as $it" } ?: "") + ". Your chats from the computer are here now.", Toast.LENGTH_LONG).show()
                    setUpWatchQuietly(i)
                    openComputer(i)
                }.onFailure { e -> loadStart("?error=" + Uri.encode(e.message ?: "Couldn't link this phone.")) }
            }
        }
    }

    /** After linking: if a watch is paired with this phone, signs it in too. */
    private fun setUpWatchQuietly(index: Int) {
        val c = Computers.get(this, index) ?: return
        thread(name = "kaffeprat-watch-setup", isDaemon = true) {
            if (!WatchLink.hasWatch(applicationContext)) return@thread
            val r = WatchLink.sendToWatch(applicationContext, c.optString("name"), c.optString("url"))
            if (r.optBoolean("ok")) runOnUiThread { Toast.makeText(this, "⌚ Your watch is set up too.", Toast.LENGTH_SHORT).show() }
        }
    }

    /** Opens a saved computer at whichever of its addresses answers from here. */
    private fun openComputer(index: Int) {
        val c = Computers.get(this, index) ?: return loadStart()
        if (!currentUrl.startsWith(startUrl)) loadStart("?connecting=" + Uri.encode(c.optString("name")))
        val request = ++connectionRequest
        thread(name = "kaffeprat-connect") {
            val url = Computers.pick(applicationContext, index)
            runOnUiThread {
                if (isDestroyed || request != connectionRequest) return@runOnUiThread
                if (url == null) {
                    loadStart("?error=" + Uri.encode("Couldn't reach ${c.optString("name")} at any of its addresses. Is the computer on and awake, with CoffeeTalk running? Away from home, Tailscale or Cloudflare needs to be turned on in its Settings."))
                } else {
                    prefs.edit().putString("last", url).apply()
                    web.loadUrl(url)
                }
            }
        }
    }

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
            .setTitle(if (waiting.size == 1) "CoffeeTalk ran into a problem" else "CoffeeTalk ran into ${waiting.size} problems")
            .setMessage(
                "Send a report to CoffeeTalk's developer so it can be fixed?\n\n" +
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
            .setMessage("CoffeeTalk's report service couldn't be reached. Send it as an email to ${Reports.EMAIL} instead? You'll see the email before it goes.")
            .setPositiveButton("Write email") { _, _ ->
                runCatching { startActivity(Reports.emailIntent(r)) }
                    .onSuccess { after() } // the report is kept if there's no email app to send it
                    .onFailure { Toast.makeText(this, "No email app found.", Toast.LENGTH_LONG).show() }
            }
            .setNegativeButton("Not now", null)
            .show()
    }

    companion object {
        /** The crash question is asked once each time the app starts. */
        @Volatile private var askedThisRun = false

        /** The screen now open, for shares that finish reading after it was made again. */
        @Volatile internal var current: MainActivity? = null
    }

    private fun addServer(name: String, url: String) = Computers.add(this, name, url)

    private fun callJs(fn: String, json: String) = runOnUiThread {
        if (!isDestroyed) web.evaluateJavascript("window.$fn && $fn($json)", null)
    }

    /** Your own CoffeeTalk: the start page, the server on this phone, or a computer you saved. */
    private fun trusted(): Boolean {
        if (currentUrl.startsWith(startUrl)) return true
        val host = runCatching { Uri.parse(currentUrl).host }.getOrNull() ?: return false
        if (host == "127.0.0.1" || host == "localhost") return true
        if (Computers.indexOf(this, currentUrl) >= 0) return true
        return prefs.getString("last", "")?.let { Uri.parse(it).host == host } == true
    }

    private inner class Client : WebViewClientCompat() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val path = request.url.path ?: ""
            if (path.startsWith(Shares.PATH)) {
                // Never asked of the computer, even when the copy is gone.
                val item = if (trusted()) Shares.open(path) else null
                val data = runCatching { item?.file?.inputStream() }.getOrNull()
                    ?: return WebResourceResponse("text/plain", "utf-8", 404, "Not found", emptyMap(), "".byteInputStream())
                return WebResourceResponse("application/octet-stream", null, 200, "OK", mapOf("Cache-Control" to "no-store"), data)
            }
            return assetLoader.shouldInterceptRequest(request.url)
        }

        override fun onPageFinished(view: WebView, url: String) = checkTakesShares()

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
            setReplyActive(false)
            ListenService.update(this@MainActivity, null)
            currentUrl = url
            switchDevice.visibility = if (url.startsWith(startUrl)) View.GONE else View.VISIBLE
            switchDevice.text = if (url.startsWith(LocalServerService.URL_LOCAL)) {
                "This phone · Switch device"
            } else {
                "Remote computer · Switch device"
            }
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
                loadStart("?error=" + Uri.encode("Couldn't reach " + (request.url.host ?: "the server") + ". Is the computer on, with CoffeeTalk running?"))
            }
        }
    }

    /** Called from the start page, and (for the microphone and speech) from your own CoffeeTalk pages. */
    private inner class Bridge {
        private fun allowed() = currentUrl.startsWith(startUrl)

        /** The page is ready for things sent from other apps' Share menu. */
        @JavascriptInterface fun shareReady() = runOnUiThread { if (!isDestroyed) giveShares() }

        /** The page has put it in a chat, or the person doesn't want it. */
        @JavascriptInterface fun shareDone(id: String) { if (trusted()) Shares.done(id) }

        /** What the page's player is playing (see listen.js), or "null" when it's closed. */
        @JavascriptInterface fun listening(json: String) {
            if (allowed() || !trusted()) return
            val playing = ListenService.Playing.from(json)
            runOnUiThread { if (!isDestroyed && !allowed()) ListenService.update(this@MainActivity, playing) }
        }

        @JavascriptInterface fun replyActive(active: Boolean) {
            val page = currentUrl
            if (allowed() || !trusted()) return
            runOnUiThread {
                if (!isDestroyed && currentUrl == page) setReplyActive(active)
            }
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

        @JavascriptInterface fun speakWithVolume(text: String, id: String, rate: Float, volume: Float) {
            if (trusted()) voice.speak(text, id, rate, volume)
        }

        @JavascriptInterface fun stopSpeaking() = voice.stopSpeaking()

        @JavascriptInterface fun headphonesConnected(): Boolean = trusted() && voice.headphonesConnected()

        @JavascriptInterface fun setHeadsetMic(on: Boolean) { if (trusted()) voice.setHeadsetMic(on) }

        @JavascriptInterface fun setBatteryGate(on: Boolean) { if (trusted()) voice.setBatteryGate(on) }

        @JavascriptInterface fun setBackgroundListening(on: Boolean) {
            if (!trusted()) return
            runOnUiThread {
                if (isDestroyed) return@runOnUiThread
                if (on) {
                    if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) {
                        VoiceListeningService.start(this@MainActivity)
                    } else {
                        askMic.launch(Manifest.permission.RECORD_AUDIO)
                    }
                } else {
                    VoiceListeningService.stop(this@MainActivity)
                }
            }
        }

        @JavascriptInterface fun voiceState(mode: String) {
            if (!trusted()) return
            VoiceListeningService.updateStatus(this@MainActivity, mode = mode)
        }

        @JavascriptInterface fun isIgnoringBatteryOptimizations(): Boolean {
            if (!trusted()) return true
            return runCatching {
                getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName)
            }.getOrDefault(true)
        }

        @JavascriptInterface fun openBatterySettings() {
            if (!trusted()) return
            runOnUiThread {
                runCatching { startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)) }
            }
        }

        @JavascriptInterface fun sendToWatch(name: String, url: String): String {
            if (!allowed()) return "{}"
            return WatchLink.sendToWatch(this@MainActivity, name, url).toString()
        }

        @JavascriptInterface fun getServers(): String = if (allowed()) Computers.forPage(this@MainActivity).toString() else "[]"

        @JavascriptInterface fun removeServer(index: Int) { if (allowed()) Computers.remove(this@MainActivity, index) }

        /** Opens a saved computer at whichever address answers from here. */
        @JavascriptInterface fun openComputer(index: Int) { if (allowed()) runOnUiThread { this@MainActivity.openComputer(index) } }

        /** Links to a computer with a code typed from its screen. */
        @JavascriptInterface fun linkWithCode(address: String, code: String) {
            if (!allowed()) return
            var url = address.trim()
            if (!url.startsWith("http://") && !url.startsWith("https://")) {
                url = (if (Regex("""\.ts\.net|^\d+\.\d+\.\d+\.\d+""").containsMatchIn(url)) "http://" else "https://") + url
            }
            if (!url.contains(Regex(""":\d+""")) && url.startsWith("http://") && Regex("""^http://\d+\.\d+\.\d+\.\d+/?$""").matches(url)) {
                url = url.trimEnd('/') + ":11500"
            }
            runOnUiThread { linkAndOpen(listOf(url), code, "") }
        }

        /** Checks whether a computer answers right now, for the start page. */
        @JavascriptInterface fun checkComputer(index: Int) {
            if (!allowed()) return
            thread(name = "kaffeprat-check", isDaemon = true) {
                val url = runCatching { Computers.pick(this@MainActivity, index) }.getOrNull()
                val c = Computers.get(this@MainActivity, index)
                callJs("kaffepratChecked", "$index, " + JSONObject().put("ok", url != null).put("url", url ?: "")
                    .put("user", c?.optString("user") ?: "").put("linked", c?.optString("token")?.isNotEmpty() == true).toString())
            }
        }

        /** From the computer's own pages (Account): sets up the watch for the computer now open. */
        @JavascriptInterface fun setUpWatch() {
            if (!trusted()) return
            val i = Computers.indexOf(this@MainActivity, currentUrl)
            val c = Computers.get(this@MainActivity, i)
            if (c == null) { callJs("kaffepratWatchResult", JSONObject().put("ok", false).put("error", "Save this computer in the app first.").toString()); return }
            val base = Uri.parse(currentUrl).let { "${it.scheme}://${it.authority}/" }
            thread(name = "kaffeprat-watch-setup", isDaemon = true) {
                callJs("kaffepratWatchResult", WatchLink.sendToWatch(this@MainActivity, c.optString("name"), base).toString())
            }
        }

        @JavascriptInterface fun addServer(name: String, url: String) { if (allowed()) this@MainActivity.addServer(name, url) }

        @JavascriptInterface fun connect(url: String) {
            if (!allowed() || !(url.startsWith("http://") || url.startsWith("https://"))) return
            runOnUiThread {
                connectionRequest++
                prefs.edit().putString("last", if (url == LocalServerService.URL_LOCAL) "local" else url).apply()
                web.loadUrl(url)
            }
        }

        @JavascriptInterface fun startLocal() {
            if (!allowed()) return
            runOnUiThread {
                connectionRequest++
                LocalServerService.start(this@MainActivity)
            }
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
                .put("edition", BuildConfig.EDITION) // "github" or "fdroid" (no watch link, no self-updates)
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
            runOnUiThread {
                runCatching { startActivity(Reports.emailIntent(r)) }
                    .onSuccess { Reports.discard(this@MainActivity, id) }
                    .onFailure { Toast.makeText(this@MainActivity, "No email app found.", Toast.LENGTH_LONG).show() }
            }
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

