package pl.synlibris.app.ui

import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import pl.synlibris.app.R
import pl.synlibris.app.data.ShareCreated
import pl.synlibris.app.data.ShareInfo
import pl.synlibris.app.data.ShareInput
import pl.synlibris.app.data.ShareOptions
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale

private val VALIDITIES = listOf("2h", "evening", "1d", "7d")
private val MEDIA: List<String> get() = pl.synlibris.app.data.MEDIA_TYPES

@Composable
private fun validityLabel(v: String): String = stringResource(
    when (v) {
        "2h" -> R.string.share_2h; "1d" -> R.string.share_1d; "7d" -> R.string.share_7d; "30d" -> R.string.share_30d
        else -> R.string.share_evening
    }
)

/** "Wed 9 Dec, 23:59" in the phone's time zone; the evening ends at 00:00, shown as 23:59. */
fun localTime(iso: String): String = runCatching {
    var t = ZonedDateTime.ofInstant(Instant.parse(iso), ZoneId.systemDefault())
    if (t.hour == 0 && t.minute == 0) t = t.minusMinutes(1)
    t.format(DateTimeFormatter.ofPattern("EEE d MMM, HH:mm", Locale.ENGLISH))
}.getOrDefault(iso)

/** Presentation settings (SHARE-030), used for the saved defaults and for one share's Options. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OptionsEditor(o: ShareOptions, onChange: (ShareOptions) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        SwitchRow(stringResource(R.string.share_opt_lent), o.lent == "show") { onChange(o.copy(lent = if (it) "show" else "hide")) }
        SwitchRow(stringResource(R.string.share_opt_borrowed), o.borrowed) { onChange(o.copy(borrowed = it)) }
        SwitchRow(stringResource(R.string.share_opt_former), o.former) { onChange(o.copy(former = it)) }
        SwitchRow(stringResource(R.string.share_opt_covers), o.covers) { onChange(o.copy(covers = it)) }
        Text(stringResource(R.string.share_opt_media), style = MaterialTheme.typography.titleSmall)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            FilterChip(selected = o.media.isEmpty(), onClick = { onChange(o.copy(media = emptyList())) }, label = { Text(stringResource(R.string.share_all_media)) })
            MEDIA.forEach { mt ->
                val on = mt in o.media
                FilterChip(selected = on, onClick = { onChange(o.copy(media = if (on) o.media - mt else o.media + mt)) }, label = { Text(mediaLabel(mt)) })
            }
        }
        Text(stringResource(R.string.share_never_expose_note), style = MaterialTheme.typography.bodySmall)
    }
}

@Composable
private fun SwitchRow(label: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f))
        Switch(checked = checked, onCheckedChange = onChange)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ValidityChips(selected: String, onSelect: (String) -> Unit) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        VALIDITIES.forEach { v -> FilterChip(selected = selected == v, onClick = { onSelect(v) }, label = { Text(validityLabel(v)) }) }
    }
}

/** Library → Share list (SHARE-010..030): defaults apply with one tap; Options change only this share. */
@Composable
fun ShareScreen(m: AppModel) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var defaults by remember { mutableStateOf<ShareOptions?>(null) }
    var opts by remember { mutableStateOf(ShareOptions()) }
    var validity by rememberSaveable { mutableStateOf("evening") }
    var showOptions by rememberSaveable { mutableStateOf(false) }
    var busy by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    LaunchedEffect(attempt) {
        error = null
        runCatching { api.shareDefaults() }.onSuccess { defaults = it; opts = it; validity = it.validity }.onFailure { error = it }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(stringResource(R.string.share_title), style = MaterialTheme.typography.headlineSmall)
        Text(stringResource(R.string.share_help))
        if (defaults == null) {
            error?.let { ErrorBox(it) { attempt++ } } ?: Busy(stringResource(R.string.loading))
            return@Column
        }
        Text(stringResource(R.string.share_valid_for), style = MaterialTheme.typography.titleSmall)
        ValidityChips(validity) { validity = it }
        TextButton(onClick = { showOptions = !showOptions }) {
            Text(stringResource(if (showOptions) R.string.share_hide_options else R.string.share_options))
        }
        if (showOptions) OptionsEditor(opts) { opts = it }
        if (busy) Busy(stringResource(R.string.share_creating))
        else Button(onClick = {
            busy = true
            error = null
            scope.launch {
                try {
                    val offset = ZonedDateTime.now().offset.totalSeconds / 60
                    // only send Options when they differ from the saved defaults (SHARE-030)
                    val custom = opts.takeIf { it.copy(validity = "") != defaults!!.copy(validity = "") }
                    val c = api.createShare(ShareInput(validity = validity, utcOffsetMinutes = offset, options = custom))
                    m.replace(Screen.ShareQr(c))
                } catch (e: Exception) {
                    error = e
                } finally {
                    busy = false
                }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.share_show_qr)) }
        error?.let { ErrorBox(it, null) }
    }
}

/**
 * The QR code full screen, with expiry and Stop sharing (SHARE-040). A
 * library link is never shown as text; a wishlist has Copy link (SHARE-045).
 */
@Composable
fun ShareQrScreen(m: AppModel, c: ShareCreated) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var error by remember { mutableStateOf<Throwable?>(null) }
    val bitmap = remember(c.qrPng) {
        runCatching {
            val b = Base64.decode(c.qrPng.substringAfter("base64,"), Base64.DEFAULT)
            BitmapFactory.decodeByteArray(b, 0, b.size)?.asImageBitmap()
        }.getOrNull()
    }
    // keep the screen on while friends scan
    val view = LocalView.current
    DisposableEffect(Unit) {
        view.keepScreenOn = true
        onDispose { view.keepScreenOn = false }
    }
    val qrLabel = stringResource(R.string.share_qr_label)
    Column(Modifier.fillMaxSize().padding(16.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(stringResource(R.string.share_scan_this), style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
        bitmap?.let {
            Image(it, contentDescription = qrLabel, filterQuality = FilterQuality.None,
                modifier = Modifier.fillMaxWidth().widthIn(max = 480.dp).aspectRatio(1f).background(Color.White).padding(8.dp))
        }
        Text(stringResource(R.string.share_valid_until, localTime(c.share.expiresAt)), style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center)
        if (c.link.isNotEmpty()) {
            val context = androidx.compose.ui.platform.LocalContext.current
            var copied by rememberSaveable { mutableStateOf(false) }
            OutlinedButton(onClick = { CopyText.copy(context, c.link); copied = true }) { Text(stringResource(R.string.wish_copy_link)) }
            if (copied) Text(stringResource(R.string.wish_link_copied), style = MaterialTheme.typography.bodySmall, textAlign = TextAlign.Center)
        }
        Button(onClick = {
            scope.launch {
                runCatching { api.stopShare(c.share.id) }.onSuccess { m.back() }.onFailure { error = it }
            }
        }) { Text(stringResource(R.string.share_stop)) }
        OutlinedButton(onClick = { m.back() }) { Text(stringResource(R.string.share_done)) }
        Text(stringResource(R.string.share_done_help), style = MaterialTheme.typography.bodySmall, textAlign = TextAlign.Center)
        error?.let { ErrorBox(it, null) }
    }
}

/** Settings → Shared lists: saved defaults and active shares (SHARE-030, SHARE-040). */
@Composable
fun SharesScreen(m: AppModel) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var defaults by remember { mutableStateOf<ShareOptions?>(null) }
    val active = remember { mutableStateListOf<ShareInfo>() }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var saved by rememberSaveable { mutableStateOf(false) }
    var attempt by remember { mutableIntStateOf(0) }
    LaunchedEffect(attempt) {
        error = null
        try {
            defaults = api.shareDefaults()
            active.clear(); active.addAll(api.shares().shares)
        } catch (e: Exception) {
            error = e
        }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(stringResource(R.string.shares_active), style = MaterialTheme.typography.titleMedium)
        if (active.isEmpty()) Text(stringResource(R.string.shares_none))
        active.forEach { s ->
            Card(Modifier.fillMaxWidth()) {
                Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(if (s.kind == "wishlist") R.string.share_kind_wishlist else R.string.share_kind_library), style = MaterialTheme.typography.titleSmall)
                        Text(stringResource(R.string.share_valid_until, localTime(s.expiresAt)))
                        Text(pluralStringResource(R.plurals.share_opened, s.openCount, s.openCount) + if (!s.createdByMe) " · " + s.createdBy else "", style = MaterialTheme.typography.bodySmall)
                    }
                    TextButton(onClick = {
                        scope.launch {
                            runCatching { api.stopShare(s.id) }.onSuccess { active.remove(s) }.onFailure { error = it }
                        }
                    }) { Text(stringResource(R.string.share_stop)) }
                }
            }
        }
        Text(stringResource(R.string.shares_defaults), style = MaterialTheme.typography.titleMedium)
        Text(stringResource(R.string.shares_defaults_help), style = MaterialTheme.typography.bodySmall)
        defaults?.let { d ->
            Text(stringResource(R.string.share_default_validity), style = MaterialTheme.typography.titleSmall)
            ValidityChips(d.validity) { defaults = d.copy(validity = it); saved = false }
            OptionsEditor(d) { defaults = it; saved = false }
            Button(onClick = {
                scope.launch {
                    runCatching { api.putShareDefaults(defaults!!) }.onSuccess { defaults = it; saved = true }.onFailure { error = it }
                }
            }) { Text(stringResource(R.string.save)) }
            if (saved) Text(stringResource(R.string.saved))
        }
        error?.let { ErrorBox(it) { attempt++ } }
    }
}
