package pl.synlibris.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import pl.synlibris.app.R
import pl.synlibris.app.data.Copy
import pl.synlibris.app.data.Item
import java.text.NumberFormat
import java.util.Currency

/**
 * A place label (CAT-080): type one, or tap one of the family's labels.
 * A new label is created on the NAS when it is saved.
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun PlacePicker(m: AppModel, value: String, label: String, onChange: (String) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        OutlinedTextField(value, { onChange(it.take(80)) }, label = { Text(label) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        val typed = value.trim()
        val shown = m.places.filter { p -> typed.isEmpty() || p.name.contains(typed, ignoreCase = true) }.take(12)
        if (shown.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            shown.forEach { p -> FilterChip(selected = p.name.equals(typed, ignoreCase = true), onClick = { onChange(p.name) }, label = { Text(p.name) }) }
        }
    }
}

/**
 * "Where?" after adding an item (CAT-080): optional and out of the way. The
 * last place is one tap; "Not now" hides it. Shown only when the family uses
 * places and this phone has not switched the question off.
 */
@Composable
fun WhereCard(m: AppModel, item: Item, onSaved: (Item) -> Unit) {
    val api = m.api ?: return
    val copy = item.copies.firstOrNull { c -> c.status == "in_library" && c.location.isEmpty() } ?: return
    var hidden by rememberSaveable(item.id) { mutableStateOf(false) }
    var other by rememberSaveable { mutableStateOf(false) }
    var typed by rememberSaveable { mutableStateOf("") }
    var error by remember { mutableStateOf<Throwable?>(null) }
    val scope = rememberCoroutineScope()
    if (hidden) return
    fun put(place: String) {
        scope.launch {
            try {
                val saved = api.patchCopy(copy, mapOf("location" to place.trim()))
                m.store.lastPlace = place.trim()
                if (m.places.none { p -> p.name.equals(place.trim(), ignoreCase = true) }) m.loadPlaces()
                onSaved(saved)
            } catch (e: Exception) { error = e }
        }
    }
    val last = m.store.lastPlace
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.where_q), style = MaterialTheme.typography.titleSmall)
            if (other) {
                PlacePicker(m, typed, stringResource(R.string.location)) { typed = it }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = { put(typed) }, enabled = typed.isNotBlank()) { Text(stringResource(R.string.save)) }
                    TextButton(onClick = { other = false }) { Text(stringResource(R.string.cancel)) }
                }
            } else Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                if (last.isNotEmpty()) Button(onClick = { put(last) }) { Text(stringResource(R.string.where_put_on, last), maxLines = 1) }
                OutlinedButton(onClick = { other = true; typed = "" }) { Text(stringResource(if (last.isNotEmpty()) R.string.where_other else R.string.where_choose)) }
                TextButton(onClick = { hidden = true }) { Text(stringResource(R.string.not_now)) }
            }
            error?.let { ErrorBox(it, null) }
        }
    }
}

/** A price or value in the library currency (CAT-120). */
fun money(v: Double?, currency: String): String {
    if (v == null) return ""
    return runCatching {
        NumberFormat.getCurrencyInstance().apply { this.currency = Currency.getInstance(currency) }.format(v)
    }.getOrElse { String.format(java.util.Locale.ROOT, "%.2f %s", v, currency) }
}

/** One line about a copy's own fields: place, condition, value (CAT-080, CAT-120). */
@Composable
fun copyFacts(c: Copy, currency: String): String = listOfNotNull(
    c.location.takeIf { it.isNotEmpty() }?.let { "⌂ $it" },
    c.condition.takeIf { it.isNotEmpty() }?.let { conditionLabel(it) },
    c.currentValue?.let { stringResource(R.string.value_is, money(it, currency)) },
    c.purchasePrice?.let { stringResource(R.string.bought_for_is, money(it, currency)) + if (c.purchaseDate.isNotEmpty()) " (${c.purchaseDate})" else "" },
).joinToString(" · ")

@Composable
fun conditionLabel(k: String) = stringResource(
    when (k) {
        "poor" -> R.string.cond_poor; "average" -> R.string.cond_average; "good" -> R.string.cond_good
        "excellent" -> R.string.cond_excellent; else -> R.string.cond_new
    }
)

/** A copy's own fields (CAT-080, CAT-120); all optional, an emptied field is cleared. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun CopyEditDialog(m: AppModel, c: Copy, currency: String, onDone: (Item?) -> Unit) {
    val api = m.api ?: return
    val scope = rememberCoroutineScope()
    fun num(d: Double?) = d?.let { v -> if (v % 1.0 == 0.0) v.toLong().toString() else v.toString() } ?: ""
    var place by remember { mutableStateOf(c.location) }
    var condition by remember { mutableStateOf(c.condition) }
    var price by remember { mutableStateOf(num(c.purchasePrice)) }
    var date by remember { mutableStateOf(c.purchaseDate) }
    var value by remember { mutableStateOf(num(c.currentValue)) }
    var notes by remember { mutableStateOf(c.notes) }
    var error by remember { mutableStateOf<Throwable?>(null) }
    var bad by rememberSaveable { mutableStateOf(false) }
    val decimal = KeyboardOptions(keyboardType = KeyboardType.Decimal)
    AlertDialog(
        onDismissRequest = { onDone(null) },
        title = { Text(stringResource(R.string.edit_copy)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                if (m.places.isNotEmpty() || c.location.isNotEmpty()) PlacePicker(m, place, stringResource(R.string.location)) { place = it }
                Text(stringResource(R.string.condition), style = MaterialTheme.typography.labelLarge)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("poor", "average", "good", "excellent", "new").forEach { k ->
                        FilterChip(selected = condition == k, onClick = { condition = if (condition == k) "" else k }, label = { Text(conditionLabel(k)) })
                    }
                }
                OutlinedTextField(price, { price = it.take(12) }, label = { Text(stringResource(R.string.bought_for) + " ($currency)") }, singleLine = true, keyboardOptions = decimal, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(date, { date = it.take(10) }, label = { Text(stringResource(R.string.bought_on)) }, placeholder = { Text("YYYY-MM-DD") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(value, { value = it.take(12) }, label = { Text(stringResource(R.string.value) + " ($currency)") }, singleLine = true, keyboardOptions = decimal, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(notes, { notes = it.take(5000) }, label = { Text(stringResource(R.string.copy_notes)) }, modifier = Modifier.fillMaxWidth())
                if (bad) Text(stringResource(R.string.bad_number), color = MaterialTheme.colorScheme.error)
                error?.let { ErrorBox(it, null) }
            }
        },
        confirmButton = {
            Button(onClick = {
                val fields = mutableMapOf<String, Any?>()
                val clear = mutableListOf<String>()
                fun text(k: String, now: String, was: String) {
                    if (now.trim() == was) return
                    if (now.isBlank()) clear += k else fields[k] = now.trim()
                }
                fun number(k: String, now: String, was: Double?): Boolean {
                    val t = now.trim().replace(',', '.')
                    if (t == num(was)) return true
                    if (t.isEmpty()) { clear += k; return true }
                    val d = t.toDoubleOrNull() ?: return false
                    if (d < 0) return false
                    fields[k] = d
                    return true
                }
                if (place.trim() != c.location) fields["location"] = place.trim()
                text("condition", condition, c.condition)
                text("purchase_date", date, c.purchaseDate)
                text("notes", notes, c.notes)
                bad = !(number("purchase_price", price, c.purchasePrice) and number("current_value", value, c.currentValue))
                if (bad) return@Button
                if (fields.isEmpty() && clear.isEmpty()) { onDone(null); return@Button }
                scope.launch {
                    try {
                        val saved = api.patchCopy(c, fields, clear)
                        if (fields.containsKey("location")) m.loadPlaces()
                        onDone(saved)
                    } catch (e: Exception) { error = e }
                }
            }) { Text(stringResource(R.string.save)) }
        },
        dismissButton = { TextButton(onClick = { onDone(null) }) { Text(stringResource(R.string.cancel)) } },
    )
}
