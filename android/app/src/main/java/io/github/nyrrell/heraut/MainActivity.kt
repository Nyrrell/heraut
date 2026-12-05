package io.github.nyrrell.heraut

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.app.NotificationManager
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import org.json.JSONObject
import java.io.IOException
import kotlin.concurrent.thread

/**
 * The messages: heraut's web client in a WebView, signed in as this paired
 * device (the pairing is the login, no identity provider in the app).
 * Notifications come from StreamService, not from Web Push; while this
 * screen is shown they are not displayed, the messages arrive live.
 */
class MainActivity : Activity() {
    companion object {
        const val EXTRA_PATH = "path"
        const val EXTRA_JUST_PAIRED = "just_paired"

        /** True while the messages are on screen (Notifier stays quiet). */
        @Volatile
        var visible = false
            private set

        /** Forgets the WebView's session (unpairing, revocation). */
        fun clearWebSession() {
            CookieManager.getInstance().removeAllCookies(null)
            CookieManager.getInstance().flush()
        }
    }

    private lateinit var prefs: Prefs
    private lateinit var web: WebView
    private lateinit var frame: FrameLayout
    private var loadedServer = ""
    private var lastRelogin = 0L

    /** The theme the page shows (Réglages → Apparence): auto, dark or light. */
    private var pageTheme = "auto"

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        prefs = Prefs(this)
        Notifier(this).createChannels()

        web = WebView(this)
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true // the client's offline copy (IndexedDB) and choices
            setSupportZoom(false)
            userAgentString = "$userAgentString HerautApp/${BuildConfig.VERSION_NAME}"
        }
        web.addJavascriptInterface(Bridge(), "HerautApp")
        web.webViewClient = object : WebViewClient() {
            // heraut's own pages stay in the app; links of the messages open
            // in the browser.
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val uri = request.url
                if (sameOrigin(uri)) return false
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, uri))
                } catch (_: Exception) {
                }
                return true
            }
        }
        // Android 15 draws apps edge to edge: the frame keeps the WebView
        // clear of the status bar, the navigation buttons, the camera
        // cutout and the keyboard, and paints these bands.
        frame = FrameLayout(this)
        frame.addView(web, FrameLayout.LayoutParams(MATCH_PARENT, MATCH_PARENT))
        if (Build.VERSION.SDK_INT >= 30) {
            // Edge to edge on Android 11+ too, so that only this padding
            // counts (no window resize for the keyboard on top of it).
            // Before 11, the window keeps clear of the bars by itself.
            window.setDecorFitsSystemWindows(false)
            frame.setOnApplyWindowInsetsListener { v, insets ->
                val b = insets.getInsets(
                    WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout() or WindowInsets.Type.ime()
                )
                v.setPadding(b.left, b.top, b.right, b.bottom)
                WindowInsets.CONSUMED
            }
        }
        setContentView(frame)
        applyTheme()
        askNotificationPermission()
        if (savedInstanceState != null && web.restoreState(savedInstanceState) != null) loadedServer = prefs.server
        handle(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handle(intent)
    }

    override fun onResume() {
        super.onResume()
        if (!prefs.paired) {
            // First start, or revoked: the pairing screen, which comes
            // back here once paired (back from it leaves the app).
            startActivity(Intent(this, SetupActivity::class.java))
            finish()
            return
        }
        visible = true
        StreamService.start(this)
        Updater.check(this)
        if (loadedServer != prefs.server) load("/")
    }

    override fun onPause() {
        visible = false
        CookieManager.getInstance().flush()
        super.onPause()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        applyTheme() // dark/light switch: the web client follows by itself
    }

    /**
     * Colors of the system bands, those of the web client's sidebar
     * (--bg-side in web/src/app.css), with matching bar icons. They follow
     * the theme the page shows: the phone's, unless the page forces one.
     */
    private fun applyTheme() {
        val dark = when (pageTheme) {
            "dark" -> true
            "light" -> false
            else -> (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) ==
                Configuration.UI_MODE_NIGHT_YES
        }
        val color = Color.parseColor(if (dark) "#0b101b" else "#edf1f6")
        frame.setBackgroundColor(color)
        web.setBackgroundColor(Color.parseColor(if (dark) "#0f1522" else "#f6f8fb"))
        @Suppress("DEPRECATION")
        window.statusBarColor = color // before Android 15 (ignored after)
        @Suppress("DEPRECATION")
        window.navigationBarColor = color
        if (Build.VERSION.SDK_INT >= 30) {
            val light = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS or
                WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS
            window.insetsController?.setSystemBarsAppearance(if (dark) 0 else light, light)
        } else {
            @Suppress("DEPRECATION")
            window.decorView.systemUiVisibility = if (dark) 0 else
                View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR or View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        web.saveState(outState)
    }

    @Deprecated("Back gesture: the web client's history first.")
    override fun onBackPressed() {
        if (web.canGoBack()) web.goBack() else super.onBackPressed()
    }

    private fun handle(intent: Intent?) {
        if (intent?.getBooleanExtra(EXTRA_JUST_PAIRED, false) == true) {
            intent.removeExtra(EXTRA_JUST_PAIRED)
            askBatteryExemption()
        }
        val path = intent?.getStringExtra(EXTRA_PATH) ?: return
        intent.removeExtra(EXTRA_PATH)
        if (!path.startsWith("/") || !prefs.paired) return
        if (loadedServer == prefs.server) {
            // Already loaded: the client navigates without reloading.
            val quoted = org.json.JSONObject.quote(path)
            web.evaluateJavascript(
                "window.herautNavigate ? window.herautNavigate($quoted) : location.assign($quoted)", null,
            )
        } else {
            load(path)
        }
    }

    /** Loads a page of heraut, with a session cookie (asked for if missing). */
    private fun load(path: String) {
        val server = prefs.server
        if (server.isEmpty()) return
        loadedServer = server
        if (CookieManager.getInstance().getCookie(server)?.contains("__Host-heraut_session=") == true) {
            web.loadUrl(server + path)
            return
        }
        openSession { web.loadUrl(server + path) }
    }

    /**
     * Asks the server for a session cookie for the WebView, then runs [then]
     * on the main thread. Unreachable server: [then] runs anyway, the web
     * client shows its offline copy.
     */
    private fun openSession(then: () -> Unit) {
        val server = prefs.server
        val token = prefs.token
        thread {
            val cookie = try {
                Api.webSession(this, server, token).cookie
            } catch (_: IOException) {
                null
            }
            runOnUiThread {
                if (cookie != null) {
                    CookieManager.getInstance().setCookie(server, cookie)
                    CookieManager.getInstance().flush()
                }
                then()
            }
        }
    }

    private fun sameOrigin(uri: Uri): Boolean {
        val s = Uri.parse(prefs.server)
        return uri.scheme == s.scheme && uri.host == s.host && uri.port == s.port
    }

    private fun askNotificationPermission() {
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
    }

    private fun askBatteryExemption() {
        if (getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName)) return
        startActivity(
            Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName"))
        )
    }

    /** window.HerautApp in the web client (web/src/lib/native.ts). */
    private inner class Bridge {
        /** The theme the page shows (auto, dark or light), for the system bands. */
        @JavascriptInterface
        fun setTheme(theme: String) {
            runOnUiThread {
                pageTheme = theme
                applyTheme()
            }
        }

        /** The pairing screen (older clients: also the connection state and settings). */
        @JavascriptInterface
        fun openSettings() {
            runOnUiThread { startActivity(Intent(this@MainActivity, SetupActivity::class.java)) }
        }

        /** What the app tab of the web settings shows, as JSON. */
        @JavascriptInterface
        fun appInfo(): String {
            val st = StreamService.status
            val latest = Updater.latest
            return JSONObject().apply {
                put("version_name", BuildConfig.VERSION_NAME)
                put("version_code", BuildConfig.VERSION_CODE)
                put("device_name", prefs.deviceName)
                put("server", prefs.server)
                put("connection", st.state.name.lowercase())
                put("connection_detail", st.detail)
                put("battery_exempt",
                    getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName))
                put("notifications_enabled",
                    getSystemService(NotificationManager::class.java).areNotificationsEnabled())
                put("update", Updater.state)
                if (latest != null) {
                    put("latest_version_name", latest.versionName)
                    put("latest_version_code", latest.versionCode)
                }
            }.toString()
        }

        /** Android's notification settings of the app (sounds, vibrations). */
        @JavascriptInterface
        fun openNotificationSettings() {
            runOnUiThread {
                startActivity(
                    Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
                )
            }
        }

        @JavascriptInterface
        fun requestBatteryExemption() {
            runOnUiThread { askBatteryExemption() }
        }

        /** Android's page of the app (permissions, storage…). */
        @JavascriptInterface
        fun openAppSettings() {
            runOnUiThread {
                startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$packageName")))
            }
        }

        /** Looks for an update now (installed when there is one). */
        @JavascriptInterface
        fun checkUpdate() {
            Updater.check(this@MainActivity, force = true)
        }

        /** Unpairs this phone, then shows the pairing screen. */
        @JavascriptInterface
        fun unpair() {
            runOnUiThread {
                SetupActivity.unpair(this@MainActivity)
                startActivity(Intent(this@MainActivity, SetupActivity::class.java))
                finish()
            }
        }

        /** The session expired or was closed: a new one, then a reload. */
        @JavascriptInterface
        fun relogin() {
            runOnUiThread {
                val now = System.currentTimeMillis()
                if (now - lastRelogin < 30_000 || !prefs.paired) return@runOnUiThread // no loop if refused
                lastRelogin = now
                openSession { web.reload() }
            }
        }
    }
}
