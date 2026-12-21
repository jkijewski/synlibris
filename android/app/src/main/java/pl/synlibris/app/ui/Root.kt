package pl.synlibris.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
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
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import pl.synlibris.app.BuildConfig
import pl.synlibris.app.R
import pl.synlibris.app.data.ApiCompat
import pl.synlibris.app.data.Counts
import pl.synlibris.app.data.NasRoute
import pl.synlibris.app.data.PairingQr
import pl.synlibris.app.data.Summary

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Root(m: AppModel) {
    val s = m.current
    // Bottom bar: Library, Scan, More; Loans and Settings are under More.
    val tab = s is Screen.Library || s is Screen.Scan || s is Screen.More
    Scaffold(
        topBar = {
            if (s !is Screen.Start && s !is Screen.Pairing) {
                TopAppBar(
                    title = { Text(stringResource(R.string.app_name)) },
                    navigationIcon = {
                        if (!tab && m.stack.size > 1) {
                            IconButton(onClick = { m.back() }) {
                                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back))
                            }
                        }
                    },
                )
            }
        },
        bottomBar = {
            if (tab) {
                NavigationBar {
                    val tabs = listOf(Screen.Library to R.string.nav_library, Screen.Scan to R.string.nav_scan, Screen.More to R.string.nav_more)
                    tabs.forEach { (screen, label) ->
                            NavigationBarItem(
                                selected = s == screen,
                                onClick = { m.root(screen) },
                                icon = {
                                    val glyph = when (screen) { Screen.Scan -> "▮▯▮"; Screen.Library -> "▤"; else -> "☰" }
                                    // LEND-080: the number of overdue loans, on More (Loans is under it)
                                    if (screen == Screen.More && m.canEdit && m.overdue > 0) {
                                        val desc = stringResource(R.string.ln_overdue_count, m.overdue)
                                        BadgedBox(badge = { Badge { Text(m.overdue.toString()) } }, modifier = Modifier.semantics { contentDescription = desc }) { Text(glyph) }
                                    } else Text(glyph)
                                },
                                label = { Text(stringResource(label)) },
                            )
                        }
                }
            }
        },
    ) { pad ->
        // Edge-to-edge: the keyboard does not resize the window, so the content
        // makes room for it; a focused field then scrolls into view.
        Box(Modifier.padding(pad).consumeWindowInsets(pad).imePadding().fillMaxSize()) {
            when (s) {
                Screen.Start -> StartScreen(m)
                Screen.Pairing -> PairingScreen(m)
                Screen.Library -> LibraryScreen(m)
                Screen.Scan -> ScanScreen(m)
                Screen.Settings -> SettingsScreen(m)
                Screen.More -> MoreScreen(m)
                is Screen.Item -> ItemScreen(m, s.id, s.fromScan)
                is Screen.ItemDetails -> ItemDetailsScreen(s.item)
                is Screen.Result -> ResultScreen(m, s.lookup)
                is Screen.NotFound -> NotFoundScreen(m, s)
                is Screen.Check -> CheckScreen(m, s)
                is Screen.Manual -> ManualScreen(m, s)
                is Screen.CoverPhoto -> CoverPhotoScreen(m, s)
                Screen.Share -> ShareScreen(m)
                is Screen.ShareQr -> ShareQrScreen(m, s.created)
                Screen.Shares -> SharesScreen(m)
                Screen.Loans -> LoansScreen(m)
                Screen.Friends -> FriendsScreen(m)
                is Screen.Friend -> FriendScreen(m, s.id)
                is Screen.Lend -> LendScreen(m, s)
                Screen.Wishlist -> WishlistScreen(m)
                Screen.WishShare -> WishShareScreen(m)
            }
        }
    }
}

/** APP-080: check the API version before anything else. */
@Composable
fun StartScreen(m: AppModel) {
    var error by remember { mutableStateOf<Throwable?>(null) }
    var verdict by remember { mutableStateOf<ApiCompat.Result?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    LaunchedEffect(attempt) {
        val api = m.api ?: return@LaunchedEffect m.root(Screen.Pairing)
        error = null
        try {
            m.recheck() // APP-015: local address first
            val c = m.compat(api.version())
            // NFR-200: learn the owner's debug switch (failure is not an error)
            val me = runCatching { api.me() }.getOrNull()
            DebugMode.on = me?.debug ?: false
            m.sharesOn = me?.shares ?: false // SHARE-010
            if (c == ApiCompat.Result.OK) pl.synlibris.app.data.MediaTypes.load(api) // CAT-020
            if (c == ApiCompat.Result.OK) m.loadPlaces() // CAT-080
            if (c == ApiCompat.Result.OK) m.home() else verdict = c
        } catch (e: Exception) {
            error = e
        }
    }
    Centered {
        when {
            verdict == ApiCompat.Result.UPDATE_APP -> VersionMessage(stringResource(R.string.update_app), m)
            verdict == ApiCompat.Result.UPDATE_NAS -> VersionMessage(stringResource(R.string.update_nas), m)
            error != null -> ErrorBox(error!!) { attempt++ }
            else -> Busy(stringResource(R.string.loading))
        }
    }
}

@Composable
private fun VersionMessage(title: String, m: AppModel) {
    Column(Modifier.padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(title, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
        Text(stringResource(R.string.update_app_help, m.nasApiVersion, BuildConfig.API_VERSION), textAlign = TextAlign.Center)
    }
}

/** ACC-060: pairing only by QR code, no typed address or code. */
@Composable
fun PairingScreen(m: AppModel) {
    val scope = rememberCoroutineScope()
    var busy by rememberSaveable { mutableStateOf(false) }
    var message by rememberSaveable { mutableStateOf("") }
    var verdict by remember { mutableStateOf<ApiCompat.Result?>(null) }
    val badQr = stringResource(R.string.pair_bad_qr)
    val unreachable = stringResource(R.string.nas_unreachable)
    Column(Modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(stringResource(R.string.pair_title), style = MaterialTheme.typography.headlineSmall)
        if (m.unpairedNotice) Text(stringResource(R.string.unpaired_on_nas), color = MaterialTheme.colorScheme.error)
        Text(stringResource(R.string.pair_help))
        when (verdict) {
            ApiCompat.Result.UPDATE_APP -> VersionMessage(stringResource(R.string.update_app), m)
            ApiCompat.Result.UPDATE_NAS -> VersionMessage(stringResource(R.string.update_nas), m)
            else -> {}
        }
        if (busy) {
            Busy(stringResource(R.string.pair_working))
        } else {
            CameraView(QR_FORMATS, paused = busy, modifier = Modifier.fillMaxWidth(0.85f).aspectRatio(1f).align(Alignment.CenterHorizontally)) { text ->
                val p = PairingQr.parse(text)
                if (p == null) {
                    message = badQr
                    return@CameraView
                }
                busy = true
                message = ""
                scope.launch {
                    try {
                        val c = m.pair(p)
                        if (c == ApiCompat.Result.OK) m.home() else verdict = c
                    } catch (e: pl.synlibris.app.data.ApiException.Unreachable) {
                        message = unreachable
                    } catch (e: Exception) {
                        message = e.message ?: e.toString()
                    } finally {
                        busy = false
                    }
                }
            }
        }
        if (message.isNotEmpty()) Text(message, color = MaterialTheme.colorScheme.error, modifier = Modifier.semantics { contentDescription = message })
    }
}

/** Library with search while typing and the status switch (CAT-060, APP-070). */
@Composable
fun LibraryScreen(m: AppModel) {
    val api = m.api ?: return
    val lib = m.library
    val q = lib.q
    val status = lib.status
    val items = lib.items
    var loading by remember { mutableStateOf(lib.loadedFor == null) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(q, status, attempt, m.libraryVersion) {
        val key = Triple(q, status, m.libraryVersion)
        // back from a book: same search, nothing changed → keep the list and its place
        if (attempt == 0 && lib.loadedFor == key) return@LaunchedEffect
        val sameSearch = lib.loadedFor?.let { it.first == q && it.second == status } ?: false
        delay(if (q.isEmpty() || sameSearch) 0 else 300) // search while typing, debounced
        loading = true
        error = null
        try {
            val r = api.items(q, status, "")
            items.clear(); items.addAll(r.items)
            lib.next = r.nextCursor
            lib.correction = r.correction
            if (lib.counts == null || m.libraryVersion > 0) lib.counts = runCatching { api.home().counts }.getOrNull()
            if (!sameSearch) lib.list.scrollToItem(0)
            lib.loadedFor = key
        } catch (e: Exception) {
            error = e
        } finally {
            loading = false
        }
    }
    val next = lib.next
    val correction = lib.correction
    val counts = lib.counts

    Column(Modifier.fillMaxSize()) {
        OutlinedTextField(
            value = q, onValueChange = { lib.q = it },
            label = { Text(stringResource(R.string.search_hint)) },
            leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
            singleLine = true, modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
        )
        LazyRow(Modifier.padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            items(listOf("current", "in_library", "lent_out", "borrowed", "former")) { st ->
                FilterChip(selected = status == st, onClick = { lib.status = st }, label = { Text(statusLabel(st)) })
            }
        }
        BackupWarningCard(m)
        DueCard(m)
        if (m.sharesOn && m.canEdit) {
            OutlinedButton(onClick = { m.go(Screen.Share) }, modifier = Modifier.padding(horizontal = 12.dp)) { Text(stringResource(R.string.share_list)) }
        }
        counts?.let { Text(pluralStringResource(R.plurals.counts_items, it.items, it.items) + " · " + stringResource(R.string.counts_rest, it.lentOut, it.borrowed), style = MaterialTheme.typography.bodySmall, modifier = Modifier.padding(horizontal = 12.dp)) }
        if (correction.isNotEmpty()) Text(stringResource(R.string.showing_results_for, correction), modifier = Modifier.padding(horizontal = 12.dp))
        when {
            error != null -> ErrorBox(error!!) { attempt++ }
            loading && items.isEmpty() -> Busy(stringResource(R.string.loading))
            items.isEmpty() -> Text(stringResource(if (q.isEmpty()) R.string.empty_library else R.string.nothing_found), modifier = Modifier.padding(24.dp))
            else -> LazyColumn(Modifier.fillMaxSize(), state = lib.list) {
                items(items, key = { it.id }) { it -> SummaryRow(m, it) { m.go(Screen.Item(it.id)) } }
                if (next.isNotEmpty()) item {
                    TextButton(onClick = {
                        scope.launch {
                            runCatching { api.items(q, status, next) }.onSuccess { r -> items.addAll(r.items); lib.next = r.nextCursor }.onFailure { error = it }
                        }
                    }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.load_more)) }
                }
            }
        }
    }
}

@Composable
fun SummaryRow(m: AppModel, s: Summary, onClick: () -> Unit) {
    val favLabel = stringResource(R.string.favourite)
    val statusWords = s.statuses.filter { it != "in_library" }.distinct().map {
        // LEND-070: an arrow out for lent out, in for borrowed, with the word
        when (it) { "lent_out" -> "↗ "; "borrowed" -> "↙ "; else -> "" } + statusLabel(it)
    }
    Card(onClick = onClick, modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp)) {
        Row(Modifier.padding(8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Cover(m, s.id, s.title, s.hasCover, s.mediaType, thumb = true, size = 48.dp)
            Column(Modifier.weight(1f)) {
                Text(s.title, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (s.people.isNotEmpty()) Text(s.people, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(
                    listOfNotNull(mediaLabel(s.mediaType), s.year.takeIf { it > 0 }?.toString()).joinToString(" · ") +
                        // status in words, never by colour alone (APP-130)
                        statusWords.joinToString("") { " · $it" },
                    style = MaterialTheme.typography.bodySmall,
                )
            }
            if (s.favourite) Text("★", modifier = Modifier.semantics { contentDescription = favLabel })
            // small dot top right: is a copy at home? (green), else lent out (amber), borrowed (blue), former (grey)
            StatusDot(s.statuses, Modifier.align(Alignment.Top).padding(top = 2.dp))
        }
    }
}


@Composable
fun SettingsScreen(m: AppModel) {
    val p = m.pairing ?: return
    val scope = rememberCoroutineScope()
    var confirm by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(stringResource(R.string.account), style = MaterialTheme.typography.titleMedium)
        Text(p.userName + " · " + stringResource(when (p.role) { "owner" -> R.string.role_owner; else -> R.string.role_member }))
        Text(stringResource(R.string.address_in_use), style = MaterialTheme.typography.titleMedium)
        val away = m.where == NasRoute.Where.AWAY && p.remoteUrl != null
        Text(stringResource(if (away) R.string.where_away else R.string.where_home))
        Text(if (away) p.remoteUrl!! else p.baseUrl, style = MaterialTheme.typography.bodySmall)
        if (p.remoteUrl == null) Text(stringResource(R.string.no_remote), style = MaterialTheme.typography.bodySmall)
        Text(stringResource(R.string.api_versions, BuildConfig.VERSION_NAME, BuildConfig.API_VERSION, m.nasApiVersion.ifEmpty { "?" }), style = MaterialTheme.typography.bodySmall)
        Text(stringResource(R.string.privacy_note), style = MaterialTheme.typography.bodySmall)
        if (m.sharesOn && m.canEdit) OutlinedButton(onClick = { m.go(Screen.Shares) }) { Text(stringResource(R.string.shares_settings)) }
        // CAT-080: only once the family uses places; on this phone only
        if (m.places.isNotEmpty() && m.canEdit) {
            var ask by remember { mutableStateOf(m.store.askPlace) }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.ask_place), modifier = Modifier.weight(1f))
                androidx.compose.material3.Switch(checked = ask, onCheckedChange = { v -> ask = v; m.store.askPlace = v })
            }
        }
        Spacer(Modifier.height(8.dp))
        OutlinedButton(onClick = { confirm = true }) { Text(stringResource(R.string.unpair)) }
        error?.let { ErrorBox(it, null) }
    }
    if (confirm) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            text = { Text(stringResource(R.string.unpair_confirm)) },
            confirmButton = {
                Button(onClick = {
                    confirm = false
                    scope.launch {
                        // tell the NAS when it is reachable; forget locally in any case (ACC-080)
                        runCatching { m.api?.unpairSelf() }
                        m.forget()
                    }
                }) { Text(stringResource(R.string.unpair)) }
            },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}
