package pl.synlibris.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject

@Serializable
data class Code(
    val raw: String = "",
    val kind: String = "",
    @SerialName("class") val cls: String = "",
    val isbn13: String = "",
    val isbn10: String = "",
    val ean13: String = "",
    val upc12: String = "",
    val issn: String = "",
)

@Serializable
data class Person(val name: String, val role: String = "")

@Serializable
data class Record(
    val source: String = "",
    @SerialName("media_type") val mediaType: String = "",
    val title: String = "",
    val subtitle: String = "",
    @SerialName("original_title") val originalTitle: String = "",
    val people: List<Person> = emptyList(),
    val publisher: String = "",
    val year: Int = 0,
    val language: String = "",
    val edition: String = "",
    val pages: Int = 0,
    val description: String = "",
    val series: String = "",
    @SerialName("series_number") val seriesNumber: String = "",
    val place: String = "",
    val subjects: List<String> = emptyList(),
    val genres: List<String> = emptyList(),
    val dimensions: String = "",
    val binding: String = "",
    val illustrations: String = "",
    @SerialName("original_language") val originalLanguage: String = "",
    val price: String = "",
    val classification: List<String> = emptyList(),
    val audience: String = "",
    @SerialName("catalogue_notes") val catalogueNotes: List<String> = emptyList(),
    val contents: List<String> = emptyList(),
    val links: Map<String, String> = emptyMap(),
    val identifiers: Map<String, String> = emptyMap(),
    @SerialName("field_sources") val fieldSources: Map<String, String> = emptyMap(),
    val sources: List<String> = emptyList(),
    @SerialName("cover_urls") val coverUrls: List<String> = emptyList(),
    val format: String = "",
    val runtime: Int = 0,
    val tracks: List<Track> = emptyList(),
    val country: String = "",
    val region: String = "",
    @SerialName("audio_languages") val audioLanguages: List<String> = emptyList(),
    @SerialName("subtitle_languages") val subtitleLanguages: List<String> = emptyList(),
    @SerialName("age_rating") val ageRating: String = "",
    /** The new item's "extra" object, ready from the NAS (any field it knows). */
    val details: JsonObject? = null,
)

@Serializable
data class Attempt(val source: String = "", val label: String = "", val result: String = "", val detail: String = "", val ms: Long = 0)

@Serializable
data class Ownership(
    @SerialName("item_id") val itemId: String,
    val title: String = "",
    val state: String = "",
    val location: String = "",
    val copies: Int = 0,
)

/** One family item found by "Check in library" (ADD-170). */
@Serializable
data class Owned(
    @SerialName("item_id") val itemId: String,
    val title: String = "",
    val state: String = "",
    val location: String = "",
    @SerialName("former_reason") val formerReason: String = "",
    val copies: Int = 0,
    val match: String = "",
    val people: String = "",
    @SerialName("published_year") val year: Int = 0,
    val publisher: String = "",
    val codes: List<String> = emptyList(),
)

@Serializable
data class CheckResult(val owned: List<Owned> = emptyList())

@Serializable
data class CheckInput(val codes: List<String>, val title: String)

@Serializable
data class LookupResult(
    val code: Code = Code(),
    val valid: Boolean = false,
    val candidate: Record? = null,
    val others: List<Record> = emptyList(),
    val attempts: List<Attempt> = emptyList(),
    @SerialName("cover_urls") val coverUrls: List<String> = emptyList(),
    val owned: Ownership? = null,
    /** API 1.6: open loans of the owned item, for "Returned by Anna?" (LEND-040). */
    val loans: List<Loan> = emptyList(),
    /** API 1.3 (ADD-190): what the company's other barcodes usually are. */
    val distributor: Distributor? = null,
)

/** ADD-190: the GS1 company prefix of an unknown product barcode. */
@Serializable
data class Distributor(
    val prefix: String = "",
    val family: String = "",
    val labels: List<String> = emptyList(),
    val seen: Int = 0,
    val country: String = "",
)

@Serializable
data class Candidates(val candidates: List<Record> = emptyList(), val attempts: List<Attempt> = emptyList())

@Serializable
data class Box(val x: Int = 0, val y: Int = 0, val w: Int = 0, val h: Int = 0)

@Serializable
data class Found(val code: String, val box: Box? = null)

@Serializable
data class Recognition(
    val kind: String = "none",
    val codes: List<Found> = emptyList(),
    val text: List<String> = emptyList(),
    val hint: String = "",
    @SerialName("ocr_available") val ocrAvailable: Boolean = false,
)

@Serializable
data class RecognizeResponse(val recognition: Recognition = Recognition(), val lookup: LookupResult? = null, val debug: DebugInfo? = null)

/** NFR-200: timings of one photo on the NAS, only while debug mode is on. */
@Serializable
data class DebugInfo(@SerialName("total_ms") val totalMs: Long = 0, val steps: List<DebugStep> = emptyList(), val lines: List<String> = emptyList())

@Serializable
data class DebugStep(val name: String = "", val ms: Long = 0, val note: String = "")

@Serializable
data class Refresh(val lookup: LookupResult? = null, val changes: Map<String, List<JsonElement>> = emptyMap())
