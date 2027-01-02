package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.net.URLEncoder
import java.time.LocalDate
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

// Crops: any plant found by its name, several crops in one field, and whether they suit each other.

/** A crop as chosen in a form. [id] is a crop of the guide or "custom", which carries its details in [info]. */
data class CropPick(val id: String, val name: String, val icon: String, val info: JSONObject?) {
    fun put(b: JSONObject): JSONObject = b.put("crop_id", id).put("crop_name", name).put("crop_info", if (id == "custom") info ?: JSONObject.NULL else JSONObject.NULL)
}

private fun extras(p: JSONObject) = p.optJSONArray("crops").list { getJSONObject(it) }
private fun growing(c: JSONObject) = c.s("status") == "growing" || c.s("status") == "planned"

/** "Maize + Black gram": everything growing in a plot. */
fun cropNames(p: JSONObject): String =
    (listOf(p.s("crop_name")) + extras(p).filter(::growing).map { it.s("crop_name") }).filter { it.isNotEmpty() }.distinct().joinToString(" + ") { t(it) }

/** The crop's name, with its planting year when the plot has more than one planting of that kind. */
fun plantingName(p: JSONObject, c: JSONObject): String = t(c.s("crop_name")) +
    if ((extras(p) + p).count { it.s("crop_name") == c.s("crop_name") } > 1 && c.s("planted_on").isNotEmpty()) " (${c.s("planted_on").take(4)})" else ""

/** Which of the plot's further crops a work entry was for; empty for the main crop or the whole field. */
fun cropOfLog(p: JSONObject, l: JSONObject): String {
    val id = l.optJSONObject("data")?.optString("plot_crop_id").orEmpty()
    return if (id.isEmpty()) "" else extras(p).firstOrNull { it.s("id") == id }?.let { plantingName(p, it) } ?: ""
}

/** The time to the first harvest, in words. */
fun harvestWait(i: JSONObject): String {
    val years = i.optJSONArray("rotation_years")
    val days = i.optInt("first_harvest_days")
    return when {
        years != null && years.length() == 2 -> t("ready to cut in %s years").format("${years.optInt(0)}–${years.optInt(1)}")
        days >= 730 -> t("first harvest in about %d years").format(Math.round(days / 365.0).toInt())
        days > 0 -> t("first harvest in %d days").format(days)
        else -> t("growth period not known yet")
    }
}

/**
 * Finds a crop by any name: the guide answers as one types, the web when asked, and the AI helper fills in how it is
 * grown. What nobody knows, the farmer types.
 */
@Composable
fun CropPicker(m: AppModel, chosen: CropPick?, change: (CropPick?) -> Unit) {
    val guide = m.cropCatalog.orEmpty()
    var q by remember { mutableStateOf("") }
    var hits by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var searched by remember { mutableStateOf("") } // the name the web was asked for
    var busy by remember { mutableStateOf("") }
    var problem by remember { mutableStateOf("") }
    var canAsk by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    LaunchedEffect(Unit) { m.loadCrops() }
    LaunchedEffect(q) {
        problem = ""
        if (q.trim().length < 2) { hits = emptyList(); return@LaunchedEffect }
        if (q == searched) return@LaunchedEffect
        delay(350)
        val r = m.ask { a, f -> a.getJson("$f/crops/find?q=${URLEncoder.encode(q.trim(), "UTF-8")}") }
        hits = r.optJSONArray("crops").list { getJSONObject(it) }
        canAsk = r.optBoolean("can_ask")
    }
    fun pick(i: JSONObject) {
        val inGuide = guide.any { it.s("id") == i.s("id") }
        change(CropPick(if (inGuide) i.s("id") else "custom", i.s("name"), i.s("icon").ifEmpty { "🌱" }, if (inGuide) null else i))
    }
    fun web() = scope.launch {
        busy = t("Searching the web…"); problem = ""
        searched = q
        val r = m.ask { a, f -> a.getJson("$f/crops/find?web=1&q=${URLEncoder.encode(q.trim(), "UTF-8")}") }
        problem = r.optString("error").ifEmpty { r.optString("problem") }
        if (!r.has("error")) { hits = r.optJSONArray("crops").list { getJSONObject(it) }; canAsk = r.optBoolean("can_ask") }
        busy = ""
    }
    fun details(name: String, scientific: String) = scope.launch {
        busy = t("Looking up how it grows. This can take a minute or two…"); problem = ""
        val r = m.ask { a, f -> a.postAndWait("$f/crops/details", JSONObject().put("name", name).put("scientific", scientific)) }
        problem = r.optString("error")
        r.optJSONObject("crop")?.let { c -> pick(c) }
        busy = ""
    }

    val keyboard = androidx.compose.ui.platform.LocalSoftwareKeyboardController.current
    androidx.compose.runtime.DisposableEffect(chosen == null) { Ui.searching = chosen == null; onDispose { Ui.searching = false } }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (chosen != null) {
            ChipRow {
                PickChip(true, {}, label = { ChipText("${chosen.icon} ${t(chosen.name)}") })
                PickChip(false, { change(null) }, label = { ChipText("✕ " + t("Another crop")) })
            }
            chosen.info?.let { CropFacts(it, { i -> change(chosen.copy(info = i)) }) }
            if (chosen.info != null && chosen.info.s("origin") != "guide" && chosen.info.s("origin") != "ai" && busy.isEmpty())
                GhostButton({ details(chosen.name, chosen.info.s("scientific")) }) { ButtonText("✨ " + t("Look up how it grows"), "✨ " + t("Look it up")) }
        } else {
            InputField(q, { q = it.take(60) }, label = { Text(t("Type any crop, tree or plant")) }, singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = androidx.compose.ui.text.input.ImeAction.Search),
                keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSearch = { keyboard?.hide() }), modifier = Modifier.fillMaxWidth())
            if (q.isBlank()) ChipRow {
                m.usualCrops(guide).take(18).forEach { c -> PickChip(false, { change(CropPick(c.s("id"), c.s("name"), c.s("icon"), null)) }, label = { ChipText("${c.s("icon")} ${t(c.s("name"))}") }) }
            }
            hits.forEach { h -> CropHit(h) { pick(h) } }
            if (q.trim().length >= 2 && busy.isEmpty()) {
                ButtonRow {
                    if (searched != q) GhostButton({ web() }) { ButtonText("🌐 " + t("Search the web")) }
                    if (canAsk) GhostButton({ details(q.trim(), "") }) { ButtonText("✨ " + t("Ask the AI helper")) }
                    GhostButton({ change(CropPick("custom", q.trim(), "🌱", JSONObject().put("name", q.trim()).put("origin", "farmer"))) }) { ButtonText("✍️ " + t("Use this name")) }
                }
                if (hits.isEmpty()) Text(t(if (searched == q) "No plant found under that name. Try another spelling, or use the name and fill in the days yourself." else "Not in the app's own list. Search the web for it."), fontSize = 13.sp, color = Muted)
            }
        }
        if (busy.isNotEmpty()) Text("⏳ $busy", fontSize = 14.sp)
        if (problem.isNotEmpty()) Text("⚠️ " + problem.replaceFirstChar { it.uppercase() }, fontSize = 13.sp, color = Warn)
    }
}

@Composable
private fun CropHit(i: JSONObject, pick: () -> Unit) {
    Row(Modifier.fillMaxWidth().card(shape = androidx.compose.material3.MaterialTheme.shapes.medium).clickable(onClick = pick).padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(i.s("icon").ifEmpty { "🌱" }, fontSize = 26.sp)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(t(i.s("name")), fontWeight = FontWeight.Bold)
            Text(listOf(i.s("scientific"), i.s("family")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
            Text(harvestWait(i), fontSize = 13.sp)
        }
    }
}

/** What is known about a looked-up crop, with the days to harvest open to correction. */
@Composable
private fun CropFacts(i: JSONObject, change: (JSONObject) -> Unit) {
    val known = i.optInt("first_harvest_days")
    var days by remember(i.s("name"), i.s("origin")) { mutableStateOf(if (known > 0) known.toString() else "") }
    fun with(k: String, v: Any) = change(JSONObject(i.toString()).put(k, v))
    if (i.s("scientific").isNotEmpty()) Text(listOf(i.s("scientific"), i.s("family")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
    if (i.s("about").isNotEmpty()) Text(i.s("about"), fontSize = 13.sp, maxLines = 5, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
    Field(t("Harvest"), harvestWait(i))
    i.optInt("harvest_every_days").takeIf { it > 0 }?.let { Field(t("Then every"), t("%d days").format(it)) }
    Field(t("Spacing"), t(i.s("spacing")))
    i.optJSONArray("temp_c")?.takeIf { it.length() == 2 }?.let { Field(t("Temperature"), "${it.optInt(0)}–${it.optInt(1)} °C") }
    Field(t("Soil"), i.s("soil"))
    InputField(days, { d -> days = d.filter(Char::isDigit).take(5); with("first_harvest_days", days.toIntOrNull() ?: 0) }, label = { Text(t("Days from planting to first harvest")) }, singleLine = true,
        supportingText = { Text(days.toIntOrNull()?.takeIf { it >= 60 }?.let { ageWords(it) } ?: t("Sets the growth plan and the harvest date.")) },
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "harvest_days")
    Text(t("Kind of crop"), fontSize = 13.sp, color = Muted)
    ChipRow {
        listOf("annual" to t("One season"), "perennial" to t("Bears for years"), "timber" to t("Timber")).forEach { (k, l) -> PickChip(i.s("kind") == k, { with("kind", k) }, label = { ChipText(l) }) }
    }
    Text(t("Water it needs"), fontSize = 13.sp, color = Muted)
    ChipRow {
        listOf("low" to t("Little"), "medium" to t("Medium"), "high" to t("Much"), "flooded" to t("Standing water")).forEach { (k, l) -> PickChip(i.s("water") == k, { with("water", k) }, label = { ChipText(l) }) }
    }
    i.optJSONArray("tips").list { getString(it) }.take(3).forEach { Text("💡 " + t(it), fontSize = 13.sp) }
    Text(when (i.s("origin")) {
        "ai" -> t("From the AI helper. Check it with your agriculture office before you plant.")
        "web" -> t("The name and family come from Wikipedia and GBIF. Growing details still need looking up.")
        "guide" -> t("From the app's own list. Dates differ by variety and place.")
        else -> t("Fill in what you know. The more it knows, the better it can compare crops.")
    }, fontSize = 12.sp, color = Muted)
}

// ---------------------------------------------------------------- do they suit each other

@Composable
fun MixCard(x: JSONObject) {
    val (word, color) = when (x.s("level")) {
        "good" -> "✅ " + t("Grow well together") to Good
        "ok" -> "👍 " + t("Fine together") to Good
        "caution" -> "⚠️ " + t("Take care together") to Warn
        "avoid" -> "⛔ " + t("Better kept apart") to Bad
        else -> "❔ " + t("Not enough known") to Muted
    }
    Column(Modifier.fillMaxWidth().padding(vertical = 4.dp)) {
        Text("${t(x.s("a"))} + ${t(x.s("b"))}", fontWeight = FontWeight.Bold)
        Text(word, color = color, fontWeight = FontWeight.SemiBold)
        x.optJSONArray("reasons").list { getJSONObject(it) }.forEach { r ->
            val mark = when (r.s("kind")) { "good" -> "＋"; "avoid", "caution" -> "−"; else -> "•" }
            Text("$mark ${mixText(r)}", fontSize = 13.sp)
        }
        if ((x.optJSONArray("sources")?.length() ?: 0) > 0) Text(t("Source: Tamil Nadu Agricultural University"), fontSize = 12.sp, color = Muted)
    }
}

/** A reason in the chosen language, with the crops' names filled in. */
fun mixText(r: JSONObject): String {
    val args = r.optJSONArray("args").list { getString(it) }.map { t(it) }
    return runCatching { t(r.s("key")).format(*args.toTypedArray()) }.getOrDefault(r.s("text"))
}

// ---------------------------------------------------------------- the plot's crops

fun LazyListScope.cropsSection(m: AppModel, d: JSONObject, p: JSONObject) {
    val more = d.optJSONArray("crops").list { getJSONObject(it) }
    val mix = d.optJSONArray("mix").list { getJSONObject(it) }
    item {
        val change = { Ui.sheet = { close -> PlotCropForm(m, p, p, main = true, close = close) } }
        Panel(t("Crops in this field")) {
            if (p.s("crop_id").isEmpty()) Text(t("Nothing growing here now."), color = Muted)
            else CropRow(m, p.s("icon"), p.s("crop_name"), p.s("variety"), p.s("status"), p.s("planted_on"), p.optDouble("share_m2"), d.optJSONObject("plan"), p, change)
            if (canSetUp(m)) {
                if (p.s("crop_id").isNotEmpty() || more.isNotEmpty()) Text(t("Hold a crop to change or remove it."), fontSize = 12.sp, color = Muted)
                Spacer(Modifier.height(8.dp))
                if (p.s("crop_id").isEmpty()) PopButton(change) { ButtonText("🌱 " + t("Plant a crop")) }
                else PopButton({ Ui.sheet = { close -> PlotCropForm(m, p, null, close = close) } }) { ButtonText("＋ " + t("Add another crop"), "＋ " + t("Add a crop")) }
            }
        }
    }
    items(more.size) { i ->
        val c = more[i].getJSONObject("crop")
        Panel { CropRow(m, c.s("icon"), c.s("crop_name"), c.s("variety"), c.s("status"), c.s("planted_on"), c.optDouble("share_m2"), more[i].optJSONObject("plan"), c) { Ui.sheet = { close -> PlotCropForm(m, p, c, close = close) } } }
    }
    if (mix.isNotEmpty()) item {
        Panel(t("Do they suit each other?")) {
            mix.forEach { MixCard(it) }
            Text(t("A general guide. Ask your agriculture office about your own soil and varieties."), fontSize = 12.sp, color = Muted)
        }
    }
}

@Composable
private fun CropRow(m: AppModel, icon: String, name: String, variety: String, status: String, planted: String, area: Double, plan: JSONObject?, crop: JSONObject, change: () -> Unit) {
    val tree = crop.optBoolean("tree_crop") && status == "growing" && crop.s("age_stage").isNotEmpty()
    Row(Modifier.fillMaxWidth().correctable(m) { change() }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(icon.ifEmpty { "🌱" }, fontSize = 30.sp)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(listOf(t(name), variety).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold)
            Text(listOf(if (tree) stageWord(crop.s("age_stage"), crop.optBoolean("timber")) else t(status), if (tree && !crop.isNull("trees")) t("Trees: %d").format(crop.optInt("trees")) else "", if (planted.isNotEmpty()) t("planted %s").format(dayText(planted)) else "", if (status != "harvested" && area > 0) m.area(area) else "").filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
            if (status == "growing") {
                plan?.optJSONObject("stage")?.s("name")?.ifEmpty { null }?.let { Text(t(it), fontSize = 13.sp) }
                plan?.optJSONObject("harvest")?.let { hv -> harvestLine(hv)?.let { Text("🧺 $it", fontSize = 13.sp) } }
            }
        }
    }
}

/** Plants another crop in a field, or changes one: with [main], the field's own crop. */
@Composable
private fun PlotCropForm(m: AppModel, p: JSONObject, c: JSONObject?, main: Boolean = false, close: () -> Unit) {
    val empty = c == null || c.s("crop_id").isEmpty()
    val unit = m.landInfo?.optString("area_unit")?.ifEmpty { null } ?: "m2"
    var crop by remember { mutableStateOf(if (empty) null else CropPick(c!!.s("crop_id"), c.s("crop_name"), c.s("icon"), c.optJSONObject("crop_info"))) }
    var date by remember { mutableStateOf(if (empty) farmToday().toString() else c!!.s("planted_on")) }
    var status by remember { mutableStateOf(if (empty) "growing" else c!!.s("status")) }
    var variety by remember { mutableStateOf(if (empty) "" else c!!.s("variety")) }
    var area by remember { mutableStateOf(c?.optDouble("area_m2", 0.0)?.takeIf { it > 0 && !main }?.let { areaInput(it, unit) } ?: "") }
    var trees by remember { mutableStateOf("") }
    var treeStage by remember { mutableStateOf(if (empty) "" else c!!.s("tree_stage")) }
    // Asked for a new crop only: afterwards the count is kept on the Trees part of the page.
    val counts = isTree(m, crop) && (empty || crop?.id != c?.s("crop_id") || crop?.name != c?.s("crop_name"))
    var mix by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var remove by remember { mutableStateOf(false) }
    val m2 = area.replace(',', '.').toDoubleOrNull()?.times(unitM2(unit))
    // Crops with their own part of the field, and this one, must leave some of it for the others.
    val taken = p.optJSONArray("crops").list { getJSONObject(it) }.filter { it.s("id") != c?.s("id") && it.s("status") != "harvested" }.sumOf { it.optDouble("area_m2", 0.0) }
    val tooBig = !main && status != "harvested" && m2 != null && m2 > 0 && taken + m2 >= p.optDouble("area_m2")
    LaunchedEffect(crop) { // before planting: does it suit what grows here already?
        val k = crop
        mix = if (k == null || c != null) emptyList() else m.ask { a, f -> a.post("$f/plots/${p.s("id")}/crops/check", k.put(JSONObject())) }.optJSONArray("mix").list { getJSONObject(it) }
    }
    if (remove && c != null) {
        FormSheet(
            onDismissRequest = { remove = false }, title = { Text(t("Remove %s from this field?").format(t(c.s("crop_name")))) },
            text = { Text(t("For a crop added by mistake. If it was harvested, mark it as harvested instead, so its record stays."), fontSize = 14.sp) },
            confirmButton = { PopButton({ m.removePlotCrop(c.s("id")); close() }, danger = true) { ButtonText(t("Yes, remove")) } },
            dismissButton = { TextButton({ remove = false }) { ButtonText(t("Cancel")) } },
        )
        return
    }
    FormSheet(
        onDismissRequest = close,
        title = { Text("🌱 " + t(if (c == null) "Add another crop" else if (empty) "Plant a crop" else "Change this crop")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CropPicker(m, crop) { crop = it }
                mix.forEach { MixCard(it) }
                ChipRow {
                    listOfNotNull("growing" to t("Growing"), "planned" to t("Planned"), if (empty) null else "harvested" to t("Harvested")).forEach { (k, l) -> PickChip(status == k, { status = k }, label = { ChipText(l) }) }
                }
                DateField(t(if (status == "planned") "To be planted on" else "Sown or planted on"), date, { date = it }, optional = status == "planned", future = status == "planned")
                InputField(variety, { variety = it.take(60) }, label = { Text(t("Variety (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "variety")
                if (isTree(m, crop)) StageChips(treeStage, c?.optBoolean("timber") == true) { treeStage = it }
                if (counts) TreesField(trees) { trees = it }
                if (!main) InputField(area, { area = it.take(10) }, label = { Text(t("Ground it takes (%s, optional)").format(t(unitName(unit)))) }, singleLine = true, isError = tooBig || (area.isNotEmpty() && m2 == null),
                    supportingText = { Text(if (tooBig) t("This plot's area is exhausted: its crops can't cover more than %s.").format(m.area(p.optDouble("area_m2"))) else t("Empty: the field is shared evenly.")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "area")
                if (c != null && !main) TextButton({ remove = true }) { ButtonText("🗑️ " + t("Remove this crop"), color = Bad) }
            }
        },
        confirmButton = {
            PopButton({
                val standing: Any = trees.toIntOrNull()?.takeIf { counts } ?: JSONObject.NULL
                val planted: Any = date.ifEmpty { null } ?: JSONObject.NULL
                if (main) {
                    val whole = JSONObject(p.toString())
                    listOf("icon", "category", "crops", "share_m2", "trees", "trees_lost", "trees_replaced", "tree_crop", "age_stage", "age_stage_auto", "age_days", "timber").forEach { whole.remove(it) }
                    whole.put("tree_stage", if (isTree(m, crop)) treeStage else "")
                    m.savePlot(p.getString("id"), crop!!.put(whole).put("trees", standing).put("status", status).put("planted_on", planted).put("variety", variety.trim()))
                } else m.savePlotCrop(p.getString("id"), c?.s("id"), crop!!.put(JSONObject()).put("trees", standing).put("status", status).put("planted_on", planted).put("variety", variety.trim())
                    .put("tree_stage", if (isTree(m, crop)) treeStage else "").put("area_m2", m2 ?: 0.0).put("notes", c?.s("notes") ?: ""))
                close()
            }, enabled = crop != null && !tooBig && (area.isEmpty() || m2 != null) && (status == "planned" || date.isNotEmpty())) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

private val workTypes = listOf("harvest" to "🧺 Harvest", "labour" to "👷 Labour", "watering" to "💧 Watering", "fertilizer" to "🧪 Fertilizer", "spray" to "🫧 Spraying", "weeding" to "🌿 Weeding", "pruning" to "✂️ Pruning", "ploughing" to "🚜 Ploughing", "sowing" to "🌱 Sowing", "note" to "📝 Note")

/** Which work was done: one of the usual jobs, or anything typed. */
@Composable
internal fun WorkField(job: String, usual: List<String>, pick: (String) -> Unit) = PickOrType(usual, true, job, { pick(it.take(60)) }, Modifier.fillMaxWidth(), true, { Text(t("Which work")) }, null, false, KeyboardOptions.Default, androidx.compose.foundation.text.KeyboardActions.Default)

private val labourWork = listOf("Harvesting", "Weeding", "Pruning", "Planting", "Ploughing", "Spraying", "Watering", "Carrying")

/** One way a crop's harvest is counted. [grams] is about what one weighs, 0 when nobody knows. */
data class HarvestUnit(val label: String, val grams: Double, val weight: Boolean = false, val own: Boolean = false, val guess: Boolean = false)

val weightUnits = setOf("kg", "quintals", "tonnes")

/** How the harvest of a crop in the open plot is counted, the usual unit first; kg from an engine that doesn't say. */
fun harvestUnits(detail: JSONObject?, crop: String): List<HarvestUnit> {
    val a = detail?.optJSONObject("harvest_units")?.optJSONArray(crop)
    if (a == null || a.length() == 0) return listOf(HarvestUnit("kg", 1000.0, true))
    return (0 until a.length()).map { a.getJSONObject(it) }.map { HarvestUnit(it.optString("label"), it.optDouble("grams", 0.0), it.optBoolean("weight"), it.optBoolean("own"), it.optBoolean("guess")) }
}

/** What was picked, in words: "100 nuts (about 60 kg)". */
fun harvestText(d: JSONObject): String {
    val unit = d.optString("unit")
    val qty = d.optDouble("qty", 0.0)
    val kg = d.optDouble("qty_kg", d.optDouble("kg", 0.0))
    if (unit.isEmpty() || qty <= 0) return if (kg > 0) "${fmtQty(kg)} kg" else ""
    val said = "${fmtCount(qty)} ${t(unit)}"
    return if (kg > 0 && unit !in weightUnits) "$said (" + t("about") + " ${fmtQty(kg)} kg)" else said
}

/** 2.25 stays 2.25: a tonne's second decimal is ten kilos. */
private fun fmtCount(q: Double): String = java.text.DecimalFormat("#,##0.##", java.text.DecimalFormatSymbols(java.util.Locale.US)).format(q)

/** Work done in the plot whose page is open: a harvest, watering, fertilizer… on any past day, for any of its crops. */
@Composable
fun PlotWorkForm(m: AppModel, start: String = "harvest", close: () -> Unit) {
    val p = m.detail?.optJSONObject("plot") ?: return
    val crops = extras(p).filter(::growing)
    val currency = m.farm?.currency ?: "INR"
    var type by remember { mutableStateOf(start) }
    var people by remember { mutableStateOf("1") }
    var job by remember { mutableStateOf(if (start == "labour") labourWork[0] else "Harvesting") }
    // A harvest starts on the trees that bear, when the field's first ones of that kind are still too young.
    var crop by remember { mutableStateOf(if (start != "harvest" || !p.optBoolean("tree_crop") || p.s("age_stage") !in setOf("sapling", "growing")) "" else crops.firstOrNull { it.s("crop_name") == p.s("crop_name") && it.s("age_stage") in setOf("yielding", "old") }?.s("id").orEmpty()) }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var qty by remember { mutableStateOf("") }
    var product by remember { mutableStateOf("") }
    var price by remember { mutableStateOf("") }
    var end by remember { mutableStateOf(false) }
    var notes by remember { mutableStateOf("") }
    val amount = qty.replace(',', '.').toDoubleOrNull()
    val units = harvestUnits(m.detail, crop)
    var unit by remember(crop) { mutableStateOf(units[0].label) }
    var unitName by remember { mutableStateOf("") }
    val chosen = units.firstOrNull { it.label == unit }
    var one by remember(crop, unit) { mutableStateOf(chosen?.grams?.takeIf { it > 0 }?.let { plainNumber(it / 1000) } ?: "") }
    val oneKg = if (chosen?.weight == true) chosen.grams / 1000 else one.replace(',', '.').toDoubleOrNull()
    val counted = type != "harvest" || ((chosen != null || unitName.isNotBlank()) && (one.isBlank() || oneKg != null))
    val minor = if (price.isBlank()) 0L else toMinor(price, currency)
    val sells = type == "harvest"
    val costs = type in setOf("fertilizer", "spray", "sowing", "labour", "ploughing", "weeding", "pruning")
    FormSheet(
        onDismissRequest = close,
        title = { Text("📝 " + t("Log work")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ChipRow { workTypes.forEach { (k, l) -> PickChip(type == k, { type = k }, label = { ChipText(t(l)) }) } }
                if (crops.isNotEmpty() && type != "watering") {
                    Text(t("Which crop"), fontSize = 13.sp, color = Muted)
                    ChipRow {
                        (listOf("" to plantingName(p, p)) + crops.map { it.s("id") to plantingName(p, it) }).forEach { (k, l) -> PickChip(crop == k, { crop = k }, label = { ChipText(l) }) }
                    }
                }
                DateField(t("Day"), date, { date = it })
                if (type == "harvest") {
                    InputField(qty, { qty = it.take(10) }, label = { Text(t("How many")) }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "kg_day")
                    PickOrName(t("Counted in"), unit, unitName, units.map { Choice(it.label, t(it.label).replaceFirstChar { c -> c.uppercase() }) }, "~other", 30) { id, words -> unit = id; unitName = words }
                    if (chosen?.weight != true) {
                        InputField(one, { one = it.take(8) }, label = { Text(t("About what one weighs (kg)")) }, singleLine = true, isError = one.isNotBlank() && oneKg == null,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                        Text(t(when {
                            chosen?.guess == true -> "The AI agent found this weight. Weigh a few of yours and correct it."
                            chosen?.own == true -> "From your last harvest."
                            (chosen?.grams ?: 0.0) > 0 -> "A typical weight. Weigh a few of yours and correct it."
                            else -> "Without it, this harvest isn't added to the shop's stock or to totals in kg."
                        }), fontSize = 12.sp, color = Muted)
                    }
                    if (unit != "kg" && amount != null && amount > 0 && oneKg != null && oneKg > 0)
                        Text("= ${if (chosen?.weight == true) "" else t("about") + " "}${fmtQty(amount * oneKg)} kg", fontWeight = FontWeight.Bold)
                }
                if (type == "labour") {
                    WorkField(job, labourWork) { job = it }
                    InputField(people, { people = it.filter(Char::isDigit).take(4) }, label = { Text(t("How many people")) }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                }
                if (type in setOf("fertilizer", "watering")) InputField(qty, { qty = it.take(10) }, label = { Text(t(if (type == "watering") "Litres (optional)" else "How many kg")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = if (type == "watering") "litres" else "kg_day")
                if (type == "fertilizer" || type == "spray") InputField(product, { product = it.take(80) }, label = { Text(t("What was used")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = if (type == "spray") "spray" else "fertilizer")
                if (canSetUp(m) && (sells || costs)) InputField(price, { price = it.take(12) }, label = { Text(t(if (sells) "Sold for (optional)" else if (type in setOf("labour", "weeding", "pruning")) "Paid (optional)" else "Cost (optional)") + " ($currency)") }, singleLine = true, isError = minor == null,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
                if (sells) ChipRow {
                    PickChip(!end, { end = false }, label = { ChipText(t("More to pick")) })
                    PickChip(end, { end = true }, label = { ChipText(t("Last harvest")) })
                }
                InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val d = JSONObject()
                if (crop.isNotEmpty() && type != "watering") d.put("plot_crop_id", crop)
                if (type == "harvest") {
                    d.put("qty", amount).put("unit", if (chosen == null) unitName.trim() else unit)
                    if (oneKg != null && oneKg > 0) d.put("unit_g", oneKg * 1000)
                } else if (amount != null && amount > 0 && type in setOf("watering", "fertilizer")) d.put(if (type == "watering") "litres" else "qty_kg", amount)
                if (type == "labour") { d.put("work", job.trim().ifEmpty { "Other" }); people.toIntOrNull()?.takeIf { it > 0 }?.let { d.put("people", it) } }
                if (product.isNotBlank() && type in setOf("fertilizer", "spray")) d.put("product", product.trim())
                if (minor != null && minor > 0 && (sells || costs)) d.put(if (sells) "price_minor" else "cost_minor", minor)
                if (sells && end) d.put("end_season", true)
                m.logPlot(p.getString("id"), type, d, notes, date)
                close()
            }, enabled = counted && minor != null && (qty.isBlank() || amount != null) && (type != "harvest" || (amount != null && amount > 0)) && (type != "note" || notes.isNotBlank())) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
