package pl.synlibris.app.data

import kotlinx.coroutines.test.runTest
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException

/** APP-015: the local address whenever it answers, the remote one only away from home. */
class NasRouteTest {
    private val home = MockWebServer()
    private val away = MockWebServer()
    private val client = OkHttpClient()

    @Before fun start() {
        home.start()
        away.start()
    }

    @After fun stop() {
        home.close()
        away.close()
    }

    private fun ok() = MockResponse.Builder().code(200).body("{}").build()

    @Test fun localAnswersSoWeAreHome() = runTest {
        home.enqueue(ok())
        val r = NasRoute(home.url("/").toString(), away.url("/").toString(), client)
        r.choose()
        assertEquals(NasRoute.Where.HOME, r.where)
        assertEquals(home.url("/").toString(), r.base)
        assertEquals("/api/v1/version", home.takeRequest().target)
        assertEquals(0, away.requestCount)
    }

    @Test fun localSilentSoWeAreAway() = runTest {
        val local = home.url("/").toString()
        home.close() // nothing listens on the home address any more
        var changes = 0
        val r = NasRoute(local, away.url("/").toString(), client).apply { onChange = { changes++ } }
        r.choose()
        assertEquals(NasRoute.Where.AWAY, r.where)
        assertEquals(away.url("/").toString(), r.base)
        assertEquals(1, changes)
    }

    @Test fun withoutRemoteWeStayHome() = runTest {
        val local = home.url("/").toString()
        home.close()
        val r = NasRoute(local, null, client)
        r.choose()
        assertEquals(NasRoute.Where.HOME, r.where)
    }

    @Test fun rebaseMovesARequestToTheAddressInUse() = runTest {
        val local = home.url("/").toString()
        home.close()
        val r = NasRoute(local, away.url("/").toString(), client)
        r.choose()
        val moved = r.rebase((local.trimEnd('/') + "/api/v1/items?q=lem").toHttpUrl())
        assertEquals(away.port, moved.port)
        assertEquals("/api/v1/items", moved.encodedPath)
        assertEquals("lem", moved.queryParameter("q"))
    }

    @Test fun onlyErrorsBeforeConnectingAreSafeToRepeat() {
        assertTrue(NasRoute.neverConnected(ConnectException("refused")))
        assertTrue(NasRoute.neverConnected(UnknownHostException("nas")))
        assertTrue(NasRoute.neverConnected(SocketTimeoutException("connect timed out")))
        assertFalse(NasRoute.neverConnected(SocketTimeoutException("timeout"))) // the request may have arrived
    }
}
