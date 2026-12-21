package pl.synlibris.app.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.serializer
import okhttp3.Call
import java.util.concurrent.TimeUnit
import okhttp3.Callback
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okio.BufferedSink
import java.io.IOException
import java.util.UUID
import kotlin.coroutines.resumeWithException

/** Errors the UI turns into messages. */
sealed class ApiException(message: String) : Exception(message) {
    /** No answer: offline, wrong network, NAS down or timeout (APP-010, APP-110). */
    class Unreachable(cause: Throwable) : ApiException(cause.message ?: "unreachable")
    /** The NAS answered with an error. */
    class Http(val status: Int, val body: ApiErrorBody) : ApiException(body.message.ifEmpty { "HTTP $status" }) {
        val changedBy: String get() = body.details["changed_by"]?.jsonPrimitive?.content ?: ""
    }
}

/** Client for the app listener. Every call goes to the NAS; nothing is queued (APP-010). */
class Api(private val route: NasRoute, private val client: OkHttpClient, private val token: String?) {
    /**
     * ACC-080: called (on the main thread) when the NAS answers 401 to this
     * phone's token, i.e. the owner unpaired it. Never called when the NAS
     * cannot be reached.
     */
    var onUnpaired: (() -> Unit)? = null
    val json = Json { ignoreUnknownKeys = true; explicitNulls = false; encodeDefaults = true; coerceInputValues = true } // null where a list or value is expected → its default
    private val jsonType = "application/json".toMediaType()

    suspend fun version(): VersionInfo = get("version")
    suspend fun pair(code: String, deviceName: String): Paired =
        send("POST", "auth/pair", body(mapOf("code" to code, "device_name" to deviceName)))
    suspend fun me(): Me = get("auth/me")
    suspend fun home(): Home = get("home")

    suspend fun items(q: String, status: String, cursor: String): ItemList {
        val u = url("items").newBuilder()
        if (q.isNotBlank()) u.addQueryParameter("q", q)
        if (status.isNotBlank()) u.addQueryParameter("status", status)
        if (cursor.isNotBlank()) u.addQueryParameter("cursor", cursor)
        u.addQueryParameter("limit", "50")
        return decode(execute(request(u.build().toString(), "GET", null)))
    }

    suspend fun item(id: String): Item = get("items/$id")
    suspend fun createItem(input: ItemInput): Item =
        send("POST", "items", json.encodeToString(ItemInput.serializer(), input).toRequestBody(jsonType),
            mapOf("Idempotency-Key" to UUID.randomUUID().toString()))
    suspend fun patchItem(id: String, version: Int, fields: Map<String, Any?>): Item =
        send("PATCH", "items/$id", body(fields), mapOf("If-Match" to "\"v$version\""))
    suspend fun deleteItem(id: String) { sendRaw("DELETE", "items/$id", null) }
    suspend fun addCopy(id: String): Item = send("POST", "items/$id/copies", "{}".toRequestBody(jsonType))
    // ---- places, copy values, series (CAT-080..120, API 1.9)
    suspend fun locations(): Locations = get("locations")
    /** The Move purpose: every copy of the item that is not former goes to the place. */
    suspend fun move(itemId: String, place: String): Item = send("POST", "items/$itemId/move", body(mapOf("location" to place)))
    /** Changes a copy's own fields; names in [clear] are emptied. */
    suspend fun patchCopy(c: Copy, fields: Map<String, Any?>, clear: List<String> = emptyList()): Item =
        send("PATCH", "copies/${c.id}", body(fields + ("clear" to clear)), mapOf("If-Match" to "\"v${c.version}\""))
    suspend fun removeCopy(copyId: String, reason: String): Item = send("POST", "copies/$copyId/remove", body(mapOf("reason" to reason)))
    suspend fun setMarks(id: String, m: Marks): Item = send("PUT", "items/$id/marks", json.encodeToString(Marks.serializer(), m).toRequestBody(jsonType))
    suspend fun history(id: String): History = get("items/$id/history")
    suspend fun undo(seq: Long): Item = send("POST", "history/$seq/undo", null)
    suspend fun refresh(id: String): Refresh = send("POST", "items/$id/refresh", null)
    /** ADD-155: the NAS's straightened, cropped version of a cover photo; null when it found no cover shape (or an older NAS). Nothing is stored. */
    suspend fun straighten(jpeg: ByteArray): ByteArray? {
        val r = execute(request(url("photos/straighten").toString(), "POST", jpeg.toRequestBody("image/jpeg".toMediaType())), allowError = true)
        return r.use { if (it.code == 200) it.body.bytes() else null }
    }
    suspend fun putCover(id: String, jpeg: ByteArray): Item = send("PUT", "items/$id/cover", jpeg.toRequestBody("image/jpeg".toMediaType()))
    suspend fun cover(id: String, thumb: Boolean): ByteArray? {
        val r = execute(request(url("covers/$id").newBuilder().apply { if (thumb) addQueryParameter("size", "thumb") }.build().toString(), "GET", null), allowError = true)
        return r.use { if (it.isSuccessful) it.body.bytes() else null }
    }

    suspend fun lookup(code: String): LookupResult =
        decode(execute(request(url("lookup").newBuilder().addQueryParameter("code", code).build().toString(), "GET", null)))
    /** [code]: the barcode of the item searched for; its country's records come first (ADD-200). */
    suspend fun search(title: String, author: String, media: String = "book", code: String = ""): Candidates {
        val u = url("lookup/search").newBuilder()
        if (code.isNotBlank()) u.addQueryParameter("code", code)
        if (title.isNotBlank()) u.addQueryParameter("title", title)
        if (author.isNotBlank()) u.addQueryParameter("author", author)
        if (media != "book") u.addQueryParameter("media", media)
        return decode(execute(request(u.build().toString(), "GET", null)))
    }
    /** ADD-140: records and films by the catalogue number on the spine or label. */
    suspend fun catno(no: String, media: String): LookupResult {
        val u = url("lookup/catno").newBuilder().addQueryParameter("no", no)
        if (media == "music" || media == "film") u.addQueryParameter("media", media)
        return decode(execute(request(u.build().toString(), "GET", null)))
    }
    /** CAT-020: media types and families. */
    suspend fun mediaTypes(): MediaTypeList = get("media-types")

    /** ADD-170: which family items have one of the codes or the title. */
    suspend fun check(codes: List<String>, title: String): CheckResult =
        send("POST", "check", json.encodeToString(CheckInput.serializer(), CheckInput(codes, title)).toRequestBody(jsonType))

    /** POST /recognize with upload progress; [onUploaded] fires when the photo is sent (APP-110 steps). */
    suspend fun recognize(jpeg: ByteArray, onUploaded: () -> Unit): RecognizeResponse {
        val body = object : RequestBody() {
            override fun contentType(): MediaType = "image/jpeg".toMediaType()
            override fun contentLength() = jpeg.size.toLong()
            override fun writeTo(sink: BufferedSink) {
                sink.write(jpeg)
                sink.flush()
                onUploaded()
            }
        }
        // Text recognition on the NAS can take 5–20 s on a DS220+: allow 60 s.
        return decode(execute(request(url("recognize").toString(), "POST", body), slow = true))
    }

    suspend fun unpairSelf() { sendRaw("DELETE", "devices/self", null) }

    // ---- shared lists (SHARE-010..040)
    suspend fun shares(): ShareList = get("shares")
    suspend fun createShare(input: ShareInput): ShareCreated =
        send("POST", "shares", json.encodeToString(ShareInput.serializer(), input).toRequestBody(jsonType))
    suspend fun stopShare(id: String) { sendRaw("DELETE", "shares/$id", null) }
    suspend fun shareDefaults(): ShareOptions = get("shares/defaults")
    suspend fun putShareDefaults(o: ShareOptions): ShareOptions =
        send("PUT", "shares/defaults", json.encodeToString(ShareOptions.serializer(), o).toRequestBody(jsonType))

    // ---- my own wishlist (WISH-010..050, API 1.7)
    suspend fun wishes(closed: Boolean = false): WishList = get(if (closed) "wishlist?state=closed" else "wishlist")
    suspend fun addWish(w: WishInput): Wish = send("POST", "wishlist", json.encodeToString(WishInput.serializer(), w).toRequestBody(jsonType))
    suspend fun patchWish(id: String, fields: Map<String, Any?>): Wish = send("PATCH", "wishlist/$id", body(fields))
    suspend fun closeWish(id: String, reason: String): Wish = send("POST", "wishlist/$id/close", body(mapOf("reason" to reason)))
    suspend fun restoreWish(id: String): Wish = send("POST", "wishlist/$id/restore", null)
    suspend fun wishToLibrary(id: String): Item = send("POST", "wishlist/$id/to-library", null)
    suspend fun wishCover(id: String): ByteArray? {
        val r = execute(request(url("wishlist/$id/cover").newBuilder().addQueryParameter("size", "thumb").build().toString(), "GET", null), allowError = true)
        return r.use { if (it.isSuccessful) it.body.bytes() else null }
    }

    // ---- lending and borrowing (LEND-010..090, API 1.6)
    suspend fun friends(q: String): FriendList {
        val u = url("friends").newBuilder()
        if (q.isNotBlank()) u.addQueryParameter("q", q)
        u.addQueryParameter("limit", "20")
        return decode(execute(request(u.build().toString(), "GET", null)))
    }
    suspend fun friend(id: String): FriendPage = get("friends/$id")
    suspend fun patchFriend(id: String, f: FriendIn): Friend = send("PATCH", "friends/$id", json.encodeToString(FriendIn.serializer(), f).toRequestBody(jsonType))
    suspend fun deleteFriend(id: String) { sendRaw("DELETE", "friends/$id", null) }
    suspend fun loans(direction: String, state: String = ""): LoanList {
        val u = url("loans").newBuilder()
        if (direction.isNotBlank()) u.addQueryParameter("direction", direction)
        if (state.isNotBlank()) u.addQueryParameter("state", state)
        return decode(execute(request(u.build().toString(), "GET", null)))
    }
    suspend fun createLoan(l: NewLoan): Loan = send("POST", "loans", json.encodeToString(NewLoan.serializer(), l).toRequestBody(jsonType))
    suspend fun due(): Due = get("loans/due")
    /** NAS health; only the owner gets the backup details (EXP-070). */
    suspend fun health(): Health = get("health")
    suspend fun loanDefaults(): LoanDefaults = get("loans/defaults")
    suspend fun returnLoan(id: String, condition: String): Loan =
        send("POST", "loans/$id/return", body(if (condition.isEmpty()) emptyMap() else mapOf("condition" to condition)))
    suspend fun extendLoan(id: String): Loan = send("POST", "loans/$id/extend", body(mapOf("by" to "2w")))
    suspend fun patchLoan(id: String, fields: Map<String, Any?>): Loan = send("PATCH", "loans/$id", body(fields))
    suspend fun loanText(id: String, kind: String): LoanText = send("POST", "loans/$id/text", body(mapOf("kind" to kind)))

    // ---- plumbing

    private fun url(path: String) = (route.base.trimEnd('/') + "/api/v1/" + path).toHttpUrl()

    private fun body(map: Map<String, Any?>): RequestBody {
        val obj = kotlinx.serialization.json.buildJsonObject {
            for ((k, v) in map) when (v) {
                null -> put(k, kotlinx.serialization.json.JsonNull)
                is String -> put(k, kotlinx.serialization.json.JsonPrimitive(v))
                is Number -> put(k, kotlinx.serialization.json.JsonPrimitive(v))
                is Boolean -> put(k, kotlinx.serialization.json.JsonPrimitive(v))
                is List<*> -> put(k, kotlinx.serialization.json.JsonArray(v.map { e -> kotlinx.serialization.json.JsonPrimitive(e.toString()) }))
                else -> error("unsupported $k")
            }
        }
        return obj.toString().toRequestBody(jsonType)
    }

    private fun request(url: String, method: String, body: RequestBody?, headers: Map<String, String> = emptyMap()): Request {
        val b = Request.Builder().url(url).method(method, body).header("Accept", "application/json")
        token?.let { b.header("Authorization", "Bearer $it") }
        headers.forEach { (k, v) -> b.header(k, v) }
        return b.build()
    }

    private suspend inline fun <reified T> get(path: String): T = decode(execute(request(url(path).toString(), "GET", null)))

    private suspend inline fun <reified T> send(method: String, path: String, body: RequestBody?, headers: Map<String, String> = emptyMap()): T =
        decode(execute(request(url(path).toString(), method, body ?: if (method == "GET") null else ByteArray(0).toRequestBody(null), headers)))

    private suspend fun sendRaw(method: String, path: String, body: RequestBody?) {
        execute(request(url(path).toString(), method, body ?: ByteArray(0).toRequestBody(null))).close()
    }

    private suspend inline fun <reified T> decode(r: Response): T = r.use {
        val s: KSerializer<T> = serializer()
        withContext(Dispatchers.Default) { json.decodeFromString(s, it.body.string()) }
    }

    private fun call(req: Request, slow: Boolean): Call =
        client.newCall(req.newBuilder().url(route.rebase(req.url)).build()).apply {
            if (slow) timeout().timeout(60, TimeUnit.SECONDS)
        }

    private suspend fun execute(req: Request, allowError: Boolean = false, slow: Boolean = false): Response {
        route.maybeRecheckInBackground()
        val r = try {
            call(req, slow).await()
        } catch (e: IOException) {
            // APP-015: the address in use did not answer; pick again and repeat
            // the request once, only when it never reached the NAS.
            if (route.remote == null || !NasRoute.neverConnected(e)) throw ApiException.Unreachable(e)
            val before = route.base
            route.choose()
            if (route.base == before) throw ApiException.Unreachable(e)
            try {
                call(req, slow).await()
            } catch (e2: IOException) {
                throw ApiException.Unreachable(e2)
            }
        }
        if (!r.isSuccessful && !allowError) {
            val err = r.use { runCatching { json.decodeFromString(ApiErrorBody.serializer(), it.body.string()) }.getOrDefault(ApiErrorBody()) }
            if (r.code == 401 && token != null) onUnpaired?.let { f -> withContext(Dispatchers.Main) { f() } }
            throw ApiException.Http(r.code, err)
        }
        return r
    }
}

/** Suspends on an OkHttp call; cancelling the coroutine cancels the call (Cancel button, APP-110). */
suspend fun Call.await(): Response = suspendCancellableCoroutine { cont ->
    cont.invokeOnCancellation { runCatching { cancel() } }
    enqueue(object : Callback {
        override fun onFailure(call: Call, e: IOException) {
            if (cont.isActive) cont.resumeWithException(e)
        }
        override fun onResponse(call: Call, response: Response) {
            cont.resume(response) { _, _, _ -> response.close() }
        }
    })
}
