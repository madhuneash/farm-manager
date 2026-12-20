package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

private val storeLogs = listOf(
    "water" to "💧 Watered", "turn" to "🔄 Turned", "add" to "➕ Added", "harvest" to "🧺 Harvested", "use" to "🥄 Used",
    "sell" to "🏷️ Sold", "spoil" to "🗑️ Spoilt or lost", "note" to "📝 Note",
)
private val stageLabel = mapOf("making" to "⏳ Making", "ready" to "✅ Ready", "in_use" to "🟢 In use", "empty" to "⚪ Empty", "closed" to "Closed")
private val storeDate = Regex("""\d{4}-\d{2}-\d{2}""")

private fun kgs(v: Double) = "${fmtQty(Math.round(v * 10) / 10.0)} kg"
private fun daysText(left: Double, d: Int?) = if (left <= 0.0 || d == null) t("None now") else t("%d days").format(d)

/** The Crops tab's Compost or Fodder view. */
internal fun LazyListScope.storesList(m: AppModel, group: String) {
    val s = m.stores?.optJSONObject("stores")
    if (s == null) { item { Empty(t("Loading…")) }; return }
    val b = s.optJSONObject("fodder") ?: JSONObject()
    val list = s.optJSONArray("stores").list { getJSONObject(it) }.filter { it.s("group") == group }
    fun opt(k: String): Int? = if (b.isNull(k)) null else b.optInt(k)
    item {
        if (group == "fodder") Panel("🌾 " + t("How long the fodder lasts")) {
            Field(t("Green fodder"), daysText(b.optDouble("green_left_kg"), opt("green_days")) + " · " + kgs(b.optDouble("green_left_kg")))
            Field(t("Dry fodder"), daysText(b.optDouble("dry_left_kg"), opt("dry_days")) + " · " + kgs(b.optDouble("dry_left_kg")))
            Field(t("Needed a day"), t("%s green, %s dry").format(kgs(b.optDouble("green_need_kg")), kgs(b.optDouble("dry_need_kg"))))
            if (b.optDouble("green_coming_kg") > 0) Field(t("Silage fermenting"), kgs(b.optDouble("green_coming_kg")))
            Text(b.s("note"), fontSize = 12.sp, color = Color.Gray)
        } else Panel("🪱 " + t("Compost")) {
            Field(t("Compost to use"), kgs(b.optDouble("compost_left_kg")))
            if (b.optInt("compost_ready") > 0) Field(t("Ready to harvest"), "${b.optInt("compost_ready")}")
            if (b.optInt("compost_making") > 0) Field(t("Making"), "${b.optInt("compost_making")}")
        }
    }
    if (list.isEmpty()) item { Empty(t(if (group == "fodder") "No fodder recorded yet. Tap + to add silage, hay, straw or green fodder." else "No compost beds yet. Tap + to add a vermicompost bed or compost heap.")) }
    items(list) { x ->
        Panel {
            Row(Modifier.fillMaxWidth().clickable { m.open(Page.Store(x.getString("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                Text(x.s("icon"), fontSize = 32.sp)
                Spacer(Modifier.width(10.dp))
                Column(Modifier.weight(1f)) {
                    Text(listOf(x.s("code"), x.s("name")).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold)
                    Text(listOf(t(x.s("kind_name")), x.s("crop")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Color.Gray)
                    val st = t(stageLabel[x.s("stage")] ?: x.s("stage"))
                    val more = if (x.s("stage") == "making" && x.s("ready_on").isNotEmpty()) t("ready %s").format(shortDay(x.s("ready_on"))) else kgs(x.optDouble("left_kg")) + " " + t("left")
                    Text("$st · $more", fontSize = 13.sp)
                    val today = java.time.LocalDate.now().toString()
                    val todo = listOfNotNull(
                        x.s("next_water").takeIf { it.isNotEmpty() && it <= today }?.let { "💧 " + t("check moisture") },
                        x.s("next_turn").takeIf { it.isNotEmpty() && it <= today }?.let { "🔄 " + t("turn it") })
                    if (todo.isNotEmpty()) Text(todo.joinToString(" · "), fontSize = 12.sp, color = Color(0xFF9A5B00))
                }
                Text("›", fontSize = 22.sp, color = Color.Gray)
            }
        }
    }
}

/** One compost bed or fodder store with its record. */
@Composable
fun StoreDetail(m: AppModel) {
    val d = m.detail ?: return Empty(t("Loading…"))
    val x = d.optJSONObject("store") ?: return Empty(t("Loading…"))
    val logs = d.optJSONArray("logs").list { getJSONObject(it) }
    var log by remember { mutableStateOf<String?>(null) }
    val compost = x.s("group") == "compost"
    val open = x.s("stage") != "closed"
    val currency = m.farm?.currency ?: "INR"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            BackRow(m, "Back")
            Header(x.s("icon"), listOf(x.s("code"), x.s("name")).filter { it.isNotEmpty() }.joinToString(" · "),
                listOf(listOf(t(x.s("kind_name")), x.s("crop")).filter { it.isNotEmpty() }.joinToString(" · "), t(stageLabel[x.s("stage")] ?: x.s("stage"))), null)
            if (open) Row(Modifier.padding(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                val pad = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
                val (first, label) = when {
                    !compost -> "use" to "🥄 " + t("Fed")
                    x.s("stage") == "ready" -> "harvest" to "🧺 " + t("Harvest")
                    x.s("stage") == "making" -> "water" to "💧 " + t("Watered")
                    else -> "use" to "🥄 " + t("Used")
                }
                Button({ log = first }, contentPadding = pad) { Text(label, maxLines = 1) }
                if (compost && x.s("stage") == "making") FilledTonalButton({ log = "turn" }, contentPadding = pad) { Text("🔄 " + t("Turned"), maxLines = 1) }
                FilledTonalButton({ log = if (compost) "use" else "add" }, contentPadding = pad) { Text("📝 " + t("Log"), maxLines = 1) }
            }
            if (open) NotesPanel(m, NoteSubject("store", x.s("id"), listOf(x.s("code"), x.s("name")).filter { it.isNotEmpty() }.joinToString(" · ")))
            Panel(t("Details")) {
                Field(t(if (compost) "Started" else "Made or brought in"), shortDay(x.s("started_on")) + " · " + t("%d days ago").format(x.optInt("age_days")))
                Field(t("Ready"), x.s("ready_on").ifEmpty { null }?.let { shortDay(it) } ?: t("at once"))
                Field(t(if (compost) "Material in" else "Amount at start"), kgs(x.optDouble("input_kg")))
                if (compost && x.optDouble("worms_kg") > 0) Field(t("Worms"), kgs(x.optDouble("worms_kg")))
                if (compost) Field(t("Last watered"), x.s("last_water").ifEmpty { null }?.let { shortDay(it) } ?: "—")
                if (x.s("next_turn").isNotEmpty()) Field(t("Turn next"), shortDay(x.s("next_turn")))
                if (x.s("notes").isNotEmpty()) Text(x.s("notes"), fontSize = 13.sp)
            }
            Panel(t(if (compost) "Compost" else "Stock")) {
                Field(t(if (compost) "Harvested" else "Made, bought or added"), kgs(x.optDouble("made_kg")))
                Field(t("Used"), kgs(x.optDouble("used_kg")))
                Field(t("Sold"), kgs(x.optDouble("sold_kg")))
                Field(t("Spoilt"), kgs(x.optDouble("spoilt_kg")))
                Field(t("Left"), kgs(x.optDouble("left_kg")))
                if (!compost) Field(t("Used a day"), kgs(x.optDouble("use_per_day_kg")))
            }
            Text(t("Record"), fontWeight = FontWeight.Bold, color = Look.ink, modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp))
        }
        if (logs.isEmpty()) item { Empty(t("Nothing logged yet.")) }
        items(logs) { l ->
            val data = l.optJSONObject("data") ?: JSONObject()
            val void = !l.isNull("voided_at")
            Panel {
                Text("${t(storeLogs.toMap()[l.s("type")] ?: l.s("type"))} · ${shortDay(l.s("date"))}", fontWeight = FontWeight.Bold, color = if (void) Color.Gray else Color.Unspecified)
                val bits = listOfNotNull(
                    l.optDouble("qty_kg").takeIf { it > 0 }?.let { kgs(it) },
                    data.s("for").ifEmpty { null }?.let { t("for %s").format(it) },
                    data.optLong("price_minor").takeIf { it > 0 }?.let { t("sold for %s").format(money(it, currency)) },
                    data.optLong("cost_minor").takeIf { it > 0 }?.let { t("cost %s").format(money(it, currency)) })
                if (bits.isNotEmpty()) Text(bits.joinToString(" · "), fontSize = 13.sp)
                if (l.s("notes").isNotEmpty()) Text(l.s("notes"), fontSize = 13.sp, color = Color.Gray)
                if (void) Text(t("void: %s").format(l.s("void_reason")), fontSize = 12.sp, color = Color.Gray)
            }
        }
    }
    log?.let { type -> StoreLogDialog(m, x, type) { log = null } }
}

/** Log watering, turning, adding, harvesting, using, selling or losing material. */
@Composable
internal fun StoreLogDialog(m: AppModel, store: JSONObject?, start: String, group: String = store?.s("group") ?: "compost", close: () -> Unit) {
    val all = m.stores?.optJSONObject("stores")?.optJSONArray("stores").list { getJSONObject(it) }.filter { it.s("group") == group && it.s("stage") != "closed" }
    var id by remember { mutableStateOf(store?.s("id") ?: all.singleOrNull()?.s("id")) }
    val compost = group == "compost"
    val types = storeLogs.filter { compost || it.first !in setOf("water", "turn", "harvest") }
    var type by remember { mutableStateOf(start.takeIf { s -> types.any { it.first == s } } ?: types.first().first) }
    var qty by remember { mutableStateOf("") }
    var forWhat by remember { mutableStateOf("") }
    var price by remember { mutableStateOf("") }
    var notes by remember { mutableStateOf("") }
    val manager = m.farm?.role != "worker"
    val currency = m.farm?.currency ?: "INR"
    val needsQty = type in setOf("add", "harvest", "use", "sell", "spoil")
    val qtyOk = !needsQty || (qty.replace(',', '.').toDoubleOrNull() ?: 0.0) > 0
    val priceOk = price.isBlank() || toMinor(price, currency) != null
    AlertDialog(
        onDismissRequest = close,
        title = { Text((store?.s("icon") ?: if (compost) "🪱" else "🌾") + " " + (store?.s("code")?.let { t("Log for %s").format(it) } ?: t("Log"))) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (store == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    all.forEach { x -> FilterChip(selected = id == x.s("id"), onClick = { id = x.s("id") }, label = { Text(listOf(x.s("code"), x.s("name")).filter { it.isNotEmpty() }.joinToString(" · ")) }) }
                }
                if (store == null && all.isEmpty()) Text(t("Add one first."), color = Color.Gray)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    types.forEach { (k, l) -> FilterChip(selected = type == k, onClick = { type = k }, label = { Text(t(l)) }) }
                }
                if (needsQty) OutlinedTextField(qty, { qty = it.take(10) }, label = { Text(t("How many kg")) }, singleLine = true, isError = qty.isNotBlank() && !qtyOk,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (type == "use") OutlinedTextField(forWhat, { forWhat = it.take(60) }, label = { Text(t(if (compost) "Used on (plot or crop)" else "Fed to")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (manager && (type == "sell" || type == "add")) OutlinedTextField(price, { price = it.take(12) }, label = { Text(t(if (type == "sell") "Sold for (optional)" else "Cost (optional)") + " ($currency)") },
                    singleLine = true, isError = !priceOk, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                OutlinedTextField(notes, { notes = it.take(300) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            Button({
                val data = JSONObject()
                if (forWhat.isNotBlank()) data.put("for", forWhat.trim())
                toMinor(price, currency)?.takeIf { it > 0 && price.isNotBlank() }?.let { data.put(if (type == "sell") "price_minor" else "cost_minor", it) }
                m.logStore(id!!, type, if (needsQty) qty.replace(',', '.').toDouble() else 0.0, data, notes.trim())
                close()
            }, enabled = id != null && qtyOk && priceOk) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

/** Add a compost bed or a fodder store. */
@Composable
internal fun NewStoreForm(m: AppModel, group: String, close: () -> Unit) {
    val kinds = m.stores?.optJSONObject("stores")?.optJSONArray("kinds").list { getJSONObject(it) }.filter { it.s("group") == group }
    var kind by remember { mutableStateOf(kinds.firstOrNull()?.s("id") ?: if (group == "compost") "vermicompost" else "silage") }
    var name by remember { mutableStateOf("") }
    var crop by remember { mutableStateOf("") }
    var started by remember { mutableStateOf("") }
    var amount by remember { mutableStateOf("") }
    var worms by remember { mutableStateOf("") }
    val compost = group == "compost"
    val numOk = listOf(amount, worms).all { it.isBlank() || (it.replace(',', '.').toDoubleOrNull() ?: -1.0) >= 0 }
    val dateOk = started.isBlank() || storeDate.matches(started.trim())
    AlertDialog(
        onDismissRequest = close,
        title = { Text(if (compost) "🪱 " + t("Add a compost bed") else "🌾 " + t("Add a fodder store")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    kinds.forEach { k -> FilterChip(selected = kind == k.s("id"), onClick = { kind = k.s("id") }, label = { Text("${k.s("icon")} ${t(k.s("name"))}") }) }
                }
                kinds.firstOrNull { it.s("id") == kind }?.let { Text(t(it.s("note")), fontSize = 12.sp, color = Color.Gray) }
                OutlinedTextField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(crop, { crop = it.take(80) }, label = { Text(t(if (compost) "Made from" else "Fodder crop")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(started, { started = it.take(10) }, label = { Text(t(if (compost) "Started on (YYYY-MM-DD), empty for today" else "Made or brought in (YYYY-MM-DD), empty for today")) },
                    singleLine = true, isError = !dateOk, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(amount, { amount = it.take(10) }, label = { Text(t(if (compost) "Material put in (kg)" else "Amount (kg)")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (kind == "vermicompost") OutlinedTextField(worms, { worms = it.take(8) }, label = { Text(t("Worms added (kg)")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            Button({
                val b = JSONObject().put("kind", kind).put("name", name.trim()).put("crop", crop.trim())
                    .put("input_kg", amount.replace(',', '.').toDoubleOrNull() ?: 0.0).put("worms_kg", worms.replace(',', '.').toDoubleOrNull() ?: 0.0)
                if (started.isNotBlank()) b.put("started_on", started.trim())
                m.addStore(b)
                close()
            }, enabled = numOk && dateOk) { Text(t("Add")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

/** The + button on the Compost or Fodder view, or on one bed or store. */
@Composable
internal fun StoreQuickAdd(m: AppModel, c: QuickContext, close: () -> Unit) {
    val group = c.storeGroup ?: "compost"
    val store = c.subjectId?.let { id -> m.detail?.optJSONObject("store")?.takeIf { it.s("id") == id } }
    var pick by remember { mutableStateOf(if (store != null) (if (group == "compost") "water" else "use") else null) }
    when (val p = pick) {
        null -> AlertDialog(
            onDismissRequest = close,
            title = { Text(if (group == "compost") "🪱 " + t("Compost") else "🌾 " + t("Fodder")) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    FilledTonalButton({ pick = "new" }, modifier = Modifier.fillMaxWidth()) { Text("➕  " + t(if (group == "compost") "Add a compost bed" else "Add a fodder store"), fontSize = 16.sp) }
                    val opts = if (group == "compost") listOf("water", "turn", "harvest", "use") else listOf("use", "add", "sell")
                    opts.forEach { k -> FilledTonalButton({ pick = k }, modifier = Modifier.fillMaxWidth()) { Text(t(storeLogs.toMap()[k]!!), fontSize = 16.sp) } }
                    FilledTonalButton({ pick = "reminder" }, modifier = Modifier.fillMaxWidth()) { Text("🔔  " + t("A reminder"), fontSize = 16.sp) }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(close) { Text(t("Cancel")) } },
        )
        "new" -> NewStoreForm(m, group, close)
        "reminder" -> NoteForm(m, c.noteSubject(), null, close)
        else -> StoreLogDialog(m, store, p, group, close)
    }
}
