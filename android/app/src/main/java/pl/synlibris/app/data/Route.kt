package pl.synlibris.app.data

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.IOException
import java.net.ConnectException
import java.net.NoRouteToHostException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.util.concurrent.TimeUnit

/**
 * Which NAS address the app talks to (APP-015): the local one whenever it
 * answers, the remote one only when the local one does not (away from home).
 * The app has no network-state permission (APP-050), so it re-checks at start,
 * when it returns to the foreground, after a failed connection, and every
 * 30 s in the background while it is on the remote address.
 */
class NasRoute(val local: String, val remote: String?, client: OkHttpClient) {
    enum class Where { HOME, AWAY }

    @Volatile var where: Where = Where.HOME
        private set
    val base: String get() = if (where == Where.AWAY && remote != null) remote else local
    /** Called when [where] changes, for the Settings screen. */
    var onChange: ((Where) -> Unit)? = null

    @Volatile private var lastLocalCheck = 0L
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val probeClient = client.newBuilder()
        .connectTimeout(1500, TimeUnit.MILLISECONDS)
        .callTimeout(3, TimeUnit.SECONDS)
        .build()

    /** Local first; remote only when the local address does not answer. */
    suspend fun choose() {
        lastLocalCheck = System.currentTimeMillis()
        set(if (remote == null || answers(local)) Where.HOME else Where.AWAY)
    }

    /** While away, looks for the local address again without delaying requests. */
    fun maybeRecheckInBackground() {
        if (where != Where.AWAY || System.currentTimeMillis() - lastLocalCheck < RECHECK_MS) return
        lastLocalCheck = System.currentTimeMillis()
        scope.launch { if (answers(local)) set(Where.HOME) }
    }

    /** Moves a request built for one address to the address in use. */
    fun rebase(url: HttpUrl): HttpUrl {
        val b = base.toHttpUrl()
        return url.newBuilder().scheme(b.scheme).host(b.host).port(b.port).build()
    }

    private fun set(w: Where) {
        if (where != w) {
            where = w
            onChange?.invoke(w)
        }
    }

    private suspend fun answers(url: String): Boolean = try {
        probeClient.newCall(Request.Builder().url(url.trimEnd('/') + "/api/v1/version").build()).await().use { it.isSuccessful }
    } catch (_: IOException) {
        false
    } catch (_: IllegalArgumentException) {
        false
    }

    companion object {
        private const val RECHECK_MS = 30_000L

        /** True when the request never reached the NAS, so repeating it elsewhere is safe. */
        fun neverConnected(e: IOException): Boolean = e is ConnectException || e is NoRouteToHostException ||
            e is UnknownHostException || (e is SocketTimeoutException && e.message?.contains("connect", ignoreCase = true) == true)
    }
}
