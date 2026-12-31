package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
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
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.util.Currency
import org.json.JSONObject

// Correcting history: a long press on any past entry opens it to change its day, its numbers and its notes, or to
// delete it. The engine puts everything that followed from the entry right too: head counts, money, due dates.

enum class Kept { Text, Number, Money, YesNo }

/** One value of an entry that can be corrected. */
data class EntryField(val key: String, val label: String, val kind: Kept)

/** What the engine works out by itself or can't change afterwards. */
private val fixedKeys = setOf("_undo", "undo", "created", "opening", "count_after", "product_id", "product_name", "withdrawal_until", "hatch_pct", "fertile_pct",
    "est_biomass_kg", "stage", "location_id", "status", "result", "inbreeding", "expected_due", "vaccine_id", "vaccine_name", "disease", "offspring",
    "sire_id", "sire_tag", "alive", "sex", "product", "site", "queen_seen", "eggs_seen", "strength", "end_season", "plot_crop_id", "child_id", "dose", "notes",
    "change", "crop_name", "tree_key", "replanted_with", "replanted_name", "replanted_key")

/** Values an entry may not have yet but which are often forgotten. */
private fun usualKeys(kind: String, type: String): List<String> = when ("$kind $type") {
    "event death", "event cull" -> listOf("cause")
    "event sale", "event harvest", "event slaughter" -> listOf("price_minor", "buyer", "buyer_phone")
    "plot harvest" -> listOf("qty_kg", "price_minor")
    "plot fertilizer", "plot spray", "plot sowing", "plot ploughing", "hive feed", "hive treatment", "hive queen", "store add" -> listOf("cost_minor")
    "plot watering" -> listOf("litres")
    "plot labour", "event labour", "houseplant labour" -> listOf("people", "cost_minor")
    "event vet_visit", "event treatment", "event vaccination", "event deworming", "houseplant feed", "houseplant repot", "houseplant pest" -> listOf("cost_minor")
    "event illness" -> listOf("illness")
    "houseplant harvest" -> listOf("qty", "price_minor")
    "hive harvest" -> listOf("honey_kg", "wax_kg", "price_minor")
    "store sell" -> listOf("price_minor")
    else -> emptyList()
}

private fun keyLabel(key: String): String = when (key) {
    "sick" -> t("How many are sick"); "illness" -> t("Disease, or what you see")
    "people" -> t("How many people"); "work" -> t("Which work"); "count" -> t("How many"); "cause" -> t("Cause"); "price_minor" -> t("Price received"); "cost_minor" -> t("Cost"); "buyer" -> t("Buyer")
    "buyer_phone" -> t("Buyer phone"); "buyer_email" -> t("Buyer email"); "qty" -> t("Quantity"); "qty_kg" -> t("How many kg"); "litres" -> t("Litres")
    "weight_kg" -> t("Weight (kg)"); "avg_weight_g" -> t("Average weight (g)"); "honey_kg" -> t("Honey (kg)"); "wax_kg" -> t("Wax (kg)")
    "reason" -> t("Reason"); "sire_note" -> t("Father"); "for" -> t("For"); "withdrawal_days" -> t("Days to wait before using milk, meat, eggs or honey")
    "replanted" -> t("How many were replaced")
    "brood_frames" -> t("Brood frames"); "queen_cells" -> t("Queen cells"); "dead" -> t("Born dead"); "cost" -> t("Cost")
    else -> t(key.replace('_', ' ').replaceFirstChar { it.uppercase() })
}

/** The values of an entry a farmer can correct: the ones it has, then the usual ones it lacks. */
fun entryFields(kind: String, type: String, data: JSONObject): List<EntryField> {
    val more = if (kind == "plot" && type == "trees" && data.optString("change") in setOf("died", "removed")) listOf("cause", "replanted") else emptyList()
    val has = data.keys().asSequence().filter { k -> k !in fixedKeys && !k.endsWith("_id") && !k.endsWith("_code") && data.get(k).let { it is Number || it is String || it is Boolean } }.toList()
    // A harvest in a unit of weight has one number to correct; what one weighs follows from the count and the weight.
    val unit = if (kind in setOf("plot", "houseplant") && type == "harvest") data.optString("unit") else ""
    val skip = if (unit.isEmpty()) emptySet() else setOf("unit", "unit_g") + if (unit in weightUnits) setOf("qty_kg") else emptySet()
    return ((if (unit.isEmpty()) emptyList() else listOf("qty")) + has + usualKeys(kind, type) + more).distinct().filter { it !in skip }.map { k ->
        val v = data.opt(k)
        val sort = when {
            k.endsWith("_minor") -> Kept.Money
            v is Boolean -> Kept.YesNo
            v is Number || k.endsWith("_kg") || k == "litres" || k == "people" || k == "sick" || k == "replanted" -> Kept.Number
            else -> Kept.Text
        }
        EntryField(k, if (unit.isNotEmpty() && k == "qty") t("How many") + " (${t(unit)})" else if (unit.isNotEmpty() && k == "qty_kg") t("Weight of all of it (kg)") else keyLabel(k), sort)
    }
}

/** Minor units as they are typed: 123450 paise as "1234.5". */
fun minorText(minor: Long, currency: String): String {
    val digits = runCatching { Currency.getInstance(currency).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0)
    return java.math.BigDecimal.valueOf(minor, digits).stripTrailingZeros().toPlainString()
}

/** The changed values only, as the engine takes them, or null while something typed isn't a number. */
fun entryChanges(fields: List<EntryField>, data: JSONObject, typed: Map<String, String>, currency: String): JSONObject? {
    val out = JSONObject()
    for (f in fields) {
        val now = typed[f.key]?.trim() ?: continue
        when (f.kind) {
            Kept.Text -> if (now != data.optString(f.key)) out.put(f.key, now)
            Kept.YesNo -> if ((now == "true") != data.optBoolean(f.key)) out.put(f.key, now == "true")
            Kept.Money -> { val v = if (now.isEmpty()) 0L else toMinor(now, currency)?.takeIf { it >= 0 } ?: return null; if (v != data.optLong(f.key)) out.put(f.key, v) }
            Kept.Number -> {
                if (now.isEmpty()) { if (data.has(f.key)) return null else continue }
                val v = now.replace(',', '.').toDoubleOrNull()?.takeIf { it >= 0 } ?: return null
                if (v != data.optDouble(f.key)) out.put(f.key, v)
            }
        }
    }
    return out
}

/** Makes a history row open for correction on a long press (owners and managers). */
@Composable
fun Modifier.correctable(m: AppModel, onTap: () -> Unit = {}, open: () -> Unit): Modifier {
    val haptic = rememberHaptic()
    return combinedClickable(onClick = onTap, onLongClickLabel = t("Change or delete"), onLongClick = if (canSetUp(m)) ({ haptic(HapticFeedbackType.LongPress); open() }) else null)
}

/** Says once above a history that rows can be held. */
@Composable
fun HoldHint(m: AppModel) = Text(t(if (canSetUp(m)) "Tap an entry to open it. Hold it to change or delete it." else "Tap an entry to open it."), fontSize = 12.sp, color = Muted)

/** A history row: a tap opens all of it, a long press goes straight to changing it when [change] is given. */
@Composable
fun Modifier.entryRow(m: AppModel, open: () -> Unit, change: (() -> Unit)?): Modifier =
    if (change != null) correctable(m, open, change) else clickable(onClick = open)

/** Bookkeeping of the engine that says nothing to a farmer. */
private val innerKeys = setOf("undo", "created", "unit", "unit_g", "tree_key", "replanted_key", "notes", "note")

/** Everything a saved entry holds, as a name and a value each, for reading. */
fun entryLines(kind: String, e: JSONObject, currency: String): List<Pair<String, String>> {
    val data = e.optJSONObject("data") ?: JSONObject()
    val out = mutableListOf(t("Day") to dayText(e.s("date")))
    val unit = data.optString("unit")
    if (kind == "store" && e.optDouble("qty_kg", 0.0) > 0) out += t("How many kg") to fmtQty(e.optDouble("qty_kg"))
    for (k in data.keys().asSequence().filter { it !in innerKeys && !it.startsWith("_") && !it.endsWith("_id") }.sortedBy { if (it == "qty") 0 else 1 }) {
        val v = data.opt(k)
        val said = when {
            v is Boolean -> t(if (v) "Yes" else "No")
            v is Number && k.endsWith("_minor") -> if (v.toLong() == 0L) "" else money(v.toLong(), currency)
            v is Number && k == "qty" && unit.isNotEmpty() -> "${plainNumber(v.toDouble())} ${t(unit)}"
            v is Number -> plainNumber(v.toDouble())
            v is String && Regex("\\d{4}-\\d{2}-\\d{2}").matches(v) -> dayText(v)
            v is String -> t(v.replace('_', ' '))
            else -> "" // lists are the engine's own
        }
        if (said.isBlank()) continue
        out += (if (k == "qty_kg" && unit.isNotEmpty()) t("Weight of all of it (kg)") else keyLabel(k)) to said
    }
    if (unit.isNotEmpty() && unit !in weightUnits && data.optDouble("unit_g", 0.0) > 0) out += t("One weighs about") to "${fmtQty(data.optDouble("unit_g") / 1000)} kg"
    return out
}

/** A money entry the same way. */
fun moneyLines(e: JSONObject, currency: String): List<Pair<String, String>> = listOf(
    t("Day") to dayText(e.s("date")), t("Amount") to money(e.optLong("amount_minor"), currency),
    t("Category") to t(e.s("category").replace('_', ' ').replaceFirstChar { it.uppercase() }), t("For") to e.s("link_label"),
).filter { it.second.isNotBlank() }

/** One saved entry in full. [costs] are money entries of the same day and place; [change] opens it for correction. */
@Composable
fun EntrySheet(m: AppModel, title: String, lines: List<Pair<String, String>>, notes: String, by: String, close: () -> Unit, costs: List<JSONObject> = emptyList(), change: (() -> Unit)? = null) {
    val currency = m.farm?.currency ?: "INR"
    FormSheet(
        onDismissRequest = close,
        title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                lines.forEach { (k, v) -> Field(k, v) }
                if (notes.isNotBlank()) Text(notes, Modifier.padding(top = 8.dp))
                if (costs.isNotEmpty()) {
                    MicroHeader(t("Costs on this day"), Modifier.padding(top = 14.dp, bottom = 2.dp))
                    costs.forEach { c -> LedgerLine(c.s("description").ifEmpty { t(c.s("category").replace('_', ' ').replaceFirstChar { it.uppercase() }) }, money(c.optLong("amount_minor"), currency), strong = false) }
                }
                if (by.isNotBlank()) Text(t("Recorded by %s").format(by), Modifier.padding(top = 10.dp), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = { PopButton(close) { ButtonText(t("Close")) } },
        dismissButton = if (change != null && canSetUp(m)) ({ TextButton(change) { ButtonText("✏️ " + t("Change or delete")) } }) else null,
    )
}

/** Change or delete one saved entry. [kind] is event, plot, hive, store or houseplant. */
@Composable
fun CorrectSheet(m: AppModel, kind: String, e: JSONObject, title: String, close: () -> Unit) {
    val data = remember { e.optJSONObject("data") ?: JSONObject() }
    val currency = m.farm?.currency ?: "INR"
    val fields = remember { entryFields(kind, e.s("type"), data) }
    val oldNotes = if (kind == "event") data.optString("notes") else e.s("notes")
    var date by remember { mutableStateOf(e.s("date")) }
    var notes by remember { mutableStateOf(oldNotes) }
    var kg by remember { mutableStateOf(if (e.optDouble("qty_kg", 0.0) > 0) fmtQty(e.optDouble("qty_kg")) else "") }
    val hasKg = kind == "store" && e.optDouble("qty_kg", 0.0) > 0
    var typed by remember { mutableStateOf(fields.associate { f -> f.key to when (f.kind) {
        Kept.Money -> data.optLong(f.key).takeIf { it > 0 }?.let { minorText(it, currency) } ?: ""
        Kept.Number -> if (data.has(f.key)) plainNumber(data.optDouble(f.key)) else ""
        Kept.YesNo -> data.optBoolean(f.key).toString()
        Kept.Text -> data.optString(f.key)
    } }) }
    var asking by remember { mutableStateOf(false) }
    val changes = entryChanges(fields, data, typed, currency)
    val newKg = kg.replace(',', '.').toDoubleOrNull()
    if (asking) return AskDelete(title, { asking = false }) { m.deleteEntry(kind, e.s("id")); close() }
    FormSheet(
        onDismissRequest = close,
        title = { Text("✏️ $title") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                DateField(t("Day"), date, { date = it })
                if (hasKg) InputField(kg, { kg = it.take(10) }, label = { Text(t("How many kg")) }, singleLine = true, isError = newKg == null || newKg <= 0,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "kg_day")
                fields.forEach { f ->
                    val v = typed.getValue(f.key)
                    fun put(s: String) { typed = typed + (f.key to s) }
                    if (f.kind == Kept.YesNo) {
                        Text(f.label, fontSize = 13.sp, color = Muted)
                        ChipRow {
                            PickChip(v == "true", { put("true") }, label = { ChipText(t("Yes")) })
                            PickChip(v != "true", { put("false") }, label = { ChipText(t("No")) })
                        }
                    } else InputField(v, { put(it.take(if (f.kind == Kept.Text) 200 else 12)) }, label = { Text(f.label + if (f.kind == Kept.Money) " ($currency)" else "") }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = if (f.kind == Kept.Text) KeyboardType.Text else KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = if (f.kind == Kept.Money) "price" else keptKeys[f.key] ?: if (f.kind == Kept.Number) "count0" else "")
                }
                InputField(notes, { notes = it.take(500) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
                TextButton({ asking = true }) { ButtonText("🗑️ " + t("Delete this entry"), color = Bad) }
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject()
                if (date != e.s("date")) b.put("date", date)
                if (notes.trim() != oldNotes) b.put("notes", notes.trim())
                if (hasKg && newKg != e.optDouble("qty_kg")) b.put("qty_kg", newKg)
                if (changes!!.length() > 0) b.put("data", changes)
                if (b.length() > 0) m.editEntry(kind, e.s("id"), b)
                close()
            }, enabled = changes != null && (!hasKg || (newKg != null && newKg > 0))) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Asks before an entry is taken out of the records. */
@Composable
fun AskDelete(title: String, close: () -> Unit, yes: () -> Unit) = FormSheet(
    onDismissRequest = close,
    title = { Text(t("Delete this entry?")) },
    text = {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(title)
            Text(t("What it changed is put back too: head counts, stock and money."), fontSize = 13.sp, color = Muted)
        }
    },
    confirmButton = { PopButton(yes, danger = true) { ButtonText(t("Yes, delete")) } },
    dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
)

/** A number as it is typed, with no rounding or grouping. */
fun plainNumber(v: Double): String = if (v.isNaN()) "" else java.math.BigDecimal.valueOf(v).stripTrailingZeros().toPlainString()
