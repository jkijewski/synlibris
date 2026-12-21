package pl.synlibris.app.data

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class MediaType(val name: String, val label: String = "", val family: String = "")

@Serializable
data class MediaFamily(
    val name: String,
    val label: String = "",
    @SerialName("not_done") val notDone: String = "",
    val partly: String = "",
    val done: String = "",
)

@Serializable
data class MediaTypeList(val types: List<MediaType> = emptyList(), val families: List<MediaFamily> = emptyList())

/**
 * Media types and families (CAT-020) come from the NAS (GET media-types), so
 * a type added there needs no new app. The built-in list is this version's
 * answer, used until the NAS has answered.
 */
object MediaTypes {
    private val builtIn = MediaTypeList(
        types = listOf(
            MediaType("book", "Book", "book"), MediaType("comic", "Comic", "book"), MediaType("periodical", "Periodical", "book"),
            MediaType("cd", "CD", "music"), MediaType("vinyl", "Vinyl", "music"), MediaType("cassette", "Cassette", "music"),
            MediaType("vhs", "VHS", "film"), MediaType("vcd", "VCD", "film"), MediaType("dvd", "DVD", "film"), MediaType("bluray", "Blu-ray", "film"),
            MediaType("box", "Box set", "other"), MediaType("game", "Game", "other"), MediaType("other", "Other", "other"),
        ),
        families = listOf(
            MediaFamily("book", "Books", "Not read", "Partly read", "Read"),
            MediaFamily("music", "Music", "Not listened", "Partly listened", "Listened"),
            MediaFamily("film", "Films", "Not watched", "Partly watched", "Watched"),
            MediaFamily("other", "Other", "Not used", "Partly used", "Used"),
        ),
    )
    var list by mutableStateOf(builtIn)
    val types: List<MediaType> get() = list.types
    val families: List<MediaFamily> get() = list.families

    fun familyOf(type: String): String = types.firstOrNull { it.name == type }?.family ?: ""
    fun label(type: String): String = types.firstOrNull { it.name == type }?.label ?: type
    fun family(name: String): MediaFamily = families.firstOrNull { it.name == name } ?: families.first()

    suspend fun load(api: Api) {
        runCatching { api.mediaTypes() }.getOrNull()?.takeIf { it.types.isNotEmpty() }?.let { list = it }
    }
}

/** Friendly names of identifier kinds (the web UI shows the same). */
fun kindLabel(kind: String): String = when (kind) {
    "isbn13" -> "ISBN-13"; "isbn10" -> "ISBN-10"; "ean" -> "EAN barcode"; "upc" -> "UPC barcode"; "issn" -> "ISSN"
    "catalogue_no" -> "Catalogue no."; "bn_id" -> "BN record no."; "dnb_id" -> "DNB record no."; "ol_id" -> "Open Library ID"
    "discogs_id" -> "Discogs release"; "musicbrainz_id" -> "MusicBrainz release"; "tmdb_id" -> "TMDB film"; "imdb_id" -> "IMDb ID"
    else -> kind
}
