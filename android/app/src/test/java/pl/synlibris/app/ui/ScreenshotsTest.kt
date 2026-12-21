package pl.synlibris.app.ui

import android.content.Context
import android.os.Looper
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import com.github.takahirom.roborazzi.captureRoboImage
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import okhttp3.Headers
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.tls.HandshakeCertificates
import okhttp3.tls.HeldCertificate
import okio.Buffer
import org.junit.After
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import pl.synlibris.app.data.Net
import pl.synlibris.app.data.Store

/**
 * Renders real app screens for the README and the user guide. The app talks
 * HTTPS with a pinned certificate to a local server that forwards every
 * request to a throwaway SynLibris server filled with the made-up demo
 * library (scripts/screenshots/run.sh). Skipped in normal test runs.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w392dp-h820dp-xhdpi")
class ScreenshotsTest {
    private val nas: String? = System.getProperty("screenshots.nas")
    private val token: String? = System.getProperty("screenshots.token")
    private val out: String = System.getProperty("screenshots.out") ?: "build/screenshots"
    private val proxy = MockWebServer()
    private val plain = OkHttpClient()

    /** The phone's pairing, kept in memory: Robolectric has no Android Keystore. */
    private class DemoStore(context: Context, private val p: Pairing) : Store(context) {
        override fun load() = p
        override fun save(p: Pairing) {}
    }

    @Before fun start() {
        assumeTrue("run through scripts/screenshots/run.sh", nas != null && token != null)
        val cert = HeldCertificate.Builder().commonName("localhost").addSubjectAlternativeName("localhost").build()
        proxy.useHttps(HandshakeCertificates.Builder().heldCertificate(cert).build().sslSocketFactory())
        proxy.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse = forward(request)
        }
        proxy.start()
        fingerprint = Net.fingerprint(cert.certificate)
    }

    private var fingerprint = ""

    @After fun stop() {
        proxy.close()
    }

    private fun forward(r: RecordedRequest): MockResponse {
        val body = r.body?.toByteArray()
        val req = Request.Builder().url(nas!!.trimEnd('/') + r.target)
            .method(r.method, if (r.method == "GET" || r.method == "HEAD") null else (body ?: ByteArray(0)).toRequestBody())
        for (h in listOf("Authorization", "Content-Type", "Idempotency-Key", "If-Match", "Accept")) r.headers[h]?.let { req.header(h, it) }
        plain.newCall(req.build()).execute().use { res ->
            val headers = Headers.Builder()
            for (h in listOf("Content-Type", "ETag")) res.header(h)?.let { headers.add(h, it) }
            return MockResponse.Builder().code(res.code).headers(headers.build()).body(Buffer().write(res.body.bytes())).build()
        }
    }

    private fun model(context: Context): AppModel {
        val p = Store.Pairing(
            baseUrl = proxy.url("/").toString().trimEnd('/'), remoteUrl = null, sharePort = 0, fingerprint = fingerprint,
            token = token!!, deviceId = "demo", userName = "Ada", role = "owner",
        )
        return AppModel(context, DemoStore(context, p))
    }

    /** Lets the screen load: the main thread runs while the answers arrive. */
    private fun settle(ms: Long = 4000) {
        val end = System.currentTimeMillis() + ms
        while (System.currentTimeMillis() < end) {
            shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofMillis(16)) // a frame
            Thread.sleep(20)
        }
    }

    @Test fun screens() {
        val activity = Robolectric.buildActivity(ComponentActivity::class.java).setup().get()
        val m = model(activity)
        activity.setContent { SynTheme { Root(m) } }
        settle(8_000) // version check, home and the list
        val root = activity.window.decorView

        m.go(Screen.Loans); settle()
        root.captureRoboImage("$out/phone-loans.png")
        m.back()

        m.go(Screen.Wishlist); settle()
        root.captureRoboImage("$out/phone-wishlist.png")
        m.back()

        val atlas = kotlinx.coroutines.runBlocking { m.api!!.items(q = "lighthouse", status = "", cursor = "").items.first().id }
        m.go(Screen.Item(atlas)); settle()
        root.captureRoboImage("$out/phone-item.png")
        // back on the list: its covers are in the cache now (on the first
        // pass Robolectric captures before the thumbnails are drawn)
        m.back(); settle()
        root.captureRoboImage("$out/phone-library.png")
    }
}
