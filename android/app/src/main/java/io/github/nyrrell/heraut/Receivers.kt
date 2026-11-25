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

/** Watchdog alarm (every 15 minutes, also in Doze): see StreamService. */
class WatchdogReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = StreamService.check(context)
}
