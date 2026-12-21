package pl.synlibris.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import pl.synlibris.app.R
import pl.synlibris.app.data.Owned
import pl.synlibris.app.data.Record

/**
 * "Check in library" (ADD-170): what the family has of the scanned book,
 * highlighted, then the editions the catalogues know, each marked
 * "Already have" when the family has that edition. Nothing is changed.
 */
@Composable
fun CheckScreen(m: AppModel, s: Screen.Check) {
    val api = m.api ?: return
    var busy by rememberSaveable { mutableStateOf(true) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var editions by remember { mutableStateOf<List<Record>>(emptyList()) }
    var owned by remember { mutableStateOf<List<Owned>>(emptyList()) }
    var attempt by remember { mutableIntStateOf(0) }

    LaunchedEffect(attempt) {
        busy = true
        error = null
        try {
            val l = s.lookup
            val words = s.words.filter { it.isNotBlank() }
            val eds = when {
                l?.candidate != null -> listOf(l.candidate) + l.others
                words.isNotEmpty() -> api.search(words[0], words.getOrElse(1) { "" }).candidates
                else -> emptyList()
            }
            val codes = buildList {
                l?.code?.let { c -> listOf(c.raw, c.isbn13, c.isbn10, c.ean13, c.upc12, c.issn).filter { it.isNotBlank() }.forEach(::add) }
                eds.forEach { e -> e.identifiers.values.filter { it.isNotBlank() }.forEach(::add) }
            }.distinct()
            val title = eds.firstOrNull()?.title?.takeIf { it.isNotBlank() } ?: words.firstOrNull().orEmpty()
            editions = eds
            owned = api.check(codes, title).owned
        } catch (e: Exception) {
            if (e !is kotlinx.coroutines.CancellationException) error = e
        } finally {
            busy = false
        }
    }

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text(stringResource(R.string.check_title), style = MaterialTheme.typography.headlineSmall)
            when {
                busy -> Busy(stringResource(R.string.check_working))
                error != null -> ErrorBox(error!!) { attempt++ }
                else -> {
                    val ownedCodes = owned.flatMap { it.codes }.toSet()
                    if (owned.isEmpty()) {
                        Card(Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive }) {
                            Text(stringResource(R.string.not_in_library), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(16.dp))
                        }
                    } else {
                        Card(
                            Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Assertive },
                            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer),
                        ) {
                            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                Text("✓ " + stringResource(R.string.already_have), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.onPrimaryContainer)
                                owned.forEach { o -> OwnedRow(o) }
                            }
                        }
                    }
                    Text(stringResource(R.string.check_editions), style = MaterialTheme.typography.titleMedium)
                    if (editions.isEmpty()) Text(stringResource(R.string.check_no_editions), style = MaterialTheme.typography.bodySmall)
                    editions.forEach { e -> EditionRow(e, e.identifiers.values.any { it in ownedCodes }) }
                    val l = s.lookup
                    if (l?.candidate != null && m.canEdit) {
                        OutlinedButton(onClick = { m.go(Screen.Result(l)) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.check_add)) }
                    }
                    Spacer(Modifier.height(72.dp)) // room for "Scan next"
                }
            }
        }
        ExtendedFloatingActionButton(
            onClick = { m.root(Screen.Scan) },
            text = { Text(stringResource(R.string.scan_next)) },
            icon = { Text("▮▯▮") },
            modifier = Modifier.align(Alignment.BottomEnd).padding(16.dp),
        )
    }
}

@Composable
private fun OwnedRow(o: Owned) {
    val c = MaterialTheme.colorScheme.onPrimaryContainer
    Column {
        Text(o.title, style = MaterialTheme.typography.titleMedium, color = c)
        val meta = listOf(o.people, o.year.takeIf { it > 0 }?.toString().orEmpty(), o.publisher).filter { it.isNotBlank() }.joinToString(" · ")
        if (meta.isNotEmpty()) Text(meta, style = MaterialTheme.typography.bodyMedium, color = c)
        val state = when (o.state) {
            "have" -> stringResource(R.string.check_state_have, o.copies) + if (o.location.isNotBlank()) ", " + stringResource(R.string.check_shelf, o.location) else ""
            "borrowed" -> stringResource(R.string.check_state_borrowed)
            "had" -> stringResource(R.string.check_state_had, o.formerReason.ifBlank { "—" })
            else -> o.state
        }
        Text(stringResource(if (o.match == "edition") R.string.check_same_edition else R.string.check_other_edition) + " · " + state,
            style = MaterialTheme.typography.bodySmall, color = c)
    }
}

@Composable
private fun EditionRow(e: Record, have: Boolean) {
    Card(Modifier.fillMaxWidth(), colors = if (have) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer) else CardDefaults.cardColors()) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            if (have) {
                Surface(color = MaterialTheme.colorScheme.primary, shape = MaterialTheme.shapes.small) {
                    Text("✓ " + stringResource(R.string.already_have), color = MaterialTheme.colorScheme.onPrimary,
                        style = MaterialTheme.typography.labelLarge, modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp))
                }
            }
            Text(e.title, style = MaterialTheme.typography.titleSmall)
            val meta = listOf(e.people.firstOrNull()?.name.orEmpty(), e.year.takeIf { it > 0 }?.toString().orEmpty(), e.publisher,
                e.identifiers["isbn13"].orEmpty()).filter { it.isNotBlank() }.joinToString(" · ")
            if (meta.isNotEmpty()) Text(meta, style = MaterialTheme.typography.bodySmall)
        }
    }
}
