package pl.synlibris.app.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import pl.synlibris.app.R
import pl.synlibris.app.data.Code
import pl.synlibris.app.data.Contributor
import pl.synlibris.app.data.ItemInput
import pl.synlibris.app.data.LookupResult
import pl.synlibris.app.data.MEDIA_TYPES
import pl.synlibris.app.data.Photos
import pl.synlibris.app.data.Record
import pl.synlibris.app.data.defaultMedia
import pl.synlibris.app.data.identifiers
import pl.synlibris.app.data.toInput

/** Confirmation card (ADD-040): what was found, from where, and whether we have it. */
@Composable
fun ResultScreen(m: AppModel, r: LookupResult) {
    val api = m.api ?: return
    val c = r.candidate ?: return
    val scope = rememberCoroutineScope()
    var busy by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        RecordCard(c)
        DebugLine(DebugMode.last)
        Text(stringResource(R.string.sources, c.sources.ifEmpty { listOf(c.source) }.map(::sourceName).distinct().joinToString(", ")), style = MaterialTheme.typography.bodySmall)
        r.owned?.let { o ->
            Card(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive }) {
                Column(Modifier.padding(12.dp)) {
                    Text(stringResource(when (o.state) { "had" -> R.string.owned_had; "borrowed" -> R.string.owned_borrowed; else -> R.string.owned_have }), style = MaterialTheme.typography.titleSmall)
                    Text(o.title + if (o.location.isNotEmpty()) " · " + o.location else "")
                    TextButton(onClick = { m.go(Screen.Item(o.itemId, fromScan = true)) }) { Text(stringResource(R.string.open_item)) }
                }
            }
        }
        // LEND-040: scanning a lent-out item asks "Returned by Anna?" instead of adding it again
        val lent = r.loans.firstOrNull { it.direction == "out" }
        if (lent != null && m.canEdit && m.purpose == Purpose.ADD) {
            Card(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive }) {
                Column(Modifier.padding(12.dp)) {
                    Text(stringResource(R.string.ln_return_q, lent.friendName), style = MaterialTheme.typography.titleMedium)
                    Text(dueWords(lent), style = MaterialTheme.typography.bodySmall)
                    Button(onClick = {
                        busy = true
                        scope.launch {
                            try {
                                api.returnLoan(lent.id, "")
                                m.libraryVersion++
                                m.stack.removeAt(m.stack.lastIndex)
                                m.go(Screen.Item(lent.itemId, fromScan = true))
                            } catch (e: Exception) { error = e } finally { busy = false }
                        }
                    }, enabled = !busy) { Text(stringResource(R.string.ln_yes)) }
                }
            }
        }
        val borrowing = m.purpose == Purpose.BORROWED
        error?.let { ErrorBox(it, null) }
        if (busy) Busy(stringResource(R.string.loading))
        else if (m.canEdit && m.purpose == Purpose.WISHLIST) {
            // WISH-010: on my own wishlist; nothing joins the library (WISH-050: a warning when we have it)
            val added = stringResource(R.string.wish_added_note, c.title)
            Button(onClick = {
                busy = true
                scope.launch {
                    try {
                        api.addWish(pl.synlibris.app.data.WishInput(item = c.toInput(r.code, r.coverUrls.ifEmpty { c.coverUrls })))
                        m.scanNote = added
                        m.root(Screen.Scan)
                    } catch (e: Exception) { error = e } finally { busy = false }
                }
            }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(if (r.owned?.state == "have") R.string.wish_add_anyway else R.string.wish_add)) }
        }
        else if (m.canEdit && borrowing) Button(onClick = {
            // LEND-050: the item joins the library as a borrowed copy, then friend and date
            busy = true
            scope.launch {
                try {
                    val o = r.owned
                    val target = if (o != null && o.state != "had") LendTarget(o.itemId, o.title)
                        else api.createItem(c.toInput(r.code, r.coverUrls.ifEmpty { c.coverUrls }).copy(copy = pl.synlibris.app.data.CopyIn("borrowed"))).let { LendTarget(it.id, it.title) }
                    m.libraryVersion++
                    m.stack.removeAt(m.stack.lastIndex)
                    m.go(Screen.Lend("in", listOf(target), fromScan = true))
                } catch (e: Exception) { error = e } finally { busy = false }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.ln_add_borrowed)) }
        else if (m.canEdit) Button(onClick = {
            busy = true
            scope.launch {
                try {
                    val o = r.owned
                    val item = if (o != null && o.state == "have") api.addCopy(o.itemId) else api.createItem(c.toInput(r.code, r.coverUrls.ifEmpty { c.coverUrls }))
                    m.wishNotice = item.wishlist // WISH-040
                    m.libraryVersion++
                    m.stack.removeAt(m.stack.lastIndex)
                    // ADD-150: no cover from the catalogues → ask for a photo
                    if (!item.hasCover && r.coverUrls.isEmpty() && c.coverUrls.isEmpty()) m.go(Screen.CoverPhoto(item.id, item.title, fromScan = true, reusePhoto = true)) else m.go(Screen.Item(item.id, fromScan = true))
                } catch (e: Exception) {
                    error = e
                } finally {
                    busy = false
                }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(if (r.owned?.state == "have") R.string.add_another_copy else R.string.add_to_library)) }
    }
}

@Composable
fun RecordCard(c: Record) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(c.title, style = MaterialTheme.typography.titleLarge)
            if (c.subtitle.isNotEmpty()) Text(c.subtitle)
            if (c.people.isNotEmpty()) Text(c.people.take(5).joinToString(", ") { it.name })
            Text(listOf(c.mediaType.takeIf { it.isNotEmpty() }?.let { mediaLabel(it) } ?: "", c.publisher, c.year.takeIf { it > 0 }?.toString() ?: "", c.series,
                if (c.pages > 0) "${c.pages} pages" else "", if (c.runtime > 0) "${c.runtime} min" else "").filter { it.isNotEmpty() }.joinToString(" · "))
            val rec = listOf(c.format, c.identifiers["catalogue_no"] ?: "", if (c.tracks.isNotEmpty()) pluralStringResource(R.plurals.tracks_n, c.tracks.size, c.tracks.size) else "").filter { it.isNotEmpty() }
            if (rec.isNotEmpty()) Text(rec.joinToString(" · "), style = MaterialTheme.typography.bodySmall)
            val more = listOf(c.genres.joinToString(", "), c.dimensions, c.binding).filter { it.isNotEmpty() }
            if (more.isNotEmpty()) Text(more.joinToString(" · "), style = MaterialTheme.typography.bodySmall)
        }
    }
}

/** Not found (ADD-010, ADD-110, ADD-130): what was tried, other ways first, manual entry last. */
@Composable
fun NotFoundScreen(m: AppModel, s: Screen.NotFound) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    val words = s.words.filter { it.isNotBlank() }
    var title by remember { mutableStateOf(words.firstOrNull() ?: "") }
    var author by remember { mutableStateOf(words.drop(1).firstOrNull() ?: "") }
    var busy by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var cands by remember { mutableStateOf<List<Record>?>(null) }
    val isRecord = s.code?.cls == "music_or_film"
    // CAT-020: which sources to ask; a record barcode suggests music
    var media by remember { mutableStateOf(s.media.ifEmpty { if (isRecord) "music" else "book" }) }
    var catno by rememberSaveable { mutableStateOf("") }
    fun search() {
        busy = true; error = null
        scope.launch {
            try { cands = api.search(title, if (media == "film") "" else author, media, s.code?.ean13.orEmpty()).candidates } catch (e: Exception) { error = e } finally { busy = false }
        }
    }
    fun lookupCatNo() {
        busy = true; error = null
        scope.launch {
            try {
                val r = api.catno(catno.trim(), media)
                if (r.candidate != null) m.go(Screen.Result(r.copy(code = s.code ?: Code()))) else cands = emptyList()
            } catch (e: Exception) { error = e } finally { busy = false }
        }
    }
    // ADD-080: text read from a cover or title page goes straight into a title search
    // (ADD-190: also with the barcode that was not found, for the disc's cover)
    LaunchedEffect(Unit) { if (title.isNotBlank()) search() }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        DebugLine(DebugMode.last)
        Text(stringResource(R.string.not_found_title), style = MaterialTheme.typography.headlineSmall, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Assertive })
        when (s.hint) {
            "invalid" -> Text(stringResource(R.string.invalid_code))
            "ocr" -> { Text(stringResource(R.string.nothing_recognised)); Text(stringResource(R.string.ocr_unavailable), style = MaterialTheme.typography.bodySmall) }
            "" -> {}
            else -> { Text(stringResource(R.string.nothing_recognised)); Text(stringResource(if (isRecord) R.string.hint_records else R.string.hint_books)) }
        }
        s.lookup?.attempts?.takeIf { it.isNotEmpty() }?.let { at ->
            Text(stringResource(R.string.tried), style = MaterialTheme.typography.titleSmall)
            at.forEach { Text("• ${it.label}: ${it.result.replace('_', ' ')}", style = MaterialTheme.typography.bodySmall) }
        }
        OutlinedButton(onClick = { m.root(Screen.Scan) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.retake_photo)) }

        Text(stringResource(R.string.search_by_words), style = MaterialTheme.typography.titleMedium)
        Text(stringResource(R.string.search_for), style = MaterialTheme.typography.bodySmall)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("book" to R.string.fam_book, "music" to R.string.fam_music, "film" to R.string.fam_film).forEach { (k, label) ->
                FilterChip(selected = media == k, onClick = { media = k; cands = null }, label = { Text(stringResource(label)) })
            }
        }
        OutlinedTextField(title, { title = it }, label = { Text(stringResource(R.string.title)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        if (media != "film") OutlinedTextField(author, { author = it }, label = { Text(stringResource(if (media == "music") R.string.artist else R.string.author)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        if (words.size > 1) {
            Text(stringResource(R.string.text_on_photo), style = MaterialTheme.typography.bodySmall)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                words.take(12).forEach { w ->
                    AssistChip(onClick = { title = w }, label = { Text(w, maxLines = 1) },
                        modifier = Modifier.semantics { contentDescription = "Use as title: $w" })
                }
            }
        }
        Button(onClick = { search() }, enabled = !busy && (title.isNotBlank() || author.isNotBlank()), modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.search)) }
        if (media != "book") {
            // ADD-140: older records and films without a barcode
            OutlinedTextField(catno, { catno = it }, label = { Text(stringResource(R.string.catno)) }, supportingText = { Text(stringResource(R.string.catno_help)) },
                singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedButton(onClick = { lookupCatNo() }, enabled = !busy && catno.isNotBlank(), modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.catno_lookup)) }
        }
        if (busy) Busy(stringResource(R.string.looking_up))
        error?.let { ErrorBox(it, null) }
        cands?.let { list ->
            // ADD-090: nothing is added until the user picks an edition
            Text(stringResource(if (list.isEmpty()) R.string.nothing_found else R.string.candidates), style = MaterialTheme.typography.titleMedium)
            list.forEach { c ->
                Card(onClick = { m.go(Screen.Result(LookupResult(code = s.code ?: Code(), valid = true, candidate = c))) }, modifier = Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(10.dp)) {
                        Text(c.title, style = MaterialTheme.typography.titleSmall)
                        Text(listOf(c.people.take(3).joinToString(", ") { it.name }, c.publisher, c.year.takeIf { it > 0 }?.toString() ?: "", c.format,
                            c.identifiers["catalogue_no"] ?: "", c.source).filter { it.isNotEmpty() }.joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
        // a wish is a specific item from the catalogues, never typed by hand
        if (m.canEdit && m.purpose != Purpose.WISHLIST) {
            Text(stringResource(R.string.manual_last), style = MaterialTheme.typography.bodySmall)
            TextButton(onClick = { m.go(Screen.Manual(s.code, title, author, when (media) { "music" -> "cd"; "film" -> "dvd"; else -> s.code.defaultMedia() })) }) { Text(stringResource(R.string.manual_entry)) }
        }
    }
}

/** Manual entry, pre-filled; title is the only required field (ADD-020). */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ManualScreen(m: AppModel, s: Screen.Manual) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var media by remember { mutableStateOf(s.media) }
    var title by remember { mutableStateOf(s.title) }
    var author by remember { mutableStateOf(s.author) }
    var publisher by rememberSaveable { mutableStateOf("") }
    var year by rememberSaveable { mutableStateOf("") }
    var code by remember { mutableStateOf(s.code?.let { it.isbn13.ifEmpty { it.ean13.ifEmpty { it.upc12.ifEmpty { it.issn } } } } ?: "") }
    var neverExpose by rememberSaveable { mutableStateOf(false) }
    var busy by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var expanded by rememberSaveable { mutableStateOf(false) }
    val titleMissing = stringResource(R.string.title_required)
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(stringResource(R.string.manual_entry), style = MaterialTheme.typography.headlineSmall)
        Text(stringResource(R.string.media_type), style = MaterialTheme.typography.labelLarge)
        androidx.compose.foundation.layout.Box {
            OutlinedButton(onClick = { expanded = true }, modifier = Modifier.fillMaxWidth()) { Text(mediaLabel(media)) }
            androidx.compose.material3.DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
                MEDIA_TYPES.forEach { t -> DropdownMenuItem(text = { Text(mediaLabel(t)) }, onClick = { media = t; expanded = false }) }
            }
        }
        OutlinedTextField(title, { title = it }, label = { Text(stringResource(R.string.title) + " *") }, isError = title.isBlank(), modifier = Modifier.fillMaxWidth())
        OutlinedTextField(author, { author = it }, label = { Text(stringResource(R.string.author)) }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(publisher, { publisher = it }, label = { Text(stringResource(R.string.publisher)) }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(year, { year = it.filter(Char::isDigit).take(4) }, label = { Text(stringResource(R.string.year)) },
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
        OutlinedTextField(code, { code = it }, label = { Text(stringResource(R.string.code)) }, modifier = Modifier.fillMaxWidth())
        Row(verticalAlignment = Alignment.CenterVertically) {
            Checkbox(neverExpose, { neverExpose = it })
            Text(stringResource(R.string.never_expose))
        }
        error?.let { ErrorBox(it, null) }
        if (busy) Busy(stringResource(R.string.loading)) else Button(onClick = {
            if (title.isBlank()) { error = IllegalArgumentException(titleMissing); return@Button }
            busy = true; error = null
            scope.launch {
                try {
                    val ids = s.code?.identifiers() ?: code.trim().takeIf { it.isNotEmpty() }?.let { listOf(pl.synlibris.app.data.Identifier(if (it.length == 13) "ean" else "catalogue_no", it)) } ?: emptyList()
                    val item = api.createItem(ItemInput(
                        mediaType = media, title = title.trim(), publisher = publisher.trim(), year = year.toIntOrNull() ?: 0,
                        enteredByHand = true, neverExpose = neverExpose,
                        contributors = author.trim().takeIf { it.isNotEmpty() }?.let { listOf(Contributor(it, "author")) } ?: emptyList(),
                        identifiers = ids,
                        copy = if (m.purpose == Purpose.BORROWED) pl.synlibris.app.data.CopyIn("borrowed") else null,
                    ))
                    m.libraryVersion++
                    if (m.purpose != Purpose.BORROWED) m.wishNotice = item.wishlist // WISH-040
                    m.stack.removeAt(m.stack.lastIndex)
                    if (m.purpose == Purpose.BORROWED) m.go(Screen.Lend("in", listOf(LendTarget(item.id, item.title)), fromScan = true)) // LEND-050
                    else m.go(Screen.CoverPhoto(item.id, item.title, fromScan = true, reusePhoto = true)) // ADD-020/ADD-157: ask for a cover photo
                } catch (e: Exception) {
                    error = e
                } finally {
                    busy = false
                }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.save)) }
    }
}

/** Cover photo (ADD-150): sent to the NAS, which crops and stores it. */
@Composable
fun CoverPhotoScreen(m: AppModel, s: Screen.CoverPhoto) {
    val api = m.api ?: return
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val taker = remember { PhotoTaker() }
    var busy by rememberSaveable { mutableStateOf("") }
    var error by remember { mutableStateOf<Throwable?>(null) }
    // ADD-155: the photo as taken and the NAS's straightened version, to choose from
    var original by remember { mutableStateOf<ByteArray?>(null) }
    var processed by remember { mutableStateOf<ByteArray?>(null) }
    var useProcessed by rememberSaveable { mutableStateOf(true) }
    // ADD-157: the photo already taken for the title search, offered before the camera
    var reused by remember { mutableStateOf(false) }
    fun done() { m.photoForCover = null; m.stack.removeAt(m.stack.lastIndex); m.go(Screen.Item(s.itemId, s.fromScan)) }
    val uploading = stringResource(R.string.step_uploading)
    val straightening = stringResource(R.string.straightening)
    LaunchedEffect(s.itemId) {
        val earlier = m.photoForCover.takeIf { s.reusePhoto } ?: return@LaunchedEffect
        busy = straightening
        // no cover shape found (or an older NAS): only the photo as taken is shown
        processed = runCatching { api.straighten(earlier) }.getOrNull()
        original = earlier
        reused = true
        useProcessed = processed != null
        busy = ""
    }
    fun upload(jpeg: ByteArray) {
        scope.launch {
            try {
                busy = uploading
                api.putCover(s.itemId, jpeg)
                m.photoForCover = null
                m.covers.forget(s.itemId)
                m.libraryVersion++
                done()
            } catch (e: Exception) { error = e } finally { busy = "" }
        }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(stringResource(when {
            processed != null -> R.string.choose_cover
            original != null -> R.string.reuse_cover
            else -> R.string.ask_cover
        }), style = MaterialTheme.typography.titleMedium)
        Text(s.title)
        error?.let { ErrorBox(it, null) }
        val o = original
        val p = processed
        when {
            busy.isNotEmpty() -> Busy(busy)
            o != null && (p != null || reused) -> {
                if (p != null) Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    CoverChoice(p, stringResource(R.string.cover_processed), useProcessed, Modifier.weight(1f)) { useProcessed = true }
                    CoverChoice(o, stringResource(R.string.cover_original), !useProcessed, Modifier.weight(1f)) { useProcessed = false }
                } else CoverPreview(o, Modifier.fillMaxWidth(0.6f).align(Alignment.CenterHorizontally))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = { upload(if (p != null && useProcessed) p else o) }, modifier = Modifier.weight(1f)) { Text(stringResource(if (reused) R.string.use_this_photo else R.string.save)) }
                    OutlinedButton(onClick = { m.photoForCover = null; reused = false; original = null; processed = null; useProcessed = true },
                        modifier = Modifier.weight(1f)) { Text(stringResource(if (reused) R.string.take_new_photo else R.string.retake)) }
                }
                if (reused) TextButton(onClick = { done() }, modifier = Modifier.align(Alignment.CenterHorizontally)) { Text(stringResource(R.string.skip)) }
            }
            s.reusePhoto && m.photoForCover != null -> Busy(straightening) // until the earlier photo is shown
            else -> {
                CameraView(emptySet(), paused = true, photoTaker = taker, modifier = Modifier.fillMaxWidth().aspectRatio(3f / 4f)) {}
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = {
                        error = null
                        scope.launch {
                            try {
                                // photo first: "busy" hides the preview and closes the camera
                                val (bytes, rot) = taker.take(context)
                                busy = straightening
                                val jpeg = withContext(Dispatchers.Default) { Photos.prepare(bytes, rot) }
                                // no cover shape found (or an older NAS): the photo is used as it is
                                val straight = runCatching { api.straighten(jpeg) }.getOrNull()
                                if (straight == null) upload(jpeg) else { original = jpeg; processed = straight; useProcessed = true; busy = "" }
                            } catch (e: Exception) { error = e; busy = "" }
                        }
                    }, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.cover_photo)) }
                    OutlinedButton(onClick = { done() }, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.skip)) }
                }
            }
        }
    }
}

/** The earlier photo alone, when the NAS found nothing to improve (ADD-157). */
@Composable
private fun CoverPreview(jpeg: ByteArray, modifier: Modifier) {
    val bmp = remember(jpeg) { android.graphics.BitmapFactory.decodeByteArray(jpeg, 0, jpeg.size)?.asImageBitmap() }
    if (bmp != null) Image(bmp, contentDescription = stringResource(R.string.cover_original), contentScale = ContentScale.Fit,
        modifier = modifier.aspectRatio(3f / 4f).border(1.dp, MaterialTheme.colorScheme.outline))
}

/** One of the two pictures to choose from (ADD-155): tap to pick; the picked one has a thick border. */
@Composable
private fun CoverChoice(jpeg: ByteArray, label: String, selected: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val bmp = remember(jpeg) { android.graphics.BitmapFactory.decodeByteArray(jpeg, 0, jpeg.size)?.asImageBitmap() }
    Column(
        modifier.selectable(selected, role = Role.RadioButton, onClick = onClick)
            .border(if (selected) 3.dp else 1.dp, if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline)
            .padding(6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (bmp != null) Image(bmp, contentDescription = null, contentScale = ContentScale.Fit, modifier = Modifier.fillMaxWidth().aspectRatio(3f / 4f))
        Row(verticalAlignment = Alignment.CenterVertically) {
            RadioButton(selected = selected, onClick = null)
            Text(label, modifier = Modifier.padding(start = 4.dp))
        }
    }
}
