package pl.synlibris.app.data

import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.Request
import okhttp3.tls.HandshakeCertificates
import okhttp3.tls.HeldCertificate
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.fail
import org.junit.Test
import java.io.IOException

/**
 * APP-020: the certificate pinned at pairing is accepted even when it is
 * self-signed and its name does not match the address (DSM's default
 * certificate); any other certificate must be valid under the public CAs.
 */
class NetTest {
    private val server = MockWebServer()

    @After fun stop() = server.close()

    private fun serve(cert: HeldCertificate) {
        server.useHttps(HandshakeCertificates.Builder().heldCertificate(cert).build().sslSocketFactory())
        server.enqueue(MockResponse.Builder().code(200).body("ok").build())
        server.start()
    }

    private fun selfSigned(name: String) = HeldCertificate.Builder().commonName(name).addSubjectAlternativeName(name).build()

    private fun get(pin: String) = Net.client(pin).newCall(Request.Builder().url(server.url("/api/v1/version")).build()).execute()

    @Test fun pinnedSelfSignedCertificateWithAnotherNameIsAccepted() {
        val dsm = selfSigned("synology") // DSM's default: not the address the phone uses
        serve(dsm)
        get(Net.fingerprint(dsm.certificate)).use { assertEquals("ok", it.body.string()) }
    }

    @Test fun pinIsCaseInsensitive() {
        val dsm = selfSigned("synology")
        serve(dsm)
        get(Net.fingerprint(dsm.certificate).lowercase()).use { assertEquals(200, it.code) }
    }

    @Test fun anotherSelfSignedCertificateIsRefused() {
        val dsm = selfSigned("synology")
        val attacker = selfSigned("localhost") // even with the right name
        serve(attacker)
        try {
            get(Net.fingerprint(dsm.certificate)).close()
            fail("a certificate that is neither pinned nor publicly trusted was accepted")
        } catch (_: IOException) {
        }
    }

    @Test fun fingerprintLooksLikeTheNasShowsIt() {
        val fp = Net.fingerprint(selfSigned("x").certificate)
        assertEquals(32 * 3 - 1, fp.length)
        assert(fp.matches(Regex("([0-9A-F]{2}:){31}[0-9A-F]{2}")))
    }
}
