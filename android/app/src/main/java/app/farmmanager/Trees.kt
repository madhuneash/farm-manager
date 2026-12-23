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
import androidx.compose.material3.TextButton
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
data class TreeCrop(val id: String, val name: String, val icon: String, val have: Int?, val lost: Int, val replaced: Int, val status: String)

fun treeCrops(p: JSONObject): List<TreeCrop> {
    fun of(c: JSONObject, id: String) = TreeCrop(id, c.s("crop_name"), c.s("icon"), if (c.isNull("trees")) null else c.optInt("trees"), c.optInt("trees_lost"), c.optInt("trees_replaced"), c.s("status"))
        .takeIf { c.optBoolean("tree_crop") && c.s("crop_id").isNotEmpty() }
    return listOfNotNull(of(p, "")) + p.optJSONArray("crops").list { getJSONObject(it) }.mapNotNull { of(it, it.s("id")) }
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
    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())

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
    items(treeCrops(p)) { c ->
        Panel("${c.icon.ifEmpty { "🌳" }} ${t(c.name)}") {
            if (c.have == null) {
                Text(t("Enter how many trees stand here. Then record any that die or are replaced."), color = Muted)
                Spacer(Modifier.height(8.dp))
                PopButton({ openTreeForm(m, "count", c.id) }) { ButtonText("🔢 " + t("Enter the number of trees"), "🔢 " + t("Enter number")) }
            } else {
                Row(verticalAlignment = Alignment.Bottom) {
                    Text("%,d".format(c.have), style = MaterialTheme.typography.headlineLarge, fontWeight = FontWeight.Bold)
                    Spacer(Modifier.width(8.dp))
                    Text(t("trees now"), color = Muted, modifier = Modifier.padding(bottom = 6.dp))
                }
                if (c.lost > 0) Text(t("Lost so far: %d").format(c.lost) + " · " + t("Replaced: %d").format(c.replaced), fontSize = 13.sp, color = Muted)
                Spacer(Modifier.height(8.dp))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (c.have > 0) PopButton({ openTreeForm(m, "died", c.id) }) { ButtonText("🥀 " + t("Died or replaced"), "🥀 " + t("Lost trees")) }
                    GhostButton({ openTreeForm(m, "planted", c.id) }) { ButtonText("🌱 " + t("More planted")) }
                    GhostButton({ openTreeForm(m, "count", c.id) }) { ButtonText("🔢 " + t("Count again")) }
                }
            }
        }
    }
    val logs = d.optJSONArray("trees").list { getJSONObject(it) }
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
    LazyColumn(Modifier.fillMaxSize()) {
        if (all.isEmpty()) { item { Empty(t("No trees lost so far. When one dies or is replaced, record it on its plot's page and it is kept here."), "🌳") }; return@LazyColumn }
        item {
            if (kinds.size > 1) FlowRow(Modifier.padding(horizontal = 16.dp, vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                PickChip(only.isEmpty(), { only = "" }, label = { ChipText(t("All")) })
                kinds.keys.forEach { k -> PickChip(only == k, { only = k }, label = { ChipText(t(k)) }) }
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

/** Records a count, more trees planted, or trees that died or were taken out and what replaced them, on any past day. */
@Composable
fun TreeForm(m: AppModel, start: String, first: String? = null, close: () -> Unit) {
    val p = m.detail?.optJSONObject("plot") ?: return
    val crops = treeCrops(p).filter { start != "died" || (it.have ?: 0) > 0 }
    if (crops.isEmpty()) return treeCrops(p).firstOrNull()?.takeIf { start != "count" }?.let { TreeForm(m, "count", it.id, close) } ?: Unit
    var crop by remember { mutableStateOf(crops.firstOrNull { it.id == first } ?: crops.first()) }
    var change by remember { mutableStateOf(start) }
    var count by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(LocalDate.now().toString()) }
    var cause by remember { mutableStateOf("") }
    var with by remember { mutableStateOf("") } // what replaced them: "" nothing, "same", "main", another crop's id, or "other"
    var other by remember { mutableStateOf("") }
    var again by remember { mutableStateOf("") }
    var notes by remember { mutableStateOf("") }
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
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { crops.forEach { c -> PickChip(crop.id == c.id, { crop = c; with = "" }, label = { ChipText("${c.icon} ${t(c.name)}") }) } }
                } else Text("${crop.icon} ${t(crop.name)}", fontWeight = FontWeight.Bold)
                crop.have?.let { Text(t("There now: %d").format(it), fontSize = 13.sp, color = Muted) }
                if (losing) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    PickChip(change == "died", { change = "died" }, label = { ChipText("🥀 " + t("Died")) })
                    PickChip(change == "removed", { change = "removed" }, label = { ChipText("🪓 " + t("Cut or taken out")) })
                }
                InputField(count, { count = wholeNumber(it) }, label = { Text(t(if (start == "count") "Trees standing now" else "How many trees")) }, singleLine = true, isError = tooMany,
                    supportingText = if (tooMany) ({ Text(t("Only %d are there.").format(crop.have ?: 0)) }) else null, keyboardOptions = number, modifier = Modifier.fillMaxWidth())
                DateField(t("Day"), date, { date = it })
                if (losing) {
                    InputField(cause, { cause = it.take(120) }, label = { Text(t("Cause (optional)")) }, placeholder = { Text(t("e.g. Pest, storm, old age")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    Text(t("Replaced with"), fontWeight = FontWeight.Bold)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        PickChip(with.isEmpty(), { with = "" }, label = { ChipText(t("Not replaced")) })
                        PickChip(with == "same", { with = "same" }, label = { ChipText("${crop.icon} ${t(crop.name)}") })
                        treeCrops(p).filter { it.id != crop.id && it.status != "harvested" }.forEach { c -> val id = c.id.ifEmpty { "main" }; PickChip(with == id, { with = id }, label = { ChipText("${c.icon} ${t(c.name)}") }) }
                        PickChip(with == "other", { with = "other" }, label = { ChipText(t("Another plant")) })
                    }
                    if (with == "other") {
                        InputField(other, { other = it.take(60) }, label = { Text(t("Name of the new plant")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                        Text(t("To count the new trees too, add them as another crop of this plot."), fontSize = 12.sp, color = Muted)
                    }
                    if (with.isNotEmpty()) InputField(again, { again = wholeNumber(it) }, label = { Text(t("How many were replaced")) }, singleLine = true, isError = wrong,
                        supportingText = { Text(t(if (wrong) "No more can be replaced than were lost." else "Empty: all of them.")) }, keyboardOptions = number, modifier = Modifier.fillMaxWidth())
                    Text(t("Nothing is deleted: they are kept under Past trees, with the day and the cause."), fontSize = 12.sp, color = Muted)
                }
                InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val d = JSONObject().put("change", change).put("count", n)
                if (crop.id.isNotEmpty()) d.put("plot_crop_id", crop.id)
                if (losing && cause.isNotBlank()) d.put("cause", cause.trim())
                if (losing && with.isNotEmpty()) { d.put("replanted", replaced).put("replanted_with", with); if (with == "other") d.put("replanted_name", other.trim()) }
                m.logPlot(p.getString("id"), "trees", d, notes, date)
                close()
            }, enabled = n != null && (n > 0 || start == "count") && !tooMany && !wrong && (with != "other" || other.isNotBlank())) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
