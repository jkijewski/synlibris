package pl.synlibris.app.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import pl.synlibris.app.R
import pl.synlibris.app.data.ShareInput
import pl.synlibris.app.data.Wish
import java.time.ZonedDateTime

private fun stars(n: Int) = "★★★".take(n.coerceIn(1, 3)) + "☆☆☆".take(3 - n.coerceIn(1, 3))

/**
 * My own wishlist (WISH-010, WISH-040, WISH-050). Nobody else sees it, not
 * even the owner; Share shows all of it as a QR code or a link (SHARE-045).
 * Items are added with the scan purpose Wishlist.
 */
@Composable
fun WishlistScreen(m: AppModel) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var closed by rememberSaveable { mutableStateOf(false) }
    val wishes = remember { mutableStateListOf<Wish>() }
    var loading by rememberSaveable { mutableStateOf(true) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    var message by rememberSaveable { mutableStateOf("") }
    var open by remember { mutableStateOf<Wish?>(null) }
    LaunchedEffect(closed, attempt) {
        loading = true; error = null
        try { val l = api.wishes(closed).entries; wishes.clear(); wishes.addAll(l) } catch (e: Exception) { error = e } finally { loading = false }
    }
    fun act(done: String, block: suspend () -> Unit) {
        error = null; message = ""
        scope.launch { try { block(); message = done; attempt++ } catch (e: Exception) { error = e } }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(stringResource(R.string.nav_wishlist), style = MaterialTheme.typography.headlineSmall)
        Text(stringResource(R.string.wish_help), style = MaterialTheme.typography.bodySmall)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = { m.purpose = Purpose.WISHLIST; m.scanNote = ""; m.root(Screen.Scan) }, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.wish_scan)) }
            if (m.sharesOn) OutlinedButton(onClick = { m.go(Screen.WishShare) }, enabled = wishes.isNotEmpty() || closed, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.wish_share)) }
        }
        TabRow(selectedTabIndex = if (closed) 1 else 0) {
            Tab(selected = !closed, onClick = { closed = false }, text = { Text(stringResource(R.string.wish_open)) })
            Tab(selected = closed, onClick = { closed = true }, text = { Text(stringResource(R.string.wish_closed)) })
        }
        if (message.isNotEmpty()) Text(message, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        error?.let { ErrorBox(it) { attempt++ } }
        when {
            loading && wishes.isEmpty() -> Busy(stringResource(R.string.loading))
            wishes.isEmpty() -> Text(stringResource(if (closed) R.string.wish_none_closed else R.string.wish_none))
            else -> wishes.forEach { w -> WishRow(m, w) { open = w } }
        }
    }
    open?.let { w ->
        WishDialog(m, w, onDismiss = { open = null }, onChanged = { done -> open = null; message = done; attempt++ },
            onLibrary = { itemId -> open = null; m.libraryVersion++; m.go(Screen.Item(itemId)) }, onError = { open = null; error = it })
    }
}

@Composable
private fun WishCover(m: AppModel, w: Wish) {
    var bmp by remember(w.id) { mutableStateOf<android.graphics.Bitmap?>(null) }
    LaunchedEffect(w.id, w.hasCover) { val api = m.api; if (w.hasCover && api != null) bmp = m.covers.wish(api, w.id) }
    val b = bmp
    if (b != null) Image(b.asImageBitmap(), contentDescription = stringResource(R.string.cover_of, w.title), modifier = Modifier.size(48.dp, 72.dp), contentScale = ContentScale.Crop)
    else Box(Modifier.size(48.dp, 72.dp).background(MaterialTheme.colorScheme.surfaceVariant), contentAlignment = Alignment.Center) {
        Text(mediaLabel(w.mediaType), style = MaterialTheme.typography.labelSmall, textAlign = TextAlign.Center)
    }
}

@Composable
private fun WishRow(m: AppModel, w: Wish, onClick: () -> Unit) {
    val starsDesc = stringResource(R.string.wish_stars, w.priority)
    Card(onClick = onClick, modifier = Modifier.fillMaxWidth()) {
        Row(Modifier.padding(8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            WishCover(m, w)
            Column(Modifier.weight(1f)) {
                Text(stars(w.priority), color = MaterialTheme.colorScheme.tertiary, modifier = Modifier.semantics { contentDescription = starsDesc })
                Text(w.title, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (w.people.isNotEmpty()) Text(w.people, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(listOf(mediaLabel(w.mediaType), w.edition, w.publisher, w.year.takeIf { it > 0 }?.toString() ?: "").filter { it.isNotEmpty() }.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall)
                if (w.note.isNotEmpty()) Text("“${w.note}”", style = MaterialTheme.typography.bodySmall, fontStyle = FontStyle.Italic)
                // WISH-050: the family has it now (someone else may have bought it)
                if (w.inLibrary && w.closedAt.isEmpty()) Text(stringResource(R.string.wish_in_library), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary)
                if (w.closedAt.isNotEmpty()) Text(stringResource(if (w.closedReason == "got") R.string.wish_r_got else R.string.wish_r_removed) + " · " + localTime(w.closedAt),
                    style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}

/** One wish: edit priority, note, where seen and price; add to the library, got it, remove, or back on the list. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun WishDialog(m: AppModel, w: Wish, onDismiss: () -> Unit, onChanged: (String) -> Unit, onLibrary: (String) -> Unit, onError: (Throwable) -> Unit) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var priority by remember { mutableIntStateOf(w.priority) }
    var note by remember { mutableStateOf(w.note) }
    var where by remember { mutableStateOf(w.whereSeen) }
    var price by remember { mutableStateOf(w.price) }
    val saved = stringResource(R.string.saved)
    val gotDone = stringResource(R.string.wish_closed_got)
    val removedDone = stringResource(R.string.wish_closed_removed)
    val restored = stringResource(R.string.wish_restored)
    fun run(block: suspend () -> Unit) { scope.launch { try { block() } catch (e: Exception) { onError(e) } } }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(w.title, maxLines = 2, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (w.codes.isNotEmpty()) Text(w.codes.joinToString(", "), style = MaterialTheme.typography.bodySmall)
                if (w.closedAt.isEmpty()) {
                    Text(stringResource(R.string.wish_priority), style = MaterialTheme.typography.titleSmall)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf(3, 2, 1).forEach { p -> FilterChip(selected = priority == p, onClick = { priority = p }, label = { Text(stars(p)) },
                            modifier = Modifier.semantics { contentDescription = "$p" }) }
                    }
                    OutlinedTextField(note, { note = it.take(500) }, label = { Text(stringResource(R.string.wish_note)) }, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(where, { where = it.take(300) }, label = { Text(stringResource(R.string.wish_where)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(price, { price = it.take(50) }, label = { Text(stringResource(R.string.wish_price)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedButton(onClick = { run { onLibrary(api.wishToLibrary(w.id).id) } }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.wish_to_library)) }
                    OutlinedButton(onClick = { run { api.closeWish(w.id, "got"); onChanged(gotDone) } }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.wish_got)) }
                    TextButton(onClick = { run { api.closeWish(w.id, "removed"); onChanged(removedDone) } }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.wish_remove)) }
                } else {
                    OutlinedButton(onClick = { run { api.restoreWish(w.id); onChanged(restored) } }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.wish_restore)) }
                    if (w.closedItemId.isNotEmpty()) TextButton(onClick = { onDismiss(); m.go(Screen.Item(w.closedItemId)) }) { Text(stringResource(R.string.open_item)) }
                }
            }
        },
        confirmButton = {
            if (w.closedAt.isEmpty()) Button(onClick = {
                run { api.patchWish(w.id, mapOf("priority" to priority, "note" to note.trim(), "where_seen" to where.trim(), "price" to price.trim())); onChanged(saved) }
            }) { Text(stringResource(R.string.save)) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}

private val WISH_VALIDITIES = listOf("1d", "7d", "30d", "60d")

/** Share my wishlist, all of it, for 1, 7, 30 or 60 days (SHARE-020, SHARE-045). */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun WishShareScreen(m: AppModel) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var validity by rememberSaveable { mutableStateOf("30d") }
    var busy by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(stringResource(R.string.wish_share_title), style = MaterialTheme.typography.headlineSmall)
        Text(stringResource(R.string.wish_share_help))
        Text(stringResource(R.string.share_valid_for), style = MaterialTheme.typography.titleSmall)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            WISH_VALIDITIES.forEach { v ->
                FilterChip(selected = validity == v, onClick = { validity = v }, label = { Text(stringResource(when (v) {
                    "1d" -> R.string.share_1d; "7d" -> R.string.share_7d; "30d" -> R.string.share_30d; else -> R.string.share_60d })) })
            }
        }
        if (busy) Busy(stringResource(R.string.share_creating))
        else Button(onClick = {
            busy = true; error = null
            scope.launch {
                try {
                    val offset = ZonedDateTime.now().offset.totalSeconds / 60
                    m.replace(Screen.ShareQr(api.createShare(ShareInput(kind = "wishlist", validity = validity, utcOffsetMinutes = offset))))
                } catch (e: Exception) { error = e } finally { busy = false }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.wish_share_go)) }
        error?.let { ErrorBox(it, null) }
    }
}

/**
 * After adding an item (WISH-040), on the item screen: my wishes that closed
 * by themselves (with Undo), and those to ask about ("This is on your
 * wishlist. Remove it?"). Only my own wishlist is ever mentioned.
 */
@Composable
fun WishNoticeCard(m: AppModel) {
    val n = m.wishNotice ?: return
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var error by remember { mutableStateOf<Throwable?>(null) }
    fun drop(w: Wish) {
        val left = n.copy(closed = n.closed - w, ask = n.ask - w)
        m.wishNotice = if (left.closed.isEmpty() && left.ask.isEmpty()) null else left
    }
    Card(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite }) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            n.closed.forEach { w ->
                Text(stringResource(R.string.wish_auto_closed, w.title))
                Row { TextButton(onClick = { scope.launch { try { api.restoreWish(w.id); drop(w) } catch (e: Exception) { error = e } } }) { Text(stringResource(R.string.undo)) }
                    TextButton(onClick = { drop(w) }) { Text(stringResource(R.string.ok)) } }
            }
            n.ask.forEach { w ->
                Text(stringResource(R.string.wish_q_remove, w.title))
                Row {
                    TextButton(onClick = { scope.launch { try { api.closeWish(w.id, "got"); drop(w) } catch (e: Exception) { error = e } } }) { Text(stringResource(R.string.wish_q_yes)) }
                    TextButton(onClick = { drop(w) }) { Text(stringResource(R.string.wish_q_keep)) }
                }
            }
            error?.let { ErrorBox(it, null) }
        }
    }
}
