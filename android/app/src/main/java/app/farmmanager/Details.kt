package app.farmmanager

import androidx.compose.ui.semantics.Role
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.platform.LocalContext
import android.net.Uri
import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import org.json.JSONArray
import java.time.LocalDate
import org.json.JSONObject

// Detail pages: one animal, flock, house plant or crop plot, in sections, with an Edit button.

private val Dark: Color @Composable @ReadOnlyComposable get() = Look.ink

/** A heading card: big icon, title lines and an Edit button. */
@Composable
internal fun Header(icon: String, title: String, lines: List<String>, onEdit: (() -> Unit)?, m: AppModel? = null, photoOf: Pair<String, String>? = null, unnamed: Boolean = false) {
    // Where the words need the whole width, Edit goes under them.
    val tight = LocalConfiguration.current.screenWidthDp / LocalDensity.current.fontScale < 340
    Panel {
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (m != null) Avatar(m, icon, photoOf?.first, photoOf?.second) else Text(icon, fontSize = 44.sp)
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                val style = MaterialTheme.typography.titleLarge.copy(fontWeight = FontWeight.Bold, fontSize = 20.sp)
                if (' ' in title) Text(title, style = style, color = Dark) else FitText(title, style = style, color = Dark, align = Alignment.CenterStart) // a tag never breaks
                lines.filter { it.isNotBlank() }.forEach { Text(it, fontSize = 14.sp, color = Muted) }
                if (unnamed && onEdit != null) Text("＋ " + t("Give it a name"), color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold, fontSize = 14.sp,
                    modifier = Modifier.clickable(role = Role.Button, onClick = onEdit).padding(vertical = 10.dp))
            }
            if (onEdit != null && !tight) GhostButton(onEdit, Modifier.padding(start = 10.dp)) { ButtonText("✏️ " + t("Edit")) }
        }
        if (onEdit != null && tight) GhostButton(onEdit, Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText("✏️ " + t("Edit")) }
    }
}

/** A tappable row that opens another record. */
@Composable
internal fun LinkRow(label: String, value: String, open: () -> Unit) {
    Row(Modifier.fillMaxWidth().clickable(onClick = open).padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(label, color = Muted, modifier = Modifier.weight(0.45f))
        Text(value, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(0.55f))
        Chevron()
    }
}

/** Where an animal or batch lives: a tap opens that shed or pond. */
@Composable
private fun PlaceRow(m: AppModel, label: String, o: JSONObject) {
    if (o.s("location_id").isNotEmpty()) LinkRow(t(label), o.s("location_code")) { m.open(Page.Place(o.s("location_id"))) } else Field(t(label), o.s("location_code"))
}

/** Money entries for a record, newest first: what was spent on it and what it earned. */
private fun LazyListScope.moneySection(m: AppModel, totals: JSONObject?, entries: JSONArray?) {
    val currency = m.farm?.currency ?: "INR"
    item {
        Panel(t("Money")) {
            if (totals == null) Text(t("Nothing recorded yet."), color = Muted)
            totals?.let { mo ->
                MoneyField(t("Spent on it"), money(mo.optLong("direct_cost"), currency))
                MoneyField(t("Share of shared costs"), money(mo.optLong("shared_cost"), currency))
                MoneyField(t("Earned"), money(mo.optLong("direct_income"), currency))
                MoneyField(t("Net"), money(mo.optLong("net"), currency))
                Text("Shared costs (feed for the whole shed, electricity) are split by head count.", fontSize = 12.sp, color = Muted)
            }
            MoneyButtons(m)
        }
    }
    if (entries == null) {
        if (m.farm?.role == "worker") item { Empty(t("Each money entry is shown to managers and owners.")) }
        return
    }
    val list = entries.list { getJSONObject(it) }.filter { it.isNull("voided_at") }
    item { ListHead(t("Entries") + " (${list.size})", if (list.isEmpty()) t("No entries for this one alone.") else null) }
    items(list) { e -> MoneyRow(m, e, currency) }
}

/** One cost or income in a card of its own. */
@Composable
internal fun MoneyRow(m: AppModel, e: JSONObject, currency: String) = Panel { MoneyLine(m, e, currency) }

/** One cost or income; a tap opens all of it. [whose] says what it was for, on a page about more than one thing. */
@Composable
internal fun MoneyLine(m: AppModel, e: JSONObject, currency: String, modifier: Modifier = Modifier, whose: Boolean = false) {
    val income = e.s("kind") == "income"
    val what = t(when (e.s("kind")) { "setup" -> "One-time cost"; "income" -> "Money received"; else -> "Day-to-day cost" })
    Row(Modifier.fillMaxWidth().entryRow(m, { Ui.sheet = { close -> EntrySheet(m, (if (income) "💵 " else "💸 ") + what, moneyLines(e, currency), e.s("description"), e.s("created_by_name"), close) } }, null).then(modifier), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text("${shortDay(e.s("date"))} · ${t(e.s("category").replace('_', ' ').replaceFirstChar { it.uppercase() })}", fontWeight = FontWeight.Bold)
            if (e.s("description").isNotEmpty()) Text(e.s("description"), fontSize = 13.sp, color = Muted)
            Text(listOf(what, if (whose) e.s("link_label") else "").filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Muted)
        }
        Text((if (income) "+" else "−") + money(e.optLong("amount_minor"), currency), fontWeight = FontWeight.Bold, color = if (income) Good else Bad, maxLines = 1)
    }
}

@Composable
private fun MoneyButtons(m: AppModel) = ButtonRow(Modifier.padding(top = 8.dp)) {
    AddHere(m, Quick.Expense); AddHere(m, Quick.Income)
}

/** The Health tab: medicine, weight and how it is, with their buttons above the record. */
private fun LazyListScope.healthSection(m: AppModel, events: List<JSONObject>, group: Boolean) {
    if (quickContext(m) != null) item {
        ButtonRow(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
            AddHere(m, Quick.Treatment); AddHere(m, Quick.Weigh); if (!group) AddHere(m, Quick.Condition)
        }
    }
    historySection(m, events.filter { it.s("type") in healthTypes }, t("No treatments or vaccinations recorded."))
}

/** History: each event, tap to see all of it. */
private fun LazyListScope.historySection(m: AppModel, events: List<JSONObject>, empty: String) {
    item { ListHead(t("History") + " (${events.size})", if (events.isEmpty()) empty else null); if (events.isNotEmpty()) Column(Modifier.padding(horizontal = 16.dp)) { HoldHint(m) } }
    items(events.take(200), key = { it.s("id") }) { e -> EventRow(m, e) }
}

@Composable
private fun EventRow(m: AppModel, e: JSONObject) {
    val (title, detail) = describeEvent(e)
    LogRow(m, "event", e, title) {
        Text("${shortDay(e.s("date"))} · $title", fontWeight = FontWeight.Bold)
        if (detail.isNotEmpty()) Text(detail, fontSize = 13.sp, color = Muted, maxLines = 2)
    }
}

private val healthTypes = setOf("treatment", "vaccination", "deworming", "vet_visit", "illness", "death")

// ---------------------------------------------------------------- one animal

@Composable
fun AnimalDetail(m: AppModel) {
    val d = m.detail ?: return Loading()
    val a = d.optJSONObject("animal") ?: return Loading()
    var section by rememberSaveable(a.s("id")) { mutableStateOf("Overview") }
    var edit by remember { mutableStateOf(false) }
    var milk by remember { mutableStateOf(false) }
    val events = d.optJSONArray("events").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
    val kids = d.optJSONArray("offspring").list { getJSONObject(it) }
    val wd = d.optJSONArray("withdrawals").list { getJSONObject(it) }
    val subject = NoteSubject("animal", a.s("id"), listOf(a.s("nickname"), a.s("tag")).filter { it.isNotEmpty() }.joinToString(" · "), a.s("species_id"))
    val here = a.s("status") !in gone
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Header(speciesIcon(a.s("species_id")), callName(a), listOf(a.s("tag").takeIf { a.s("nickname").isNotEmpty() }.orEmpty(), t(a.s("status").replace('_', ' '))), { edit = true }, m, "animal" to a.s("id"), unnamed = a.s("nickname").isEmpty())
            val left = a.s("status") in gone
            if (left) PastBanner(m, a.s("status"), events, callName(a))
            if (wd.isNotEmpty() && !left) Panel(t("⚠️ Withdrawal periods")) { wd.forEach { Text("No ${it.s("product")} until ${shortDay(it.s("until"))} (${it.s("reason")})") } }
            if (!left) SoldWaiting(m, "animal", a.s("id"))
            val names = listOf("Overview", "Health", "Family", "Money", "History", notesTab(m))
            Sections(names, names.first { it.startsWith(section) }) { section = it.substringBefore(" (") }
        }
        when (section) {
            "Notes" -> { if (here) item { NotesPanel(m, subject) }; writtenSection(m, subject, a.s("notes")) }
            "Money" -> moneySection(m, d.optJSONObject("money"), m.detailMoney)
            "Family" -> {
                familySection(m, "animal", a, d.optJSONObject("family"))
                item { ListHead("Offspring (${kids.size})", if (kids.isEmpty()) t("No offspring recorded.") else null) }
                items(kids) { k ->
                    Panel {
                        Row(Modifier.fillMaxWidth().clickable { m.open(Page.Animal(k.getString("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                            Text(speciesIcon(k.s("species_id").ifEmpty { a.s("species_id") }), fontSize = 26.sp)
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Text(listOf(k.s("nickname"), k.s("tag")).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold)
                                Text(listOf(k.s("sex"), if (k.s("dob").isNotEmpty()) "born ${shortDay(k.s("dob"))}" else "", k.s("status")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
                            }
                            Chevron()
                        }
                    }
                }
                item {
                    d.optJSONObject("performance")?.takeIf { it.optInt("births") > 0 }?.let { p ->
                        Panel(t("Breeding record")) {
                            Field(t("Births"), p.optInt("births").toString())
                            Field(t("Born alive"), p.optInt("born_alive").toString())
                            Field(t("Born dead"), p.optInt("born_dead").toString())
                            if (p.optDouble("avg_litter") > 0) Field(t("Average litter"), fmtQty(p.optDouble("avg_litter")))
                            if (p.optInt("avg_interval_days") > 0) Field(t("Days between births"), p.optInt("avg_interval_days").toString())
                        }
                    }
                }
            }
            "History" -> historySection(m, events, t("Nothing recorded yet."))
            "Health" -> { if (here) item { HelpPanel(m, "animal", a.s("id"), subject.label) }; vaccineSection(m, "animal", a); healthSection(m, events, false) }
            else -> item {
                if (here) { NotesPanel(m, subject, ifAny = true); GrowthPanel(m, a.s("id")) }
                val milkDays = dailyTotals(events, "milk", LocalDate.now())
                if (milkDays.any { it.second != null }) ProductionChart("🥛 " + t("Milk, last 30 days"), "L", milkDays)
                Panel(t("Details")) {
                    Field(t("Breed"), a.s("breed"))
                    Field(t("Sex"), sexWord(a.s("species_id"), a.s("sex")))
                    Field(t("Born"), a.s("dob") + if (a.optBoolean("dob_estimated")) " (estimated)" else "")
                    PlaceRow(m, "Shed", a)
                    Field(t("Came from"), a.s("source").replace('_', ' '))
                    Field(t("Own ear tag"), a.s("own_tag"))
                    if (a.s("dam_id").isNotEmpty()) LinkRow(t("Mother"), a.s("dam_tag")) { m.open(Page.Animal(a.s("dam_id"))) } else Field(t("Mother"), a.s("dam_tag"))
                    if (a.s("sire_id").isNotEmpty()) LinkRow(t("Father"), a.s("sire_tag")) { m.open(Page.Animal(a.s("sire_id"))) } else Field(t("Father"), a.s("sire_note"))
                    if (a.s("sex") == "female" && a.s("species_id") in setOf("cow", "buffalo", "goat", "sheep") && a.s("status") !in gone) {
                        Spacer(Modifier.height(8.dp))
                        GhostButton({ milk = true }) { ButtonText("🥛 " + t("Record milk today")) }
                    }
                }
                PhotosPanel(m, "animal", a.getString("id"))
                QrPanel(m, a.s("tag"), a.s("nickname"))
                if (a.s("status") !in gone) RemoveButton(m, "animal", a.getString("id"), callName(a))
            }
        }
    }
    if (milk) QtyDialog(t("Milk today"), t("Litres"), "litres", { milk = false }) { qty -> m.logProduction("animal", a.getString("id"), "milk", qty, callName(a)) }
    if (edit) EditDialog(t("Edit") + " · " + callName(a), listOf(
        EditField("nickname", "Your own name for it", a.s("nickname")),
        EditField("own_tag", "Own ear tag", a.s("own_tag")),
        EditField("breed", "Breed", a.s("breed"), picks = "breed:" + a.s("species_id")),
        EditField("sex", "Sex", a.s("sex"), choices = listOf("female", "male", "unknown")),
        EditField("dob", "Born", a.s("dob"), date = true),
        EditField("notes", "Notes", a.s("notes"), lines = 3),
    ), { edit = false }) { changed -> m.saveAnimal(a.getString("id"), changed) }
}

// ---------------------------------------------------------------- one flock or batch

@Composable
fun BatchDetail(m: AppModel) {
    val d = m.detail ?: return Loading()
    val b = d.optJSONObject("batch") ?: return Loading()
    var section by rememberSaveable(b.s("id")) { mutableStateOf("Overview") }
    var edit by remember { mutableStateOf(false) }
    var eggs by remember { mutableStateOf(false) }
    val events = d.optJSONArray("events").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
    val poultry = b.s("species_id") in setOf("chicken", "duck", "quail")
    val subject = NoteSubject("batch", b.s("id"), listOf(b.s("name"), b.s("tag")).filter { it.isNotEmpty() }.joinToString(" · "), b.s("species_id"))
    val here = b.s("status") == "active"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Header(speciesIcon(b.s("species_id")), callName(b), listOf(b.s("tag").takeIf { b.s("name").isNotEmpty() }.orEmpty(), t("%d alive").format(b.optInt("live_count")) + " · " + t(b.s("stage").replace('_', ' '))), { edit = true }, m, "batch" to b.s("id"), unnamed = b.s("name").isEmpty())
            if (b.s("status") == "active") SoldWaiting(m, "batch", b.s("id"))
            if (b.s("status") != "active") PastBanner(m, b.s("status"), events, callName(b))
            val names = listOf("Overview", "Health", "Family", "Money", "History", notesTab(m))
            Sections(names, names.first { it.startsWith(section) }) { section = it.substringBefore(" (") }
        }
        when (section) {
            "Notes" -> { if (here) item { NotesPanel(m, subject) }; writtenSection(m, subject, b.s("notes")) }
            "Family" -> familySection(m, "batch", b, d.optJSONObject("family"))
            "Money" -> moneySection(m, d.optJSONObject("money"), m.detailMoney)
            "History" -> historySection(m, events, t("Nothing recorded yet."))
            "Health" -> { if (here) item { HelpPanel(m, "batch", b.s("id"), subject.label) }; if (!isFish(b.s("species_id"))) vaccineSection(m, "batch", b); healthSection(m, events, true) }
            else -> item {
                if (here) { NotesPanel(m, subject, ifAny = true); GrowthPanel(m, b.s("id")) }
                val eggDays = dailyTotals(events, "eggs", LocalDate.now())
                if (poultry && eggDays.any { it.second != null }) ProductionChart("🥚 " + t("Eggs, last 30 days"), t("eggs"), eggDays)
                Panel(t("Details")) {
                    Field(t("Purpose"), b.s("purpose"))
                    Field(t("Stage"), t(b.s("stage").replace('_', ' ')))
                    PlaceRow(m, "Shed or pond", b)
                    Field(t("Started"), b.s("start_date"))
                    Field(t("Hatched or born"), b.s("born_on"))
                    d.optJSONObject("stats")?.let { st ->
                        Field(t("Added"), st.optInt("added").toString())
                        Field(t("Lost"), st.optInt("lost").toString())
                        Field(t("Survival"), "${fmtQty(st.optDouble("survival_pct"))} %")
                    }
                    if (poultry && b.s("status") == "active") { Spacer(Modifier.height(8.dp)); GhostButton({ eggs = true }) { ButtonText("🥚 " + t("Record eggs today")) } }
                }
                PhotosPanel(m, "batch", b.getString("id"))
                QrPanel(m, b.s("tag"), b.s("name"))
                if (b.s("status") == "active") RemoveButton(m, "batch", b.getString("id"), callName(b))
            }
        }
    }
    if (eggs) QtyDialog(t("Eggs collected today"), t("Number of eggs"), "eggs", { eggs = false }) { qty -> m.logProduction("batch", b.getString("id"), "eggs", qty, callName(b)) }
    if (edit) EditDialog(t("Edit") + " · " + callName(b), listOf(
        EditField("name", "Your own name for it", b.s("name")),
        EditField("purpose", "Purpose", b.s("purpose"), picks = "purpose"),
        EditField("born_on", "Hatched or born", b.s("born_on"), date = true),
        EditField("notes", "Notes", b.s("notes"), lines = 3),
    ), { edit = false }) { changed -> m.saveBatch(b.getString("id"), changed) }
}

// ---------------------------------------------------------------- one house plant

private val lights = listOf("low", "medium", "bright_indirect", "direct")

@Composable
fun PlantDetail(m: AppModel) {
    val d = m.detail ?: return Loading()
    val p = d.optJSONObject("plant") ?: return Loading()
    val g = d.optJSONObject("guide") ?: p.optJSONObject("care")
    val s = p.optJSONObject("schedule")
    val logs = d.optJSONArray("logs").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
    val name = p.s("nickname").ifEmpty { p.s("name").ifEmpty { p.s("custom_name") } }
    var section by rememberSaveable(p.s("id")) { mutableStateOf("Care") }
    var edit by remember { mutableStateOf(false) }
    val manager = m.farm?.role != "worker"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Header(p.s("icon").ifEmpty { "🪴" }, name, listOf(if (p.s("nickname").isNotEmpty()) p.s("name") else "", p.s("scientific"), listOf(p.s("code"), p.s("room")).filter { it.isNotEmpty() }.joinToString(" · ")),
                if (manager) ({ edit = true }) else null, m, unnamed = p.s("nickname").isEmpty())
            SoldWaiting(m, "houseplant", p.s("id"))
            Panel {
                Text(waterStatus(s), fontWeight = FontWeight.Bold)
                if (s?.s("feed_status") == "due") Text(t("🧪 Feed due"))
                Spacer(Modifier.height(6.dp))
                ButtonRow {
                    PopButton({ m.plantLog(p.getString("id"), "water", "💧 $name watered") }) { ButtonText(t("💧 Watered")) }
                    GhostButton({ m.plantLog(p.getString("id"), "feed", "🧪 $name fed") }) { ButtonText(t("🧪 Fed")) }
                }
            }
            val names = listOf("Care", "History", "Details", notesTab(m))
            Sections(names, names.first { it.startsWith(section) }) { section = it.substringBefore(" (") }
        }
        when (section) {
            "Notes" -> { item { NotesPanel(m, NoteSubject("houseplant", p.s("id"), name)) }; writtenSection(m, NoteSubject("houseplant", p.s("id"), name), p.s("notes")) }
            "History" -> {
                item { Panel(t("History") + " (${logs.size})") { if (logs.isEmpty()) Text(t("Nothing logged yet."), color = Muted) else HoldHint(m) } }
                items(logs.take(200), key = { it.s("id") }) { l ->
                    LogRow(m, "houseplant", l, plantLogName(l.s("type"))) {
                        Text("${shortDay(l.s("date"))} · ${plantLogName(l.s("type"))}", fontWeight = FontWeight.Bold)
                        if (l.s("notes").isNotEmpty()) Text(l.s("notes"), fontSize = 13.sp, color = Muted)
                    }
                }
            }
            "Details" -> item {
                Panel(t("Details")) {
                    Field(t("Code"), p.s("code"))
                    Field(t("Room"), p.s("room"))
                    Field(t("Light where it is"), p.s("light").replace('_', ' '))
                    Field(t("Pot"), if (p.optDouble("pot_cm") > 0) "${fmtQty(p.optDouble("pot_cm"))} cm" else "")
                    Field(t("Kept for"), when (p.s("purpose")) { "mother" -> "Mother plant (cuttings)"; "sale" -> "Selling"; else -> "Home" })
                    Field(t("Feeding"), p.s("feed"))
                    Field(t("Got it on"), p.s("acquired_on"))
                }
                PhotosPanel(m, "houseplant", p.getString("id"))
            }
            else -> item {
                NotesPanel(m, NoteSubject("houseplant", p.s("id"), name), ifAny = true)
                if (s != null) Panel(t("Schedule")) {
                    s.let {
                        Field(t("Water every"), "${it.optInt("water_every_days")} days")
                        Field(t("Next watering"), shortDay(it.s("next_water")))
                        Field(t("Feed every"), if (it.optInt("feed_every_days") > 0) "${it.optInt("feed_every_days")} days" else "")
                        Field(t("Next feed"), shortDay(it.s("next_feed")))
                        Field(t("Repot by"), shortDay(it.s("repot_due")))
                        Spacer(Modifier.height(6.dp))
                        if (it.s("season_note").isNotEmpty()) Text("🗓️ ${it.s("season_note")}", fontSize = 13.sp)
                        if (it.s("water_note").isNotEmpty()) Text("💧 ${it.s("water_note")}", fontSize = 13.sp)
                        if (it.s("feed_note").isNotEmpty()) Text("🧪 ${it.s("feed_note")}", fontSize = 13.sp)
                        if (it.s("light_note").isNotEmpty()) Text("☀️ ${it.s("light_note")}", fontSize = 13.sp)
                    }
                }
                if (g == null) Empty(t("No care guide for this plant.")) else Panel(t("How to care for it")) {
                    Field(t("Light"), g.s("light").replace('_', ' '))
                    if (g.s("light_note").isNotEmpty()) Text(g.s("light_note"), fontSize = 13.sp, color = Muted)
                    g.optJSONArray("water_days")?.let { w -> Field(t("Water"), "every ${w.optInt(0)}–${w.optInt(1)} days") }
                    if (g.s("water_how").isNotEmpty()) Text(g.s("water_how"), fontSize = 13.sp, color = Muted)
                    Field(t("Humidity"), g.s("humidity"))
                    g.optJSONArray("temp_c")?.let { t -> Field(t("Temperature"), "${t.optInt(0)}–${t.optInt(1)} °C") }
                    g.optJSONObject("fertilizer")?.let { f -> Field(t("Feed"), "${f.s("kind")}, every ${f.optInt("every_days")} days") }
                    Field(t("Soil"), g.s("soil"))
                    if (g.optInt("repot_years") > 0) Field(t("Repot"), "every ${g.optInt("repot_years")} years")
                    Field(t("Difficulty"), g.s("difficulty"))
                    Field(t("Pets"), if (g.has("pet_safe")) (if (g.optBoolean("pet_safe")) "Safe for pets" else g.s("toxicity").ifEmpty { "Not safe for pets" }) else "")
                }
                val probs = g?.optJSONArray("problems").list { getJSONObject(it) }
                if (probs.isNotEmpty()) FoldPanel("problems", "🐛 " + t("Problems and fixes")) {
                    probs.forEach { pr -> Text("• ${pr.s("sign")}: ${pr.s("cause")}. ${pr.s("fix")}", fontSize = 14.sp); Spacer(Modifier.height(4.dp)) }
                }
                val props = g?.optJSONArray("propagation").list { getJSONObject(it) }
                if (props.isNotEmpty()) FoldPanel("growing", "🌱 " + t("Growing more")) {
                    props.forEach { pr -> Text("• ${pr.s("method")}: ${pr.s("how")}", fontSize = 14.sp); Spacer(Modifier.height(4.dp)) }
                }
                val tips = (s?.optJSONArray("tips") ?: g?.optJSONArray("tips")).list { getString(it) }
                if (tips.isNotEmpty()) FoldPanel("tips", "💡 " + t("Tips")) { tips.forEach { Text("• $it", fontSize = 14.sp) } }
                HelpPanel(m, "houseplant", p.s("id"), name)
            }
        }
    }
    if (edit) EditDialog(t("Edit") + " · " + name, listOf(
        EditField("nickname", "Your own name for it", p.s("nickname")),
        EditField("room", "Room", p.s("room"), picks = "room"),
        EditField("light", "Light where it is", p.s("light"), choices = lights),
        EditField("pot_cm", "Pot size (cm)", if (p.optDouble("pot_cm") > 0) fmtQty(p.optDouble("pot_cm")) else "", number = true, picks = "pot_cm"),
        EditField("purpose", "Kept for", p.s("purpose"), choices = listOf("home", "mother", "sale")),
        EditField("notes", "Notes", p.s("notes"), lines = 3),
    ), { edit = false }) { changed ->
        val whole = JSONObject(p.toString())
        listOf("schedule", "name", "scientific", "icon").forEach { whole.remove(it) }
        changed.keys().forEach { k -> whole.put(k, if (k == "pot_cm") changed.optString(k).toDoubleOrNull() ?: 0.0 else changed.get(k)) }
        m.savePlant(p.getString("id"), whole)
    }
}

private fun plantLogName(t: String) = when (t) {
    "water" -> "💧 Watered"; "feed" -> "🧪 Fed"; "repot" -> "🪴 Repotted"; "prune" -> "✂️ Pruned"; "pest" -> "🐛 Pest treatment"; "note" -> "📝 Note"
    else -> t.replace('_', ' ').replaceFirstChar { it.uppercase() }
}

// ---------------------------------------------------------------- one crop plot

@Composable
fun PlotDetail(m: AppModel) {
    val d = m.detail ?: return Loading()
    val p = d.optJSONObject("plot") ?: return Loading()
    val plan = d.optJSONObject("plan")
    val logs = d.optJSONArray("logs").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
    val spent = d.optJSONArray("money_entries").list { getJSONObject(it) } // none for workers
    var section by rememberSaveable(p.s("id")) { mutableStateOf("Overview") }
    var edit by remember { mutableStateOf(false) }
    var work by remember { mutableStateOf("") } // the kind of work being logged
    val manager = m.farm?.role != "worker"
    val currency = m.farm?.currency ?: "INR"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Header(p.s("icon").ifEmpty { "🌱" }, plotOwn(p).ifEmpty { cropNames(p) },
                listOf(if (plotOwn(p).isNotEmpty()) "${p.s("code")} · ${cropNames(p)}" else p.s("code"), "${m.area(p.optDouble("area_m2"))} · ${t(p.s("status"))}"),
                if (manager) ({ edit = true }) else null, unnamed = plotOwn(p).isEmpty())
            val names = listOf("Overview", "Care", "Crops") + (if (treeCrops(p).isEmpty()) emptyList() else listOf("Trees")) + listOf("Work log", "Money", notesTab(m))
            Sections(names, names.firstOrNull { it.startsWith(section) } ?: names[0]) { section = it.substringBefore(" (") }
        }
        when (section) {
            "Notes" -> { item { NotesPanel(m, NoteSubject("plot", p.s("id"), plotLabel(p))) }; writtenSection(m, NoteSubject("plot", p.s("id"), plotLabel(p)), p.s("notes")) }
            "Crops" -> cropsSection(m, d, p)
            "Trees" -> treesSection(m, d, p)
            "Care" -> {
                val w = plan?.optJSONObject("water")
                item {
                    val care = plan?.optJSONArray("care").list { getJSONObject(it) }
                    if (care.isNotEmpty()) Panel(t("Care now")) { care.forEach { Text("• ${it.s("text")}", fontSize = 14.sp) } }
                    Panel(t("Watering")) {
                        if (w == null) Text(t("No watering plan."), color = Muted)
                        w?.let {
                            Text(it.s("advice").ifEmpty { it.s("headline") }, fontWeight = FontWeight.Bold)
                            it.optJSONArray("timing").list { getString(it) }.forEach { t -> Text(t, fontSize = 13.sp, color = Muted) }
                            Spacer(Modifier.height(6.dp))
                            Field(t("Soil water left"), "${it.optInt("soil_pct")} %")
                            Field(t("Crop uses a day"), "${fmtQty(it.optDouble("crop_mm_day"))} mm")
                            Field(t("Rain past 3 days"), "${fmtQty(it.optDouble("rain_past3_mm"))} mm")
                            Field(t("Rain next 3 days"), "${fmtQty(it.optDouble("rain_next3_mm"))} mm")
                            Field(t("Each week"), "about ${"%,.0f".format(it.optDouble("per_week_l"))} L")
                            if (p.s("water_status") == "water_today" || it.s("status") == "water_today") {
                                Spacer(Modifier.height(6.dp))
                                PopButton({ m.plotWatered(p.getString("id"), plotCall(p)) }) { ButtonText(t("💧 Watered")) }
                            }
                        }
                    }
                }
                val days = w?.optJSONArray("schedule").list { getJSONObject(it) }
                if (days.isNotEmpty()) item {
                    FoldPanel("waterings", "🗓️ " + t("Next waterings") + " (${days.size})") {
                        days.forEach { day ->
                            Text("${shortDay(day.s("date"))} · ${day.s("window")}${if (day.optBoolean("hot")) " · 🔥 hot day" else ""}", fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 8.dp))
                            Text(day.s("how"), fontSize = 13.sp)
                            if (day.s("alt_window").isNotEmpty()) Text("Or in the evening: ${day.s("alt_window")}", fontSize = 12.sp, color = Muted)
                        }
                    }
                }
                val skipped = w?.optJSONArray("postponed").list { getJSONObject(it) }
                if (skipped.isNotEmpty()) item { Panel(t("🌧️ Put off for rain")) { skipped.forEach { Text("${shortDay(it.s("date"))}: ${it.s("reason")}", fontSize = 13.sp) } } }
                val f = plan?.optJSONObject("fertilizer")
                val doses = f?.optJSONArray("doses").list { getJSONObject(it) }
                item { Panel("Fertilizer (${f?.s("method").orEmpty()})") { if (doses.isEmpty()) Text(t("No fertilizer plan."), color = Muted) } }
                items(doses) { ds ->
                    Panel {
                        val mark = when (ds.s("status")) { "done" -> "✅"; "missed" -> "⚠️"; "due" -> "🧪"; else -> "🗓️" }
                        Text("$mark ${shortDay(ds.s("date"))} · ${doseName(ds.s("label"))}", fontWeight = FontWeight.Bold)
                        ds.optJSONArray("items").list { getJSONObject(it) }.forEach { itx ->
                            Text("• ${itx.s("name")}: ${fmtQty(itx.optDouble("kg"))} kg${if (itx.optBoolean("from_farm")) " (from your farm)" else ""}", fontSize = 13.sp)
                            if (itx.s("how").isNotEmpty()) Text(itx.s("how"), fontSize = 12.sp, color = Muted)
                        }
                    }
                }
                item {
                    Panel { OpenRow("🔄", t("What to plant next"), t("Crops that follow well on each plot.")) { m.open(Page.Improve(Improve.NextCrop, p.s("id"), p.s("code"))) } }
                    HelpPanel(m, "plot", p.s("id"), plotLabel(p))
                }
            }
            "Work log" -> {
                val parts = workParts(logs, spent)
                val part = parts.shown("work")
                item { PartTabs("work", parts, part, slide = true) }
                item { Column(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
                    GhostButton({ work = if (part.id in listOf("all", "trees")) "harvest" else part.id }, Modifier.fillMaxWidth()) { ButtonText("＋ " + t("Log work")) }
                    if (part.rows.isNotEmpty()) HoldHint(m)
                } }
                if (part.id !in listOf("all", "trees", "note")) item { WorkChart(part.id, part.rows, currency) }
                if (part.rows.isEmpty()) item { Panel { Text(t("Nothing logged yet."), color = Muted) } }
                items(part.rows.take(200), key = { it.s("id") }) { l ->
                    if (isMoney(l)) MoneyRow(m, l, currency)
                    else LogRow(m, "plot", l, plotLogLine(l, currency), spent.filter { it.s("date") == l.s("date") && it.s("kind") != "income" }) {
                        val of = cropOfLog(p, l)
                        Text("${shortDay(l.s("date"))} · ${plotLogLine(l, currency)}${if (of.isEmpty() || l.s("type") == "trees") "" else " · $of"}", fontWeight = FontWeight.Bold)
                        if (l.s("type") == "trees" && treeSwap(l).isNotEmpty()) Text(treeSwap(l), fontSize = 13.sp)
                        if (l.s("notes").isNotEmpty()) Text(l.s("notes"), fontSize = 13.sp, color = Muted)
                        if (l.s("created_by_name").isNotEmpty()) Text("By ${l.s("created_by_name")}", fontSize = 12.sp, color = Muted)
                    }
                }
            }
            "Money" -> {
              item {
                Panel(t("Money")) {
                    val mo = d.optJSONObject("money")
                    if (mo == null) Text(t("Nothing recorded yet."), color = Muted)
                    mo?.let {
                        MoneyField(t("Spent"), money(it.optLong("cost"), currency))
                        MoneyField(t("Earned"), money(it.optLong("income"), currency))
                        MoneyField(t("Net"), money(it.optLong("net"), currency))
                    }
                    MoneyButtons(m)
                }
              }
              if (spent.isNotEmpty()) item { ListHead(t("Entries") + " (${spent.size})", null) }
              items(spent, key = { it.s("id") }) { e -> MoneyRow(m, e, currency) }
            }
            else -> item {
                NotesPanel(m, NoteSubject("plot", p.s("id"), plotLabel(p)), ifAny = true)
                Panel(t("Growth")) {
                    val st = plan?.optJSONObject("stage")
                    if (plan?.optInt("day_of_crop") ?: 0 > 0) Text("Day ${plan!!.optInt("day_of_crop")} of the crop", fontWeight = FontWeight.Bold)
                    st?.let {
                        Text("${it.s("name")} · ${it.optInt("days_left")} days left in this stage")
                        Spacer(Modifier.height(4.dp))
                        LinearProgressIndicator(progress = { it.optInt("progress_pct") / 100f }, modifier = Modifier.fillMaxWidth())
                        if (it.s("tip").isNotEmpty()) Text("💡 ${it.s("tip")}", fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp))
                    }
                    plan?.optJSONObject("harvest")?.let { hv -> harvestLine(hv)?.let { Text("🧺 $it", modifier = Modifier.padding(top = 6.dp)) } }
                }
                Panel(t("Details")) {
                    Field(t("Planted"), p.s("planted_on"))
                    treesIn(p)?.let { Field(t("Trees"), it.toString()) }
                    Field(t("Growing"), if (p.s("method") == "organic") "Organic" else p.s("method"))
                    Field(t("Watering by"), p.s("irrigation"))
                    if (p.optInt("emitters") > 0) Field(t("Drippers"), "${p.optInt("emitters")} × ${fmtQty(p.optDouble("emitter_lph"))} L/h")
                    Field(t("Soil"), p.s("soil"))
                }
            }
        }
    }
    val unit = m.landInfo?.optString("area_unit")?.ifEmpty { null } ?: "m2"
    val room = landLeft(m.landInfo)?.let { it + p.optDouble("area_m2") } // what this plot could grow to
    fun m2Of(v: String) = v.replace(',', '.').toDoubleOrNull()?.takeIf { it > 0 }?.times(unitM2(unit))
    if (edit) EditDialog(t("Edit") + " · " + p.s("name").ifEmpty { p.s("code") }, listOf(
        EditField("name", "Your own name for it", plotOwn(p), picks = "plot_name"),
        EditField("area_m2", t("Area (%s)").format(t(unitName(unit))), areaInput(p.optDouble("area_m2"), unit), number = true, picks = "area"),
        EditField("variety", "Variety", p.s("variety"), picks = "variety"),
        EditField("emitters", "Number of drippers", if (p.optInt("emitters") > 0) p.optInt("emitters").toString() else "", number = true, picks = "drippers"),
        EditField("notes", "Notes", p.s("notes"), lines = 3),
    ), { edit = false }, problem = { k, v ->
        val m2 = if (k == "area_m2") m2Of(v) else null
        when {
            k != "area_m2" -> null
            m2 == null -> t("Enter an area more than zero.")
            room != null && m2 > room * 1.0001 -> (if (landFull(m.landInfo)) t("Total land area is exhausted") + ". " else "") + t("This plot can be at most %s.").format(m.area(room))
            else -> null
        }
    }) { changed ->
        val whole = JSONObject(p.toString())
        listOf("icon", "category", "crops", "share_m2").forEach { whole.remove(it) }
        changed.keys().forEach { k -> whole.put(k, when (k) { "emitters" -> changed.optString(k).toIntOrNull() ?: 0; "area_m2" -> m2Of(changed.optString(k)); else -> changed.get(k) }) }
        m.savePlot(p.getString("id"), whole)
    }
    if (work.isNotEmpty()) PlotWorkForm(m, work) { work = "" }
}

private fun plotLogLine(l: JSONObject, currency: String): String {
    val d = l.optJSONObject("data") ?: JSONObject()
    val kg = d.optDouble("qty_kg", d.optDouble("kg", 0.0))
    fun line(name: String, vararg more: String) = name + more.filter { it.isNotEmpty() }.joinToString(", ").let { if (it.isEmpty()) "" else ": $it" }
    val cost = if (d.optLong("cost_minor") > 0) money(d.optLong("cost_minor"), currency) else ""
    val used = arrayOf(d.optString("product").ifEmpty { d.optString("name") }, if (kg > 0) "${fmtQty(kg)} kg" else "")
    return when (l.s("type")) {
        "watering" -> "💧 " + line(t("Watered"), if (d.optDouble("litres", 0.0) > 0) "${"%,.0f".format(d.optDouble("litres"))} L" else "")
        "harvest" -> "🧺 " + t("Harvest") + harvestText(d).let { if (it.isEmpty()) "" else " $it" } + if (d.optLong("price_minor") > 0) " · ${money(d.optLong("price_minor"), currency)}" else ""
        "labour" -> "👷 " + line(t(d.optString("work").ifEmpty { "Labour" }), d.optInt("people").let { if (it > 0) t(if (it == 1) "%d person" else "%d people").format(it) else "" }, cost)
        "fertilizer" -> "🧪 " + line(t("Fertilizer"), *used)
        "spray" -> "🫧 " + line(t("Spraying"), *used)
        "pruning" -> "✂️ " + t("Pruning"); "ploughing" -> "🚜 " + line(t("Ploughing"), cost); "weeding" -> "🌿 " + t("Weeding"); "sowing" -> "🌱 " + t("Sowing")
        "trees" -> treeLine(l)
        else -> "📝 " + t("Note")
    }
}

// ---------------------------------------------------------------- edit dialog

/** A saved entry in a card: a tap opens all of it, a long press opens it to be changed or deleted. */
@Composable
internal fun LogRow(m: AppModel, kind: String, l: JSONObject, title: String, costs: List<JSONObject> = emptyList(), content: @Composable () -> Unit) {
    val can = l.isNull("voided_at") && l.s("type") != "split"
    val change = { Ui.sheet = { close -> CorrectSheet(m, kind, l, title, close) } }
    val notes = l.s("notes").ifEmpty { (l.optJSONObject("data") ?: JSONObject()).let { d -> d.optString("notes").ifEmpty { d.optString("note") } } }
    val open = { Ui.sheet = { close -> EntrySheet(m, title, entryLines(kind, l, m.farm?.currency ?: "INR"), notes, l.s("created_by_name"), close, costs, if (can) change else null) } }
    Panel { Column(Modifier.fillMaxWidth().entryRow(m, open, if (can) change else null)) { content() } }
}

/** One field of the edit dialog; choices show as buttons instead of a text box. */
data class EditField(val key: String, val label: String, val value: String, val choices: List<String> = emptyList(), val lines: Int = 1, val number: Boolean = false, val date: Boolean = false, val picks: String = "")

/** Edits some fields and saves only the ones that changed. */
@Composable
fun EditDialog(title: String, fields: List<EditField>, dismiss: () -> Unit, problem: (String, String) -> String? = { _, _ -> null }, save: (JSONObject) -> Unit) {
    val values = remember { fields.associate { it.key to mutableStateOf(it.value) } }
    val wrong = fields.associate { f -> f.key to values.getValue(f.key).value.trim().let { v -> if (v == f.value) null else problem(f.key, v) } }
    FormSheet(
        onDismissRequest = dismiss,
        title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                fields.forEach { f ->
                    val v = values.getValue(f.key)
                    if (f.date) DateField(t(f.label), v.value, { v.value = it }, optional = true)
                    else if (f.choices.isNotEmpty()) {
                        Text(t(f.label), fontSize = 13.sp, color = Muted)
                        ChipRow {
                            f.choices.forEach { c -> PickChip(selected = v.value == c, onClick = { v.value = c }, label = { ChipText(t(c.replace('_', ' '))) }) }
                        }
                    } else {
                        InputField(v.value, { v.value = it }, label = { Text(t(f.label)) }, singleLine = f.lines == 1, minLines = f.lines, isError = wrong[f.key] != null,
                            supportingText = wrong[f.key]?.let { w -> { Text(w) } },
                            keyboardOptions = KeyboardOptions(keyboardType = if (f.number) KeyboardType.Decimal else KeyboardType.Text), modifier = Modifier.fillMaxWidth(), picks = f.picks)
                    }
                }
            }
        },
        confirmButton = {
            PopButton({
                val changed = JSONObject()
                fields.forEach { f -> val v = values.getValue(f.key).value.trim(); if (v != f.value) changed.put(f.key, v) }
                if (changed.length() > 0) save(changed)
                dismiss()
            }, enabled = wrong.values.all { it == null }) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(dismiss) { ButtonText(t("Cancel")) } },
    )
}

// ---------------------------------------------------------------- leaving the farm, and past animals

private val exitTypes = setOf("sale", "death", "slaughter", "given_away", "removed", "close", "harvest", "cull")

/** On a past animal's or batch's page: when and why it left, and (if removed) a way to put it back. */
@Composable
private fun PastBanner(m: AppModel, status: String, events: List<JSONObject>, label: String) {
    val exit = events.filter { it.s("type") in exitTypes }.maxByOrNull { it.s("date") + it.s("created_at") }
    Panel("🗂️ " + t("No longer on the farm")) {
        val why = listOfNotNull(t(status.replace('_', ' ')), exit?.let { t("on %s").format(shortDay(it.s("date"))) }).joinToString(" ")
        Text(why, fontWeight = FontWeight.Bold)
        exit?.optJSONObject("data")?.let { d ->
            listOf(d.optString("reason"), d.optString("cause")).filter { it.isNotBlank() }.forEach { Text(it, fontSize = 14.sp) }
            if (d.optString("buyer").isNotBlank()) BuyerContact(d.optString("buyer"), d.optString("buyer_phone"), d.optString("buyer_email"))
        }
        Text(t("Its history stays here: breeding, vaccinations, treatments, money and photos, for a buyer or your own records."), fontSize = 12.sp, color = Muted)
        if (status == "removed" && exit?.s("type") == "removed" && m.farm?.role != "worker") {
            Spacer(Modifier.height(6.dp))
            GhostButton({ m.restore(exit.s("id"), label) }) { ButtonText("↩️ " + t("Put back on the farm")) }
        }
    }
}

/** Takes an animal or batch off the lists; it moves to Past animals with all its history. */
@Composable
private fun RemoveButton(m: AppModel, type: String, id: String, label: String) {
    if (m.farm?.role == "worker") return
    var open by remember { mutableStateOf(false) }
    TextButton({ open = true }) { ButtonText("🗂️ " + t("Remove from the list"), color = Warn) }
    if (!open) return
    val reasons = listOf("Entered by mistake", "Lost or missing", "Moved to another farm", "Other")
    var reason by remember { mutableStateOf(reasons.first()) }
    var note by remember { mutableStateOf("") }
    FormSheet(
        onDismissRequest = { open = false },
        title = { Text("🗂️ " + t("Remove %s from the list?").format(label)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(t("It moves to 🗂️ Past animals on the Animals tab. Nothing is deleted: its history stays, and you can put it back."), fontSize = 14.sp)
                Text(t("If it was sold or died, record that with + instead, so the sale or death is in its history."), fontSize = 13.sp, color = Muted)
                ChipRow {
                    reasons.forEach { r -> PickChip(selected = reason == r, onClick = { reason = r }, label = { ChipText(t(r)) }) }
                }
                InputField(note, { note = it.take(200) }, label = { Text(t("Note (optional)")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                m.remove(type, id, listOf(t(reason), note.trim()).filter { it.isNotEmpty() }.joinToString(": "), label)
                open = false
            }) { ButtonText(t("Remove")) }
        },
        dismissButton = { TextButton({ open = false }) { ButtonText(t("Cancel")) } },
    )
}

/** A buyer's name with buttons to call or email them (the phone's own dialler and mail app). */
@Composable
internal fun BuyerContact(name: String, phone: String, email: String) {
    val ctx = LocalContext.current
    Text(t("Buyer") + ": " + name, fontSize = 14.sp, fontWeight = FontWeight.Bold)
    if (phone.isNotBlank()) Text("📞 " + phone, fontSize = 14.sp)
    if (email.isNotBlank()) Text("✉️ " + email, fontSize = 14.sp)
    if (phone.isNotBlank() || email.isNotBlank()) ButtonRow {
        if (phone.isNotBlank()) GhostButton({
            runCatching { ctx.startActivity(Intent(Intent.ACTION_DIAL, Uri.parse("tel:" + phone.filter { it.isDigit() || it == '+' }))) }
        }) { ButtonText("📞 " + t("Call")) }
        if (email.isNotBlank()) GhostButton({
            runCatching { ctx.startActivity(Intent(Intent.ACTION_SENDTO, Uri.parse("mailto:" + email))) }
        }) { ButtonText("✉️ " + t("Email")) }
    }
}
