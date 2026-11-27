package io.github.nyrrell.heraut

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Restarts the connection after a reboot or an update of the app. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (Prefs(context).paired) StreamService.start(context)
    }
}

/**
 * A button of a notification: asks the server to run it, off the main
 * thread (the foreground service keeps the process alive meanwhile).
 */
class ActionReceiver : BroadcastReceiver() {
    companion object {
        const val EXTRA_MID = "mid"
        const val EXTRA_INDEX = "index"
        const val EXTRA_LABEL = "label"
        const val EXTRA_URL = "url"
    }

    override fun onReceive(context: Context, intent: Intent) {
        val prefs = Prefs(context)
        if (!prefs.paired) return
        val mid = intent.getLongExtra(EXTRA_MID, -1)
        val index = intent.getIntExtra(EXTRA_INDEX, -1)
        if (mid < 0 || index < 0) return
        val label = intent.getStringExtra(EXTRA_LABEL).orEmpty()
        val url = intent.getStringExtra(EXTRA_URL) ?: "/"
        val notifier = Notifier(context.applicationContext)
        notifier.clearActionFailure(mid)
        Thread {
            val reason = Api.runAction(prefs.server, prefs.token, mid, index)
            if (reason != null) notifier.actionFailed(mid, label, reason, url)
        }.start()
    }
}

/** Watchdog alarm (every 15 minutes, also in Doze): see StreamService. */
class WatchdogReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = StreamService.check(context)
}
