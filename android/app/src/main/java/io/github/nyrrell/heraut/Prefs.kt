package io.github.nyrrell.heraut

import android.content.Context
import android.content.SharedPreferences

/**
 * What the app remembers: the server, the device token received at pairing
 * and the position in the event log (to catch up after a cut). Private to
 * the app and excluded from backups (data_extraction_rules.xml).
 */
class Prefs(context: Context) {
    private val p: SharedPreferences =
        context.applicationContext.getSharedPreferences("heraut", Context.MODE_PRIVATE)

    var server: String
        get() = p.getString("server", "") ?: ""
        set(v) = p.edit().putString("server", v).apply()

    var token: String
        get() = p.getString("token", "") ?: ""
        set(v) = p.edit().putString("token", v).apply()

    var deviceName: String
        get() = p.getString("device_name", "") ?: ""
        set(v) = p.edit().putString("device_name", v).apply()

    var lastEventId: String
        get() = p.getString("last_event_id", "") ?: ""
        set(v) = p.edit().putString("last_event_id", v).apply()

    val paired: Boolean get() = server.isNotEmpty() && token.isNotEmpty()

    fun clearPairing() {
        p.edit().remove("token").remove("device_name").remove("last_event_id").apply()
    }
}
