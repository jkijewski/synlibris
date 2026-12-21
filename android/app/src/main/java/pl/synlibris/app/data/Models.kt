package pl.synlibris.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject

// Mirrors api/openapi.yaml by hand; OpenApiContractTest fails when a field
// here is not described there. Split by area: LendingModels, LookupModels.

@Serializable
data class VersionInfo(
    @SerialName("api_version") val apiVersion: String,
    @SerialName("oldest_compatible_api_version") val oldestCompatible: String,
    @SerialName("package_version") val packageVersion: String = "",
)

@Serializable
data class User(val id: String = "", val role: String = "", val name: String = "")

@Serializable
data class Paired(val token: String, @SerialName("device_id") val deviceId: String, val user: User)

@Serializable
data class Me(
    @SerialName("user_id") val userId: String = "",
    val name: String = "",
    val role: String = "",
    @SerialName("device_id") val deviceId: String = "",
    val debug: Boolean = false, // NFR-200: owner switched on debug mode
    val shares: Boolean = false, // SHARE-010: shared lists are on and this person may share
)

/** Presentation settings of a shared list (SHARE-030). */
@Serializable
data class ShareOptions(
    val lent: String = "show",
    val borrowed: Boolean = false,
    val former: Boolean = false,
    val media: List<String> = emptyList(),
    val covers: Boolean = true,
    val validity: String = "evening",
)

/** An active shared list (SHARE-040); never carries the link. */
@Serializable
data class ShareInfo(
    val id: String = "",
    val kind: String = "library",
    val options: ShareOptions = ShareOptions(),
    @SerialName("created_by") val createdBy: String = "",
    @SerialName("created_by_me") val createdByMe: Boolean = false,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("open_count") val openCount: Int = 0,
    @SerialName("last_opened_at") val lastOpenedAt: String = "",
)

@Serializable
data class ShareList(val enabled: Boolean = false, val shares: List<ShareInfo> = emptyList())

/**
 * A new share: a library link is only inside the QR picture (SHARE-040); a
 * wishlist link also comes as text for the Copy link button (SHARE-045).
 */
@Serializable
data class ShareCreated(val share: ShareInfo = ShareInfo(), @SerialName("qr_png") val qrPng: String = "", val link: String = "")

@Serializable
data class ShareInput(
    val kind: String = "library",
    val validity: String,
    @SerialName("utc_offset_minutes") val utcOffsetMinutes: Int,
    val options: ShareOptions? = null,
)

@Serializable
data class Counts(val items: Int = 0, val copies: Int = 0, @SerialName("lent_out") val lentOut: Int = 0, val borrowed: Int = 0)

@Serializable
data class Summary(
    val id: String,
    @SerialName("media_type") val mediaType: String = "book",
    val title: String = "",
    val subtitle: String = "",
    val people: String = "",
    @SerialName("published_year") val year: Int = 0,
    val publisher: String = "",
    @SerialName("has_cover") val hasCover: Boolean = false,
    val copies: Int = 0,
    val statuses: List<String> = emptyList(),
    val favourite: Boolean = false,
    @SerialName("read_status") val readStatus: String = "",
)

@Serializable
data class Home(
    val counts: Counts = Counts(),
    val recent: List<Summary> = emptyList(),
    /** API 1.6 (LEND-080): worded on the NAS. */
    @SerialName("due_soon") val dueSoon: List<Loan> = emptyList(),
    val overdue: List<Loan> = emptyList(),
    @SerialName("overdue_count") val overdueCount: Int = 0,
)


@Serializable
data class ItemList(
    val items: List<Summary> = emptyList(),
    @SerialName("next_cursor") val nextCursor: String = "",
    val correction: String = "",
)

@Serializable
data class Contributor(val name: String, val role: String = "author")

@Serializable
data class Identifier(val kind: String, val value: String)

@Serializable
data class FieldSource(val field: String, val provider: String, @SerialName("fetched_at") val fetchedAt: String = "")

@Serializable
data class Copy(
    val id: String,
    val status: String,
    @SerialName("former_reason") val formerReason: String = "",
    @SerialName("former_date") val formerDate: String = "",
    val location: String = "",
    val condition: String = "",
    // CAT-120: the copy's own, optional values (API 1.9 shows them in the app)
    @SerialName("purchase_date") val purchaseDate: String = "",
    @SerialName("purchase_price") val purchasePrice: Double? = null,
    @SerialName("current_value") val currentValue: Double? = null,
    val notes: String = "",
    val version: Int = 0,
)

/** A place label on copies (CAT-080), with the copies on it. */
@Serializable
data class Location(val id: String = "", val name: String = "", val copies: Int = 0)

/** GET /locations: the places and the library currency (API 1.9). */
@Serializable
data class Locations(val locations: List<Location> = emptyList(), val currency: String = "PLN")

/** One volume of a series (CAT-100). */
@Serializable
data class SeriesVolume(
    @SerialName("item_id") val itemId: String = "",
    val title: String = "",
    val number: String = "",
    val n: Int = 0,
    val owned: Boolean = false,
)

/** A series with the volumes the family has and the missing numbers (CAT-100). */
@Serializable
data class Series(
    val name: String = "",
    val total: Int = 0,
    val volumes: List<SeriesVolume> = emptyList(),
    @SerialName("owned_text") val ownedText: String = "",
    @SerialName("missing_text") val missingText: String = "",
    @SerialName("after_text") val afterText: String = "",
)

/** One disc or volume of a box set (CAT-110). */
@Serializable
data class Part(val title: String = "", val number: String = "", val code: String = "", val people: String = "")

@Serializable
data class Marks(
    val status: String = "",
    val rating: Int = 0,
    val favourite: Boolean = false,
)

@Serializable
data class Item(
    val id: String,
    @SerialName("media_type") val mediaType: String = "book",
    val title: String = "",
    val subtitle: String = "",
    @SerialName("original_title") val originalTitle: String = "",
    val publisher: String = "",
    @SerialName("published_year") val year: Int = 0,
    val language: String = "",
    val pages: Int = 0,
    val description: String = "",
    val notes: String = "",
    @SerialName("series_name") val seriesName: String = "",
    @SerialName("series_number") val seriesNumber: String = "",
    @SerialName("has_cover") val hasCover: Boolean = false,
    @SerialName("cover_source") val coverSource: String = "",
    @SerialName("cover_licence") val coverLicence: CoverLicence? = null,
    @SerialName("entered_by_hand") val enteredByHand: Boolean = false,
    @SerialName("never_expose") val neverExpose: Boolean = false,
    val version: Int = 0,
    @SerialName("created_by") val createdBy: String = "",
    @SerialName("deleted_at") val deletedAt: String = "",
    val contributors: List<Contributor> = emptyList(),
    val identifiers: List<Identifier> = emptyList(),
    val copies: List<Copy> = emptyList(),
    /** API 1.6: loans of the copies, open first (LEND-070). */
    val loans: List<Loan> = emptyList(),
    @SerialName("field_sources") val fieldSources: List<FieldSource> = emptyList(),
    @SerialName("my_marks") val myMarks: Marks? = null,
    val edition: String = "",
    val runtime: Int = 0,
    @SerialName("format_detail") val formatDetail: String = "",
    val extra: ItemDetails = ItemDetails(),
    /** Notices the item's sources require (LKP-140). */
    val attributions: List<String> = emptyList(),
    /** API 1.7: after adding, what happened to my own wishlist (WISH-040). */
    val wishlist: WishAfterAdd? = null,
    /** API 1.9: the item's series with the other volumes (CAT-100). */
    val series: Series? = null,
    /** API 1.9: currency of the copies' prices and values (CAT-120). */
    val currency: String = "PLN",
)

/** One wish on my own wishlist (WISH-010); nobody else sees it. */
@Serializable
data class Wish(
    val id: String,
    @SerialName("media_type") val mediaType: String = "book",
    val title: String = "",
    val people: String = "",
    val publisher: String = "",
    val year: Int = 0,
    val edition: String = "",
    val format: String = "",
    val codes: List<String> = emptyList(),
    val priority: Int = 2,
    val note: String = "",
    @SerialName("where_seen") val whereSeen: String = "",
    val price: String = "",
    @SerialName("has_cover") val hasCover: Boolean = false,
    /** The family has this edition now (WISH-050). */
    @SerialName("in_library") val inLibrary: Boolean = false,
    @SerialName("created_at") val createdAt: String = "",
    val version: Int = 0,
    @SerialName("closed_at") val closedAt: String = "",
    @SerialName("closed_reason") val closedReason: String = "",
    @SerialName("closed_item_id") val closedItemId: String = "",
)

@Serializable
data class WishList(val entries: List<Wish> = emptyList())

@Serializable
data class WishInput(
    val item: ItemInput,
    val priority: Int = 2,
    val note: String = "",
    @SerialName("where_seen") val whereSeen: String = "",
    val price: String = "",
)

/** After adding an item: my wishes that just closed, and those to ask about (WISH-040). */
@Serializable
data class WishAfterAdd(
    @SerialName("on_add") val onAdd: String = "remove",
    val closed: List<Wish> = emptyList(),
    val ask: List<Wish> = emptyList(),
)

/** One track of a record (CAT-020). */
@Serializable
data class Track(
    val disc: Int = 1,
    val position: String = "",
    val title: String = "",
    val length: String = "",
    val artist: String = "",
)

/** More about an edition, kept in the item's "extra" object (CAT-010, LKP-040). */
@Serializable
data class ItemDetails(
    val place: String = "",
    val genres: List<String> = emptyList(),
    val subjects: List<String> = emptyList(),
    val dimensions: String = "",
    val binding: String = "",
    val illustrations: String = "",
    @SerialName("original_language") val originalLanguage: String = "",
    val price: String = "",
    val classification: List<String> = emptyList(),
    val audience: String = "",
    @SerialName("catalogue_notes") val catalogueNotes: List<String> = emptyList(),
    val contents: List<String> = emptyList(),
    // catalogue record pages: kept with the item, shown in the web UI only (the app opens no other apps)
    val links: Map<String, String> = emptyMap(),
    // music and films (CAT-020)
    val tracks: List<Track> = emptyList(),
    val country: String = "",
    val region: String = "",
    @SerialName("audio_languages") val audioLanguages: List<String> = emptyList(),
    @SerialName("subtitle_languages") val subtitleLanguages: List<String> = emptyList(),
    @SerialName("age_rating") val ageRating: String = "",
    /** Box sets: the discs or volumes (CAT-110). */
    val parts: List<Part> = emptyList(),
) {
    val isEmpty get() = this == ItemDetails()
}

@Serializable
data class Change(
    val seq: Long,
    val entity: String = "",
    val op: String = "",
    @SerialName("changed_at") val changedAt: String = "",
    @SerialName("user_name") val userName: String = "",
    val device: String = "",
)

@Serializable
data class History(val entries: List<Change> = emptyList())


@Serializable
data class ApiErrorBody(val code: String = "", val message: String = "", val details: Map<String, JsonElement> = emptyMap())

/** Body of POST /items. */
@Serializable
data class ItemInput(
    @SerialName("media_type") val mediaType: String,
    val title: String,
    val subtitle: String = "",
    @SerialName("original_title") val originalTitle: String = "",
    val publisher: String = "",
    @SerialName("published_year") val year: Int = 0,
    val language: String = "",
    val edition: String = "",
    val pages: Int = 0,
    val description: String = "",
    val notes: String = "",
    @SerialName("series_name") val seriesName: String = "",
    @SerialName("series_number") val seriesNumber: String = "",
    @SerialName("entered_by_hand") val enteredByHand: Boolean = false,
    @SerialName("never_expose") val neverExpose: Boolean = false,
    val contributors: List<Contributor> = emptyList(),
    val identifiers: List<Identifier> = emptyList(),
    @SerialName("field_sources") val fieldSources: List<FieldSource> = emptyList(),
    @SerialName("cover_urls") val coverUrls: List<String> = emptyList(),
    val runtime: Int = 0,
    /** The first copy; null = in the library. Borrowed purpose: borrowed (LEND-050). */
    val copy: CopyIn? = null,
    @SerialName("format_detail") val formatDetail: String = "",
    /** Sent as the NAS gave it (Record.details), so no detail is lost. */
    val extra: JsonObject = JsonObject(emptyMap()),
)

/** Builds the item to add from a lookup candidate and the scanned code. */
fun Record.toInput(code: Code?, coverUrls: List<String>): ItemInput {
    val ids = identifiers.map { Identifier(it.key, it.value) }.toMutableList()
    code?.let { c ->
        listOf("isbn13" to c.isbn13, "isbn10" to c.isbn10, "ean" to c.ean13, "upc" to c.upc12, "issn" to c.issn)
            .filter { it.second.isNotEmpty() && ids.none { i -> i.kind == it.first } }
            .forEach { ids += Identifier(it.first, it.second) }
    }
    val fieldMap = mapOf("year" to "published_year", "series" to "series_name", "people" to "contributors", "format" to "format_detail")
    val fs = (if (fieldSources.isNotEmpty()) fieldSources else mapOf("title" to source))
        .map { FieldSource(fieldMap[it.key] ?: it.key, it.value) }
    return ItemInput(
        mediaType = mediaType.ifEmpty { code.defaultMedia() },
        title = title, subtitle = subtitle, originalTitle = originalTitle, publisher = publisher, year = year,
        language = language, edition = edition, pages = pages, description = description,
        seriesName = series, seriesNumber = seriesNumber,
        contributors = people.map { Contributor(it.name, it.role.ifEmpty { if (MediaTypes.familyOf(mediaType) == "music") "artist" else "author" }) },
        identifiers = ids, fieldSources = fs, coverUrls = coverUrls.ifEmpty { this.coverUrls },
        runtime = runtime, formatDetail = format,
        extra = details ?: Json.encodeToJsonElement(ItemDetails.serializer(),
            ItemDetails(place, genres, subjects, dimensions, binding, illustrations, originalLanguage, price, classification, audience, catalogueNotes, contents, links,
                tracks, country, region, audioLanguages, subtitleLanguages, ageRating)).jsonObject,
    )
}

fun Code?.defaultMedia(): String = when (this?.cls) {
    "music_or_film" -> "cd"
    "periodical" -> "periodical"
    else -> "book"
}

fun Code.identifiers(): List<Identifier> =
    listOf("isbn13" to isbn13, "isbn10" to isbn10, "ean" to ean13, "upc" to upc12, "issn" to issn)
        .filter { it.second.isNotEmpty() }.map { Identifier(it.first, it.second) }

/** The media types, from the NAS when it has answered (MediaTypes). */
val MEDIA_TYPES: List<String> get() = MediaTypes.types.map { it.name }

/** Cover licence notes (LKP-150), shown on the Details page. */
@Serializable
data class CoverLicence(
    val source: String = "",
    @SerialName("source_url") val sourceUrl: String = "",
    @SerialName("fetched_at") val fetchedAt: String = "",
    @SerialName("class") val licenceClass: String = "",
    val note: String = "",
)

/** GET /health: the NAS's state. `backup` comes only for the owner (EXP-070). */
@Serializable
data class Health(val status: String = "", val backup: BackupState? = null)

/** The daily checked copy for Hyper Backup; `warning` is set when it failed its check or is over 2 days old. */
@Serializable
data class BackupState(val warning: String = "")
