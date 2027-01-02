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
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.time.LocalDate
import java.time.temporal.ChronoUnit

/** What can be logged on a hive, with its icon. Splits are made on the laptop or web app. */
internal val hiveLogTypes = listOf(
    "inspection" to "🔍 Inspection", "harvest" to "🍯 Harvest", "feed" to "🥣 Feeding", "treatment" to "💊 Treatment",
    "queen" to "👑 New queen", "move" to "🚚 Moved", "loss" to "⚰️ Colony lost", "note" to "📝 Note",
)
private val logIcon = mapOf("inspection" to "🔍", "harvest" to "🍯", "feed" to "🥣", "treatment" to "💊", "queen" to "👑", "swarm" to "🌪️",
    "move" to "🚚", "loss" to "⚰️", "note" to "📝", "split" to "✂️")
private val hiveStatus = mapOf("active" to "🟢 Active", "queenless" to "🔴 Queenless", "weak" to "🟠 Weak", "dead" to "⚫ Dead",
    "absconded" to "💨 Absconded", "merged" to "🔗 Merged", "sold" to "🏷️ Sold", "gone" to "Gone")
private val isoDate = Regex("""\d{4}-\d{2}-\d{2}""")

private fun kg(v: Double) = "${fmtQty(Math.round(v * 10) / 10.0)} kg"

/** "1 y 3 m", "5 months" or "12 days" from a date. */
internal fun ageSince(iso: String): String = runCatching {
    val days = ChronoUnit.DAYS.between(LocalDate.parse(iso), farmToday()).toInt()
    when {
        days < 0 -> ""
        days < 60 -> t("%d days").format(days)
        days < 730 -> t("%d months").format((days / 30.44).toInt())
        else -> { val mo = (days / 30.44).toInt(); "${mo / 12} y ${mo % 12} m" }
    }
}.getOrDefault("")

/** The Animals tab's Bees list: the apiary at a glance, then each hive. */
internal fun LazyListScope.beesList(m: AppModel) {
    val a = m.apiary?.optJSONObject("apiary")
    val currency = m.apiary?.s("currency") ?: m.farm?.currency ?: "INR"
    val seeMoney = m.apiary?.optBoolean("can_see_money") == true
    val hives = a?.optJSONArray("hives").list { getJSONObject(it) }
    item {
        Text("🐝 " + t("Apiary") + " · " + countOf(a?.optInt("kept") ?: 0, "colony"), fontWeight = FontWeight.Bold, color = Look.ink,
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
    }
    if (a == null) { item { Loading() }; return }
    if (hives.isEmpty()) { item { Empty(t("No hives yet. Tap + to add each box with its colony.")) }; return }
    item {
        val year = farmToday().year.toString()
        val y = a.optJSONArray("years").list { getJSONObject(it) }.firstOrNull { it.s("year") == year }
        Panel {
            Field(t("Colonies"), "${a.optInt("kept")}" + listOfNotNull(
                a.optInt("queenless").takeIf { it > 0 }?.let { t("%d queenless").format(it) },
                a.optInt("weak").takeIf { it > 0 }?.let { t("%d weak").format(it) }).joinToString(", ", prefix = " (", postfix = ")").takeIf { it != " ()" }.orEmpty())
            Field(t("Honey in %s").format(year), kg(y?.optDouble("honey_kg") ?: 0.0))
            Field(t("Per box this year"), kg(y?.optDouble("kg_per_box") ?: 0.0))
            Field(t("Honey in all"), kg(a.optDouble("honey_kg_total")))
            if (seeMoney) {
                MoneyField(t("Invested"), money(a.optLong("setup_minor"), currency))
                MoneyField(t("Running costs"), money(a.optLong("running_minor"), currency))
                MoneyField(t("Income"), money(a.optLong("income_minor"), currency))
                MoneyField(t("Profit so far"), money(a.optLong("profit_minor"), currency))
            }
        }
    }
    val (kept, past) = hives.partition { it.optBoolean("kept") }
    val today = farmToday().toString()
    val parts = listOf(Part("kept", "All", kept), Part("look", "Needs a look", kept.filter { it.s("status") in setOf("weak", "queenless") || it.optBoolean("swarm_risk") || it.s("next_inspection").let { d -> d.isNotEmpty() && d <= today } }),
        Part("past", "Past hives", past)).filled()
    val part = parts.shown("hives")
    if (parts.useful()) item { PartTabs("hives", parts, part) }
    items(part.rows) { h ->
        Panel {
            Row(Modifier.fillMaxWidth().clickable { m.open(Page.Hive(h.getString("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                Text(h.s("bee_icon").ifEmpty { "🐝" }, fontSize = 34.sp)
                Spacer(Modifier.width(10.dp))
                Column(Modifier.weight(1f)) {
                    Text(listOf(h.s("name"), h.s("code")).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold)
                    Text(listOfNotNull(t(hiveStatus[h.s("status")] ?: h.s("status")), h.s("site").ifEmpty { null },
                        h.s("queen_born_on").ifEmpty { null }?.let { t("queen %s").format(ageSince(it)) }).joinToString(" · "), fontSize = 13.sp, color = Muted)
                    val warn = listOfNotNull(if (h.optBoolean("swarm_risk")) "⚠️ " + t("swarm risk") else null,
                        h.s("harvest_lock_till").ifEmpty { null }?.let { "🔒 " + t("no honey until %s").format(shortDay(it)) },
                        h.s("next_inspection").ifEmpty { null }?.takeIf { h.optBoolean("kept") }?.let { "🔍 " + shortDay(it) })
                    if (warn.isNotEmpty()) Text(warn.joinToString(" · "), fontSize = 12.sp, color = Warn)
                }
                Chevron()
            }
        }
    }
}

/** One hive: its colony and queen, harvests, warnings and record. */
@Composable
fun HiveDetail(m: AppModel) {
    val d = m.detail ?: return Loading()
    val h = d.optJSONObject("hive") ?: return Loading()
    val logs = d.optJSONArray("logs").list { getJSONObject(it) }
    var log by remember { mutableStateOf<String?>(null) }
    var section by rememberSaveable(h.s("id")) { mutableStateOf("Colony") }
    val currency = m.farm?.currency ?: "INR"
    val subject = NoteSubject("hive", h.s("id"), listOf(h.s("name"), h.s("code")).filter { it.isNotEmpty() }.joinToString(" · "))
    LazyColumn(Modifier.fillMaxSize(), contentPadding = androidx.compose.foundation.layout.PaddingValues(bottom = 90.dp)) {
        item {
            Header(h.s("bee_icon").ifEmpty { "🐝" }, callName(h),
                listOf(listOf(h.s("code").takeIf { h.s("name").isNotEmpty() }.orEmpty(), h.s("bee_name"), h.s("site")).filter { it.isNotEmpty() }.joinToString(" · "), t(hiveStatus[h.s("status")] ?: h.s("status"))),
                if (canSetUp(m)) ({ Ui.sheet = { close -> NewHiveForm(m, h, close) } }) else null, unnamed = h.s("name").isEmpty())
            if (h.optBoolean("kept")) ButtonRow(Modifier.padding(horizontal = 16.dp)) {
                val pad = PaddingValues(horizontal = 12.dp, vertical = 8.dp)
                PopButton({ log = "inspection" }, contentPadding = pad) { ButtonText("🔍 " + t("Inspect")) }
                GhostButton({ log = "harvest" }, contentPadding = pad) { ButtonText("🍯 " + t("Harvest")) }
                GhostButton({ log = "feed" }, contentPadding = pad) { ButtonText("📝 " + t("Log")) }
                if (canSetUp(m)) GhostButton({ Ui.sheet = { close -> SplitHiveForm(m, h, close) } }, contentPadding = pad) { ButtonText("✂️ " + t("Split")) }
            }
            val warn = listOfNotNull(
                if (h.s("status") == "queenless") "🔴 " + t("No queen: give a queen or a frame with eggs, or join this colony to another hive.") else null,
                if (h.optBoolean("swarm_risk")) "⚠️ " + t("Queen cells at the last inspection: the colony may swarm. Give it more room, or split it.") else null,
                h.s("harvest_lock_till").ifEmpty { null }?.let { "🔒 " + t("Treated: don't take honey until after %s.").format(shortDay(it)) })
            if (warn.isNotEmpty()) Panel { warn.forEach { Text(it, fontSize = 14.sp) } }
            val names = listOf("Colony", "Harvests", "Record", notesTab(m))
            Sections(names, names.first { it.startsWith(section) }) { section = it.substringBefore(" (") }
        }
        when (section) {
            "Notes" -> { if (h.optBoolean("kept")) item { NotesPanel(m, subject) }; writtenSection(m, subject, h.s("notes")) }
            "Harvests" -> item {
                Panel(t("Honey by year")) {
                    val by = h.optJSONObject("honey_kg_by_year")
                    val years = by?.keys()?.asSequence()?.toList()?.sortedDescending().orEmpty()
                    if (years.isEmpty()) Text(t("No honey taken yet."), color = Muted)
                    years.forEach { y -> Field(y, kg(by!!.optDouble(y))) }
                    Spacer(Modifier.width(4.dp))
                    Text(t("%s honey and %s wax in all.").format(kg(h.optDouble("honey_kg_total")), kg(h.optDouble("wax_kg_total"))), fontSize = 13.sp, color = Muted)
                }
            }
            "Record" -> {
                if (logs.isEmpty()) item { Empty(t("Nothing logged yet. Tap 🔍 Inspect after each look inside.")) }
                else item { Column(Modifier.padding(horizontal = 16.dp)) { HoldHint(m) } }
                items(logs) { l -> HiveLogRow(m, l, currency) }
            }
            else -> item {
                if (h.optBoolean("kept")) NotesPanel(m, subject, ifAny = true)
                Panel(t("Colony")) {
                    Field(t("Colony age"), h.s("colony_started_on").ifEmpty { null }?.let { ageSince(it) } ?: "—")
                    Field(t("Started from"), t(h.s("colony_source").replace('_', ' ')).ifEmpty { "—" })
                    Field(t("Queen age"), h.s("queen_born_on").ifEmpty { null }?.let { ageSince(it) } ?: t("not known"))
                    Field(t("Queen"), listOf(t(h.s("queen_source")), h.s("queen_mark").ifEmpty { null }?.let { t("marked %s").format(it) } ?: "").filter { it.isNotEmpty() }.joinToString(", ").ifEmpty { "—" })
                    Field(t("New queen due"), h.s("requeen_due").ifEmpty { null }?.let { shortDay(it) } ?: "—")
                    Field(t("Strength"), t(h.s("strength")).ifEmpty { t("not inspected") })
                    Field(t("Last inspection"), h.s("last_inspection").ifEmpty { null }?.let { shortDay(it) } ?: "—")
                    Field(t("Next inspection"), h.s("next_inspection").ifEmpty { null }?.let { shortDay(it) } ?: "—")
                    Field(t("Frames"), "${h.optInt("frames")} · " + t("%d supers").format(h.optInt("supers")))
                    Field(t("Split from"), h.s("parent_code"))
                }
                if (h.optBoolean("kept")) HelpPanel(m, "hive", h.s("id"), subject.label)
            }
        }
    }
    log?.let { type -> HiveLogDialog(m, h, type, closing(m) { log = null }) }
}

@Composable
private fun HiveLogRow(m: AppModel, l: JSONObject, currency: String) {
    val d = l.optJSONObject("data") ?: JSONObject()
    val bits = mutableListOf<String>()
    when (l.s("type")) {
        "inspection" -> {
            if (d.has("queen_seen")) bits += t(if (d.optBoolean("queen_seen")) "queen seen" else "queen not seen")
            if (d.has("eggs_seen")) bits += t(if (d.optBoolean("eggs_seen")) "eggs seen" else "no eggs")
            if (d.optInt("brood_frames") > 0) bits += t("%d brood frames").format(d.optInt("brood_frames"))
            if (d.s("strength").isNotEmpty()) bits += t(d.s("strength"))
            if (d.optInt("queen_cells") > 0) bits += t("%d queen cells").format(d.optInt("queen_cells"))
            if (d.s("pests").isNotEmpty()) bits += t("pests: %s").format(d.s("pests"))
        }
        "harvest" -> listOf("honey_kg" to "kg honey", "wax_kg" to "kg wax", "pollen_kg" to "kg pollen", "propolis_g" to "g propolis")
            .forEach { (k, u) -> if (d.optDouble(k, 0.0) > 0) bits += "${fmtQty(d.optDouble(k))} ${t(u)}" }
        "feed" -> bits += listOf(d.s("feed_type"), if (d.optDouble("qty_kg", 0.0) > 0) "${fmtQty(d.optDouble("qty_kg"))} kg" else "").filter { it.isNotEmpty() }.joinToString(", ")
        "treatment" -> bits += listOf(d.s("product"), if (d.optInt("withdrawal_days") > 0) t("no honey for %d days").format(d.optInt("withdrawal_days")) else "").filter { it.isNotEmpty() }.joinToString(", ")
        "queen" -> bits += listOf(t(d.s("source")), d.s("mark")).filter { it.isNotEmpty() }.joinToString(", ")
        "move" -> bits += t("to %s").format(d.s("site"))
        "loss" -> bits += t(d.s("status").ifEmpty { "dead" })
        "split" -> bits += t("with %s").format(d.s("other_hive_code"))
    }
    if (d.optLong("price_minor") > 0) bits += t("sold for %s").format(money(d.optLong("price_minor"), currency))
    if (d.optLong("cost_minor") > 0) bits += t("cost %s").format(money(d.optLong("cost_minor"), currency))
    val void = !l.isNull("voided_at")
    val name = "${logIcon[l.s("type")] ?: "📝"} ${t(hiveLogTypes.toMap()[l.s("type")]?.substringAfter(' ') ?: l.s("type").replaceFirstChar { it.uppercase() })}"
    LogRow(m, "hive", l, name) {
        Text("${logIcon[l.s("type")] ?: "📝"} ${t(hiveLogTypes.toMap()[l.s("type")]?.substringAfter(' ') ?: l.s("type").replaceFirstChar { it.uppercase() })} · ${shortDay(l.s("date"))}",
            fontWeight = FontWeight.Bold, color = if (void) Muted else Color.Unspecified)
        val text = bits.filter { it.isNotBlank() }.joinToString(" · ")
        if (text.isNotEmpty()) Text(text, fontSize = 13.sp)
        if (l.s("notes").isNotEmpty()) Text(l.s("notes"), fontSize = 13.sp, color = Muted)
        if (void) Text(t("void: %s").format(l.s("void_reason")), fontSize = 12.sp, color = Muted)
    }
}

/** Log an inspection, harvest, feeding, treatment, new queen, move, loss or note. */
@Composable
internal fun HiveLogDialog(m: AppModel, hive: JSONObject?, start: String, close: () -> Unit) {
    val hives = m.apiary?.optJSONObject("apiary")?.optJSONArray("hives").list { getJSONObject(it) }.filter { it.optBoolean("kept") }
    var hiveId by remember { mutableStateOf(hive?.s("id") ?: hives.singleOrNull()?.s("id")) }
    var type by remember { mutableStateOf(start) }
    var date by remember { mutableStateOf(farmToday().toString()) }
    val v = remember { mutableStateOf(mapOf<String, String>()) }
    fun put(k: String, s: String) { v.value = v.value + (k to s) }
    fun get(k: String) = v.value[k].orEmpty()
    val manager = m.farm?.role != "worker"
    val currency = m.farm?.currency ?: "INR"
    @Composable
    fun num(k: String, label: String) = InputField(get(k), { put(k, it.take(10)) }, label = { Text(t(label)) }, singleLine = true,
        isError = get(k).isNotBlank() && get(k).replace(',', '.').toDoubleOrNull()?.takeIf { it >= 0 } == null,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = hiveKeys[k].orEmpty())
    @Composable
    fun text(k: String, label: String) = InputField(get(k), { put(k, it.take(80)) }, label = { Text(t(label)) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = hiveKeys[k].orEmpty())
    @Composable
    fun chips(k: String, label: String, opts: List<Pair<String, String>>) {
        Text(t(label), fontSize = 13.sp, color = Muted)
        ChipRow {
            opts.forEach { (id, l) -> PickChip(selected = get(k) == id, onClick = { put(k, if (get(k) == id) "" else id) }, label = { ChipText(t(l)) }) }
        }
    }
    val yesNo = listOf("yes" to "Yes", "no" to "No")
    val numbersOk = v.value.filterKeys { it !in setOf("strength", "temper", "pests", "feed_type", "product", "source", "mark", "site", "status", "queen_seen", "eggs_seen", "born_on", "notes", "price", "cost") }
        .values.all { it.isBlank() || it.replace(',', '.').toDoubleOrNull()?.let { n -> n >= 0 } == true }
    val moneyOk = listOf("price", "cost").all { get(it).isBlank() || toMinor(get(it), currency) != null }
    val needs = when (type) {
        "harvest" -> listOf("honey_kg", "wax_kg", "pollen_kg", "propolis_g").any { (get(it).replace(',', '.').toDoubleOrNull() ?: 0.0) > 0 }
        "treatment" -> get("product").isNotBlank()
        "move" -> get("site").isNotBlank()
        "queen" -> get("born_on").isBlank() || isoDate.matches(get("born_on"))
        else -> true
    }
    FormSheet(
        onDismissRequest = close,
        title = { Text("🐝 " + (hive?.let(::callName)?.let { t("Log for %s").format(it) } ?: t("Log a hive"))) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (hive == null) {
                    Text(t("Hive"), fontSize = 13.sp, color = Muted)
                    ChipRow {
                        hives.forEach { h -> PickChip(selected = hiveId == h.s("id"), onClick = { hiveId = h.s("id") }, label = { ChipText(listOf(h.s("name"), h.s("code")).filter { it.isNotEmpty() }.joinToString(" · ")) }) }
                    }
                }
                ChipRow {
                    hiveLogTypes.forEach { (id, l) -> PickChip(selected = type == id, onClick = { type = id }, label = { ChipText(t(l)) }) }
                }
                when (type) {
                    "inspection" -> {
                        chips("queen_seen", "Queen seen?", yesNo)
                        chips("eggs_seen", "Eggs seen?", yesNo)
                        num("brood_frames", "Frames with brood")
                        num("honey_frames", "Frames with honey")
                        chips("strength", "Strength", listOf("strong" to "💪 Strong", "medium" to "👍 Medium", "weak" to "😟 Weak"))
                        chips("temper", "Temper", listOf("calm" to "😌 Calm", "nervous" to "😬 Nervous", "aggressive" to "😠 Aggressive"))
                        num("queen_cells", "Queen cells seen")
                        text("pests", "Pests seen (e.g. wax moth, ants)")
                    }
                    "harvest" -> {
                        num("honey_kg", "Honey (kg)"); num("wax_kg", "Wax (kg)"); num("pollen_kg", "Pollen (kg)"); num("propolis_g", "Propolis (g)")
                        if (manager) InputField(get("price"), { put("price", it.take(12)) }, label = { Text(t("Sold for (optional)") + " ($currency)") }, singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
                    }
                    "feed" -> {
                        chips("feed_type", "Feed", listOf("sugar syrup" to "Sugar syrup", "pollen patty" to "Pollen patty", "candy" to "Sugar candy"))
                        num("qty_kg", "Amount (kg or litres)")
                    }
                    "treatment" -> { text("product", "Treatment (e.g. formic acid)"); num("withdrawal_days", "Days before honey can be taken") }
                    "queen" -> {
                        DateField(t("Born or introduced on"), get("born_on").ifEmpty { farmToday().toString() }, { put("born_on", it) })
                        chips("source", "Queen", listOf("reared" to "Reared here", "bought" to "Bought", "natural" to "The bees raised her"))
                        text("mark", "Mark (paint colour)")
                    }
                    "move" -> text("site", "New site")
                    "loss" -> chips("status", "What happened", listOf("dead" to "⚫ Died", "absconded" to "💨 Absconded", "merged" to "🔗 Joined to another hive", "sold" to "🏷️ Sold"))
                }
                if (manager && type in setOf("feed", "treatment", "queen")) InputField(get("cost"), { put("cost", it.take(12)) }, label = { Text(t("Cost (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "money")
                DateField(t("Day"), date, { date = it })
                InputField(get("notes"), { put("notes", it.take(300)) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val data = JSONObject()
                for ((k, s) in v.value) {
                    if (s.isBlank() || k == "notes") continue
                    when (k) {
                        "queen_seen", "eggs_seen" -> data.put(k, s == "yes")
                        "price" -> toMinor(s, currency)?.takeIf { it > 0 }?.let { data.put("price_minor", it) }
                        "cost" -> toMinor(s, currency)?.takeIf { it > 0 }?.let { data.put("cost_minor", it) }
                        "strength", "temper", "pests", "feed_type", "product", "source", "mark", "site", "status", "born_on" -> data.put(k, s.trim())
                        else -> data.put(k, s.replace(',', '.').toDouble())
                    }
                }
                m.logHive(hiveId!!, type, data, get("notes").trim(), date)
                close()
            }, enabled = hiveId != null && numbersOk && moneyOk && needs) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Add a hive, or change [h]: its bee, box, site, and when the colony and queen started. */
@Composable
internal fun NewHiveForm(m: AppModel, h: JSONObject? = null, close: () -> Unit) {
    val a = m.apiary?.optJSONObject("apiary")
    val bees = a?.optJSONArray("bees").list { getJSONObject(it) }
    val boxes = a?.optJSONObject("boxes")
    var bee by remember { mutableStateOf(h?.s("bee") ?: "apis_cerana") }
    var box by remember { mutableStateOf(h?.s("box_type") ?: "") }
    var name by remember { mutableStateOf(h?.s("name") ?: "") }
    var site by remember { mutableStateOf(h?.s("site") ?: "") }
    var colony by remember { mutableStateOf(h?.s("colony_started_on") ?: "") }
    var queen by remember { mutableStateOf(h?.s("queen_born_on") ?: "") }
    var source by remember { mutableStateOf(h?.s("colony_source") ?: "") }
    var frames by remember { mutableStateOf((h?.optInt("frames") ?: 8).toString()) }
    var supers by remember { mutableStateOf((h?.optInt("supers") ?: 0).toString()) }
    var mark by remember { mutableStateOf(h?.s("queen_mark") ?: "") }
    var status by remember { mutableStateOf(h?.s("status") ?: "active") }
    var notes by remember { mutableStateOf(h?.s("notes") ?: "") }
    val datesOk = listOf(colony, queen).all { it.isBlank() || isoDate.matches(it.trim()) }
    FormSheet(
        onDismissRequest = close,
        title = { Text("🐝 " + t(if (h == null) "Add a hive" else "Change this hive")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ChipRow {
                    bees.forEach { b -> PickChip(selected = bee == b.s("id"), onClick = { bee = b.s("id") }, label = { ChipText("${b.s("icon")} ${t(b.s("name"))}") }) }
                }
                if (boxes != null) {
                    Text(t("Box"), fontSize = 13.sp, color = Muted)
                    ChipRow {
                        boxes.keys().asSequence().toList().forEach { k -> PickChip(selected = box == k, onClick = { box = if (box == k) "" else k }, label = { ChipText(t(boxes.s(k))) }) }
                    }
                }
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "hive_name")
                InputField(site, { site = it.take(80) }, label = { Text(t("Where it stands")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "site")
                Text(t("Colony came from"), fontSize = 13.sp, color = Muted)
                ChipRow {
                    listOf("swarm" to "Caught swarm", "nucleus" to "Nucleus colony", "bought" to "Bought colony", "wild" to "From the wild").forEach { (v, l) ->
                        PickChip(selected = source == v, onClick = { source = if (source == v) "" else v }, label = { ChipText(t(l)) })
                    }
                }
                DateField(t("Colony hived on"), colony, { colony = it }, optional = true)
                DateField(t("Queen born or introduced"), queen, { queen = it }, optional = true)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    InputField(frames, { frames = it.filter(Char::isDigit).take(2) }, label = { Text(t("Frames")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f), picks = "frames")
                    InputField(supers, { supers = it.filter(Char::isDigit).take(2) }, label = { Text(t("Supers")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f), picks = "supers")
                }
                if (h != null) {
                    InputField(mark, { mark = it.take(40) }, label = { Text(t("Queen's mark (paint colour)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "queen_mark")
                    ChipRow { hiveStatus.forEach { (k, l) -> PickChip(status == k, { status = k }, label = { ChipText(t(l)) }) } }
                    InputField(notes, { notes = it.take(500) }, label = { Text(t("Notes (optional)")) }, modifier = Modifier.fillMaxWidth())
                } else Text(t("These dates give the colony's and the queen's age. It gets the next number, such as HIV-03."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("bee", bee).put("box_type", box).put("name", name.trim()).put("site", site.trim()).put("colony_source", source)
                    .put("frames", frames.toIntOrNull() ?: 0).put("supers", supers.toIntOrNull() ?: 0)
                if (colony.isNotBlank()) b.put("colony_started_on", colony.trim())
                if (queen.isNotBlank()) b.put("queen_born_on", queen.trim())
                if (h == null) m.addHive(b)
                else m.saveHive(h.s("id"), b.put("queen_mark", mark.trim()).put("queen_source", h.s("queen_source")).put("status", status).put("notes", notes.trim()))
                close()
            }, enabled = datesOk) { ButtonText(t(if (h == null) "Add" else "Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** The + button on the Bees list or on a hive. */
@Composable
internal fun BeeQuickAdd(m: AppModel, c: QuickContext, close: () -> Unit) {
    var pick by remember { mutableStateOf(if (c.subjectId != null) "inspection" else null) }
    val hive = c.subjectId?.let { id -> m.apiary?.optJSONObject("apiary")?.optJSONArray("hives").list { getJSONObject(it) }.firstOrNull { it.s("id") == id } }
        ?: (m.detail?.optJSONObject("hive")?.takeIf { it.s("id") == c.subjectId })
    when (val p = pick) {
        null -> FormSheet(
            onDismissRequest = close,
            title = { Text("🐝 " + t("Apiary")) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    GhostButton({ pick = "new" }, modifier = Modifier.fillMaxWidth()) { ButtonText("➕  " + t("Add a hive"), fontSize = 16.sp) }
                    hiveLogTypes.take(4).forEach { (id, l) -> GhostButton({ pick = id }, modifier = Modifier.fillMaxWidth()) { ButtonText(t(l), fontSize = 16.sp) } }
                    GhostButton({ close(); m.open(c.helpPage()) }, modifier = Modifier.fillMaxWidth()) { ButtonText("🩺  " + t("Ask for help"), fontSize = 16.sp) }
                    if (c.subjectId != null) GhostButton({ pick = "note" }, modifier = Modifier.fillMaxWidth()) { ButtonText("📝  " + t("A note"), fontSize = 16.sp) }
                    GhostButton({ pick = "reminder" }, modifier = Modifier.fillMaxWidth()) { ButtonText("🔔  " + t("A reminder"), fontSize = 16.sp) }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
        )
        "new" -> NewHiveForm(m, close = close)
        "note" -> WrittenForm(m, c.noteSubject(), null, close)
        "reminder" -> NoteForm(m, c.noteSubject(), null, close)
        else -> HiveLogDialog(m, hive, p, close)
    }
}
