package io.github.nyrrell.heraut

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.util.Log
import okhttp3.Request
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Updates the app from the heraut server itself (no store): the server
 * embeds the APK built with it and announces its version
 * (GET /api/v1/native/app, and an "app" event on the stream).
 *
 * The update is installed with PackageInstaller. From Android 12, once
 * Héraut is the installer of record of itself (after its first
 * self-update, which asks for one confirmation), the following updates
 * install without any action. Before that, or on older Android versions,
 * a notification asks to confirm.
 */
object Updater {
    private const val TAG = "heraut-update"
    private const val UPDATE_ID = 3
    private const val MIN_INTERVAL_MS = 10 * 60 * 1000L
    private val running = AtomicBoolean(false)
    private val executor = Executors.newSingleThreadExecutor()
    @Volatile private var lastCheck = 0L

    data class Info(val versionCode: Int, val versionName: String, val sha256: String)

    /** Latest version known from the server, for the main screen. */
    @Volatile var latest: Info? = null
        private set

    /**
     * Where the last check stands, for the app's settings in the web
     * client: "" (none yet), checking, up_to_date, installing,
     * needs_permission, no_apk (the server has none), or error.
     */
    @Volatile var state = ""
        private set

    fun fetchInfo(server: String, token: String): Info? {
        val req = Request.Builder().url("$server/api/v1/native/app")
            .header("Authorization", "Bearer $token").header("User-Agent", Api.USER_AGENT).build()
        Api.http.newCall(req).execute().use { res ->
            if (res.code == 404) return null // the server has no APK
            if (!res.isSuccessful) throw Api.ApiException("HTTP ${res.code}")
            val o = JSONObject(res.body?.string().orEmpty())
            return Info(o.getInt("version_code"), o.optString("version_name"), o.getString("sha256"))
        }
    }

    /**
     * Checks for an update and installs it, in the background. The server
     * may hint the latest version code (stream "app" event): nothing is
     * fetched when it is not newer.
     */
    fun check(context: Context, hint: Int? = null, force: Boolean = false) {
        if (hint != null && hint <= BuildConfig.VERSION_CODE) return
        val now = System.currentTimeMillis()
        if (!force && hint == null && now - lastCheck < MIN_INTERVAL_MS) return
        if (!running.compareAndSet(false, true)) return
        lastCheck = now
        state = "checking"
        val app = context.applicationContext
        executor.execute {
            try {
                run(app)
            } catch (e: Exception) {
                Log.w(TAG, "update failed", e)
                state = "error"
            } finally {
                running.set(false)
            }
        }
    }

    private fun run(context: Context) {
        val prefs = Prefs(context)
        if (!prefs.paired) {
            state = ""
            return
        }
        val info = fetchInfo(prefs.server, prefs.token)
        if (info == null) {
            state = "no_apk"
            return
        }
        latest = info
        if (info.versionCode <= BuildConfig.VERSION_CODE) {
            state = "up_to_date"
            return
        }
        Log.i(TAG, "update ${BuildConfig.VERSION_CODE} → ${info.versionCode}")

        if (!context.packageManager.canRequestPackageInstalls()) {
            // Once: allow Héraut to install apps (its own updates).
            val intent = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}"))
            notify(context, context.getString(R.string.update_permission_title, info.versionName),
                context.getString(R.string.update_permission_text), intent)
            state = "needs_permission"
            return
        }

        val apk = File(context.cacheDir, "update.apk")
        val req = Request.Builder().url("${prefs.server}/api/v1/native/app.apk")
            .header("Authorization", "Bearer ${prefs.token}").header("User-Agent", Api.USER_AGENT).build()
        val digest = MessageDigest.getInstance("SHA-256")
        Api.http.newBuilder().readTimeout(120, java.util.concurrent.TimeUnit.SECONDS).build()
            .newCall(req).execute().use { res ->
                if (!res.isSuccessful) throw Api.ApiException("download: HTTP ${res.code}")
                res.body!!.byteStream().use { input ->
                    apk.outputStream().use { out ->
                        val buf = ByteArray(64 * 1024)
                        while (true) {
                            val n = input.read(buf)
                            if (n < 0) break
                            digest.update(buf, 0, n)
                            out.write(buf, 0, n)
                        }
                    }
                }
            }
        val sha = digest.digest().joinToString("") { "%02x".format(it) }
        if (!sha.equals(info.sha256, ignoreCase = true)) {
            apk.delete()
            throw Api.ApiException("checksum mismatch")
        }

        val installer = context.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(context.packageName)
            if (Build.VERSION.SDK_INT >= 31) {
                setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
        }
        val id = installer.createSession(params)
        installer.openSession(id).use { session ->
            session.openWrite("heraut.apk", 0, apk.length()).use { out ->
                apk.inputStream().use { it.copyTo(out) }
                session.fsync(out)
            }
            val flags = PendingIntent.FLAG_UPDATE_CURRENT or
                (if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0)
            val pi = PendingIntent.getBroadcast(context, id, Intent(context, InstallReceiver::class.java), flags)
            session.commit(pi.intentSender)
        }
        apk.delete()
        state = "installing"
    }

    fun notify(context: Context, title: String, text: String, intent: Intent) {
        val pi = PendingIntent.getActivity(
            context, UPDATE_ID, intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        context.getSystemService(NotificationManager::class.java).notify(
            UPDATE_ID,
            Notification.Builder(context, Notifier.CH_NORMAL)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(context.getColor(R.color.accent))
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setAutoCancel(true)
                .setContentIntent(pi)
                .build(),
        )
    }
}

/** Result of an update install. */
class InstallReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                // Not yet the installer of record, or Android < 12: one tap.
                @Suppress("DEPRECATION")
                val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                Updater.notify(context, context.getString(R.string.update_ready_title),
                    context.getString(R.string.update_ready_text), confirm)
            }
            PackageInstaller.STATUS_SUCCESS -> Log.i("heraut-update", "installed")
            else -> Log.w("heraut-update", "install failed ($status): " +
                intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE))
        }
    }
}
