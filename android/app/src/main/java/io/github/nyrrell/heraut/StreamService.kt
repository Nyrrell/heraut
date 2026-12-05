package io.github.nyrrell.heraut

import android.app.AlarmManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import okhttp3.Request
import okhttp3.Response
import okhttp3.sse.EventSource
import okhttp3.sse.EventSourceListener
import okhttp3.sse.EventSources
import org.json.JSONException
import org.json.JSONObject
import java.util.concurrent.TimeUnit

/**
 * Keeps the Server-Sent Events stream of heraut open (GET
 * /api/v1/native/stream) and turns its events into notifications.
 *
 * It runs as a foreground service so that Android does not kill it, and
 * relies on the app being exempt from battery optimization to keep its
 * network access and wake locks in Doze. A dead connection is noticed by
 * the read timeout (the server sends a ping every 30 s) and by a watchdog
 * alarm every 15 minutes; it is then reopened with Last-Event-ID, so that
 * nothing is lost.
 */
class StreamService : Service() {

    enum class State { CONNECTING, CONNECTED, WAITING, REVOKED, STOPPED }

    data class Status(val state: State, val detail: String = "", val at: Long = System.currentTimeMillis())

    companion object {
        private const val TAG = "heraut"
        private const val ACTION_CHECK = "check"
        private const val WATCHDOG_MS = 15 * 60 * 1000L
        private const val STALE_MS = 90 * 1000L
        private val BACKOFF_S = longArrayOf(2, 5, 15, 30, 60)

        @Volatile
        var status = Status(State.STOPPED)
            private set
        private val listeners = mutableSetOf<(Status) -> Unit>()

        fun addListener(l: (Status) -> Unit) = synchronized(listeners) { listeners += l }
        fun removeListener(l: (Status) -> Unit) = synchronized(listeners) { listeners -= l }

        fun start(context: Context) {
            context.startForegroundService(Intent(context, StreamService::class.java))
        }

        /** Called by the watchdog alarm: reconnects if the stream is silent. */
        fun check(context: Context) {
            if (!Prefs(context).paired) return
            context.startForegroundService(Intent(context, StreamService::class.java).setAction(ACTION_CHECK))
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, StreamService::class.java))
        }
    }

    private lateinit var prefs: Prefs
    private lateinit var notifier: Notifier
    private lateinit var wakeLock: PowerManager.WakeLock
    private val handler = Handler(Looper.getMainLooper())
    private var source: EventSource? = null
    private var generation = 0 // callbacks of an older connection are ignored
    private var attempt = 0
    private var lastActivity = 0L
    private var connected = false
    private val reconnect = Runnable { connect() }

    private val client by lazy {
        // Read timeout > 2 server pings: a dead connection fails instead of
        // waiting forever.
        Api.http.newBuilder().readTimeout(75, TimeUnit.SECONDS).build()
    }

    private val network = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(net: Network) {
            // Wi-Fi ↔ mobile: the old socket is probably dead, reopen now.
            handler.post { if (!connected || attempt > 0) reconnectNow() }
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        prefs = Prefs(this)
        notifier = Notifier(this)
        notifier.createChannels()
        wakeLock = getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "heraut:reconnect")
            .apply { setReferenceCounted(false) }
        getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(network)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val n = notifier.serviceNotification(getString(R.string.service_connecting))
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(Notifier.SERVICE_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(Notifier.SERVICE_ID, n)
        }
        if (!prefs.paired) {
            stopSelf()
            return START_NOT_STICKY
        }
        scheduleWatchdog()
        when {
            source == null -> connect()
            intent?.action == ACTION_CHECK &&
                SystemClock.elapsedRealtime() - lastActivity > STALE_MS -> {
                Log.i(TAG, "watchdog: stream silent, reconnecting")
                reconnectNow()
            }
        }
        return START_STICKY
    }

    override fun onDestroy() {
        generation++
        source?.cancel()
        source = null
        handler.removeCallbacksAndMessages(null)
        getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(network)
        cancelWatchdog()
        if (wakeLock.isHeld) wakeLock.release()
        if (status.state != State.REVOKED) publish(Status(State.STOPPED))
        super.onDestroy()
    }

    private fun publish(s: Status) {
        status = s
        val copy = synchronized(listeners) { listeners.toList() }
        handler.post { copy.forEach { it(s) } }
    }

    private fun reconnectNow() {
        handler.removeCallbacks(reconnect)
        attempt = 0
        connect()
    }

    private fun connect() {
        handler.removeCallbacks(reconnect)
        generation++
        source?.cancel()
        connected = false
        val gen = generation
        val server = prefs.server
        publish(Status(State.CONNECTING))
        notifier.updateService(getString(R.string.status_connecting_to, host(server)))

        val req = Request.Builder().url("$server/api/v1/native/stream")
            .header("Authorization", "Bearer ${prefs.token}")
            .header("Accept", "text/event-stream")
            .header("User-Agent", Api.USER_AGENT)
            .apply { prefs.lastEventId.takeIf { it.isNotEmpty() }?.let { header("Last-Event-ID", it) } }
            .build()
        lastActivity = SystemClock.elapsedRealtime()
        source = EventSources.createFactory(client).newEventSource(req, object : EventSourceListener() {
            override fun onOpen(eventSource: EventSource, response: Response) = onMain(gen) {
                connected = true
                attempt = 0
                lastActivity = SystemClock.elapsedRealtime()
                if (wakeLock.isHeld) wakeLock.release()
                publish(Status(State.CONNECTED))
                notifier.updateService(getString(R.string.status_connected, host(server)))
            }

            override fun onEvent(eventSource: EventSource, id: String?, type: String?, data: String) = onMain(gen) {
                lastActivity = SystemClock.elapsedRealtime()
                try {
                    when (type) {
                        "notify" -> notifier.show(server, JSONObject(data))
                        "dismiss" -> notifier.dismiss(JSONObject(data))
                        // The server announces the app version it serves.
                        "app" -> Updater.check(this@StreamService, hint = JSONObject(data).optInt("version_code"))
                    }
                } catch (e: JSONException) {
                    Log.w(TAG, "bad event $type", e)
                }
                // After the event is handled: a crash in between replays it.
                if (!id.isNullOrEmpty()) prefs.lastEventId = id
            }

            override fun onClosed(eventSource: EventSource) = onMain(gen) {
                Log.i(TAG, "stream closed by the server")
                scheduleReconnect(getString(R.string.stream_closed))
            }

            override fun onFailure(eventSource: EventSource, t: Throwable?, response: Response?) {
                val code = response?.code
                // Read here: the body is closed once this returns.
                val revoked = code != null && isRevocation(code, response)
                onMain(gen) {
                    Log.w(TAG, "stream failure: ${code ?: t?.message}")
                    when {
                        revoked -> revoked()
                        code == null -> scheduleReconnect(t?.message ?: getString(R.string.network_unavailable))
                        else -> scheduleReconnect("HTTP $code")
                    }
                }
            }
        })
    }

    /** Runs a stream callback on the main thread, unless it is stale. */
    private fun onMain(gen: Int, block: () -> Unit) {
        handler.post { if (gen == generation) block() }
    }

    private fun scheduleReconnect(reason: String) {
        connected = false
        source?.cancel()
        source = null
        val delay = BACKOFF_S[minOf(attempt, BACKOFF_S.size - 1)]
        attempt++
        publish(Status(State.WAITING, reason))
        notifier.updateService(getString(R.string.service_retry, delay))
        // Allowed in Doze for an app exempt from battery optimization: the
        // timer must run even if the screen is off.
        wakeLock.acquire((delay + 10) * 1000)
        handler.postDelayed(reconnect, delay * 1000)
    }

    /**
     * Whether heraut itself refused the device: its JSON error
     * ("unauthenticated", "not_native"). A 401 or 403 from something in
     * between (a proxy, a captive portal, an SSO gate) is a passing failure:
     * it must not erase the pairing.
     */
    private fun isRevocation(code: Int, response: Response): Boolean {
        if (code != 401 && code != 403) return false
        return try {
            val body = response.peekBody(4096).string()
            val err = JSONObject(body).optJSONObject("error")?.optString("code")
            (code == 401 && err == "unauthenticated") || (code == 403 && err == "not_native")
        } catch (e: Exception) {
            false
        }
    }

    private fun revoked() {
        Log.i(TAG, "device revoked")
        prefs.clearPairing()
        MainActivity.clearWebSession()
        publish(Status(State.REVOKED))
        notifier.state(
            getString(R.string.revoked_title),
            getString(R.string.revoked_text),
        )
        stopSelf()
    }

    private fun watchdogIntent(): PendingIntent = PendingIntent.getBroadcast(
        this, 0, Intent(this, WatchdogReceiver::class.java), PendingIntent.FLAG_IMMUTABLE,
    )

    private fun scheduleWatchdog() {
        getSystemService(AlarmManager::class.java).setAndAllowWhileIdle(
            AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + WATCHDOG_MS, watchdogIntent(),
        )
    }

    private fun cancelWatchdog() = getSystemService(AlarmManager::class.java).cancel(watchdogIntent())

    private fun host(server: String) = server.substringAfter("://").substringBefore('/')
}
