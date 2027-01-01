package app.farmmanager

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import org.json.JSONObject

// Trees are counted one by one: how many stand in each plot, and which died or were replaced, when and why. The engine
// works the number out from the entries, so a lost tree stays on record like an animal that died.

/** One tree crop of a plot: [id] is empty for the field's own crop. [have] is null until the trees are counted. */
data class TreeCrop(val id: String, val name: String, val icon: String, val have: Int?, val lost: Int, val replaced: Int, val status: String,
    val planted: String = "", val days: Int? = null, val stage: String = "", val chosen: String = "", val timber: Boolean = false)

fun treeCrops(p: JSONObject): List<TreeCrop> {
    fun of(c: JSONObject, id: String) = TreeCrop(id, c.s("crop_name"), c.s("icon"), if (c.isNull("trees")) null else c.optInt("trees"), c.optInt("trees_lost"), c.optInt("trees_replaced"), c.s("status"),
        c.s("planted_on"), if (c.isNull("age_days")) null else c.optInt("age_days"), c.s("age_stage"), c.s("tree_stage"), c.optBoolean("timber"))
        .takeIf { c.optBoolean("tree_crop") && c.s("crop_id").isNotEmpty() }
    return listOfNotNull(of(p, "")) + p.optJSONArray("crops").list { getJSONObject(it) }.mapNotNull { of(it, it.s("id")) }
}

// Trees of one kind planted in different years are age groups of the plot, each with its own number and stage.

val treeStages = listOf("sapling", "growing", "yielding", "old")

/** The stage in words; [plant] is for a house plant, which has no harvest. */
fun stageWord(stage: String, timber: Boolean = false, plant: Boolean = false): String = when (stage) {
    "sapling" -> "🌱 " + t(if (plant) "Young plant" else "Sapling")
    "growing" -> "🌿 " + t("Still growing")
    "yielding" -> if (plant) "🪴 " + t("Full grown") else if (timber) "🪓 " + t("Ready to cut") else "🧺 " + t("Yielding")
    "old" -> "🍂 " + t("Old")
    else -> "❔ " + t("Stage not set")
}

fun treeAgeText(days: Int?): String {
    val years = ((days ?: return "") / 365.25).toInt()
    return when { years >= 2 -> t("%d years").format(years); years == 1 -> t("1 year"); days >= 60 -> t("%d months").format((days / 30.44).toInt()); else -> t("%d days").format(days) }
}

/** The crop's name, with the year it was planted when the plot has more of the same kind. */
private fun TreeCrop.label(all: List<TreeCrop>) = t(name) + if (planted.length >= 4 && all.count { it.name == name } > 1) " · " + planted.take(4) else ""

/** Goes by the age, or the stage the farmer chooses. */
@Composable
fun StageChips(chosen: String, timber: Boolean = false, plant: Boolean = false, set: (String) -> Unit) {
    Text(t("Stage"), fontSize = 13.sp, color = Muted)
    ChipRow { (listOf("") + treeStages).forEach { k -> PickChip(chosen == k, { set(k) }, label = { ChipText(if (k.isEmpty()) "📅 " + t("Go by the age") else stageWord(k, timber, plant)) }) } }
}

/** All the trees counted in a plot, or null when none are. */
fun treesIn(p: JSONObject): Int? = treeCrops(p).mapNotNull { it.have }.takeIf { it.isNotEmpty() }?.sum()

/** Whether a crop chosen in a form is counted tree by tree. */
fun isTree(m: AppModel, c: CropPick?): Boolean = when {
    c == null -> false
    c.id != "custom" -> m.cropCatalog.orEmpty().firstOrNull { it.s("id") == c.id }?.optBoolean("tree") == true
    else -> c.info == null || c.info.optBoolean("tree") || c.info.s("kind").isEmpty()
}

fun wholeNumber(v: String) = v.filter(Char::isDigit).take(6)

/** The number asked for when a tree crop is planted. */
@Composable
fun TreesField(value: String, set: (String) -> Unit) = InputField(value, { set(wholeNumber(it)) }, label = { Text(t("Number of trees (optional)")) }, singleLine = true,
    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "count")

/** "Mango: 5 died": what an entry about trees says. */
fun treeLine(l: JSONObject): String {
    val d = l.optJSONObject("data") ?: JSONObject()
    val words = when (d.optString("change")) {
        "count" -> "🔢 %s: " + t("%d counted")
        "planted" -> "🌱 %s: " + t("%d planted")
        "died" -> "🥀 %s: " + t("%d died")
        else -> "🪓 %s: " + t("%d taken out")
    }
    return words.format(t(d.optString("crop_name")), d.optInt("count"))
}

/** "Replaced: 2 · Teak", or that they were not replaced; empty for a count or a planting. */
fun treeSwap(l: JSONObject): String {
    val d = l.optJSONObject("data") ?: return ""
    if (d.optString("change") !in setOf("died", "removed")) return ""
    val n = d.optInt("replanted")
    return if (n <= 0) t("Not replaced") else "♻️ " + t("Replaced: %d").format(n) + " · " + t(d.optString("replanted_name"))
}

private fun openTreeForm(m: AppModel, change: String, crop: String) { Ui.sheet = { close -> TreeForm(m, change, crop, close) } }

/** The Trees part of a plot's page: how many stand, what to record, and everything that happened to them. */
fun LazyListScope.treesSection(m: AppModel, d: JSONObject, p: JSONObject) {
    val all = treeCrops(p)
    fun sum(list: List<TreeCrop>) = list.sumOf { it.have ?: 0 }
    val parts = listOf(Part("all", "All", all, sum(all))) + (treeStages + "").mapNotNull { k ->
        val of = all.filter { it.stage == k }
        val name = when (k) { "sapling" -> "Saplings"; "growing" -> "Still growing"; "yielding" -> if (of.all { it.timber }) "Ready to cut" else "Yielding"; "old" -> "Old"; else -> "Stage not set" }
        if (of.isEmpty()) null else Part(k.ifEmpty { "none" }, name, of, sum(of))
    }
    val part = parts.shown("tree ages")
    if (parts.size > 2) item { PartTabs("tree ages", parts, part) }
    items(part.rows, key = { "group " + it.id }) { c ->
        Panel("${c.icon.ifEmpty { "🌳" }} ${c.label(all)}") {
            Text(stageWord(c.stage, c.timber), fontWeight = FontWeight.Bold)
            Text(if (c.planted.isEmpty()) t("Planting day not known") else listOf(t("planted %s").format(dayText(c.planted)), treeAgeText(c.days)).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
            Spacer(Modifier.height(6.dp))
            if (c.have == null) {
                Text(t("Enter how many trees stand here. Then record any that die or are replaced."), color = Muted)
                Spacer(Modifier.height(8.dp))
                ButtonRow {
                    PopButton({ openTreeForm(m, "count", c.id) }) { ButtonText("🔢 " + t("Enter the number of trees"), "🔢 " + t("Enter number")) }
                    if (canSetUp(m)) GhostButton({ Ui.sheet = { close -> TreeAgeForm(m, p.s("id"), c, close) } }) { ButtonText("📅 " + t("Age and stage")) }
                }
            } else {
                Row(verticalAlignment = Alignment.Bottom) {
                    Text("%,d".format(c.have), style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.Bold)
                    Spacer(Modifier.width(8.dp))
                    Text(t("trees now"), color = Muted, modifier = Modifier.padding(bottom = 6.dp))
                }
                if (c.lost > 0) Text(t("Lost so far: %d").format(c.lost) + " · " + t("Replaced: %d").format(c.replaced), fontSize = 13.sp, color = Muted)
                Spacer(Modifier.height(8.dp))
                ButtonRow {
                    if (c.have > 0) PopButton({ openTreeForm(m, "died", c.id) }) { ButtonText("🥀 " + t("Died or replaced"), "🥀 " + t("Lost trees")) }
                    GhostButton({ openTreeForm(m, "planted", c.id) }) { ButtonText("🌱 " + t("More planted")) }
                    GhostButton({ openTreeForm(m, "count", c.id) }) { ButtonText("🔢 " + t("Count again")) }
                    if (canSetUp(m)) GhostButton({ Ui.sheet = { close -> TreeAgeForm(m, p.s("id"), c, close) } }) { ButtonText("📅 " + t("Age and stage")) }
                }
            }
        }
    }
    val logs = d.optJSONArray("trees").list { getJSONObject(it) }
    if (all.any { it.have != null }) item {
        Text(t("Planted some in another year? Tap More planted and keep them as a new age group, so each age has its own number and stage."), fontSize = 13.sp, color = Muted, modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp))
    }
    item {
        Panel(t("What happened to the trees")) {
            if (logs.isEmpty()) Text(t("Nothing logged yet."), color = Muted) else HoldHint(m)
            Spacer(Modifier.height(6.dp))
            GhostButton({ m.open(Page.PastTrees(p.s("id"), p.s("code"))) }) { ButtonText("🗂️ " + t("Past trees")) }
        }
    }
    items(logs, key = { "tree " + it.s("id") }) { TreeRow(m, it) }
}

/** One entry about trees; a long press corrects or deletes it. */
@Composable
private fun TreeRow(m: AppModel, l: JSONObject, plot: String = "") {
    LogRow(m, "plot", l, treeLine(l)) {
        Text(treeLine(l), fontWeight = FontWeight.Bold)
        Text(listOf(dayText(l.s("date")), plot).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
        treeSwap(l).takeIf { it.isNotEmpty() }?.let { Text(it, fontSize = 13.sp) }
        l.optJSONObject("data")?.optString("cause").orEmpty().takeIf { it.isNotEmpty() }?.let { Text("${t("Cause")}: $it", fontSize = 13.sp) }
        if (l.s("notes").isNotEmpty()) Text(l.s("notes"), fontSize = 13.sp, color = Muted)
    }
}

/** Every tree that died or was taken out, on the farm or in one plot, latest first: which kind, when, where, and what replaced it. */
@Composable
fun PastTreesScreen(m: AppModel, page: Page.PastTrees) {
    val lost = m.detail?.optJSONArray("lost") ?: return Loading()
    val all = lost.list { getJSONObject(it) }.filter { page.plot.isEmpty() || it.s("plot_id") == page.plot }
    fun kind(l: JSONObject) = l.optJSONObject("data")?.optString("crop_name").orEmpty()
    fun n(l: JSONObject, k: String) = l.optJSONObject("data")?.optInt(k) ?: 0
    val kinds = all.groupBy(::kind)
    var only by remember { mutableStateOf("") }
    val shown = kinds[only] ?: all
    LazyColumn(Modifier.fillMaxSize(), contentPadding = androidx.compose.foundation.layout.PaddingValues(bottom = 90.dp)) {
        if (all.isEmpty()) { item { Empty(t("No trees lost so far. When one dies or is replaced, record it on its plot's page and it is kept here."), "🌳") }; return@LazyColumn }
        item {
            if (kinds.size > 1) {
                val parts = listOf(Part("", "All", all)) + kinds.map { (k, l) -> Part(k, k, l) }
                PartTabs("past trees", parts, parts.first { it.id == only }) { only = it }
            }
            Panel(t("Past trees")) {
                fun sum(change: String) = shown.filter { it.optJSONObject("data")?.optString("change") == change }.sumOf { n(it, "count") }
                MoneyField(t("Died"), "%,d".format(sum("died")))
                MoneyField(t("Cut or taken out"), "%,d".format(sum("removed")))
                MoneyField(t("Replaced"), "%,d".format(shown.sumOf { n(it, "replanted") }))
                HoldHint(m)
            }
        }
        items(shown, key = { it.s("id") }) { l -> TreeRow(m, l, if (page.plot.isNotEmpty()) "" else listOf(l.s("plot_code"), l.s("plot_name")).filter { it.isNotEmpty() }.distinct().joinToString(" ")) }
    }
}

/** When a group of trees was planted, and its stage if the farmer knows better than the age. */
@Composable
private fun TreeAgeForm(m: AppModel, plot: String, c: TreeCrop, close: () -> Unit) {
    var date by remember { mutableStateOf(c.planted) }
    var stage by remember { mutableStateOf(c.chosen) }
    FormSheet(
        onDismissRequest = close,
        title = { Text("📅 " + t("Age and stage")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("${c.icon} ${t(c.name)}", fontWeight = FontWeight.Bold)
                DateField(t("Planted on"), date, { date = it })
                Text(t("Only know the year? Choose any day in it."), fontSize = 12.sp, color = Muted)
                StageChips(stage, c.timber) { stage = it }
                Text(t("The age and this kind's first harvest decide the stage, unless you choose one."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = { PopButton({ m.setTreeAge(plot, c.id, date, stage); close() }, enabled = date.isNotEmpty()) { ButtonText(t("Save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Records a count, more trees planted, or trees that died or were taken out and what replaced them, on any past day. */
@Composable
fun TreeForm(m: AppModel, start: String, first: String? = null, close: () -> Unit) {
    val p = m.detail?.optJSONObject("plot") ?: return
    val crops = treeCrops(p).filter { start != "died" || (it.have ?: 0) > 0 }
    if (crops.isEmpty()) return treeCrops(p).firstOrNull()?.takeIf { start != "count" }?.let { TreeForm(m, "count", it.id, close) } ?: Unit
    var crop by remember { mutableStateOf(crops.firstOrNull { it.id == first } ?: crops.first()) }
    var change by remember { mutableStateOf(start) }
    var count by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var cause by remember { mutableStateOf("") }
    var with by remember { mutableStateOf("") } // what replaced them: "" nothing, "same", "main", another crop's id, or "other"
    var other by remember { mutableStateOf("") }
    var again by remember { mutableStateOf("") }
    var notes by remember { mutableStateOf("") }
    var fresh by remember { mutableStateOf(start == "planted") } // more trees are a new age group, unless said otherwise
    val losing = start == "died"
    val n = count.toIntOrNull()
    val tooMany = losing && n != null && n > (crop.have ?: 0)
    val replaced = if (with.isEmpty()) 0 else if (again.isEmpty()) n else again.toIntOrNull()
    val wrong = n != null && replaced != null && (replaced > n || (with.isNotEmpty() && replaced == 0))
    val number = KeyboardOptions(keyboardType = KeyboardType.Number)
    FormSheet(
        onDismissRequest = close,
        title = { Text(when (start) { "count" -> "🔢 " + t("Number of trees"); "planted" -> "🌱 " + t("More trees planted"); else -> "🥀 " + t("Trees died or replaced") }) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (crops.size > 1) {
                    Text(t("Which crop"), fontSize = 13.sp, color = Muted)
                    ChipRow { crops.forEach { c -> PickChip(crop.id == c.id, { crop = c; with = "" }, label = { ChipText("${c.icon} ${c.label(crops)}") }) } }
                } else Text("${crop.icon} ${t(crop.name)}", fontWeight = FontWeight.Bold)
                crop.have?.let { Text(t("There now: %d").format(it), fontSize = 13.sp, color = Muted) }
                if (losing) ChipRow {
                    PickChip(change == "died", { change = "died" }, label = { ChipText("🥀 " + t("Died")) })
                    PickChip(change == "removed", { change = "removed" }, label = { ChipText("🪓 " + t("Cut or taken out")) })
                }
                InputField(count, { count = wholeNumber(it) }, label = { Text(t(if (start == "count") "Trees standing now" else "How many trees")) }, singleLine = true, isError = tooMany,
                    supportingText = if (tooMany) ({ Text(t("Only %d are there.").format(crop.have ?: 0)) }) else null, keyboardOptions = number, modifier = Modifier.fillMaxWidth(), picks = "count")
                if (start == "planted") {
                    Text(t("Keep them as"), fontSize = 13.sp, color = Muted)
                    ChipRow {
                        PickChip(fresh, { fresh = true }, label = { ChipText("🌱 " + t("A new age group")) })
                        PickChip(!fresh, { fresh = false }, label = { ChipText(t("Part of this group")) })
                    }
                    Text(t(if (fresh) "They get their own number, age and stage." else "Only for trees of about the same age."), fontSize = 12.sp, color = Muted)
                }
                DateField(t(if (start == "planted") "Planted on" else "Day"), date, { date = it })
                if (losing) {
                    InputField(cause, { cause = it.take(120) }, label = { Text(t("Cause (optional)")) }, placeholder = { Text(t("e.g. Pest, storm, old age")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "tree_cause")
                    Text(t("Replaced with"), fontWeight = FontWeight.Bold)
                    ChipRow {
                        PickChip(with.isEmpty(), { with = "" }, label = { ChipText(t("Not replaced")) })
                        PickChip(with == "new", { with = "new" }, label = { ChipText("🌱 " + t("New saplings")) })
                        PickChip(with == "same", { with = "same" }, label = { ChipText("${crop.icon} " + t("Same age group")) })
                        treeCrops(p).filter { it.id != crop.id && it.status != "harvested" }.forEach { c -> val id = c.id.ifEmpty { "main" }; PickChip(with == id, { with = id }, label = { ChipText("${c.icon} ${c.label(treeCrops(p))}") }) }
                        PickChip(with == "other", { with = "other" }, label = { ChipText(t("Another plant")) })
                    }
                    if (with == "new") Text(t("They become an age group of their own, planted that day."), fontSize = 12.sp, color = Muted)
                    if (with == "other") {
                        InputField(other, { other = it.take(60) }, label = { Text(t("Name of the new plant")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                        Text(t("To count the new trees too, add them as another crop of this plot."), fontSize = 12.sp, color = Muted)
                    }
                    if (with.isNotEmpty()) InputField(again, { again = wholeNumber(it) }, label = { Text(t("How many were replaced")) }, singleLine = true, isError = wrong,
                        supportingText = { Text(t(if (wrong) "No more can be replaced than were lost." else "Empty: all of them.")) }, keyboardOptions = number, modifier = Modifier.fillMaxWidth(), picks = "count0")
                    Text(t("Nothing is deleted: they are kept under Past trees, with the day and the cause."), fontSize = 12.sp, color = Muted)
                }
                InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val d = JSONObject().put("change", change).put("count", n)
                if (crop.id.isNotEmpty()) d.put("plot_crop_id", crop.id)
                if (start == "planted" && fresh) d.put("new_group", true)
                if (losing && cause.isNotBlank()) d.put("cause", cause.trim())
                if (losing && with.isNotEmpty()) { d.put("replanted", replaced).put("replanted_with", with); if (with == "other") d.put("replanted_name", other.trim()) }
                m.logPlot(p.getString("id"), "trees", d, notes, date)
                close()
            }, enabled = n != null && (n > 0 || start == "count") && !tooMany && !wrong && (with != "other" || other.isNotBlank())) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
