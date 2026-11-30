package io.github.nyrrell.heraut

import android.content.Context
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.IOException
import java.util.concurrent.TimeUnit

/** Calls to heraut outside the stream: pairing and unpairing. */
object Api {
    val http: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(20, TimeUnit.SECONDS)
        .build()

    private val json = "application/json".toMediaType()
    const val USER_AGENT = "heraut-android/" + BuildConfig.VERSION_NAME

    class ApiException(message: String) : IOException(message)

    data class Paired(val token: String, val deviceName: String)

    /** Normalizes what the user typed into "https://host[:port][/path]". */
    fun normalizeServer(raw: String): String {
        var s = raw.trim().trimEnd('/')
        if (!s.startsWith("http://") && !s.startsWith("https://")) s = "https://$s"
        return s
    }

    /** POST /api/v1/native/pair. Blocking: call off the main thread. */
    fun pair(ctx: Context, server: String, code: String, model: String): Paired {
        val body = JSONObject().put("code", code).put("model", model).toString().toRequestBody(json)
        val req = Request.Builder().url("$server/api/v1/native/pair").post(body)
            .header("User-Agent", USER_AGENT).build()
        http.newCall(req).execute().use { res ->
            val text = res.body?.string().orEmpty()
            if (res.code != 201) {
                throw ApiException(
                    when (res.code) {
                        401 -> ctx.getString(R.string.pair_error_code)
                        404 -> ctx.getString(R.string.pair_error_no_app)
                        429 -> ctx.getString(R.string.pair_error_too_many)
                        else -> ctx.getString(R.string.error_http, res.code)
                    }
                )
            }
            val o = JSONObject(text)
            return Paired(o.getString("token"), o.optString("device_name"))
        }
    }

    /** A session cookie for the WebView (Set-Cookie syntax, for CookieManager). */
    data class WebSession(val cookie: String)

    /** POST /api/v1/native/web-session. Blocking: call off the main thread. */
    fun webSession(ctx: Context, server: String, token: String): WebSession {
        val req = Request.Builder().url("$server/api/v1/native/web-session")
            .post(ByteArray(0).toRequestBody(null))
            .header("Authorization", "Bearer $token").header("User-Agent", USER_AGENT).build()
        http.newCall(req).execute().use { res ->
            val text = res.body?.string().orEmpty()
            if (res.code != 201) {
                throw ApiException(
                    when (res.code) {
                        401 -> ctx.getString(R.string.error_revoked)
                        404 -> ctx.getString(R.string.error_server_too_old)
                        else -> ctx.getString(R.string.error_http, res.code)
                    }
                )
            }
            val o = JSONObject(text)
            // __Host- cookie: Secure, Path=/ and no Domain, as heraut sets it.
            return WebSession(
                "${o.getString("name")}=${o.getString("value")}; Max-Age=${o.getLong("max_age")}; " +
                    "Path=/; Secure; HttpOnly; SameSite=Lax"
            )
        }
    }

    /**
     * POST /api/v1/messages/{id}/actions/{index}: runs a button. Returns
     * null when it succeeded, else why not. Blocking: call off the main thread.
     */
    fun runAction(ctx: Context, server: String, token: String, mid: Long, index: Int): String? {
        val req = Request.Builder().url("$server/api/v1/messages/$mid/actions/$index")
            .post(ByteArray(0).toRequestBody(null))
            .header("Authorization", "Bearer $token").header("User-Agent", USER_AGENT).build()
        return try {
            http.newCall(req).execute().use { res ->
                val o = try {
                    JSONObject(res.body?.string().orEmpty())
                } catch (_: Exception) {
                    JSONObject()
                }
                when {
                    res.code == 200 -> o.optJSONObject("action")?.optString("error")?.ifEmpty { null }
                    res.code == 409 && o.optJSONObject("error")?.optString("code") == "done" -> null
                    else -> o.optJSONObject("error")?.optString("message")?.ifEmpty { null } ?: "HTTP ${res.code}"
                }
            }
        } catch (_: IOException) {
            ctx.getString(R.string.error_unreachable)
        }
    }

    /**
     * PUT /api/v1/channels/{id}/read: the channel is read up to a message
     * (never backwards). Returns null when it succeeded, else why not.
     * Blocking: call off the main thread.
     */
    fun markRead(ctx: Context, server: String, token: String, cid: Long, mid: Long): String? {
        val body = JSONObject().put("last_read_id", mid).toString().toRequestBody(json)
        val req = Request.Builder().url("$server/api/v1/channels/$cid/read").put(body)
            .header("Authorization", "Bearer $token").header("User-Agent", USER_AGENT).build()
        return try {
            http.newCall(req).execute().use { res ->
                if (res.code == 200) return null
                val o = try {
                    JSONObject(res.body?.string().orEmpty())
                } catch (_: Exception) {
                    JSONObject()
                }
                o.optJSONObject("error")?.optString("message")?.ifEmpty { null } ?: "HTTP ${res.code}"
            }
        } catch (_: IOException) {
            ctx.getString(R.string.error_unreachable)
        }
    }

    /** POST /api/v1/native/unpair: revokes this device. Errors are ignored. */
    fun unpair(server: String, token: String) {
        val req = Request.Builder().url("$server/api/v1/native/unpair")
            .post(ByteArray(0).toRequestBody(null))
            .header("Authorization", "Bearer $token").header("User-Agent", USER_AGENT).build()
        try {
            http.newCall(req).execute().close()
        } catch (_: IOException) {
        }
    }
}
