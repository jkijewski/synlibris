package pl.synlibris.app.ui

import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.exifinterface.media.ExifInterface
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import pl.synlibris.app.R
import pl.synlibris.app.data.LookupResult
import pl.synlibris.app.data.Photos

private enum class Step { CAPTURE, IDLE, LOOKUP, UPLOAD, READ }

/**
 * Scan screen (ADD-030, ADD-040, ADD-070): purpose switch, live barcode scan,
 * one photo button and a typed code. Without the NAS nothing is queued (ADD-060).
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun ScanScreen(m: AppModel) {
    val api = m.api ?: return
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var step by remember { mutableStateOf(Step.IDLE) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var lastCode by rememberSaveable { mutableStateOf("") }
    var typed by rememberSaveable { mutableStateOf("") }
    var several by remember { mutableStateOf<List<String>>(emptyList()) }
    var job by remember { mutableStateOf<Job?>(null) }
    val taker = remember { PhotoTaker() }

    val lendNeedsCode = stringResource(R.string.ln_scan_code)
    val notes = lendNotes()
    val moveNotes = moveNotes()
    fun lookup(code: String) {
        lastCode = code
        m.photoForCover = null
        step = Step.LOOKUP
        error = null
        job = scope.launch {
            val t0 = System.currentTimeMillis()
            try {
                val r = api.lookup(code)
                if (DebugMode.on) DebugMode.last = "lookup $code: ${System.currentTimeMillis() - t0} ms on the phone; " +
                    r.attempts.joinToString(" · ") { "${it.source} ${it.ms} ms ${it.result}" }
                if (m.purpose == Purpose.MOVE) moveScanned(m, r, moveNotes) else showLookup(m, r, emptyList(), "", notes)
            } catch (e: Exception) {
                if (DebugMode.on) DebugMode.last = "lookup $code failed after ${System.currentTimeMillis() - t0} ms"
                if (e !is kotlinx.coroutines.CancellationException) error = e
            } finally {
                step = Step.IDLE
            }
        }
    }

    fun recognize(load: suspend () -> ByteArray) {
        step = Step.UPLOAD
        m.photoForCover = null
        error = null
        several = emptyList()
        job = scope.launch {
            var t0 = System.currentTimeMillis()
            var size = 0
            try {
                val jpeg = load()
                size = jpeg.size
                t0 = System.currentTimeMillis()
                val r = api.recognize(jpeg) { scope.launch { step = Step.READ } }
                if (DebugMode.on) DebugMode.last = "photo ${size / 1024} KB: ${System.currentTimeMillis() - t0} ms on the phone" +
                    (r.debug?.let { d -> ", NAS ${d.totalMs} ms (" + d.steps.joinToString(" · ") { "${it.name} ${it.ms}" + if (it.note.isNotEmpty()) " ${it.note}" else "" } + ")" } ?: "")
                val rec = r.recognition
                val pending = m.pendingCover
                when {
                    rec.codes.size > 1 -> { m.pendingCover = null; several = rec.codes.map { it.code } } // ADD-100
                    r.lookup != null && m.purpose == Purpose.MOVE -> { m.pendingCover = null; moveScanned(m, r.lookup, moveNotes) } // CAT-090
                    m.purpose == Purpose.MOVE -> m.scanNote = moveNotes.needCode
                    r.lookup != null -> { m.pendingCover = null; showLookup(m, r.lookup, rec.text, rec.hint, notes) }
                    // ADD-190: the cover of the disc whose barcode was not found
                    pending != null -> {
                        m.pendingCover = null
                        m.photoForCover = jpeg // ADD-157
                        m.go(Screen.NotFound(pending.code, pending, rec.text, rec.hint.ifEmpty { if (rec.ocrAvailable) "" else "ocr" },
                            pending.distributor?.family?.takeIf { it == "music" || it == "film" } ?: "music"))
                    }
                    m.purpose == Purpose.CHECK && rec.text.isNotEmpty() -> m.go(Screen.Check(null, rec.text)) // ADD-170
                    m.purpose == Purpose.LEND -> m.scanNote = lendNeedsCode
                    else -> {
                        m.photoForCover = jpeg // ADD-157: probably the cover, offered again if no catalogue cover is found
                        m.go(Screen.NotFound(null, null, rec.text, rec.hint.ifEmpty { if (rec.ocrAvailable) "" else "ocr" }))
                    }
                }
            } catch (e: Exception) {
                if (DebugMode.on) DebugMode.last = "photo ${size / 1024} KB failed after ${System.currentTimeMillis() - t0} ms on the phone"
                if (e !is kotlinx.coroutines.CancellationException) error = e
            } finally {
                step = Step.IDLE
            }
        }
    }

    val picker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri: Uri? ->
        if (uri != null) recognize {
            withContext(Dispatchers.IO) {
                val bytes = context.contentResolver.openInputStream(uri)!!.use { it.readBytes() }
                val rot = runCatching { ExifInterface(bytes.inputStream()).rotationDegrees }.getOrDefault(0)
                Photos.prepare(bytes, rot)
            }
        }
    }

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        // Purpose switch (ADD-030), one line.
        var purposeOpen by rememberSaveable { mutableStateOf(false) }
        val purposeLabel = stringResource(purposeName(m.purpose))
        androidx.compose.foundation.layout.Box {
            OutlinedButton(onClick = { purposeOpen = true }, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(R.string.purpose) + ": " + purposeLabel + "  ▾", maxLines = 1)
            }
            androidx.compose.material3.DropdownMenu(expanded = purposeOpen, onDismissRequest = { purposeOpen = false }) {
                // Move only when the family uses places (ADD-030, CAT-080)
                Purpose.entries.filter { (m.canEdit || it == Purpose.CHECK || it == Purpose.ADD) && (it != Purpose.MOVE || (m.canEdit && m.places.isNotEmpty())) }.forEach { p ->
                    DropdownMenuItem(text = { Text(stringResource(purposeName(p))) }, onClick = { m.purpose = p; m.scanNote = ""; purposeOpen = false })
                }
            }
        }

        if (lastCode.isNotEmpty()) Text(stringResource(R.string.code_read, lastCode), modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        if (m.purpose == Purpose.LEND) LendBatchCard(m)
        if (m.purpose == Purpose.MOVE) MoveCard(m)
        if (m.purpose == Purpose.WISHLIST && m.scanNote.isNotEmpty()) Text(m.scanNote, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        m.pendingCover?.let { p -> PendingCoverCard(m, p) }
        when {
            error != null -> ErrorBox(error!!) { if (lastCode.isNotEmpty()) lookup(lastCode) else error = null }
            step == Step.LOOKUP -> Busy(stringResource(R.string.looking_up), onCancel = { job?.cancel() })
            step == Step.UPLOAD -> Busy(stringResource(R.string.step_uploading), onCancel = { job?.cancel() })
            step == Step.READ -> Busy(stringResource(R.string.step_reading), onCancel = { job?.cancel() })
            several.isNotEmpty() -> {
                Text(stringResource(R.string.several_codes))
                several.forEach { c -> OutlinedButton(onClick = { several = emptyList(); lookup(c) }, modifier = Modifier.fillMaxWidth()) { Text(c) } }
            }
            else -> {
                // ADD-190: with a barcode already read, only the cover photo is asked for
                if (m.pendingCover == null) Text(stringResource(R.string.scan_hint))
                // Portrait (3:4), like most books; at most 45 % of the screen height so
                // the photo buttons stay in view without scrolling.
                val maxH = with(LocalDensity.current) { (LocalWindowInfo.current.containerSize.height * 0.45f).toDp() }
                CameraView(MEDIA_FORMATS, paused = step != Step.IDLE || m.pendingCover != null, photoTaker = taker,
                    modifier = Modifier.align(Alignment.CenterHorizontally).heightIn(max = maxH).aspectRatio(3f / 4f, matchHeightConstraintsFirst = true)) { code ->
                    lookup(code)
                }
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = {
                // Take the photo while the camera is still on screen: the
                // upload step replaces the preview, which unbinds the camera
                // ("Camera is closed").
                step = Step.CAPTURE
                error = null
                scope.launch {
                    try {
                        val (bytes, rot) = taker.take(context)
                        recognize { withContext(Dispatchers.Default) { Photos.prepare(bytes, rot) } }
                    } catch (e: Exception) {
                        if (e !is kotlinx.coroutines.CancellationException) error = e
                        step = Step.IDLE
                    }
                }
            }, enabled = step == Step.IDLE, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.take_photo)) }
            OutlinedButton(onClick = { picker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) },
                enabled = step == Step.IDLE, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.pick_photo)) }
        }
        OutlinedTextField(
            value = typed, onValueChange = { typed = it.take(40) }, label = { Text(stringResource(R.string.type_code)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Text, imeAction = ImeAction.Search),
            keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSearch = {
                val t = typed.trim()
                m.photoForCover = null
                if (t.any { it.isDigit() } && t.count { it.isLetter() } <= 1) lookup(t)
                else if (m.purpose == Purpose.CHECK) m.go(Screen.Check(null, listOf(t))) // ADD-170
                else if (m.purpose == Purpose.LEND) m.scanNote = lendNeedsCode
                else if (m.purpose == Purpose.MOVE) m.scanNote = moveNotes.needCode
                else m.go(Screen.NotFound(null, null, t.split(' '), "")) // words → catalogue search (ADD-130)
            }),
            modifier = Modifier.fillMaxWidth(),
        )
        DebugLine(DebugMode.last)
    }
}

/** Words for the scan screen's Move purpose, read while composing. */
class MoveNotes(val moved: String, val notHere: String, val noPlace: String, val needCode: String, val invalid: String)

@Composable
private fun moveNotes() = MoveNotes(
    stringResource(R.string.mv_moved), stringResource(R.string.mv_not_here), stringResource(R.string.mv_no_place),
    stringResource(R.string.mv_need_code), stringResource(R.string.ln_scan_invalid),
)

/** Move purpose (CAT-090): each scanned item of ours goes to the chosen place. */
private suspend fun moveScanned(m: AppModel, r: LookupResult, n: MoveNotes) {
    val api = m.api ?: return
    val o = r.owned
    val title = o?.title ?: r.candidate?.title ?: r.code.raw
    val place = m.moveTo.trim()
    m.scanNote = when {
        !r.valid -> n.invalid
        place.isEmpty() -> n.noPlace
        o == null || o.state == "had" -> n.notHere.format(title)
        else -> {
            api.move(o.itemId, place)
            m.libraryVersion++
            if (m.places.none { it.name.equals(place, ignoreCase = true) }) m.loadPlaces()
            m.store.lastPlace = place
            n.moved.format(title, place)
        }
    }
}

/** The Move purpose's place: one of the labels, or a new one typed. */
@Composable
private fun MoveCard(m: AppModel) {
    if (m.moveTo.isEmpty()) m.moveTo = m.store.lastPlace
    PlacePicker(m, m.moveTo, label = stringResource(R.string.mv_to)) { m.moveTo = it }
    if (m.scanNote.isNotEmpty()) Text(m.scanNote, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
}

/** Words for the scan screen's Lend purpose, read while composing. */
class LendNotes(val added: String, val notHere: String, val notOurs: String, val lentTo: String, val gone: String, val invalid: String)

@Composable
private fun lendNotes() = LendNotes(
    stringResource(R.string.ln_scan_added), stringResource(R.string.ln_scan_not_here), stringResource(R.string.ln_scan_not_ours),
    stringResource(R.string.ln_scan_lent_to), stringResource(R.string.ln_scan_gone), stringResource(R.string.ln_scan_invalid),
)

/**
 * Lend purpose (LEND-030): each scanned item of ours joins the batch on the
 * scan screen; friend and date are asked once for all of them.
 */
private fun addToLend(m: AppModel, r: LookupResult, n: LendNotes) {
    val o = r.owned
    val title = o?.title ?: r.candidate?.title ?: r.code.raw
    val open = r.loans.firstOrNull { it.direction == "out" || it.direction == "in" }
    m.scanNote = when {
        !r.valid -> n.invalid
        o == null -> n.notHere.format(title)
        o.state == "borrowed" -> n.notOurs.format(title, r.loans.firstOrNull { it.direction == "in" }?.friendName ?: "?")
        o.state != "have" -> n.gone.format(title)
        open != null && open.direction == "out" && o.copies <= r.loans.count { it.direction == "out" } -> n.lentTo.format(title, open.friendName)
        else -> {
            if (m.lendBatch.none { it.itemId == o.itemId }) m.lendBatch.add(LendTarget(o.itemId, title))
            n.added.format(title)
        }
    }
}

@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun LendBatchCard(m: AppModel) {
    if (m.scanNote.isNotEmpty()) Text(m.scanNote, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
    if (m.lendBatch.isEmpty()) return
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(10.dp)) {
            Text(stringResource(R.string.ln_batch, m.lendBatch.size), style = MaterialTheme.typography.titleSmall)
            Text(m.lendBatch.joinToString(", ") { it.title }, maxLines = 3)
            androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = { m.go(Screen.Lend("out", m.lendBatch.toList(), fromScan = true)) }) { Text(stringResource(R.string.ln_lend_n, m.lendBatch.size)) }
                TextButton(onClick = { m.lendBatch.clear(); m.scanNote = "" }) { Text(stringResource(R.string.ln_clear)) }
            }
        }
    }
}

private fun purposeName(p: Purpose) = when (p) {
    Purpose.ADD -> R.string.purpose_add; Purpose.MOVE -> R.string.purpose_move; Purpose.CHECK -> R.string.purpose_check
    Purpose.LEND -> R.string.purpose_lend; Purpose.BORROWED -> R.string.purpose_borrowed
    Purpose.WISHLIST -> R.string.purpose_wishlist
}

private fun showLookup(m: AppModel, r: LookupResult, words: List<String>, hint: String, notes: LendNotes) {
    if (m.purpose == Purpose.CHECK && r.valid) { m.go(Screen.Check(r, words)); return } // ADD-170
    if (m.purpose == Purpose.LEND) { addToLend(m, r, notes); return }
    if (r.valid && r.candidate != null) m.go(Screen.Result(r))
    // ADD-190: a record or film barcode no source knows: straight to a cover
    // photo on the scan screen (the barcode is kept for the item)
    else if (r.valid && words.isEmpty() && r.code.cls == "music_or_film") m.pendingCover = r
    else m.go(Screen.NotFound(if (r.valid) r.code else null, r, words, hint.ifEmpty { if (!r.valid) "invalid" else "" }))
}

/** ADD-190: the barcode was not found; the next photo is the front cover. */
@Composable
private fun PendingCoverCard(m: AppModel, p: LookupResult) {
    val fam = p.distributor?.family ?: ""
    Card(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive }) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.pending_not_found, p.code.raw), style = MaterialTheme.typography.titleSmall)
            if (fam == "music" || fam == "film") {
                val labels = p.distributor?.labels.orEmpty().joinToString(", ")
                Text(stringResource(if (fam == "film") R.string.pending_probably_film else R.string.pending_probably_music) +
                    if (labels.isNotEmpty()) " ($labels)" else "", style = MaterialTheme.typography.bodySmall)
            }
            Text(stringResource(R.string.pending_take_cover))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = {
                    m.pendingCover = null
                    m.go(Screen.NotFound(p.code, p, emptyList(), "", fam.takeIf { it == "music" || it == "film" } ?: ""))
                }, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.pending_type_title)) }
                TextButton(onClick = { m.pendingCover = null }) { Text(stringResource(R.string.cancel)) }
            }
        }
    }
}

