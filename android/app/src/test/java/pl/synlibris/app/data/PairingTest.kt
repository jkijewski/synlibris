package pl.synlibris.app.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test
import java.util.Base64

class PairingTest {
    private val fp = List(32) { "AB" }.joinToString(":")

    private fun qr(json: String) = "synlibris:" + Base64.getUrlEncoder().withoutPadding().encodeToString(json.toByteArray())

    @Test fun parsesTheNasPayload() { // ACC-050: same format as backend/internal/httpapi PairingPayload
        val p = PairingQr.parse(qr("""{"v":1,"url":"https://library.example.com:8787","share_port":8443,"fp":"$fp","code":"abc"}"""))
        assertNotNull(p)
        assertEquals("https://library.example.com:8787", p!!.url)
        assertEquals(8443, p.sharePort)
    }

    @Test fun parsesLocalAndRemote() { // ACC-050, APP-015
        val p = PairingQr.parse(qr("""{"v":2,"url":"https://192.168.1.10:9443","remote_url":"https://library.example.com:9443","share_port":8443,"fp":"$fp","code":"abc"}"""))
        assertNotNull(p)
        assertEquals("https://192.168.1.10:9443", p!!.url)
        assertEquals("https://library.example.com:9443", p.remoteUrl)
        assertNull(PairingQr.parse(qr("""{"v":2,"url":"https://192.168.1.10:9443","fp":"$fp","code":"abc"}"""))!!.remoteUrl)
    }

    @Test fun rejectsOtherCodes() {
        assertNull(PairingQr.parse("https://example.com"))
        assertNull(PairingQr.parse(qr("""{"v":1,"url":"http://nas:8787","fp":"$fp","code":"abc"}"""))) // no plain HTTP (APP-020)
        assertNull(PairingQr.parse(qr("""{"v":1,"url":"https://nas:8787","fp":"AB:CD","code":"abc"}""")))
        assertNull(PairingQr.parse(qr("""{"v":3,"url":"https://nas:8787","fp":"$fp","code":"abc"}""")))
        assertNull(PairingQr.parse(qr("""{"v":2,"url":"https://nas:9443","remote_url":"http://nas:9443","fp":"$fp","code":"abc"}""")))
        assertNull(PairingQr.parse("synlibris:%%%"))
    }

    @Test fun apiCompatibility() { // APP-080
        fun v(api: String, oldest: String) = VersionInfo(api, oldest)
        assertEquals(ApiCompat.Result.OK, ApiCompat.check("1.0", v("1.0", "1.0")))
        assertEquals(ApiCompat.Result.OK, ApiCompat.check("1.0", v("1.3", "1.0")))
        assertEquals(ApiCompat.Result.UPDATE_APP, ApiCompat.check("1.0", v("1.3", "1.2")))
        assertEquals(ApiCompat.Result.UPDATE_APP, ApiCompat.check("1.0", v("2.0", "2.0")))
        assertEquals(ApiCompat.Result.UPDATE_NAS, ApiCompat.check("1.2", v("1.0", "1.0")))
        assertEquals(ApiCompat.Result.UPDATE_NAS, ApiCompat.check("2.0", v("1.4", "1.0")))
    }
}
