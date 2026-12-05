package io.github.nyrrell.heraut

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.TextView
import java.io.IOException
import kotlin.concurrent.thread

/**
 * The app's own screen: pairing, connection state, and the settings that
 * make notifications reliable (permission, battery optimization). Shown at
 * first start, then from the web client's settings (MainActivity's bridge).
 */
class SetupActivity : Activity() {
    companion object {
        /** Forgets the pairing here, and revokes the device on the server. */
        fun unpair(context: Context) {
            val prefs = Prefs(context)
            val s = prefs.server
            val t = prefs.token
            StreamService.stop(context)
            prefs.clearPairing()
            MainActivity.clearWebSession()
            thread { Api.unpair(s, t) }
        }
    }

    private lateinit var prefs: Prefs
    private val statusListener: (StreamService.Status) -> Unit = { render() }

    private val status by lazy { findViewById<TextView>(R.id.status) }
    private val detail by lazy { findViewById<TextView>(R.id.detail) }
    private val server by lazy { findViewById<EditText>(R.id.server) }
    private val code by lazy { findViewById<EditText>(R.id.code) }
    private val pairButton by lazy { findViewById<Button>(R.id.pair) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_setup)
        prefs = Prefs(this)
        Notifier(this).createChannels()

        findViewById<TextView>(R.id.version).text =
            getString(R.string.setup_version, BuildConfig.VERSION_NAME, BuildConfig.VERSION_CODE)
        server.setText(prefs.server)
        pairButton.setOnClickListener { pair() }
        findViewById<Button>(R.id.batteryButton).setOnClickListener {
            startActivity(
                Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName"))
            )
        }
        findViewById<Button>(R.id.notifSettings).setOnClickListener {
            startActivity(
                Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
            )
        }
        findViewById<Button>(R.id.openWeb).setOnClickListener { finish() }
        findViewById<Button>(R.id.unpair).setOnClickListener { unpair() }
        handleLink(intent)
        askNotificationPermission()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleLink(intent)
    }

    override fun onResume() {
        super.onResume()
        StreamService.addListener(statusListener)
        if (prefs.paired) {
            StreamService.start(this)
            Updater.check(this)
        }
        render()
    }

    override fun onPause() {
        StreamService.removeListener(statusListener)
        super.onPause()
    }

    /**
     * heraut://pair?server=…&code=… (button of the web settings). Any page
     * or app can open such a link: the pairing waits for the user to
     * confirm the server, shown by its host, and only https is accepted.
     * Paired already: the fields are filled, nothing more.
     */
    private fun handleLink(intent: Intent?) {
        val uri = intent?.data ?: return
        if (uri.scheme != "heraut" || uri.host != "pair") return
        val linkServer = uri.getQueryParameter("server") ?: return
        val linkCode = uri.getQueryParameter("code") ?: return
        val target = Uri.parse(Api.normalizeServer(linkServer))
        val host = target.host
        if (target.scheme != "https" || host.isNullOrEmpty()) return
        if (prefs.paired) {
            server.setText(linkServer)
            code.setText(linkCode)
            return
        }
        AlertDialog.Builder(this)
            .setTitle(R.string.pair_confirm_title)
            .setMessage(getString(R.string.pair_confirm_message, host))
            .setNegativeButton(R.string.pair_confirm_cancel, null)
            .setPositiveButton(R.string.pair_confirm_ok) { _, _ ->
                server.setText(linkServer)
                code.setText(linkCode)
                pair()
            }
            .show()
    }

    private fun askNotificationPermission() {
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
        }
    }

    private fun pair() {
        val url = Api.normalizeServer(server.text.toString())
        val typed = code.text.toString().trim()
        if (typed.isEmpty() || url == "https://") {
            detail.setText(R.string.setup_missing)
            return
        }
        pairButton.isEnabled = false
        detail.setText(R.string.setup_pairing)
        val model = listOf(Build.MANUFACTURER, Build.MODEL).distinct().joinToString(" ")
        thread {
            val result = try {
                Result.success(Api.pair(this, url, typed, model))
            } catch (e: IOException) {
                Result.failure(e)
            }
            runOnUiThread {
                pairButton.isEnabled = true
                result.onSuccess {
                    prefs.server = url
                    prefs.token = it.token
                    prefs.deviceName = it.deviceName
                    prefs.lastEventId = ""
                    code.setText("")
                    StreamService.start(this)
                    // On to the messages; MainActivity asks for the battery
                    // exemption (without it, Doze cuts the connection).
                    startActivity(
                        Intent(this, MainActivity::class.java)
                            .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP)
                            .putExtra(MainActivity.EXTRA_JUST_PAIRED, true)
                    )
                    finish()
                    return@runOnUiThread
                }.onFailure {
                    detail.text = (it as? Api.ApiException)?.message
                        ?: getString(R.string.setup_unreachable, it.message)
                }
                render()
            }
        }
    }

    private fun unpair() {
        unpair(this)
        detail.setText(R.string.setup_unpaired)
        render()
    }

    private fun batteryExempt() =
        getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName)

    private fun render() {
        val paired = prefs.paired
        findViewById<View>(R.id.pairForm).visibility = if (paired) View.GONE else View.VISIBLE
        findViewById<View>(R.id.pairedPanel).visibility = if (paired) View.VISIBLE else View.GONE
        val exempt = batteryExempt()
        findViewById<View>(R.id.battery).visibility = if (exempt) View.GONE else View.VISIBLE
        findViewById<View>(R.id.batteryButton).visibility = if (exempt) View.GONE else View.VISIBLE

        val st = StreamService.status
        val host = prefs.server.substringAfter("://")
        val (text, color) = when {
            !paired && st.state == StreamService.State.REVOKED ->
                getString(R.string.status_revoked) to R.color.danger
            !paired -> getString(R.string.status_not_paired) to R.color.warn
            st.state == StreamService.State.CONNECTED -> getString(R.string.status_connected, host) to R.color.ok
            st.state == StreamService.State.WAITING -> getString(R.string.status_offline, st.detail) to R.color.danger
            else -> getString(R.string.status_connecting_to, host) to R.color.warn
        }
        status.text = "●  $text"
        status.setTextColor(getColor(color))
        if (paired) detail.text = getString(R.string.status_device, prefs.deviceName)

        val latest = Updater.latest
        findViewById<TextView>(R.id.update).text = when {
            latest == null -> ""
            latest.versionCode > BuildConfig.VERSION_CODE -> getString(R.string.update_installing, latest.versionName)
            else -> getString(R.string.update_up_to_date, latest.versionName)
        }
    }
}
