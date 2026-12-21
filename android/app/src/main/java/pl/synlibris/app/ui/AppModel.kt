package pl.synlibris.app.ui

import android.content.Context
import android.os.Build
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import pl.synlibris.app.BuildConfig
import pl.synlibris.app.data.Api
import pl.synlibris.app.data.ApiCompat
import pl.synlibris.app.data.Code
import pl.synlibris.app.data.Covers
import pl.synlibris.app.data.LookupResult
import pl.synlibris.app.data.NasRoute
import pl.synlibris.app.data.Net
import pl.synlibris.app.data.PairingPayload
import pl.synlibris.app.data.Store
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json

/** Where the user is. The stack replaces a navigation library. */
@Serializable
sealed interface Screen {
    @Serializable data object Start : Screen
    @Serializable data object Pairing : Screen
    @Serializable data object Library : Screen
    @Serializable data object Scan : Screen
    @Serializable data object Settings : Screen
    /** Bottom bar "More": Loans, Settings and later options. */
    @Serializable data object More : Screen
    /** fromScan: opened right after a scan, so the screen offers "Scan next" (ADD-160). */
    @Serializable data class Item(val id: String, val fromScan: Boolean = false) : Screen
    @Serializable data class ItemDetails(val item: pl.synlibris.app.data.Item) : Screen
    @Serializable data class Result(val lookup: LookupResult) : Screen
    @Serializable data class Check(val lookup: LookupResult?, val words: List<String>) : Screen
    /** media: the family to search first ("" = from the code). */
    @Serializable data class NotFound(val code: Code?, val lookup: LookupResult?, val words: List<String>, val hint: String, val media: String = "") : Screen
    @Serializable data class Manual(val code: Code?, val title: String, val author: String, val media: String) : Screen
    /** reusePhoto: offer [AppModel.photoForCover] first (ADD-157). */
    @Serializable data class CoverPhoto(val itemId: String, val title: String, val fromScan: Boolean = false, val reusePhoto: Boolean = false) : Screen
    /** Shared lists (SHARE-010..040). */
    @Serializable data object Share : Screen
    @Serializable data class ShareQr(val created: pl.synlibris.app.data.ShareCreated) : Screen
    @Serializable data object Shares : Screen
    /** Lending and borrowing (LEND-010..090). */
    @Serializable data object Loans : Screen
    @Serializable data object Friends : Screen
    @Serializable data class Friend(val id: String) : Screen
    /** direction out = lend, in = borrowed; fromScan: back to the scan screen afterwards. */
    @Serializable data class Lend(val direction: String, val items: List<LendTarget>, val fromScan: Boolean = false) : Screen
    /** My own wishlist (WISH-010) and sharing it (SHARE-045). */
    @Serializable data object Wishlist : Screen
    @Serializable data object WishShare : Screen
}

/** The open screens as saved state; passing answers end the list. */
internal fun saveScreens(stack: List<Screen>): String =
    Json.encodeToString(ListSerializer(Screen.serializer()), stack.takeWhile { it.restorable() })

/** Saved screens to reopen after the start checks, or null. */
internal fun loadScreens(saved: String?): List<Screen>? =
    saved?.let { runCatching { Json.decodeFromString(ListSerializer(Screen.serializer()), it) }.getOrNull() }
        ?.dropWhile { it is Screen.Start || it is Screen.Pairing }
        ?.takeIf { it.isNotEmpty() }

private fun Screen.restorable(): Boolean = when (this) {
    is Screen.Result, is Screen.Check, is Screen.NotFound, is Screen.Manual, is Screen.CoverPhoto,
    is Screen.ShareQr, is Screen.ItemDetails, is Screen.Lend -> false
    else -> true
}

class AppModel(context: Context, val store: Store = Store(context)) {
    val covers = Covers(context.cacheDir)
    var pairing by mutableStateOf(store.load())
        private set
    var route: NasRoute? = null
        private set
    var api: Api? = null
        private set
    /** Home network or away from home, shown in Settings (APP-015). */
    var where by mutableStateOf(NasRoute.Where.HOME)
        private set

    init {
        pairing?.let { p ->
            val client = Net.client(p.fingerprint)
            val r = newRoute(p.baseUrl, p.remoteUrl, client)
            api = Api(r, client, p.token).also { it.onUnpaired = ::unpairedOnNas }
        }
    }

    private fun newRoute(local: String, remote: String?, client: okhttp3.OkHttpClient): NasRoute =
        NasRoute(local, remote, client).also { r ->
            r.onChange = { where = it }
            route = r
            where = r.where
        }

    /** Start and return to the foreground: local address first (APP-015). */
    suspend fun recheck() {
        route?.choose()
    }
    var nasApiVersion by mutableStateOf("")
    val stack = mutableStateListOf<Screen>(Screen.Start)
    val current: Screen get() = stack.last()
    val canEdit: Boolean get() = pairing?.role == "owner" || pairing?.role == "member"
    /** Scan purpose (ADD-030): kept while the app runs, so "Scan next" stays in Check mode. */
    var purpose by mutableStateOf(Purpose.ADD)
    /**
     * ADD-190: a record or film barcode no source knows. The scan screen asks
     * for a photo of the front cover; the code stays with the item found.
     */
    var pendingCover by mutableStateOf<LookupResult?>(null)
    /**
     * ADD-157: the photo that was read for a title search (a cover, no ISBN on it).
     * If the item is then added without a catalogue cover, this photo is offered
     * as the cover instead of opening the camera again. Kept in memory only.
     */
    var photoForCover: ByteArray? = null
    /** The owner turned shared lists on and this person may share (SHARE-010). */
    var sharesOn by mutableStateOf(false)
    /** Items scanned with the Lend purpose, lent together to one friend (LEND-030). */
    val lendBatch = mutableStateListOf<LendTarget>()
    /** A line on the scan screen about the last scan with the Lend purpose. */
    var scanNote by mutableStateOf("")
    /** Overdue loans, the badge on the Loans tab (LEND-080). */
    var overdue by mutableIntStateOf(0)
    /** After adding an item: my wishes that closed or are to ask about (WISH-040), shown on the item. */
    var wishNotice by mutableStateOf<pl.synlibris.app.data.WishAfterAdd?>(null)
    /** Place labels and the library currency (CAT-080, CAT-120); no place = no location field anywhere. */
    var places by mutableStateOf<List<pl.synlibris.app.data.Location>>(emptyList())
    var currency by mutableStateOf("PLN")
    /** The Move purpose's place (CAT-090). */
    var moveTo by mutableStateOf("")
    suspend fun loadPlaces() {
        val a = api ?: return
        runCatching { a.locations() }.onSuccess { l -> places = l.locations; currency = l.currency }
    }
    /** Bumped when the library changed, so the list reloads. */
    var libraryVersion by mutableIntStateOf(0)

    /**
     * Screens saved when Android stops the app in the background, so the
     * user comes back where they were. Screens that only show a passing
     * answer (a scan result, a QR code) end the saved stack.
     */
    fun savedStack(): String = saveScreens(stack)

    /** Read by [StartScreen] once the NAS has been checked. */
    var restored: List<Screen>? = null

    fun restore(saved: String?) {
        restored = loadScreens(saved)
    }

    /** After the start checks: back where the user was, or the library. */
    fun home() {
        val r = restored
        restored = null
        if (r == null) root(Screen.Library) else { stack.clear(); stack.addAll(r) }
    }

    fun go(s: Screen) { stack.add(s) }
    fun replace(s: Screen) { stack[stack.lastIndex] = s }
    fun root(s: Screen) { stack.clear(); stack.add(s) }
    fun back(): Boolean = if (stack.size > 1) { stack.removeAt(stack.lastIndex); true } else false

    /** APP-080: the library is shown only when the API versions fit. */
    fun compat(nas: pl.synlibris.app.data.VersionInfo): ApiCompat.Result {
        nasApiVersion = nas.apiVersion
        return ApiCompat.check(BuildConfig.API_VERSION, nas)
    }

    suspend fun pair(p: PairingPayload): ApiCompat.Result {
        val client = Net.client(p.fp)
        val r = newRoute(p.url, p.remoteUrl, client)
        r.choose()
        val open = Api(r, client, null)
        val c = compat(open.version())
        if (c != ApiCompat.Result.OK) return c
        val name = (Build.MANUFACTURER.replaceFirstChar { it.uppercase() } + " " + Build.MODEL).take(80)
        val paired = open.pair(p.code, name)
        val saved = Store.Pairing(p.url, p.remoteUrl, p.sharePort, p.fp, paired.token, paired.deviceId, paired.user.name, paired.user.role)
        store.save(saved)
        pairing = saved
        api = Api(r, client, paired.token).also { it.onUnpaired = ::unpairedOnNas }
        unpairedNotice = false
        return c
    }

    /** Library list kept while the app runs, so coming back from a book keeps the place (APP-070). */
    var library = LibraryState()
        private set

    /** The pairing screen says the owner unpaired this phone on the NAS (ACC-080). */
    var unpairedNotice by mutableStateOf(false)

    /** The NAS answered 401 to this phone's token: the owner unpaired it (ACC-080). */
    private fun unpairedOnNas() {
        if (pairing == null) return
        forget()
        unpairedNotice = true
    }

    /** Unpairing forgets everything on the phone (ACC-080, APP-030). */
    fun forget() {
        store.clear()
        covers.clear()
        pairing = null
        api = null
        route = null
        library = LibraryState()
        lendBatch.clear()
        scanNote = ""
        pendingCover = null
        photoForCover = null
        wishNotice = null
        places = emptyList()
        overdue = 0
        sharesOn = false
        root(Screen.Pairing)
    }
}

/** What the library list shows; lives in [AppModel] so it survives opening a book. */
class LibraryState {
    var q by mutableStateOf("")
    var status by mutableStateOf("current")
    val items = androidx.compose.runtime.mutableStateListOf<pl.synlibris.app.data.Summary>()
    var next by mutableStateOf("")
    var correction by mutableStateOf("")
    var counts by mutableStateOf<pl.synlibris.app.data.Counts?>(null)
    val list = androidx.compose.foundation.lazy.LazyListState()
    /** q, status and library version of the loaded list; null = not loaded yet. */
    var loadedFor: Triple<String, String, Int>? = null
}

/** Scan purposes (ADD-030); WISHLIST puts the item on my own wishlist (WISH-010). */
enum class Purpose { ADD, MOVE, CHECK, LEND, BORROWED, WISHLIST }
