// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the Kaffeprat contributors
package org.kaffeprat.app

import android.Manifest
import android.annotation.SuppressLint
import android.app.ActivityManager
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.widget.FrameLayout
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

        @JavascriptInterface fun openExternal(url: String) {
            if (url.startsWith("https://")) runCatching { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
        }
    }
}

