package pl.synlibris.app.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.OkHttpClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class ApiTest {
    private val nas = MockWebServer()
    private lateinit var api: Api

    @Before fun start() {
        Dispatchers.setMain(UnconfinedTestDispatcher())
        nas.start()
        val client = OkHttpClient()
        api = Api(NasRoute(nas.url("/").toString(), null, client), client, "device-token")
    }

    @After fun stop() {
        nas.close()
        Dispatchers.resetMain()
    }

    private fun answer(code: Int, body: String) =
        nas.enqueue(MockResponse.Builder().code(code).addHeader("Content-Type", "application/json").body(body).build())

    /** NFR-130: a new item carries an Idempotency-Key, so a retry never adds it twice. */
    @Test fun createSendsIdempotencyKeyAndToken() = runTest {
        answer(201, """{"id":"i1","media_type":"book","title":"Solaris","version":1}""")
        val it = api.createItem(ItemInput(mediaType = "book", title = "Solaris"))
        assertEquals("Solaris", it.title)
        val r = nas.takeRequest()
        assertEquals("POST", r.method)
        assertEquals("/api/v1/items", r.target)
        assertNotNull(r.headers["Idempotency-Key"])
        assertTrue(r.headers["Authorization"]!!.endsWith("device-token"))
    }

    /** CAT-030: an edit names the version it was made on. */
    @Test fun patchSendsIfMatch() = runTest {
        answer(200, """{"id":"i1","media_type":"book","title":"Solaris (2021)","version":3}""")
        api.patchItem("i1", 2, mapOf("title" to "Solaris (2021)"))
        assertEquals("\"v2\"", nas.takeRequest().headers["If-Match"])
    }

    /** EXP-070: the owner's phone reads the NAS's backup warning from /health. */
    @Test fun healthCarriesTheBackupWarning() = runTest {
        answer(200, """{"status":"warning","backup":{"warning":"The copy for Hyper Backup is 3 days old.","copy_time":"02:30"},"jobs_queued":0}""")
        assertEquals("The copy for Hyper Backup is 3 days old.", api.health().backup?.warning)
        assertEquals("/api/v1/health", nas.takeRequest().target)
        answer(200, """{"status":"ok","api_version":"1.14"}""")
        assertEquals(null, api.health().backup)
    }

    /** An error answer becomes a message the user can read, with who changed the item. */
    @Test fun errorBodyBecomesMessage() = runTest {
        answer(412, """{"code":"changed","message":"Someone else changed this item.","details":{"changed_by":"Ola"}}""")
        try {
            api.patchItem("i1", 1, mapOf("title" to "x"))
            fail("no error")
        } catch (e: ApiException.Http) {
            assertEquals(412, e.status)
            assertEquals("Someone else changed this item.", e.message)
            assertEquals("Ola", e.changedBy)
        }
    }

    /** ACC-080: a 401 to this phone's token means it was unpaired on the NAS. */
    @Test fun unauthorizedTellsTheAppItWasUnpaired() = runTest {
        var unpaired = false
        api.onUnpaired = { unpaired = true }
        answer(401, """{"code":"unpaired","message":"This phone was unpaired."}""")
        try {
            api.home()
        } catch (_: ApiException.Http) {
        }
        assertTrue(unpaired)
    }

    /** Unknown fields from a newer NAS are ignored (NFR-130). */
    @Test fun newerNasFieldsAreIgnored() = runTest {
        answer(200, """{"api_version":"1.30","oldest_compatible_api_version":"1.0","something_new":[1,2,3]}""")
        assertEquals("1.30", api.version().apiVersion)
    }
}
