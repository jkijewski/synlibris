package pl.synlibris.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.util.Base64

/**
 * Content of the pairing QR (ACC-050): "synlibris:" + base64url(JSON).
 * [url] is the local (home network) address; [remoteUrl], when set, is used
 * only away from home (APP-015).
 */
@Serializable
data class PairingPayload(
    val v: Int,
    val url: String,
    @SerialName("remote_url") val remoteUrl: String? = null,
    @SerialName("share_port") val sharePort: Int = 0,
    val fp: String,
    val code: String,
)

object PairingQr {
    private val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }
    private val fpRe = Regex("^([0-9A-F]{2}:){31}[0-9A-F]{2}$")

    /** Returns the payload, or null when the text is not a valid SynLibris pairing code. */
    fun parse(text: String): PairingPayload? {
        val body = text.trim().removePrefix("synlibris:").takeIf { text.trim().startsWith("synlibris:") } ?: return null
        val p = runCatching {
            json.decodeFromString<PairingPayload>(String(Base64.getUrlDecoder().decode(body)))
        }.getOrNull() ?: return null
        if (p.v !in 1..2 || !p.url.startsWith("https://") || p.code.isBlank() || !fpRe.matches(p.fp)) return null
        if (p.remoteUrl != null && !p.remoteUrl.startsWith("https://")) return null
        return p
    }
}

/** API compatibility (APP-080): same major version, and the NAS still supports ours. */
object ApiCompat {
    enum class Result { OK, UPDATE_APP, UPDATE_NAS }

    fun check(app: String, nas: VersionInfo): Result {
        val a = parse(app)
        val n = parse(nas.apiVersion)
        val oldest = parse(nas.oldestCompatible)
        return when {
            n.first > a.first -> if (cmp(oldest, a) > 0) Result.UPDATE_APP else Result.OK
            n.first < a.first -> Result.UPDATE_NAS
            cmp(oldest, a) > 0 -> Result.UPDATE_APP
            cmp(n, a) < 0 -> Result.UPDATE_NAS // NAS older than this app within the same major
            else -> Result.OK
        }
    }

    private fun parse(v: String): Pair<Int, Int> {
        val p = v.split('.')
        return (p.getOrNull(0)?.toIntOrNull() ?: 0) to (p.getOrNull(1)?.toIntOrNull() ?: 0)
    }

    private fun cmp(x: Pair<Int, Int>, y: Pair<Int, Int>) = compareValuesBy(x, y, { it.first }, { it.second })
}
