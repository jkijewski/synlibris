package pl.synlibris.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDatePickerState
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import pl.synlibris.app.R
import pl.synlibris.app.data.Due
import pl.synlibris.app.data.Friend
import pl.synlibris.app.data.FriendIn
import pl.synlibris.app.data.FriendPage
import pl.synlibris.app.data.Loan
import pl.synlibris.app.data.LoanText
import pl.synlibris.app.data.NewLoan
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.Locale

private val CONDITIONS = listOf("poor", "average", "good", "excellent", "new")

/** "15 Jan 2027" from YYYY-MM-DD. */
fun fmtDay(d: String): String = runCatching {
    LocalDate.parse(d.take(10)).format(DateTimeFormatter.ofPattern("d MMM yyyy", Locale.ENGLISH))
}.getOrDefault(d)

/** The due part in words, never by colour alone (LEND-070). */
@Composable
fun dueWords(l: Loan): String {
    if (l.state == "returned") return stringResource(R.string.ln_returned_on, fmtDay(l.returnedAt))
    if (l.dueOn.isEmpty()) return stringResource(R.string.ln_no_date)
    val n = l.daysLeft
    val rest = when {
        n == null -> ""
        n < 0 -> pluralStringResource(R.plurals.ln_days_overdue, -n, -n)
        n == 0 -> stringResource(R.string.ln_today)
        n == 1 -> stringResource(R.string.ln_tomorrow)
        else -> pluralStringResource(R.plurals.ln_days_left, n, n)
    }
    return stringResource(R.string.ln_due, fmtDay(l.dueOn)) + if (rest.isNotEmpty()) " · $rest" else ""
}

/** "Due soon / overdue" card at the top of Library (LEND-080); the NAS words each line. */
@Composable
fun DueCard(m: AppModel) {
    val api = m.api ?: return
    if (!m.canEdit) return
    var due by remember { mutableStateOf<Due?>(null) }
    LaunchedEffect(m.libraryVersion) {
        due = runCatching { api.due() }.getOrNull()
        due?.let { m.overdue = it.overdueCount }
    }
    val d = due ?: return
    if (d.overdue.isEmpty() && d.dueSoon.isEmpty()) return
    Card(onClick = { m.root(Screen.More); m.go(Screen.Loans) }, modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp)) {
        Column(Modifier.padding(10.dp)) {
            Text(stringResource(R.string.ln_due_title), style = MaterialTheme.typography.titleSmall)
            d.overdue.forEach { Text(stringResource(R.string.ln_overdue) + ": " + it.text, color = MaterialTheme.colorScheme.error) }
            d.dueSoon.forEach { Text(stringResource(R.string.ln_due_soon) + ": " + it.text) }
        }
    }
}

/**
 * Backup warning at the top of Library (EXP-070), on the owner's phone only:
 * the daily copy for Hyper Backup failed its check or is over 2 days old. Only
 * the owner can fix it, in the web UI; the NAS words the warning.
 */
@Composable
fun BackupWarningCard(m: AppModel) {
    val api = m.api ?: return
    if (m.pairing?.role != "owner") return
    var warning by remember { mutableStateOf("") }
    LaunchedEffect(m.libraryVersion) {
        warning = runCatching { api.health().backup?.warning.orEmpty() }.getOrDefault(warning)
    }
    if (warning.isEmpty()) return
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
    ) {
        Column(Modifier.padding(10.dp)) {
            Text(stringResource(R.string.backup_warning_title), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onErrorContainer)
            Text(warning, color = MaterialTheme.colorScheme.onErrorContainer)
            Text(stringResource(R.string.backup_warning_fix), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onErrorContainer)
        }
    }
}

/** Loans (LEND-070): Lent out and Borrowed, overdue first. */
@Composable
fun LoansScreen(m: AppModel) {
    val api = m.api ?: return
    var tab by remember { mutableIntStateOf(0) }
    val loans = remember { mutableStateListOf<Loan>() }
    var loading by rememberSaveable { mutableStateOf(true) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    LaunchedEffect(tab, attempt) {
        loading = true; error = null
        try {
            val r = api.loans(if (tab == 0) "out" else "in")
            loans.clear(); loans.addAll(r.loans)
            m.overdue = runCatching { api.due().overdueCount }.getOrDefault(m.overdue)
        } catch (e: Exception) { error = e } finally { loading = false }
    }
    Column(Modifier.fillMaxSize()) {
        TabRow(selectedTabIndex = tab) {
            Tab(selected = tab == 0, onClick = { tab = 0 }, text = { Text(stringResource(R.string.ln_lent_out)) })
            Tab(selected = tab == 1, onClick = { tab = 1 }, text = { Text(stringResource(R.string.ln_borrowed)) })
        }
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick = { m.go(Screen.Friends) }) { Text(stringResource(R.string.ln_friends)) }
            when {
                error != null -> ErrorBox(error!!) { attempt++ }
                loading && loans.isEmpty() -> Busy(stringResource(R.string.loading))
                loans.isEmpty() -> Text(stringResource(if (tab == 0) R.string.ln_none_out else R.string.ln_none_in))
                else -> loans.forEach { l -> LoanCard(m, l, showTitle = true) { attempt++; m.libraryVersion++ } }
            }
        }
    }
}

/** One loan with its actions: returned, extend 2 weeks, reminder text (LEND-040, 060, 090). */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LoanCard(m: AppModel, l: Loan, showTitle: Boolean, showFriend: Boolean = true, onChanged: () -> Unit) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var returning by rememberSaveable { mutableStateOf(false) }
    var text by remember { mutableStateOf<LoanText?>(null) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    fun act(block: suspend () -> Unit) {
        error = null
        scope.launch { try { block() } catch (e: Exception) { error = e } }
    }
    val overdue = l.state == "overdue"
    Card(Modifier.fillMaxWidth(), colors = if (overdue) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer) else CardDefaults.cardColors()) {
        Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                if (showTitle) Cover(m, l.itemId, l.title, l.hasCover, "book", thumb = true, size = 44.dp)
                Column(Modifier.weight(1f)) {
                    if (showTitle) TextButton(onClick = { m.go(Screen.Item(l.itemId)) }, contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                        Text(l.title, style = MaterialTheme.typography.titleMedium)
                    }
                    if (showFriend) TextButton(onClick = { m.go(Screen.Friend(l.friendId)) }, contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
                        Text(stringResource(if (l.direction == "out") R.string.ln_to else R.string.ln_from, l.friendName))
                    }
                    val stateWord = when (l.state) { "overdue" -> stringResource(R.string.ln_overdue) + " · "; "due_soon" -> stringResource(R.string.ln_due_soon) + " · "; else -> "" }
                    Text(stateWord + dueWords(l), style = MaterialTheme.typography.bodyMedium)
                    val by = if (l.createdBy.isNotEmpty() && !l.createdByMe) " · " + stringResource(if (l.direction == "out") R.string.ln_lent_by else R.string.ln_borrowed_by, l.createdBy) else ""
                    Text(stringResource(R.string.ln_since, fmtDay(l.startedOn)) + by, style = MaterialTheme.typography.bodySmall)
                    if (l.note.isNotEmpty()) Text(l.note, style = MaterialTheme.typography.bodySmall)
                }
            }
            if (l.state != "returned") FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Button(onClick = { returning = true }) { Text(stringResource(if (l.direction == "out") R.string.ln_return else R.string.ln_given_back)) }
                OutlinedButton(onClick = { act { api.extendLoan(l.id); onChanged() } }) { Text(stringResource(R.string.ln_extend)) }
                OutlinedButton(onClick = { act { text = api.loanText(l.id, "remind") } }) { Text(stringResource(R.string.ln_remind)) }
            }
            error?.let { ErrorBox(it, null) }
        }
    }
    if (returning) {
        var cond by rememberSaveable { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { returning = false },
            title = { Text(stringResource(if (l.direction == "out") R.string.ln_return_q else R.string.ln_given_back_q, l.friendName)) },
            text = {
                Column {
                    Text(stringResource(R.string.ln_condition_opt))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        CONDITIONS.forEach { c -> FilterChip(selected = cond == c, onClick = { cond = if (cond == c) "" else c }, label = { Text(c) }) }
                    }
                }
            },
            confirmButton = { Button(onClick = { returning = false; act { api.returnLoan(l.id, cond); onChanged() } }) { Text(stringResource(R.string.ln_yes)) } },
            dismissButton = { TextButton(onClick = { returning = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
    text?.let { t -> TextDialog(t) { text = null } }
}

/**
 * A prepared text (LEND-090) with the friend's phone and email as plain
 * text and a Copy button. The app opens no SMS, email or dialler app.
 */
@Composable
fun TextDialog(t: LoanText, onClose: () -> Unit) {
    val context = LocalContext.current
    var copied by rememberSaveable { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = onClose,
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(t.text)
                Text(t.friend + (if (t.phone.isNotEmpty()) " · " + stringResource(R.string.ln_phone) + ": " + t.phone else "") +
                    (if (t.email.isNotEmpty()) " · " + stringResource(R.string.ln_email) + ": " + t.email else ""), style = MaterialTheme.typography.bodySmall)
                if (copied) Text(stringResource(R.string.ln_copied), modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
            }
        },
        confirmButton = { Button(onClick = { CopyText.copy(context, t.text); copied = true }) { Text(stringResource(R.string.ln_copy)) } },
        dismissButton = { TextButton(onClick = onClose) { Text(stringResource(R.string.close)) } },
    )
}

/** One item to lend or to record as borrowed. */
@kotlinx.serialization.Serializable
data class LendTarget(val itemId: String, val title: String, val copyId: String? = null)

/**
 * Lend (LEND-030) or record borrowed items (LEND-050): friend → return date,
 * once for every item scanned with the Lend purpose.
 */
@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
fun LendScreen(m: AppModel, s: Screen.Lend) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var name by rememberSaveable { mutableStateOf("") }
    val friends = remember { mutableStateListOf<Friend>() }
    var friendId by rememberSaveable { mutableStateOf("") }
    var period by rememberSaveable { mutableStateOf("1m") }
    var date by rememberSaveable { mutableStateOf("") }
    var picking by rememberSaveable { mutableStateOf(false) }
    var note by rememberSaveable { mutableStateOf("") }
    var busy by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var done by remember { mutableStateOf<List<Loan>?>(null) }
    var text by remember { mutableStateOf<LoanText?>(null) }
    LaunchedEffect(Unit) { runCatching { api.loanDefaults() }.onSuccess { period = it.period } }
    LaunchedEffect(name) {
        delay(150)
        runCatching { api.friends(name) }.onSuccess { friends.clear(); friends.addAll(it.friends) }
    }
    val out = s.direction == "out"
    val pickFriend = stringResource(R.string.ln_pick_friend)
    val finished = done
    if (finished != null) {
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            val first = finished.first()
            Text(pluralStringResource(if (out) R.plurals.ln_lent_done else R.plurals.ln_borrowed_done, finished.size, finished.size, first.friendName),
                style = MaterialTheme.typography.titleMedium, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
            finished.forEach { Text("• " + it.title + " · " + dueWords(it)) }
            OutlinedButton(onClick = { scope.launch { runCatching { api.loanText(first.id, "lend") }.onSuccess { text = it }.onFailure { error = it } } }) {
                Text(stringResource(R.string.ln_message))
            }
            Button(onClick = {
                m.stack.removeAt(m.stack.lastIndex)
                if (s.fromScan) m.root(Screen.Scan) else if (m.current !is Screen.Item) m.go(Screen.Item(first.itemId))
            }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(if (s.fromScan) R.string.scan_next else R.string.ln_done)) }
            error?.let { ErrorBox(it, null) }
        }
        text?.let { t -> TextDialog(t) { text = null } }
        return
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(stringResource(if (out) R.string.ln_lend_title else R.string.ln_borrow_title), style = MaterialTheme.typography.titleLarge)
        s.items.forEach { Text("• " + it.title) }
        Text(stringResource(R.string.ln_friend), style = MaterialTheme.typography.titleSmall)
        OutlinedTextField(name, { name = it; if (friendId != "new") friendId = "" }, label = { Text(stringResource(R.string.ln_friend_hint)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        friends.forEach { f -> Choice(f.name, friendId == f.id) { friendId = f.id } }
        Choice(stringResource(R.string.ln_new_friend) + if (name.isNotBlank()) ": " + name.trim() else "", friendId == "new") { friendId = "new" }
        Text(stringResource(R.string.ln_period), style = MaterialTheme.typography.titleSmall)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("2w" to R.string.ln_p_2w, "1m" to R.string.ln_p_1m, "3m" to R.string.ln_p_3m, "none" to R.string.ln_p_none).forEach { (k, label) ->
                FilterChip(selected = period == k, onClick = { period = k }, label = { Text(stringResource(label)) })
            }
            FilterChip(selected = period == "date", onClick = { picking = true }, label = { Text(if (period == "date") fmtDay(date) else stringResource(R.string.ln_p_date)) })
        }
        OutlinedTextField(note, { note = it.take(500) }, label = { Text(stringResource(R.string.ln_note)) }, modifier = Modifier.fillMaxWidth())
        error?.let { ErrorBox(it, null) }
        if (busy) Busy(stringResource(R.string.saving)) else Button(onClick = {
            if (friendId.isEmpty() || friendId == "new" && name.isBlank()) { error = IllegalArgumentException(pickFriend); return@Button }
            busy = true; error = null
            scope.launch {
                try {
                    val made = mutableListOf<Loan>()
                    var fid = friendId.takeIf { it != "new" }
                    for (t in s.items) {
                        val l = api.createLoan(NewLoan(s.direction, itemId = if (t.copyId == null) t.itemId else null, copyId = t.copyId,
                            friendId = fid, friend = if (fid == null) FriendIn(name = name.trim()) else null,
                            due = if (period == "date") date else period, note = note.trim()))
                        fid = l.friendId // one new friend for all the items
                        made.add(l)
                    }
                    m.lendBatch.clear()
                    m.libraryVersion++
                    done = made
                } catch (e: Exception) { error = e } finally { busy = false }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(if (out) R.string.ln_lend else R.string.save)) }
    }
    if (picking) {
        val state = rememberDatePickerState()
        DatePickerDialog(
            onDismissRequest = { picking = false },
            confirmButton = {
                TextButton(onClick = {
                    state.selectedDateMillis?.let { ms -> date = Instant.ofEpochMilli(ms).atZone(ZoneOffset.UTC).toLocalDate().toString(); period = "date" }
                    picking = false
                }) { Text(stringResource(R.string.save)) }
            },
            dismissButton = { TextButton(onClick = { picking = false }) { Text(stringResource(R.string.cancel)) } },
        ) { DatePicker(state) }
    }
}

@Composable
private fun Choice(label: String, selected: Boolean, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().sizeIn(minHeight = 48.dp).selectable(selected, role = Role.RadioButton, onClick = onClick), verticalAlignment = Alignment.CenterVertically) {
        RadioButton(selected = selected, onClick = null)
        Text(label, modifier = Modifier.padding(start = 8.dp))
    }
}

/** The family's friends list (LEND-010). */
@Composable
fun FriendsScreen(m: AppModel) {
    val api = m.api ?: return
    var q by rememberSaveable { mutableStateOf("") }
    val friends = remember { mutableStateListOf<Friend>() }
    var error by remember { mutableStateOf<Throwable?>(null) }
    LaunchedEffect(q) {
        delay(if (q.isEmpty()) 0 else 200)
        try { val r = api.friends(q); friends.clear(); friends.addAll(r.friends) } catch (e: Exception) { error = e }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        OutlinedTextField(q, { q = it }, label = { Text(stringResource(R.string.ln_friend_hint)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        Text(stringResource(R.string.fr_help), style = MaterialTheme.typography.bodySmall)
        error?.let { ErrorBox(it, null) }
        if (friends.isEmpty()) Text(stringResource(R.string.fr_none))
        friends.forEach { f ->
            Card(onClick = { m.go(Screen.Friend(f.id)) }, modifier = Modifier.fillMaxWidth()) {
                Column(Modifier.padding(10.dp)) {
                    Text(f.name, style = MaterialTheme.typography.titleMedium)
                    if (f.hasFromUs > 0 || f.weHave > 0) Text(stringResource(R.string.fr_counts, f.hasFromUs, f.weHave), style = MaterialTheme.typography.bodySmall)
                }
            }
        }
    }
}

/** A friend's page (LEND-020): contact shown as plain text, loans both ways, history. */
@Composable
fun FriendScreen(m: AppModel, id: String) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    var page by remember { mutableStateOf<FriendPage?>(null) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    var editing by rememberSaveable { mutableStateOf(false) }
    var deleting by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(id, attempt) { try { page = api.friend(id) } catch (e: Exception) { error = e } }
    val p = page
    if (p == null) { Centered { if (error != null) ErrorBox(error!!) { attempt++ } else Busy(stringResource(R.string.loading)) }; return }
    val f = p.friend
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (editing) {
            var name by remember { mutableStateOf(f.name) }
            var phone by remember { mutableStateOf(f.phone) }
            var email by remember { mutableStateOf(f.email) }
            var note by remember { mutableStateOf(f.note) }
            OutlinedTextField(name, { name = it.take(120) }, label = { Text(stringResource(R.string.name)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(phone, { phone = it.take(40) }, label = { Text(stringResource(R.string.ln_phone)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(email, { email = it.take(200) }, label = { Text(stringResource(R.string.ln_email)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(note, { note = it.take(500) }, label = { Text(stringResource(R.string.notes)) }, modifier = Modifier.fillMaxWidth())
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = {
                    scope.launch {
                        try { api.patchFriend(id, FriendIn(name = name.trim(), phone = phone.trim(), email = email.trim(), note = note.trim())); editing = false; attempt++ }
                        catch (e: Exception) { error = e }
                    }
                }) { Text(stringResource(R.string.save)) }
                TextButton(onClick = { editing = false }) { Text(stringResource(R.string.cancel)) }
            }
        } else {
            Text(f.name, style = MaterialTheme.typography.headlineSmall)
            if (f.phone.isNotEmpty()) Text(stringResource(R.string.ln_phone) + ": " + f.phone)
            if (f.email.isNotEmpty()) Text(stringResource(R.string.ln_email) + ": " + f.email)
            if (f.note.isNotEmpty()) Text(f.note, style = MaterialTheme.typography.bodySmall)
            if (!f.deleted) Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = { editing = true }) { Text(stringResource(R.string.edit)) }
                OutlinedButton(onClick = { deleting = true }) { Text(stringResource(R.string.delete)) }
            }
        }
        error?.let { ErrorBox(it, null) }
        listOf(R.string.fr_has_from_us to p.hasFromUs, R.string.fr_we_have to p.weHave, R.string.fr_history to p.history).forEach { (label, list) ->
            if (list.isNotEmpty()) {
                Text(stringResource(label), style = MaterialTheme.typography.titleMedium)
                list.forEach { l -> LoanCard(m, l, showTitle = true, showFriend = false) { attempt++; m.libraryVersion++ } }
            }
        }
    }
    if (deleting) {
        AlertDialog(
            onDismissRequest = { deleting = false },
            text = { Text(stringResource(R.string.fr_delete_q)) },
            confirmButton = { Button(onClick = { deleting = false; scope.launch { try { api.deleteFriend(id); m.back() } catch (e: Exception) { error = e } } }) { Text(stringResource(R.string.delete)) } },
            dismissButton = { TextButton(onClick = { deleting = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

/** Bottom bar "More": Loans, Friends and Settings; later options go here too. */
@Composable
fun MoreScreen(m: AppModel) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (m.canEdit) {
            val loans = stringResource(R.string.nav_loans)
            val label = if (m.overdue > 0) loans + " · " + stringResource(R.string.ln_overdue_count, m.overdue) else loans
            MoreEntry("⇄", label) { m.go(Screen.Loans) }
            MoreEntry("☺", stringResource(R.string.ln_friends)) { m.go(Screen.Friends) }
            MoreEntry("♡", stringResource(R.string.nav_wishlist)) { m.go(Screen.Wishlist) }
        }
        MoreEntry("⚙", stringResource(R.string.nav_settings)) { m.go(Screen.Settings) }
    }
}

@Composable
private fun MoreEntry(glyph: String, label: String, onClick: () -> Unit) {
    Card(onClick = onClick, modifier = Modifier.fillMaxWidth().sizeIn(minHeight = 56.dp)) {
        Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(glyph, style = MaterialTheme.typography.titleLarge)
            Text(label, style = MaterialTheme.typography.titleMedium)
        }
    }
}
