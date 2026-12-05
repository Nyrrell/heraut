package io.github.nyrrell.heraut

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import org.json.JSONObject

/**
 * Android side of heraut's notification levels. Each level is an Android
 * notification channel, so the user can tune sound and vibration per level
 * in the system settings; the level itself is computed by the server
 * (channel mode on this device × message priority).
 */
class Notifier(private val context: Context) {
    private val nm = context.getSystemService(NotificationManager::class.java)

    companion object {
        const val CH_URGENT = "urgent"
        const val CH_NORMAL = "normal"
        const val CH_SILENT = "silent"
        const val CH_SERVICE = "service"
        const val SERVICE_ID = 1
        const val STATE_ID = 2
        private const val TAG_MESSAGE = "msg"
        private const val TAG_ACTION = "act"
        private const val TAG_SUMMARY = "sum"
    }

    private fun str(id: Int): String = context.getString(id)

    /**
     * Creates the channels, or renames them in the phone's language (called
     * at each start: a language change shows in the system settings).
     */
    fun createChannels() {
        nm.createNotificationChannels(
            listOf(
                NotificationChannel(CH_URGENT, str(R.string.channel_urgent), NotificationManager.IMPORTANCE_HIGH).apply {
                    description = str(R.string.channel_urgent_desc)
                    enableVibration(true)
                },
                NotificationChannel(CH_NORMAL, str(R.string.channel_normal), NotificationManager.IMPORTANCE_DEFAULT).apply {
                    description = str(R.string.channel_normal_desc)
                },
                NotificationChannel(CH_SILENT, str(R.string.channel_silent), NotificationManager.IMPORTANCE_LOW).apply {
                    description = str(R.string.channel_silent_desc)
                },
                NotificationChannel(CH_SERVICE, str(R.string.channel_service), NotificationManager.IMPORTANCE_MIN).apply {
                    description = str(R.string.channel_service_desc)
                    setShowBadge(false)
                },
            )
        )
    }

    private fun open(path: String, requestCode: Int): PendingIntent {
        // Opens the message in the app (MainActivity's WebView).
        // A distinct action per path: PendingIntents that differ only by
        // their extras would be the same one, overwritten.
        val intent = Intent(context, MainActivity::class.java).setAction("open:$path")
            .putExtra(MainActivity.EXTRA_PATH, path)
        return PendingIntent.getActivity(
            context, requestCode, intent,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
    }

    /** A length of time, briefly: "12 min", "2 h 05", "3 d 4 h" (as the web client). */
    private fun duration(ms: Long): String {
        val m = ms / 60_000
        return when {
            m < 1 -> context.getString(R.string.duration_under_minute)
            m < 60 -> context.getString(R.string.duration_minutes, m)
            m < 24 * 60 -> context.getString(R.string.duration_hours, m / 60, m % 60)
            m / 60 % 24 == 0L -> context.getString(R.string.duration_days, m / (24 * 60))
            else -> context.getString(R.string.duration_days_hours, m / (24 * 60), m / 60 % 24)
        }
    }

    /** Shows the "notify" event of the stream (delivery.Payload). */
    fun show(server: String, p: JSONObject) {
        // The messages it supersedes (an alert, now resolved): their
        // notifications give way to this one.
        p.optJSONArray("rp")?.let { rp ->
            for (i in 0 until rp.length()) nm.cancel(TAG_MESSAGE, rp.optLong(i).toInt())
        }
        // The messages are on screen: they arrive live, as with Web Push presence.
        if (MainActivity.visible) return
        val mid = p.optLong("mid")
        val cid = p.optLong("cid")
        val level = p.optString("level", "normal")
        val channelName = p.optString("ch")
        val test = p.optBoolean("test")
        val title = if (test) context.getString(R.string.push_test_title) else p.optString("t").ifEmpty { channelName }
        // The server sends how long the resolved alert lasted; the text is
        // written here, in the phone's language.
        val recovered = if (p.has("om")) {
            context.getString(R.string.push_recovered_after, duration(p.optLong("om")))
        } else ""
        val body = if (test) {
            context.getString(R.string.push_test_body)
        } else {
            listOf(recovered, p.optString("b")).filter { it.isNotEmpty() }.joinToString("\n")
        }
        val url = p.optString("url", "/")
        val group = "c$cid"
        val androidChannel = when (level) {
            "urgent" -> CH_URGENT
            "silent" -> CH_SILENT
            else -> CH_NORMAL
        }

        val builder = Notification.Builder(context, androidChannel)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(context.getColor(if (level == "urgent") R.color.danger else R.color.accent))
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(Notification.BigTextStyle().bigText(body))
            .setSubText(channelName)
            .setWhen(p.optLong("ts", System.currentTimeMillis()))
            .setShowWhen(true)
            .setAutoCancel(true)
            .setCategory(Notification.CATEGORY_MESSAGE)
            .setGroup(group)
            .setContentIntent(open(url, mid.toInt()))
        var buttons = 0
        p.optJSONArray("ac")?.let { ac ->
            for (k in 0 until minOf(ac.length(), 3)) {
                val a = ac.optJSONObject(k) ?: continue
                builder.addAction(action(a, mid, url, k))
                buttons++
            }
        }
        // Android shows three buttons at most: the message's own come first,
        // "mark as read" takes a slot left free.
        if (buttons < 3) builder.addAction(markRead(mid, cid, url))
        nm.notify(TAG_MESSAGE, mid.toInt(), builder.build())

        // Group summary: Android shows the channel's messages under it.
        val channelPath = url.substringBefore("/m/")
        val unread = p.optInt("unread", 0)
        val summary = Notification.Builder(context, androidChannel)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(context.getColor(R.color.accent))
            .setContentTitle(channelName)
            .setContentText(if (unread > 1) context.resources.getQuantityString(R.plurals.unread, unread, unread) else title)
            .setSubText(channelName)
            .setGroup(group)
            .setGroupSummary(true)
            .setGroupAlertBehavior(Notification.GROUP_ALERT_CHILDREN)
            .setAutoCancel(true)
            .setContentIntent(open(channelPath, -cid.toInt() - 1))
            .build()
        nm.notify(TAG_SUMMARY, cid.toInt(), summary)
    }

    /**
     * A button of the notification: a view one opens its link; one to
     * confirm opens the message in the app (it is confirmed there); an http
     * one runs from the notification (ActionReceiver).
     */
    private fun action(a: JSONObject, mid: Long, url: String, k: Int): Notification.Action {
        val label = a.optString("l")
        val index = a.optInt("i")
        val requestCode = (mid * 4 + k).toInt()
        val pi = when {
            a.optString("ty") == "view" -> PendingIntent.getActivity(
                context, requestCode, Intent(Intent.ACTION_VIEW, Uri.parse(a.optString("u"))),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            a.optBoolean("c") -> open(url, requestCode)
            else -> PendingIntent.getBroadcast(
                context, requestCode,
                Intent(context, ActionReceiver::class.java).setAction("run:$mid/$index")
                    .putExtra(ActionReceiver.EXTRA_MID, mid)
                    .putExtra(ActionReceiver.EXTRA_INDEX, index)
                    .putExtra(ActionReceiver.EXTRA_LABEL, label)
                    .putExtra(ActionReceiver.EXTRA_URL, url),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
        }
        val builder = Notification.Action.Builder(null, label, pi)
        // An http action calls something real (a gate, a service): not
        // from a locked phone, whoever holds it.
        if (Build.VERSION.SDK_INT >= 31 && a.optString("ty") != "view") builder.setAuthenticationRequired(true)
        return builder.build()
    }

    /**
     * "Marquer comme lu": the channel is read up to this message (ReadReceiver),
     * which also removes the older notifications of the channel.
     */
    private fun markRead(mid: Long, cid: Long, url: String): Notification.Action {
        val pi = PendingIntent.getBroadcast(
            context, (mid * 4 + 3).toInt(),
            Intent(context, ReadReceiver::class.java).setAction("read:$mid")
                .putExtra(ReadReceiver.EXTRA_MID, mid)
                .putExtra(ReadReceiver.EXTRA_CID, cid)
                .putExtra(ReadReceiver.EXTRA_URL, url),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        return Notification.Action.Builder(null, str(R.string.mark_read), pi).build()
    }

    /**
     * A button of a notification failed: says why, and opens the message
     * (to try again there). Its success needs nothing: the server's
     * "dismiss" removes the notification.
     */
    fun actionFailed(mid: Long, label: String, reason: String, url: String) {
        nm.notify(
            TAG_ACTION, mid.toInt(),
            Notification.Builder(context, CH_NORMAL)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(context.getColor(R.color.danger))
                .setContentTitle(context.getString(R.string.action_failed, label))
                .setContentText(reason)
                .setAutoCancel(true)
                .setContentIntent(open(url, -(mid * 4 + 3).toInt()))
                .build(),
        )
    }

    /** Removes the failure of an earlier try of a button. */
    fun clearActionFailure(mid: Long) = nm.cancel(TAG_ACTION, mid.toInt())

    /**
     * Removes notifications made obsolete elsewhere: {"cid", "up_to"} when a
     * channel was read up to a message, {"cid", "mid"} when one was deleted.
     */
    fun dismiss(d: JSONObject) {
        val cid = d.optLong("cid")
        val upTo = d.optLong("up_to", -1)
        val mid = d.optLong("mid", -1)
        val group = "c$cid"
        val active = nm.activeNotifications
        for (sbn in active) {
            if (sbn.tag != TAG_MESSAGE || sbn.notification.group != group) continue
            if ((upTo >= 0 && sbn.id <= upTo) || sbn.id.toLong() == mid) nm.cancel(TAG_MESSAGE, sbn.id)
        }
        val left = nm.activeNotifications.any { it.tag == TAG_MESSAGE && it.notification.group == group }
        if (!left) nm.cancel(TAG_SUMMARY, cid.toInt())
    }

    /** The foreground service's own notification (channel "service"). */
    fun serviceNotification(text: String): Notification {
        val intent = Intent(context, MainActivity::class.java)
        val pi = PendingIntent.getActivity(context, 0, intent, PendingIntent.FLAG_IMMUTABLE)
        return Notification.Builder(context, CH_SERVICE)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(context.getColor(R.color.accent))
            .setContentTitle("Héraut")
            .setContentText(text)
            .setOngoing(true)
            .setShowWhen(false)
            .setContentIntent(pi)
            .build()
    }

    fun updateService(text: String) = nm.notify(SERVICE_ID, serviceNotification(text))

    /** A notification about the app itself (device revoked...). */
    fun state(title: String, text: String) {
        val pi = PendingIntent.getActivity(
            context, 1, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
        nm.notify(
            STATE_ID,
            Notification.Builder(context, CH_NORMAL)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(context.getColor(R.color.danger))
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setAutoCancel(true)
                .setContentIntent(pi)
                .build(),
        )
    }
}
