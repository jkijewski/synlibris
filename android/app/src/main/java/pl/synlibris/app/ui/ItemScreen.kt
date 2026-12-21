package pl.synlibris.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material3.Card
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExtendedFloatingActionButton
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
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import pl.synlibris.app.R
import pl.synlibris.app.data.ApiException
import pl.synlibris.app.data.Change
import pl.synlibris.app.data.Copy
import pl.synlibris.app.data.Item
import pl.synlibris.app.data.Marks
import pl.synlibris.app.data.MediaFamily
import pl.synlibris.app.data.MediaTypes
import pl.synlibris.app.data.Track
import pl.synlibris.app.data.kindLabel
import pl.synlibris.app.data.Refresh

/** Item detail (APP-070 4): metadata, copies, marks, history, edit, re-fetch, cover photo. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun ItemScreen(m: AppModel, id: String, fromScan: Boolean = false) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var item by remember { mutableStateOf<Item?>(null) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    var editing by rememberSaveable { mutableStateOf(false) }
    var history by remember { mutableStateOf<List<Change>?>(null) }
    var removing by remember { mutableStateOf<Copy?>(null) }
    var refresh by remember { mutableStateOf<Refresh?>(null) }
    var undoSeq by remember { mutableStateOf<Long?>(null) }
    var message by rememberSaveable { mutableStateOf("") }
    var coverKey by remember { mutableIntStateOf(0) }
    var editCopy by remember { mutableStateOf<Copy?>(null) }

    LaunchedEffect(id, attempt) {
        error = null
        try { item = api.item(id) } catch (e: Exception) { error = e }
    }
    fun act(block: suspend () -> Unit) {
        error = null; message = ""
        scope.launch { try { block() } catch (e: Exception) { error = e } }
    }

    var bigCover by rememberSaveable(id) { mutableStateOf(false) }
    val it = item
    if (it == null) {
        Centered { if (error != null) ErrorBox(error!!) { attempt++ } else Busy(stringResource(R.string.loading)) }
        return
    }
    if (editing) {
        EditItem(m, it, onDone = { saved -> editing = false; if (saved != null) { item = saved; m.libraryVersion++ } })
        return
    }
    // ADD-160: right after a scan, "Scan next" sits bottom right, in thumb reach, for a whole shelf in a row.
    val scanNext = fromScan && m.canEdit
    Box(Modifier.fillMaxSize()) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(start = 16.dp, top = 16.dp, end = 16.dp, bottom = if (scanNext) 96.dp else 16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)) {
        WishNoticeCard(m)
        // CAT-080: "Where?" right after adding, optional and out of the way
        if (fromScan && m.canEdit && m.places.isNotEmpty() && m.store.askPlace) WhereCard(m, it) { saved -> item = saved }
        // APP-125: tap the cover to see it whole (tap again for the small one); with no cover, tap to photograph it
        if (bigCover && it.hasCover) CoverLarge(m, it.id, it.title, refreshKey = coverKey) { bigCover = false }
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            if (!(bigCover && it.hasCover)) Cover(m, it.id, it.title, it.hasCover, it.mediaType, thumb = false, size = 110.dp, refreshKey = coverKey,
                onClickLabel = stringResource(if (it.hasCover) R.string.cover_enlarge else R.string.cover_photo),
                onClick = when {
                    it.hasCover -> { { bigCover = true } }
                    m.canEdit -> { { m.go(Screen.CoverPhoto(id, it.title)) } }
                    else -> null
                })
            Column(Modifier.weight(1f)) {
                Text(it.title, style = MaterialTheme.typography.headlineSmall)
                if (it.subtitle.isNotEmpty()) Text(it.subtitle)
                Text(it.contributors.joinToString(", ") { c -> c.name + if (c.role != "author" && c.role.isNotEmpty()) " (${c.role})" else "" })
                Text(listOf(mediaLabel(it.mediaType), it.publisher, it.year.takeIf { y -> y > 0 }?.toString() ?: "").filter { s -> s.isNotEmpty() }.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall)
                if (it.enteredByHand) Text(stringResource(R.string.entered_by_hand), style = MaterialTheme.typography.bodySmall)
                if (it.neverExpose) Text("🔒 " + stringResource(R.string.never_expose), style = MaterialTheme.typography.bodySmall)
            }
        }
        if (it.deletedAt.isNotEmpty()) Text(stringResource(R.string.deleted), color = MaterialTheme.colorScheme.error)
        Details(it)
        SeriesBlock(m, it)
        Tracklist(it.extra.tracks)
        Parts(it.extra.parts)
        OutlinedButton(onClick = { m.go(Screen.ItemDetails(it)) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.details)) }
        it.identifiers.forEach { i -> Text("${kindLabel(i.kind)}: ${i.value}", style = MaterialTheme.typography.bodySmall) }
        if (it.description.isNotEmpty()) Text(it.description)
        if (it.notes.isNotEmpty()) Text(stringResource(R.string.notes) + ": " + it.notes)
        if (it.fieldSources.isNotEmpty()) Text(stringResource(R.string.sources, it.fieldSources.map { f -> sourceName(f.provider) }.distinct().joinToString(", ")), style = MaterialTheme.typography.bodySmall)
        // LKP-140: the notices of the sources whose data is shown
        it.attributions.forEach { a -> Text(a, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }

        error?.let { e ->
            if (e is ApiException.Http && e.status == 412) {
                Text(stringResource(R.string.changed_by, e.changedBy), color = MaterialTheme.colorScheme.error)
                TextButton(onClick = { attempt++ }) { Text(stringResource(R.string.reload)) }
            } else ErrorBox(e, null)
        }
        if (message.isNotEmpty()) Text(message)

        if (m.canEdit) MarksRow(it.myMarks ?: Marks(), MediaTypes.family(MediaTypes.familyOf(it.mediaType).ifEmpty { "book" })) { marks -> act { item = api.setMarks(id, marks) } }

        Text(stringResource(R.string.copies), style = MaterialTheme.typography.titleMedium)
        it.copies.forEach { c ->
            // Copy row: status as a coloured icon, the copy's facts, then Lend / edit (pencil) / Remove
            val facts = copyFacts(c, it.currency)
            Row(Modifier.fillMaxWidth().padding(vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                StatusIcon(c.status)
                Column(Modifier.weight(1f).padding(start = 10.dp)) {
                    if (c.formerReason.isNotEmpty()) Text(reasonLabel(c.formerReason) + if (c.formerDate.isNotEmpty()) " · " + c.formerDate else "", style = MaterialTheme.typography.bodyMedium)
                    if (facts.isNotEmpty()) Text(facts, style = MaterialTheme.typography.bodySmall)
                    if (c.notes.isNotEmpty()) Text(c.notes, style = MaterialTheme.typography.bodySmall)
                }
                // LEND-030: Lend → friend → date
                if (m.canEdit && c.status == "in_library") TextButton(onClick = { m.go(Screen.Lend("out", listOf(LendTarget(it.id, it.title, c.id)))) }) { Text(stringResource(R.string.ln_lend)) }
                if (m.canEdit) IconButton(onClick = { editCopy = c }) { Icon(Icons.Default.Edit, contentDescription = stringResource(R.string.edit_copy_desc)) }
                if (m.canEdit && c.status != "former") TextButton(onClick = { removing = c }) { Text(stringResource(R.string.copy_left)) }
            }
            HorizontalDivider()
            it.loans.firstOrNull { l -> l.copyId == c.id && l.state != "returned" }?.let { l ->
                LoanCard(m, l, showTitle = false) { attempt++; m.libraryVersion++ }
            }
        }
        val past = it.loans.filter { l -> l.state == "returned" }
        if (past.isNotEmpty()) {
            Text(stringResource(R.string.ln_loans_of_item), style = MaterialTheme.typography.titleSmall)
            past.forEach { l -> LoanCard(m, l, showTitle = false) { attempt++ } }
        }
        if (m.canEdit) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Button(onClick = { editing = true }) { Text(stringResource(R.string.edit)) }
                OutlinedButton(onClick = { act { item = api.addCopy(id).also { a -> m.wishNotice = a.wishlist } } }) { Text(stringResource(R.string.add_another_copy)) }
                OutlinedButton(onClick = { m.go(Screen.CoverPhoto(id, it.title)) }) { Text(stringResource(R.string.cover_photo)) }
                OutlinedButton(onClick = { act { refresh = api.refresh(id) } }) { Text(stringResource(R.string.check_again)) }
                OutlinedButton(onClick = { act { history = api.history(id).entries } }) { Text(stringResource(R.string.history)) }
                if (it.deletedAt.isEmpty()) OutlinedButton(onClick = {
                    act {
                        api.deleteItem(id)
                        // FAM-020: undo instead of a confirmation dialog
                        undoSeq = api.history(id).entries.firstOrNull { e -> e.entity == "item" && e.op == "delete" }?.seq
                        item = api.item(id)
                        m.libraryVersion++
                    }
                }) { Text(stringResource(R.string.delete)) }
            }
        }
        undoSeq?.let { seq ->
            Card(Modifier.fillMaxWidth()) {
                Row(Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(stringResource(R.string.deleted), modifier = Modifier.weight(1f))
                    Button(onClick = { act { item = api.undo(seq); undoSeq = null; m.libraryVersion++ } }) { Text(stringResource(R.string.undo)) }
                }
            }
        }
        refresh?.let { r ->
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(10.dp)) {
                    if (r.changes.isEmpty()) Text(stringResource(R.string.no_changes))
                    r.changes.forEach { (k, v) -> Text("$k: ${v.getOrNull(0)} → ${v.getOrNull(1)}") }
                    TextButton(onClick = { refresh = null }) { Text(stringResource(R.string.close)) }
                }
            }
        }
        history?.let { h ->
            Text(stringResource(R.string.history), style = MaterialTheme.typography.titleMedium)
            h.forEach { e ->
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("${e.changedAt.take(16).replace('T', ' ')} · ${e.userName}${if (e.device.isNotEmpty()) " (${e.device})" else ""} · ${e.entity} ${e.op}",
                        style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f))
                    val undoable = (e.entity == "item" && e.op in setOf("update", "delete", "never_expose")) || (e.entity == "copy" && e.op == "former")
                    if (m.canEdit && undoable) TextButton(onClick = { act { item = api.undo(e.seq); history = api.history(id).entries; m.libraryVersion++ } }) { Text(stringResource(R.string.undo)) }
                }
            }
        }
    }
    if (scanNext) {
        ExtendedFloatingActionButton(
            onClick = { m.root(Screen.Scan) },
            text = { Text(stringResource(R.string.scan_next)) },
            icon = { Text("▮▯▮") },
            modifier = Modifier.align(Alignment.BottomEnd).padding(16.dp),
        )
    }
    }

    editCopy?.let { c ->
        CopyEditDialog(m, c, it.currency) { saved -> editCopy = null; if (saved != null) { item = saved; m.libraryVersion++ } }
    }

    removing?.let { c ->
        var reason by rememberSaveable { mutableStateOf("sold") }
        AlertDialog(
            onDismissRequest = { removing = null },
            title = { Text(stringResource(R.string.why_left)) },
            text = {
                Column {
                    listOf("sold", "given_away", "lost", "discarded", "delete_record").forEach { r ->
                        Row(Modifier.fillMaxWidth().sizeIn(minHeight = 48.dp).selectable(reason == r, role = Role.RadioButton) { reason = r },
                            verticalAlignment = Alignment.CenterVertically) {
                            RadioButton(selected = reason == r, onClick = null)
                            Text(reasonLabel(r), modifier = Modifier.padding(start = 8.dp))
                        }
                    }
                }
            },
            confirmButton = { Button(onClick = { removing = null; act { item = api.removeCopy(c.id, reason); m.libraryVersion++ } }) { Text(stringResource(R.string.save)) } },
            dismissButton = { TextButton(onClick = { removing = null }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@Composable
private fun reasonLabel(r: String) = stringResource(
    when (r) {
        "sold" -> R.string.reason_sold; "given_away" -> R.string.reason_given_away; "lost" -> R.string.reason_lost
        "discarded" -> R.string.reason_discarded; else -> R.string.reason_delete_record
    }
)

/** CAT-130: reading status, 1–5 hearts and a favourite star, per user. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun MarksRow(marks: Marks, fam: MediaFamily, onChange: (Marks) -> Unit) {
    // CAT-130: "listened" for music, "watched" for films (words from the NAS)
    Text(stringResource(if (fam.name == "book") R.string.reading else R.string.status_title), style = MaterialTheme.typography.titleSmall)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        listOf("not_read" to fam.notDone, "partly" to fam.partly, "read" to fam.done).forEach { (k, label) ->
            FilterChip(selected = (marks.status.ifEmpty { "not_read" }) == k, onClick = { onChange(marks.copy(status = k)) }, label = { Text(label) })
        }
    }
    Row(verticalAlignment = Alignment.CenterVertically) {
        (1..5).forEach { n ->
            val desc = stringResource(R.string.rating_n, n)
            TextButton(onClick = { onChange(marks.copy(rating = if (marks.rating == n) 0 else n)) },
                modifier = Modifier.semantics { contentDescription = desc }) {
                Text(if (marks.rating >= n) "♥" else "♡", style = MaterialTheme.typography.titleLarge, color = MaterialTheme.colorScheme.error)
            }
        }
        val fav = stringResource(if (marks.favourite) R.string.favourite else R.string.not_favourite)
        TextButton(onClick = { onChange(marks.copy(favourite = !marks.favourite)) }, modifier = Modifier.semantics { contentDescription = fav }) {
            Text(if (marks.favourite) "★" else "☆", style = MaterialTheme.typography.titleLarge)
        }
    }
}

/** Edit with the item's version (NFR-120): a conflict shows who changed it. */
@Composable
private fun EditItem(m: AppModel, it: Item, onDone: (Item?) -> Unit) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var title by remember { mutableStateOf(it.title) }
    var subtitle by remember { mutableStateOf(it.subtitle) }
    var publisher by remember { mutableStateOf(it.publisher) }
    var year by remember { mutableStateOf(if (it.year > 0) it.year.toString() else "") }
    var notes by remember { mutableStateOf(it.notes) }
    var neverExpose by remember { mutableStateOf(it.neverExpose) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var busy by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedTextField(title, { title = it }, label = { Text(stringResource(R.string.title) + " *") }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(subtitle, { subtitle = it }, label = { Text(stringResource(R.string.subtitle)) }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(publisher, { publisher = it }, label = { Text(stringResource(R.string.publisher)) }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(year, { year = it.filter(Char::isDigit).take(4) }, label = { Text(stringResource(R.string.year)) },
            keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
        OutlinedTextField(notes, { notes = it }, label = { Text(stringResource(R.string.notes)) }, minLines = 2, modifier = Modifier.fillMaxWidth())
        Row(verticalAlignment = Alignment.CenterVertically) {
            Checkbox(neverExpose, { neverExpose = it })
            Text(stringResource(R.string.never_expose))
        }
        error?.let { e ->
            if (e is ApiException.Http && e.status == 412) Text(stringResource(R.string.changed_by, e.changedBy), color = MaterialTheme.colorScheme.error)
            else ErrorBox(e, null)
        }
        if (busy) Busy(stringResource(R.string.loading)) else Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = {
                busy = true; error = null
                scope.launch {
                    try {
                        onDone(api.patchItem(it.id, it.version, mapOf("title" to title.trim(), "subtitle" to subtitle.trim(), "publisher" to publisher.trim(),
                            "published_year" to (year.toIntOrNull() ?: 0), "notes" to notes, "never_expose" to neverExpose)))
                    } catch (e: Exception) { error = e } finally { busy = false }
                }
            }, enabled = title.isNotBlank()) { Text(stringResource(R.string.save)) }
            OutlinedButton(onClick = { onDone(null) }) { Text(stringResource(R.string.cancel)) }
        }
    }
}

/** Main bibliographic facts on the item screen; empty ones are left out (CAT-010). */
@Composable
private fun Details(it: pl.synlibris.app.data.Item) {
    val discs = it.extra.tracks.map { t -> t.disc }.distinct().size
    Rows(listOf(
        R.string.d_original_title to it.originalTitle,
        R.string.d_format to listOf(it.formatDetail, if (discs > 1) pluralStringResource(R.plurals.d_discs, discs, discs) else "").filter { s -> s.isNotEmpty() }.joinToString(" · "),
        R.string.d_runtime to (if (it.runtime > 0) stringResource(R.string.d_runtime_min, it.runtime) else ""),
        R.string.d_language to (if (it.language.isNotEmpty()) languageName(it.language) else ""),
        R.string.d_edition to it.edition,
        R.string.d_pages to (if (it.pages > 0) it.pages.toString() else ""),
        R.string.d_series to listOf(it.seriesName, it.seriesNumber).filter { s -> s.isNotEmpty() }.joinToString(" "),
    ))
}

/** CAT-100: what the family has of the item's series, and the other volumes. */
@Composable
private fun SeriesBlock(m: AppModel, it: Item) {
    val sr = it.series ?: return
    if (sr.ownedText.isNotEmpty()) Text(
        listOfNotNull(
            stringResource(R.string.sr_have, sr.ownedText),
            sr.missingText.takeIf { t -> t.isNotEmpty() }?.let { t -> stringResource(R.string.sr_missing, t) },
            sr.afterText.takeIf { t -> t.isNotEmpty() }?.let { t -> stringResource(R.string.sr_after, t) },
        ).joinToString(" · "),
        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    val others = sr.volumes.filter { v -> v.itemId != it.id }
    if (others.isEmpty()) return
    Text(stringResource(R.string.sr_other_volumes), style = MaterialTheme.typography.titleSmall)
    others.forEach { v ->
        TextButton(onClick = { m.go(Screen.Item(v.itemId)) }, modifier = Modifier.fillMaxWidth()) {
            Text((if (v.number.isNotEmpty()) v.number + "  " else "") + v.title + if (!v.owned) " (" + stringResource(R.string.sr_not_owned) + ")" else "",
                modifier = Modifier.fillMaxWidth())
        }
    }
}

/** CAT-110: the discs or volumes of a box set. */
@Composable
private fun Parts(parts: List<pl.synlibris.app.data.Part>) {
    if (parts.isEmpty()) return
    Text(stringResource(R.string.parts_n, parts.size), style = MaterialTheme.typography.titleSmall)
    parts.forEachIndexed { i, p ->
        Text("${p.number.ifEmpty { "${i + 1}" }}. ${p.title}" + (if (p.people.isNotEmpty()) " — ${p.people}" else "") + (if (p.code.isNotEmpty()) " · ${p.code}" else ""),
            style = MaterialTheme.typography.bodySmall)
    }
}

/** CAT-020: the tracklist of a record, by disc when there are several. */
@Composable
private fun Tracklist(tracks: List<Track>) {
    if (tracks.isEmpty()) return
    val discs = tracks.map { it.disc }.distinct().size
    Text(stringResource(R.string.d_tracks), style = MaterialTheme.typography.titleSmall)
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        tracks.forEachIndexed { i, t ->
            if (discs > 1 && (i == 0 || tracks[i - 1].disc != t.disc)) Text(stringResource(R.string.d_disc, t.disc), style = MaterialTheme.typography.labelLarge)
            Row(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}) {
                Text(t.position.ifEmpty { "${i + 1}" }, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.width(40.dp))
                Text(t.title + if (t.artist.isNotEmpty()) " — ${t.artist}" else "", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                Text(t.length, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

@Composable
private fun Rows(all: List<Pair<Int, String>>) {
    val rows = all.filter { r -> r.second.isNotEmpty() }
    if (rows.isEmpty()) return
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        rows.forEach { (label, value) ->
            Row(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}) {
                Text(stringResource(label), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(0.38f))
                Text(value, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(0.62f))
            }
        }
    }
}

/** The Details page: everything the catalogues know about the edition. */
@Composable
fun ItemDetailsScreen(it: pl.synlibris.app.data.Item) {
    val x = it.extra
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(stringResource(R.string.details), style = MaterialTheme.typography.headlineSmall)
        Text(it.title, style = MaterialTheme.typography.titleMedium)
        if (x.isEmpty && it.coverLicence == null) Text(stringResource(R.string.no_details))
        val film = MediaTypes.familyOf(it.mediaType) == "film"
        Rows(listOf(
            R.string.d_place to x.place,
            R.string.d_country to x.country,
            R.string.d_dimensions to x.dimensions,
            R.string.d_binding to x.binding,
            R.string.d_illustrations to x.illustrations,
            (if (film) R.string.d_film_language else R.string.d_original_language) to (if (x.originalLanguage.isNotEmpty()) languageName(x.originalLanguage) else ""),
            R.string.d_audio to x.audioLanguages.joinToString(", "),
            R.string.d_subtitles to x.subtitleLanguages.joinToString(", "),
            R.string.d_region to x.region,
            R.string.d_age_rating to x.ageRating,
            R.string.d_price to x.price,
            R.string.d_audience to x.audience,
            R.string.d_genres to x.genres.joinToString(", "),
            R.string.d_subjects to x.subjects.joinToString(", "),
            R.string.d_classification to x.classification.joinToString(", "),
            R.string.d_catalogue_notes to x.catalogueNotes.joinToString("\n"),
            R.string.d_catalogues to x.links.keys.joinToString(", ") { k -> catalogueName(k) },
        ))
        if (x.contents.isNotEmpty()) {
            Text(stringResource(R.string.d_contents), style = MaterialTheme.typography.titleSmall)
            x.contents.forEachIndexed { i, c -> Text("${i + 1}. $c", style = MaterialTheme.typography.bodySmall) }
        }
        it.attributions.forEach { a -> Text(a, style = MaterialTheme.typography.bodySmall) }
        // LKP-150: where the cover came from and what may be done with it
        it.coverLicence?.let { l ->
            Text(stringResource(R.string.d_cover), style = MaterialTheme.typography.titleSmall)
            Text(l.note, style = MaterialTheme.typography.bodySmall)
            Text(listOf(l.source, l.fetchedAt.take(10)).filter { s -> s.isNotEmpty() }.joinToString(" · "), style = MaterialTheme.typography.bodySmall)
        }
    }
}

private fun catalogueName(k: String) = when (k) {
    "bn" -> "Biblioteka Narodowa"
    "dnb" -> "Deutsche Nationalbibliothek"
    "bnf" -> "Bibliothèque nationale de France"
    "openlibrary" -> "Open Library"
    "googlebooks" -> "Google Books"
    "discogs" -> "Discogs"
    "musicbrainz" -> "MusicBrainz"
    "tmdb" -> "TMDB"
    else -> k
}
