package pl.synlibris.app.data

import okhttp3.OkHttpClient
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.concurrent.TimeUnit
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

/**
 * HTTPS client for the NAS (APP-020): the certificate pinned at pairing is
 * accepted even when self-signed (DSM's default); any other certificate must
 * be valid for the host under the system's public CAs.
 */
object Net {
    /** "AB:CD:…" SHA-256 of the DER certificate, as the NAS shows it. */
    fun fingerprint(cert: X509Certificate): String =
        MessageDigest.getInstance("SHA-256").digest(cert.encoded).joinToString(":") { "%02X".format(it) }

    fun client(pinnedFingerprint: String): OkHttpClient {
        val system = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
            .apply { init(null as KeyStore?) }
            .trustManagers.filterIsInstance<X509TrustManager>().first()
        val tm = PinnedTrustManager(pinnedFingerprint, system)
        val ssl = SSLContext.getInstance("TLS").apply { init(null, arrayOf(tm), null) }
        val defaultVerifier = HttpsURLConnection.getDefaultHostnameVerifier()
        val verifier = HostnameVerifier { host, session ->
            val leaf = runCatching { session.peerCertificates.firstOrNull() as? X509Certificate }.getOrNull()
            (leaf != null && fingerprint(leaf).equals(pinnedFingerprint, ignoreCase = true)) || defaultVerifier.verify(host, session)
        }
        return OkHttpClient.Builder()
            .sslSocketFactory(ssl.socketFactory, tm)
            .hostnameVerifier(verifier)
            .connectTimeout(10, TimeUnit.SECONDS)
            // No per-read limit: OkHttp's default 10 s read timeout cut off
            // photos while the NAS was still reading them ("NAS not reachable"
            // after ~10 s, 2026-12-09). The whole call is bounded instead.
            .readTimeout(0, TimeUnit.SECONDS)
            .writeTimeout(0, TimeUnit.SECONDS)
            .callTimeout(30, TimeUnit.SECONDS) // APP-110: no answer in 30 s → "NAS not reachable"
            .followRedirects(false)
            .build()
    }

    // Lint's CustomX509TrustManager: this manager never weakens validation;
    // it accepts exactly the pinned certificate and otherwise defers to the
    // system's checks. NetTest covers both paths.
    @android.annotation.SuppressLint("CustomX509TrustManager")
    class PinnedTrustManager(private val pin: String, private val system: X509TrustManager) : X509TrustManager {
        override fun checkClientTrusted(chain: Array<out X509Certificate>, authType: String) =
            throw CertificateException("client certificates are not used")

        override fun checkServerTrusted(chain: Array<out X509Certificate>, authType: String) {
            if (chain.isNotEmpty() && fingerprint(chain[0]).equals(pin, ignoreCase = true)) return
            system.checkServerTrusted(chain, authType)
        }

        override fun getAcceptedIssuers(): Array<X509Certificate> = system.acceptedIssuers
    }
}
