package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import org.json.JSONObject

// Sheds, pens, cages, ponds and tanks: how big each is, how many full-grown animals it has room for, who lives there
// and what it cost. The space each animal needs comes from the engine's guide.

internal const val FEET = 0.3048

/** Whether this farm measures in feet: farms with land in cents, acres, guntha or square feet do. */
internal fun inFeet(unit: String?) = unit.isNullOrEmpty() || unit in setOf("cent", "acre", "guntha", "sqft")

internal fun decimal(v: String) = v.filter { it.isDigit() || it == '.' || it == ',' }.take(8)
internal fun number(v: String): Double? = v.replace(',', '.').toDoubleOrNull()?.takeIf { it > 0 }

/** Metres as they are typed or shown: whole feet and tenths, or metres. */
internal fun lengthText(m: Double, feet: Boolean) = plainNumber(Math.round((if (feet) m / FEET else m) * 10) / 10.0)
internal fun sizeText(l: Double, w: Double, feet: Boolean) = "${lengthText(l, feet)} × ${lengthText(w, feet)} " + t(if (feet) "ft" else "m")
internal fun surfaceText(m2: Double, feet: Boolean) = if (feet) "%,.0f ".format(m2 / FEET / FEET) + t("sq ft") else fmtQty(Math.round(m2 * 10) / 10.0) + " m²"

internal fun waysFor(guide: JSONObject?, species: String): List<JSONObject> = guide?.optJSONArray("ways").list { getJSONObject(it) }.filter { it.s("species") == species }

/** How many full-grown animals fit under the roof and in the yard; null where the size or need isn't known. The engine counts the same way. */
internal fun roomFor(way: JSONObject?, coveredM2: Double, openM2: Double): Pair<Int?, Int?> {
    fun fit(area: Double, each: Double) = if (area > 0 && each > 0) (area / each + 1e-6).toInt() else null
    return fit(coveredM2, way?.optDouble("covered_m2", 0.0) ?: 0.0) to fit(openM2, way?.optDouble("open_m2", 0.0) ?: 0.0)
}

internal fun placeIcon(l: JSONObject): String = l.s("species_id").ifEmpty { null }?.let { speciesIcon(it) } ?: placeKinds.toMap()[l.s("kind")]?.substringBefore(' ') ?: "🏠"
internal fun placeName(l: JSONObject) = l.s("name").takeIf { it != l.s("code") }.orEmpty().ifEmpty { l.s("code") }
private fun kindName(kind: String) = t(placeKinds.toMap()[kind] ?: kind)

/** "12 of 40", or just how many live there when its room isn't known. */
@Composable
private fun RoomLine(l: JSONObject) {
    val limit = l.optInt("limit")
    val count = l.optInt("count")
    when (l.s("state")) {
        "over" -> Text("⚠️ " + t("Crowded: %1\$d animals, room for %2\$d").format(count, limit), fontSize = 13.sp, color = Bad, fontWeight = FontWeight.SemiBold)
        "full" -> Text(t("Full: %d animals").format(count), fontSize = 13.sp, color = Warn)
        "room" -> Text(t("%1\$d living here, room for %2\$d").format(count, limit), fontSize = 13.sp)
        else -> Text(t("%d living here").format(count), fontSize = 13.sp)
    }
}

/** Every shed, pen and pond, or those for one kind of animal. */
@Composable
fun PlacesScreen(m: AppModel, page: Page.Places) {
    val h = m.housing ?: return Loading()
    val currency = m.farm?.currency ?: "INR"
    val list = h.optJSONArray("places").list { getJSONObject(it) }
        .filter { l -> page.species == null || l.s("species_id") == page.species || l.optJSONArray("living").list { getJSONObject(it) }.any { it.s("species_id") == page.species } }
    val plans = if (page.species == null) h.optJSONArray("plans").list { getJSONObject(it) } else emptyList()
    val feet = inFeet(m.landInfo?.optString("area_unit"))
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel {
                Text(t("Add a shed's size and the app works out how many animals it has room for. It warns you when one is crowded."), fontSize = 14.sp, color = Muted)
                val invested = list.sumOf { it.optLong("invested_minor") }
                if (invested > 0) MoneyField(t("Invested in all of them"), money(invested, currency))
                if (canSetUp(m)) ButtonRow(Modifier.padding(top = 8.dp)) {
                    PopButton({ Ui.sheet = { close -> PlaceForm(m, if (isFish(page.species)) "pond" else "shed", page.species, null, close) } }) { ButtonText("＋ " + t("Add a shed or pond"), "＋ " + t("Add")) }
                    if (page.species == null) GhostButton({ m.newPlan(); m.open(Page.Planner()) }) { ButtonText("📐 " + t("Plan a new farm"), "📐 " + t("Plan")) }
                } else AskManager("land, places and stock")
            }
        }
        if (list.isEmpty()) item { Empty(t("No sheds, pens or ponds yet."), "🏠") }
        items(list) { l ->
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.open(Page.Place(l.s("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                    Text(placeIcon(l), fontSize = 32.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(placeLabel(l), fontWeight = FontWeight.Bold)
                        if (l.optDouble("length_m") > 0) Text(sizeText(l.optDouble("length_m"), l.optDouble("width_m"), feet), fontSize = 13.sp, color = Muted)
                        RoomLine(l)
                        if (l.optLong("invested_minor") > 0) Text(t("Invested: %s").format(money(l.optLong("invested_minor"), currency)), fontSize = 13.sp, color = Muted)
                    }
                    Chevron()
                }
            }
        }
        if (plans.isNotEmpty()) item { ListHead(t("Your farm plans")) }
        items(plans) { p ->
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.open(Page.Planner(p.s("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                    Text("📐", fontSize = 28.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(p.s("name"), fontWeight = FontWeight.Bold)
                        Text(shortDay(p.s("created_at").take(10)) + if (p.s("built_at").isNotEmpty()) " · " + t("sheds added") else "", fontSize = 13.sp, color = Muted)
                    }
                    Chevron()
                }
            }
        }
    }
}

/** One shed, pen or pond. */
@Composable
fun PlaceDetail(m: AppModel) {
    val d = m.detail ?: return Loading()
    val l = d.optJSONObject("place") ?: return Loading()
    val currency = m.farm?.currency ?: "INR"
    val feet = inFeet(m.landInfo?.optString("area_unit"))
    val way = waysFor(d.optJSONObject("guide"), l.s("species_id")).firstOrNull { it.s("id") == l.s("system") }
    val subject = NoteSubject("location", l.s("id"), placeLabel(l), l.s("species_id"))
    var section by rememberSaveable(l.s("id")) { mutableStateOf("Overview") }
    var closing by remember { mutableStateOf(false) }
    val named = placeName(l) != l.s("code")
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Header(placeIcon(l), placeName(l), listOf(listOf(l.s("code").takeIf { named }.orEmpty(), kindName(l.s("kind"))).filter { it.isNotEmpty() }.joinToString(" · "),
                l.s("species_id").ifEmpty { null }?.let { t("For %s").format(t(speciesName(it))) }.orEmpty()),
                if (canSetUp(m)) ({ Ui.sheet = { close -> PlaceForm(m, l.s("kind"), l.s("species_id").ifEmpty { null }, l, close) } }) else null, unnamed = !named)
            val names = listOfNotNull("Overview", "Money".takeIf { canSetUp(m) }, notesTab(m))
            Sections(names, names.first { it.startsWith(section) }) { section = it.substringBefore(" (") }
        }
        if (section == "Notes") { writtenSection(m, subject, l.s("notes")); return@LazyColumn }
        if (section == "Money") {
            val entries = d.optJSONArray("money").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
            item {
                Panel(t("Money")) {
                    MoneyField(t("Invested: building and fittings"), money(l.optLong("invested_minor"), currency))
                    MoneyField(t("Repairs and running costs"), money(l.optLong("running_minor"), currency))
                    ButtonRow(Modifier.padding(top = 8.dp)) { AddHere(m, Quick.Expense) }
                }
                ListHead(t("Entries") + " (${entries.size})", if (entries.isEmpty()) t("Nothing recorded yet.") else null)
            }
            items(entries) { e ->
                Panel {
                    Row {
                        Column(Modifier.weight(1f)) {
                            Text("${shortDay(e.s("date"))} · ${t(e.s("category").replace('_', ' ').replaceFirstChar { it.uppercase() })}", fontWeight = FontWeight.Bold)
                            if (e.s("description").isNotEmpty()) Text(e.s("description"), fontSize = 13.sp, color = Muted)
                            Text(t(when (e.s("kind")) { "setup" -> "One-time cost"; "income" -> "Money received"; else -> "Day-to-day cost" }), fontSize = 12.sp, color = Muted)
                        }
                        val income = e.s("kind") == "income"
                        Text((if (income) "+" else "−") + money(e.optLong("amount_minor"), currency), fontWeight = FontWeight.Bold, color = if (income) Good else Bad)
                    }
                }
            }
            return@LazyColumn
        }
        item {
            Panel("🐾 " + t("Space for animals")) {
                RoomLine(l)
                val limit = l.optInt("limit")
                if (limit > 0) LinearProgressIndicator(progress = { (l.optInt("count").toFloat() / limit).coerceIn(0f, 1f) }, color = if (l.s("state") == "over") Bad else Good, modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp))
                val fits = l.optInt("fits")
                if (!l.isNull("capacity")) Field(t("Your own limit"), "%,d".format(l.optInt("capacity")))
                if (fits > 0) Field(t(if (way?.optBoolean("water") == true) "Fish its size has room for" else "Animals its size has room for"), "%,d".format(fits))
                val yard = l.optInt("openfits")
                if (yard > 0) Field(t("Animals the yard has room for"), "%,d".format(yard))
                if (yard in 1 until fits) Text(t("The yard is the smaller of the two. Make it bigger, or keep to %d animals.").format(yard), fontSize = 13.sp, color = Warn)
                if (limit == 0) Text(t("Tap Edit to add its size and which animal it is for, and the app works out how many fit."), fontSize = 13.sp, color = Muted)
                else Text(t("Counted for full-grown animals. Young ones need less room, but they grow into it."), fontSize = 12.sp, color = Muted)
            }
            Panel(t("Living here")) {
                val living = l.optJSONArray("living").list { getJSONObject(it) }
                if (living.isEmpty()) Text(t("Empty now."), color = Muted)
                living.forEach { r ->
                    val name = listOf(r.s("name"), r.s("tag")).filter { it.isNotEmpty() }.distinct().joinToString(" · ")
                    LinkRow("${speciesIcon(r.s("species_id"))} ${"%,d".format(r.optInt("count"))}", name) { m.open(if (r.s("type") == "animal") Page.Animal(r.s("id")) else Page.Batch(r.s("id"))) }
                }
            }
            Panel(t("Details")) {
                if (l.optDouble("length_m") > 0) {
                    Field(t("Size"), sizeText(l.optDouble("length_m"), l.optDouble("width_m"), feet))
                    Field(t("Area"), surfaceText(l.optDouble("length_m") * l.optDouble("width_m"), feet))
                }
                if (l.optDouble("open_m2") > 0) Field(t("Open yard"), surfaceText(l.optDouble("open_m2"), feet))
                if (l.s("built_on").isNotEmpty()) Field(t("Built on"), shortDay(l.s("built_on")))
                if (l.optLong("invested_minor") > 0) MoneyField(t("Invested"), money(l.optLong("invested_minor"), currency))
                if (way != null) WayGuide(way, feet)
            }
            if (canSetUp(m)) Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) { GhostButton({ closing = true }, Modifier.fillMaxWidth()) { ButtonText("🚪 " + t("No longer used")) } }
        }
    }
    if (closing) FormSheet(
        onDismissRequest = { closing = false },
        title = { Text(t("Stop using %s?").format(placeName(l))) },
        text = { Text(if (l.optInt("count") > 0) t("Animals still live here. Move them to another place first.") else t("It leaves your lists. Its costs and history stay in the farm's records.")) },
        confirmButton = { PopButton({ closing = false; m.savePlace(l.s("id"), JSONObject(l.toString()).put("closed_on", LocalDate.now().toString()), gone = true) }, enabled = l.optInt("count") == 0) { ButtonText(t("Yes, stop using it")) } },
        dismissButton = { TextButton({ closing = false }) { ButtonText(t("Cancel")) } },
    )
}

/** The space guide for one way of keeping an animal, in the farm's own units. */
@Composable
internal fun WayGuide(way: JSONObject, feet: Boolean) {
    Text("📏 " + t(way.s("name")), fontWeight = FontWeight.Bold, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp))
    val each = way.optDouble("covered_m2", 0.0)
    fun space(v: Double) = if (feet) plainNumber(Math.round(v / FEET / FEET * 10) / 10.0) + " " + t("sq ft") else plainNumber(Math.round(v * 100) / 100.0) + " m²"
    if (way.optBoolean("water")) Field(t("Fish in a square metre"), plainNumber(Math.round(10 / each) / 10.0))
    else Field(t("Roofed space for each"), space(each))
    if (way.optDouble("open_m2", 0.0) > 0) Field(t("Open yard for each"), space(way.optDouble("open_m2")))
    if (way.s("note").isNotEmpty()) Text(t(way.s("note")), fontSize = 12.sp, color = Muted)
    if (!way.optBoolean("verified")) Text(t("Typical values, without a checked source. Ask your animal husbandry office."), fontSize = 12.sp, color = Muted)
}

/** Adds a place, or changes [place]: what it is, for which animal, its size and what it cost. Shows at once how many fit. */
@Composable
internal fun PlaceForm(m: AppModel, kind: String, species: String?, place: JSONObject?, close: () -> Unit) {
    LaunchedEffect(Unit) { m.loadHousing() }
    val guide = m.housing?.optJSONObject("guide")
    val currency = m.farm?.currency ?: "INR"
    var type by rememberSaveable { mutableStateOf(kind) }
    var name by rememberSaveable { mutableStateOf(place?.let { p -> placeName(p).takeIf { it != p.s("code") } } ?: "") }
    var animal by rememberSaveable { mutableStateOf(place?.s("species_id") ?: species ?: "") }
    var system by rememberSaveable { mutableStateOf(place?.s("system") ?: "") }
    var feet by rememberSaveable { mutableStateOf(inFeet(m.landInfo?.optString("area_unit"))) }
    fun shown(k: String) = place?.optDouble(k, 0.0)?.takeIf { it > 0 }
    var length by rememberSaveable { mutableStateOf(shown("length_m")?.let { lengthText(it, feet) } ?: "") }
    var width by rememberSaveable { mutableStateOf(shown("width_m")?.let { lengthText(it, feet) } ?: "") }
    var yard by rememberSaveable { mutableStateOf(shown("open_m2")?.let { plainNumber(Math.round((if (feet) it / FEET / FEET else it) * 10) / 10.0) } ?: "") }
    val before = remember { listOf(length, width, yard) }
    var capacity by rememberSaveable { mutableStateOf(place?.takeIf { !it.isNull("capacity") }?.optInt("capacity")?.toString() ?: "") }
    var cost by rememberSaveable { mutableStateOf("") }
    var built by rememberSaveable { mutableStateOf(place?.s("built_on") ?: "") }
    val unit = if (feet) FEET else 1.0
    // An untouched figure goes back exactly as it came, whatever unit it was shown in.
    fun metres(now: String, was: String, k: String, each: Double) = if (place != null && now == was) place.optDouble(k, 0.0) else (number(now) ?: 0.0) * each
    val l = metres(length, before[0], "length_m", unit)
    val w = metres(width, before[1], "width_m", unit)
    val open = metres(yard, before[2], "open_m2", unit * unit)
    val holds = type !in setOf("store", "field", "incubator")
    val ways = waysFor(guide, animal)
    val way = ways.firstOrNull { it.s("id") == system } ?: ways.firstOrNull()
    val (fits, yardFits) = roomFor(way, l * w, open)
    val minor = toMinor(cost, currency)
    val half = (length.isBlank()) != (width.isBlank())
    FormSheet(
        onDismissRequest = close,
        title = { Text(if (place == null) "🏠 " + t("Add a shed, pen or pond") else "✏️ " + placeLabel(place)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (place == null) ChipRow {
                    placeKinds.filter { livesIn(species, it.first) }.forEach { (k, n) -> PickChip(type == k, { type = k; if (animal.isNotEmpty() && !livesIn(animal, k)) { animal = ""; system = "" } }, label = { ChipText(t(n)) }) }
                }
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, placeholder = { Text(t("e.g. Cow shed, Nursery pond")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (holds && (species == null || place != null)) {
                    Text(t("Which animal is it for?"), fontWeight = FontWeight.Bold)
                    val kinds = guide?.optJSONArray("ways").list { getJSONObject(it).s("species") }.distinct().filter { livesIn(it, type) }
                    Picker(listOf("" to t("Any animal")) + kinds.map { it to "${speciesIcon(it)} ${t(speciesName(it))}" }, animal) { animal = it; system = "" }
                }
                if (holds && ways.size > 1) {
                    Text(t("How are they kept?"), fontWeight = FontWeight.Bold)
                    ChipRow { ways.forEach { x -> PickChip(way?.s("id") == x.s("id"), { system = x.s("id") }, label = { ChipText(t(x.s("name"))) }) } }
                }
                Text(t("Size (optional)"), fontWeight = FontWeight.Bold)
                ChipRow {
                    listOf(true to "Feet", false to "Metres").forEach { (f, n) -> PickChip(feet == f, {
                        if (feet != f) { // the same size, in the other unit
                            val to = if (f) 1 / FEET else FEET
                            fun turn(v: String, by: Double) = number(v)?.let { plainNumber(Math.round(it * by * 10) / 10.0) } ?: v
                            length = turn(length, to); width = turn(width, to); yard = turn(yard, to * to); feet = f
                        }
                    }, label = { ChipText(t(n)) }) }
                }
                val keys = KeyboardOptions(keyboardType = KeyboardType.Decimal)
                val u = t(if (feet) "ft" else "m")
                InputField(length, { length = decimal(it) }, label = { Text(t("Length") + " ($u)") }, singleLine = true, keyboardOptions = keys, modifier = Modifier.fillMaxWidth())
                InputField(width, { width = decimal(it) }, label = { Text(t("Width") + " ($u)") }, singleLine = true, isError = half, keyboardOptions = keys, modifier = Modifier.fillMaxWidth())
                if (half) Text(t("Give both the length and the width."), fontSize = 12.sp, color = Bad)
                if (holds && !(way?.optBoolean("water") ?: (type in setOf("pond", "tank")))) InputField(yard, { yard = decimal(it) }, label = { Text(t("Open yard beside it") + " (${if (feet) t("sq ft") else "m²"})") }, singleLine = true, keyboardOptions = keys, modifier = Modifier.fillMaxWidth())
                if (holds && way != null) {
                    if (fits != null) Text("✅ " + t("Room for about %1\$s %2\$s").format("%,d".format(fits), t(speciesName(animal))), fontWeight = FontWeight.Bold, fontSize = 17.sp, color = Good)
                    if (fits != null && way.optDouble("open_m2", 0.0) > 0) Text(when {
                        yardFits == null -> t("They also need an open yard of about %s.").format(surfaceText(fits * way.optDouble("open_m2"), feet))
                        yardFits < fits -> t("The yard has room for only %d.").format(yardFits)
                        else -> t("The yard is big enough.")
                    }, fontSize = 13.sp, color = if (yardFits != null && yardFits < fits) Warn else Muted)
                    WayGuide(way, feet)
                }
                if (holds) InputField(capacity, { capacity = it.filter(Char::isDigit).take(7) }, label = { Text(t("Your own limit (optional)")) }, singleLine = true,
                    supportingText = { Text(t("Leave empty to use what fits its size.")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                if (place == null) InputField(cost, { cost = it.take(14) }, label = { Text(t("What it cost to build (optional)") + " ($currency)") }, singleLine = true, isError = cost.isNotBlank() && minor == null, keyboardOptions = keys, modifier = Modifier.fillMaxWidth())
                DateField(t("Built on (optional)"), built, { built = it }, optional = true)
                Text(if (place == null) t("It gets a code such as SHD-01 or PND-02 that you can paint on the door or a post.") else t("Add building costs and repairs on its Money tab."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val b = (place?.let { JSONObject(it.toString()) } ?: JSONObject().put("notes", "")).put("kind", type).put("name", name.trim()).put("capacity", capacity.toIntOrNull()?.takeIf { it > 0 } ?: JSONObject.NULL)
                    .put("species_id", if (holds) animal else "").put("system", if (holds && animal.isNotEmpty()) way?.s("id") ?: "" else "")
                    .put("length_m", l).put("width_m", w).put("open_m2", if (holds) open else 0.0).put("built_on", built)
                if (place == null) { b.put("cost_minor", minor ?: 0L); m.addPlace(b) } else m.savePlace(place.s("id"), b)
                close()
            }, enabled = !half && (cost.isBlank() || (minor != null && minor >= 0))) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
