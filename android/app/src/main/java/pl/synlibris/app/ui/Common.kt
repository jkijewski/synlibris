package pl.synlibris.app.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import pl.synlibris.app.R
import pl.synlibris.app.data.ApiException
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon

// APP-130: AA contrast in both themes; text follows the system font size.
private val Light = lightColorScheme(primary = Color(0xFF1F4E79), onPrimary = Color.White, secondary = Color(0xFF6B4E16), error = Color(0xFFA4161A))
private val Dark = darkColorScheme(primary = Color(0xFF8CB8E6), onPrimary = Color(0xFF0D1520), secondary = Color(0xFFE2C27F), error = Color(0xFFFF8A8A))

@Composable
fun SynTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = if (isSystemInDarkTheme()) Dark else Light, content = content)
}

/** A spinner with a message, announced to TalkBack (APP-110, APP-120). */
@Composable
fun Busy(text: String, modifier: Modifier = Modifier, onCancel: (() -> Unit)? = null) {
    Column(
        modifier.fillMaxWidth().padding(24.dp).semantics { liveRegion = LiveRegionMode.Polite },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        CircularProgressIndicator()
        Text(text, textAlign = TextAlign.Center)
        // after 5 s say why it takes long; requests wait up to 30 s
        var slow by rememberSaveable { mutableStateOf(false) }
        LaunchedEffect(Unit) {
            kotlinx.coroutines.delay(5_000)
            slow = true
        }
        if (slow) Text(stringResource(R.string.still_working), textAlign = TextAlign.Center, style = MaterialTheme.typography.bodySmall)
        onCancel?.let { Button(onClick = it) { Text(stringResource(R.string.cancel)) } }
    }
}

/**
 * NFR-200 debug mode, switched by the owner in the web UI and read at start.
 * Only a test build of the NAS can switch it on: release builds have no debug
 * mode, so people using a release never see these details.
 */
object DebugMode {
    var on by mutableStateOf(false)
    /** What the last photo or lookup took, shown under the scan screen. */
    var last by mutableStateOf("")

    fun describe(e: Throwable): String = generateSequence(e) { it.cause }.take(3)
        .joinToString(" ← ") { it.javaClass.simpleName + (it.message?.let { m -> ": $m" } ?: "") }
}

/** One line of debug text, only in debug mode. */
@Composable
fun DebugLine(text: String) {
    if (DebugMode.on && text.isNotEmpty()) Text("Debug: $text", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.tertiary)
}

/** "NAS not reachable" with Retry (APP-010) or the NAS's own message. */
@Composable
fun ErrorBox(error: Throwable, onRetry: (() -> Unit)?) {
    Column(
        Modifier.fillMaxWidth().padding(24.dp).semantics { liveRegion = LiveRegionMode.Assertive },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (error is ApiException.Unreachable) {
            Text(stringResource(R.string.nas_unreachable), style = MaterialTheme.typography.titleMedium)
            Text(stringResource(R.string.nas_unreachable_help), textAlign = TextAlign.Center)
        } else {
            Text(stringResource(R.string.error_with, error.message ?: ""), color = MaterialTheme.colorScheme.error, textAlign = TextAlign.Center)
        }
        DebugLine(DebugMode.describe(error))
        onRetry?.let { Button(onClick = it) { Text(stringResource(R.string.retry)) } }
    }
}

@Composable
fun mediaLabel(type: String): String {
    val id = when (type) {
        "book" -> R.string.mt_book; "comic" -> R.string.mt_comic; "periodical" -> R.string.mt_periodical
        "cd" -> R.string.mt_cd; "vinyl" -> R.string.mt_vinyl; "cassette" -> R.string.mt_cassette
        "vhs" -> R.string.mt_vhs; "vcd" -> R.string.mt_vcd; "dvd" -> R.string.mt_dvd; "bluray" -> R.string.mt_bluray
        "box" -> R.string.mt_box; "game" -> R.string.mt_game; "other" -> R.string.mt_other
        else -> return pl.synlibris.app.data.MediaTypes.label(type) // a type this app does not know yet
    }
    return stringResource(id)
}

@Composable
fun statusLabel(s: String): String = stringResource(
    when (s) {
        "lent_out" -> R.string.st_lent_out; "borrowed" -> R.string.st_borrowed; "former" -> R.string.st_former
        "all", "current" -> R.string.st_all; else -> R.string.st_in_library
    }
)

/** Cover loaded through the NAS only (never from an outside URL); the title is the description (APP-120). */
@Composable
fun Cover(model: AppModel, id: String, title: String, hasCover: Boolean, mediaType: String, thumb: Boolean, size: Dp, refreshKey: Int = 0,
          onClickLabel: String? = null, onClick: (() -> Unit)? = null) {
    var bmp by remember(id, refreshKey) { mutableStateOf<android.graphics.Bitmap?>(null) }
    LaunchedEffect(id, hasCover, refreshKey) {
        val api = model.api
        if (hasCover && api != null) bmp = model.covers.get(api, id, thumb)
    }
    val desc = stringResource(R.string.cover_of, title)
    val b = bmp
    val tap = if (onClick != null) Modifier.clickable(onClickLabel = onClickLabel, role = Role.Button, onClick = onClick) else Modifier
    if (b != null) {
        Image(b.asImageBitmap(), contentDescription = desc, modifier = Modifier.size(size, size * 1.5f).then(tap), contentScale = ContentScale.Crop)
    } else {
        Box(
            Modifier.size(size, size * 1.5f).background(MaterialTheme.colorScheme.surfaceVariant).then(tap).semantics(mergeDescendants = true) {},
            contentAlignment = Alignment.Center,
        ) { Text(mediaLabel(mediaType), style = MaterialTheme.typography.labelSmall, textAlign = TextAlign.Center) }
    }
}

/** The whole cover, as wide as the screen and not cropped; tapping it goes back to the small one. */
@Composable
fun CoverLarge(model: AppModel, id: String, title: String, refreshKey: Int = 0, onClick: () -> Unit) {
    var bmp by remember(id, refreshKey) { mutableStateOf<android.graphics.Bitmap?>(null) }
    LaunchedEffect(id, refreshKey) {
        val api = model.api
        if (api != null) bmp = model.covers.get(api, id, false)
    }
    val b = bmp ?: return
    Image(
        b.asImageBitmap(), contentDescription = stringResource(R.string.cover_of, title),
        modifier = Modifier.fillMaxWidth().aspectRatio(b.width.toFloat() / b.height.coerceAtLeast(1))
            .clickable(onClickLabel = stringResource(R.string.cover_shrink), role = Role.Button, onClick = onClick),
        contentScale = ContentScale.Fit,
    )
}

@Composable
fun Centered(content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { content() }
}

@Composable
fun RowGap(content: @Composable () -> Unit) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) { content() }
}

/** A copy's status as a coloured round icon (green in library, amber lent out, blue borrowed, grey former); the label is read out by TalkBack. */
@Composable
fun StatusIcon(status: String) {
    val bg: Color
    val fg: Color
    val icon: ImageVector
    when (status) {
        "lent_out" -> { bg = statusColor(status); fg = Color(0xFF1F1F1F); icon = Icons.AutoMirrored.Filled.ArrowForward }
        "borrowed" -> { bg = statusColor(status); fg = Color.White; icon = Icons.AutoMirrored.Filled.ArrowBack }
        "former" -> { bg = statusColor(status); fg = Color.White; icon = Icons.Filled.Close }
        else -> { bg = statusColor(status); fg = Color.White; icon = Icons.Filled.Check }
    }
    val label = statusLabel(status)
    Box(
        Modifier.size(32.dp).background(bg, CircleShape).semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) { Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(20.dp)) }
}


/** The library row's dot: the copy status that matters most (in library first); its word is read out by TalkBack. */
@Composable
fun StatusDot(statuses: List<String>, modifier: Modifier = Modifier) {
    val st = listOf("in_library", "lent_out", "borrowed", "former").firstOrNull { it in statuses } ?: return
    val label = statusLabel(st)
    Box(modifier.size(10.dp).background(statusColor(st), CircleShape).semantics { contentDescription = label })
}

fun statusColor(status: String): Color = when (status) {
    "lent_out" -> Color(0xFFF9A825)
    "borrowed" -> Color(0xFF1565C0)
    "former" -> Color(0xFF757575)
    else -> Color(0xFF2E7D32)
}

/** Readable names of the catalogues a record or cover came from. */
private val SOURCE_NAMES = mapOf(
    "own_photo" to "your photo", "manual" to "entered by hand", "bn" to "Biblioteka Narodowa", "eisbn" to "e-ISBN",
    "dnb" to "DNB", "bnf" to "BnF", "loc" to "Library of Congress", "bne" to "BNE", "oria" to "Oria", "obv" to "OBV",
    "swisscovery" to "swisscovery", "libris" to "LIBRIS", "ndl" to "NDL", "openlibrary" to "Open Library",
    "googlebooks" to "Google Books", "musicbrainz" to "MusicBrainz", "discogs" to "Discogs", "tmdb" to "TMDB",
    "hardcover" to "Hardcover", "theaudiodb" to "TheAudioDB", "fanarttv" to "fanart.tv",
)

fun sourceName(name: String): String = SOURCE_NAMES[name] ?: name

/** A catalogue's language code (pol, eng, de …) as an English name, e.g. Polish. */
fun languageName(code: String): String =
    java.util.Locale.forLanguageTag(code).getDisplayLanguage(java.util.Locale.ENGLISH).ifEmpty { code }
