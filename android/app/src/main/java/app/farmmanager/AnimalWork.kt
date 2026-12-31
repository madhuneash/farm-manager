package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import org.json.JSONObject

// The work log of an animal, a flock or a house plant: everything done or seen, each kind in its own tab.

/** The animal log's tabs: the first four always show, so it is clear they can be logged. */
private val animalKinds = listOf("feed" to "Feed", "vaccination" to "Vaccination", "illness" to "Disease", "labour" to "Labour", "milk" to "Milk", "eggs" to "Eggs", "medicine" to "Medicine",
    "weight" to "Weight", "vet_visit" to "Vet visits", "cleaning" to "Cleaning", "breeding" to "Breeding", "changes" to "Changes", "note" to "Notes")
private val plantKinds = listOf("water" to "Watering", "feed" to "Fertilizer", "labour" to "Labour", "harvest" to "Harvest", "repot" to "Repotting", "prune" to "Pruning", "pest" to "Pest spraying", "note" to "Notes")
private val breedingTypes = setOf("heat", "service", "preg_check", "birth", "abortion", "dry_off", "candling", "hatch", "promote")
private val plainParts = setOf("all", "note", "changes", "breeding", "weight") // nothing to add up

/** The tab an entry belongs in. */
internal fun animalKind(e: JSONObject): String = if (isMoney(e)) "labour" else when (val type = e.s("type")) {
    "production" -> e.optJSONObject("data")?.optString("product")?.takeIf { it == "milk" || it == "eggs" } ?: "changes"
    "treatment", "deworming" -> "medicine"
    "weigh", "sample" -> "weight"
    "status" -> if (e.optJSONObject("data")?.optString("status") in setOf("sick", "quarantine")) "illness" else "changes"
    in breedingTypes -> "breeding"
    "feed", "vaccination", "illness", "labour", "vet_visit", "cleaning", "note" -> type
    else -> "changes"
}

private fun parts(kinds: List<Pair<String, String>>, rows: List<JSONObject>, kind: (JSONObject) -> String): List<Part<JSONObject>> {
    val all = rows.sortedByDescending { it.s("date") }
    val by = all.groupBy(kind)
    return kinds.map { (id, name) -> Part(id, name, by[id].orEmpty()) }.filterIndexed { i, p -> i < 4 || p.rows.isNotEmpty() } + Part("all", "All", all)
}

/** [fed] is feed given, [paid] is labour paid for without an entry of work. Fish are not vaccinated. */
internal fun animalParts(events: List<JSONObject>, fed: List<JSONObject>, paid: List<JSONObject>, fish: Boolean = false): List<Part<JSONObject>> =
    parts(animalKinds, events + fed + paid, ::animalKind).filter { !fish || it.id != "vaccination" || it.rows.isNotEmpty() }

internal fun plantParts(logs: List<JSONObject>, paid: List<JSONObject>): List<Part<JSONObject>> = parts(plantKinds, logs + paid) { if (isMoney(it)) "labour" else it.s("type") }

internal val workNames = mapOf(
    "heat" to "💗 Heat seen", "service" to "💞 Mating", "preg_check" to "🩺 Pregnancy check", "birth" to "🍼 A birth", "abortion" to "💔 Lost pregnancy", "dry_off" to "🥛 Stopped milking",
    "move" to "🚚 Moved", "treatment" to "💊 Medicine", "vaccination" to "💉 Vaccination", "deworming" to "🪱 Deworming", "weigh" to "⚖️ Weight", "sample" to "⚖️ Weight", "status" to "🏷️ Sick or well",
    "death" to "🕊️ A death", "sale" to "💰 A sale", "slaughter" to "🔪 Slaughtered", "given_away" to "🎁 Given away", "removed" to "🗂️ Removed", "note" to "📝 Note",
    "labour" to "👷 Labour", "illness" to "🤒 Disease", "vet_visit" to "🩺 Vet visit", "cleaning" to "🧹 Cleaning", "feed" to "🌾 Feed",
    "stock" to "➕ More added", "hatch" to "🐣 Eggs hatched", "candling" to "🔦 Eggs checked by light", "cull" to "✂️ Culled", "harvest" to "🎣 Harvest", "stage" to "📈 New stage",
    "split" to "➗ Split the batch", "promote" to "⭐ Keep one as a breeder", "close" to "📦 Closed",
)

private fun named(iconAndName: String) = iconAndName.substringBefore(' ') + " " + t(iconAndName.substringAfter(' '))

internal fun workTitle(e: JSONObject): String = if (e.s("type") == "production") when (e.optJSONObject("data")?.optString("product")) {
    "milk" -> "🥛 " + t("Milk"); "eggs" -> "🥚 " + t("Eggs"); else -> "🧺 " + t("Harvest")
} else named(workNames[e.s("type")] ?: ("📝 " + e.s("type").replace('_', ' ').replaceFirstChar { it.uppercase() }))

private fun people(d: JSONObject) = d.optInt("people").let { if (it > 0) t(if (it == 1) "%d person" else "%d people").format(it) else "" }

/** The details of an entry in one line, in the farmer's language. */
internal fun workDetail(e: JSONObject, currency: String): String {
    val d = e.optJSONObject("data") ?: JSONObject()
    val cost = d.optLong("cost_minor").let { if (it > 0) money(it, currency) else "" }
    val notes = d.optString("notes").ifEmpty { d.optString("text") }
    return when (e.s("type")) {
        "production" -> listOf(fmtQty(d.optDouble("qty", 0.0)) + when (d.optString("product")) { "milk" -> " L"; "eggs" -> " " + t("eggs"); else -> " " + d.optString("unit") }, notes)
        "labour" -> listOf(t(d.optString("work")), people(d), cost, notes)
        "illness" -> listOf(t(d.optString("illness")), d.optInt("sick").let { if (it > 0) t("%d sick").format(it) else "" }, notes)
        "vet_visit", "cleaning" -> listOf(t(d.optString("reason").ifEmpty { d.optString("work") }), cost, notes)
        "note" -> listOf(notes)
        "treatment", "vaccination", "deworming" -> listOf(d.optString("product_name"), t(d.optString("dose")), d.optString("next_due").let { if (it.isEmpty()) "" else t("Next dose") + ": " + dayText(it) }, cost, notes)
        else -> entryLines("event", e, currency).drop(1).map { (k, v) -> "$k: $v" } + notes
    }.filter { it.isNotBlank() }.joinToString(" · ")
}

private fun fedText(e: JSONObject): String {
    val d = e.optJSONObject("data") ?: JSONObject()
    return if (d.optDouble("kg", 0.0) > 0) "${fmtQty(d.optDouble("kg"))} kg" else "${fmtQty(d.optDouble("qty", 0.0))} ${t(d.optString("unit"))}"
}

/** Which form each tab's button opens; the other tabs open the whole + menu. */
private val partForms = mapOf("feed" to Quick.Feed, "vaccination" to Quick.Vaccines, "illness" to Quick.Illness, "labour" to Quick.Labour, "milk" to Quick.Milk, "eggs" to Quick.Eggs,
    "medicine" to Quick.Treatment, "weight" to Quick.Weigh, "vet_visit" to Quick.VetVisit, "cleaning" to Quick.Cleaning, "note" to Quick.Note)

/** The Work log tab of an animal or a flock ([type] "animal" or "batch"). */
internal fun LazyListScope.animalWork(m: AppModel, type: String, r: JSONObject, events: List<JSONObject>) {
    val d = m.detail ?: return
    val currency = m.farm?.currency ?: "INR"
    val sp = r.s("species_id")
    val parts = animalParts(events, d.optJSONArray("feed_given").list { getJSONObject(it) }, d.optJSONArray("paid_labour").list { getJSONObject(it) }, isFish(sp))
    val part = parts.shown("animal work")
    item { PartTabs("animal work", parts, part) }
    item {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
            if (quickContext(m) != null) {
                val q = partForms[part.id]
                GhostButton({ Ui.sheet = { close -> WorkSheet(m, type, r, q, close) } }, Modifier.fillMaxWidth()) { ButtonText("＋ " + t(if (q == Quick.Vaccines) "Record a vaccination" else q?.label ?: "Log work")) }
            }
            if (part.rows.isNotEmpty() && part.id != "feed") HoldHint(m)
            if (part.id == "feed" && part.rows.any { it.optBoolean("shared") }) Text(t("Feed marked For all was shared with the others, so it isn't added up here."), fontSize = 12.sp, color = Muted)
        }
    }
    if (part.id !in plainParts) item { WorkChart(part.id, part.rows.filter { !it.optBoolean("shared") }, currency) }
    if (part.rows.isEmpty()) item { Panel { Text(t("Nothing logged yet."), color = Muted) } }
    items(part.rows.take(200), key = { it.s("id") }) { e ->
        when {
            isMoney(e) -> MoneyRow(m, e, currency)
            e.s("type") == "feed" -> Panel {
                Column(Modifier.fillMaxWidth().clickable { m.open(Page.FeedItem(e.s("item_id"))) }) {
                    Text("${shortDay(e.s("date"))} · ${workTitle(e)} · ${fedText(e)}", fontWeight = FontWeight.Bold)
                    val whose = if (e.optBoolean("shared")) t("For all: %s").format(t(speciesName(sp))) else ""
                    Text(listOf(e.optJSONObject("data")?.optString("product").orEmpty(), whose, e.s("notes")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
                }
            }
            else -> LogRow(m, "event", e, workTitle(e)) {
                Text("${shortDay(e.s("date"))} · ${workTitle(e)}", fontWeight = FontWeight.Bold)
                val said = workDetail(e, currency)
                if (said.isNotEmpty()) Text(said, fontSize = 13.sp, color = Muted, maxLines = 3)
            }
        }
    }
}

/** The form behind a tab's button. A vaccination is chosen from the record's own chart when it has one. */
@Composable
private fun WorkSheet(m: AppModel, type: String, r: JSONObject, q: Quick?, close: () -> Unit) {
    val subject = "$type|${r.s("id")}"
    val doses = if (q != Quick.Vaccines) emptyList() else m.vaccines?.optJSONArray("subjects").list { getJSONObject(it) }.firstOrNull { "${it.s("subject_type")}|${it.s("subject_id")}" == subject }
        ?.optJSONArray("doses").list { getJSONObject(it) }
    if (doses.isNotEmpty()) GiveSheet(m, subject, callName(r), doses, null, close) else quickContext(m)?.let { QuickAdd(m, it, q, close) }
}

// ---------------------------------------------------------------- house plants

private val plantWorkNames = mapOf("water" to "💧 Watered", "feed" to "🧪 Fertilizer", "repot" to "🪴 Repotting", "prune" to "✂️ Pruning", "pest" to "🐛 Pest spraying", "labour" to "👷 Labour", "harvest" to "🧺 Harvest", "note" to "📝 Note")
private val plantJobs = listOf("Watering", "Pruning", "Repotting", "Weeding", "Spraying", "Harvesting", "Carrying", "Other")
private val plantUnits = listOf("flowers", "leaves", "cuttings", "bunches", "fruits", "g", "kg")

private fun plantDetail(l: JSONObject, currency: String): String {
    val d = l.optJSONObject("data") ?: JSONObject()
    val minor = d.optLong("cost_minor").takeIf { it > 0 } ?: d.optLong("price_minor")
    return listOf(if (d.optDouble("qty", 0.0) > 0) "${fmtQty(d.optDouble("qty"))} ${t(d.optString("unit"))}" else "", t(d.optString("work")), people(d), if (minor > 0) money(minor, currency) else "", l.s("notes"))
        .filter { it.isNotBlank() }.joinToString(" · ")
}

/** The Work log tab of a house plant. */
internal fun LazyListScope.plantWork(m: AppModel, p: JSONObject, logs: List<JSONObject>) {
    val currency = m.farm?.currency ?: "INR"
    val parts = plantParts(logs, m.detail?.optJSONArray("paid_labour").list { getJSONObject(it) })
    val part = parts.shown("plant work")
    item { PartTabs("plant work", parts, part) }
    item {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
            if (quickContext(m) != null) GhostButton({ Ui.sheet = { close -> PlantWorkForm(m, if (part.id == "all") "water" else part.id, close) } }, Modifier.fillMaxWidth()) { ButtonText("＋ " + t("Log work")) }
            if (part.rows.isNotEmpty()) HoldHint(m)
        }
    }
    if (part.id !in plainParts) item { WorkChart(part.id, part.rows, currency) }
    if (part.rows.isEmpty()) item { Panel { Text(t("Nothing logged yet."), color = Muted) } }
    items(part.rows.take(200), key = { it.s("id") }) { l ->
        if (isMoney(l)) return@items MoneyRow(m, l, currency)
        val title = named(plantWorkNames[l.s("type")] ?: "📝 Note")
        LogRow(m, "houseplant", l, title) {
            Text("${shortDay(l.s("date"))} · $title", fontWeight = FontWeight.Bold)
            val said = plantDetail(l, currency)
            if (said.isNotEmpty()) Text(said, fontSize = 13.sp, color = Muted, maxLines = 3)
        }
    }
}

/** Work on the house plant whose page is open, on any past day. */
@Composable
internal fun PlantWorkForm(m: AppModel, start: String = "water", close: () -> Unit) {
    val p = m.detail?.optJSONObject("plant") ?: return
    val currency = m.farm?.currency ?: "INR"
    var type by remember { mutableStateOf(start) }
    var date by remember { mutableStateOf(LocalDate.now().toString()) }
    var job by remember { mutableStateOf(plantJobs[0]) }
    var people by remember { mutableStateOf("1") }
    var qty by remember { mutableStateOf("") }
    var unit by remember { mutableStateOf(plantUnits[0]) }
    var unitName by remember { mutableStateOf("") }
    var price by remember { mutableStateOf("") }
    var notes by remember { mutableStateOf("") }
    val sells = type == "harvest"
    val asksMoney = canSetUp(m) && type in setOf("harvest", "labour", "feed", "repot", "pest")
    val amount = qty.replace(',', '.').toDoubleOrNull()
    val minor = if (price.isBlank() || !asksMoney) 0L else toMinor(price, currency)
    val counted = if (unit == "~other") unitName.trim() else unit
    FormSheet(
        onDismissRequest = close,
        title = { Text("📝 " + t("Log work")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ChipRow { plantWorkNames.forEach { (k, l) -> PickChip(type == k, { type = k }, label = { ChipText(named(if (k == "water") "💧 Watering" else l)) }) } }
                DateField(t("Day"), date, { date = it })
                if (sells) {
                    InputField(qty, { qty = it.take(10) }, label = { Text(t("How many")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "kg_day")
                    PickField(t("Counted in"), unit, plantUnits.map { Choice(it, t(it)) } + Choice("~other", "✏️ " + t("Other"))) { unit = it }
                    if (unit == "~other") InputField(unitName, { unitName = it.take(30) }, label = { Text(t("Name of the unit")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                }
                if (type == "labour") {
                    PickField(t("Which work"), job, plantJobs.map { Choice(it, t(it)) }) { job = it }
                    InputField(people, { people = it.filter(Char::isDigit).take(3) }, label = { Text(t("How many people")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                }
                if (asksMoney) InputField(price, { price = it.take(12) }, label = { Text(t(if (sells) "Sold for (optional)" else if (type == "labour") "Paid (optional)" else "Cost (optional)") + " ($currency)") }, singleLine = true,
                    isError = minor == null, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
                InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val d = JSONObject()
                if (sells) d.put("qty", amount).put("unit", counted)
                if (type == "labour") { d.put("work", job); people.toIntOrNull()?.takeIf { it > 0 }?.let { d.put("people", it) } }
                if (minor != null && minor > 0) d.put(if (sells) "price_minor" else "cost_minor", minor)
                m.plantWork(p.s("id"), type, d, notes.trim(), date)
                close()
            }, enabled = minor != null && (!sells || (amount != null && amount > 0 && counted.isNotEmpty())) && (type != "note" || notes.isNotBlank())) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
