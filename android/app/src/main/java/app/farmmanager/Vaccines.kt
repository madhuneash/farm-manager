package app.farmmanager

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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Switch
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
import java.time.LocalDate
import org.json.JSONArray
import org.json.JSONObject

// Vaccines: each animal's and flock's own chart (what was given, what is due), and the farm's list of vaccines,
// where a manager adds one, changes one, or switches one off.

/** A number of days as a farmer says it: "42 days (6 weeks)", "365 days (1 year)". */
fun ageWords(days: Int): String {
    val more = when {
        days >= 730 && days % 365 == 0 -> t("%d years").format(days / 365)
        days == 365 -> t("1 year")
        days >= 60 && days % 30 == 0 -> t("%d months").format(days / 30)
        days >= 14 && days % 7 == 0 -> t("%d weeks").format(days / 7)
        else -> ""
    }
    return t("%d days").format(days) + if (more.isEmpty()) "" else " ($more)"
}

private val dosesInOrder = listOf("overdue", "due", "soon", "upcoming", "not_recorded", "done", "too_old")

@Composable
private fun doseLook(d: JSONObject): Pair<String, Color> = when (d.s("status")) {
    "overdue" -> "🔴 " + t("Overdue since %s").format(dayText(d.s("due"))) to Bad
    "due" -> "🟠 " + t("Due %s").format(dayText(d.s("due"))) to Warn
    "soon", "upcoming" -> "🗓️ " + t("Due %s").format(dayText(d.s("due"))) to Muted
    "done" -> "✅ " + t("All doses given") to Good
    "too_old" -> "➖ " + t("Past the age for it") to Muted
    else -> "❔ " + t("No record: was it given before it came?") to Muted
}

/** The Vaccines section of an animal's or flock's page. */
fun LazyListScope.vaccineSection(m: AppModel, type: String, r: JSONObject) {
    val plan = m.vaccines
    val chart = plan?.optJSONArray("subjects").list { getJSONObject(it) }.firstOrNull { it.s("subject_type") == type && it.s("subject_id") == r.s("id") }
    val doses = chart?.optJSONArray("doses").list { getJSONObject(it) }.sortedBy { dosesInOrder.indexOf(it.s("status")) }
    item {
        Panel(t("Vaccine chart")) {
            when {
                plan == null -> Text(t("Loading…"), color = Muted)
                r.s("status") in gone || r.s("status") == "closed" -> Text(t("No longer on the farm. Its vaccinations are in the Health section."), color = Muted)
                doses.isNotEmpty() -> {
                    Text(t("Age %s").format(ageWords(chart!!.optInt("age_days"))), fontWeight = FontWeight.Bold)
                    if (chart.optBoolean("born_assumed")) Text(t("Counted from the day it started: add the hatch date with Edit if you know it."), fontSize = 13.sp, color = Muted)
                }
                type == "animal" && r.s("dob").isEmpty() -> Text(t("Add its date of birth with Edit, even a rough one, and its chart appears here."), color = Muted)
                else -> Text(t("No vaccines are set for this kind of animal. Add them to the farm's vaccine list."), color = Muted)
            }
            Spacer(Modifier.height(8.dp))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                if (doses.isNotEmpty()) PopButton({ Ui.sheet = { close -> GiveSheet(m, "$type|${r.s("id")}", r.s("tag"), doses, null, close) } }) { ButtonText("💉 " + t("Record a vaccination"), "💉 " + t("Record")) }
                GhostButton({ m.open(Page.Vaccines(r.s("species_id"), "$type|${r.s("id")}", r.s("tag"))) }) {
                    ButtonText("📋 " + t(if (type == "batch") "This batch's schedule" else "This animal's schedule"), "📋 " + t("Vaccine list"))
                }
            }
        }
    }
    items(doses) { d -> DoseCard(m, "$type|${r.s("id")}", r.s("tag"), doses, d) }
}

@Composable
private fun DoseCard(m: AppModel, subject: String, tag: String, doses: List<JSONObject>, d: JSONObject) {
    var open by remember { mutableStateOf(false) }
    val (status, color) = doseLook(d)
    Panel {
        Column(Modifier.fillMaxWidth().clickable { open = !open }) {
            Text(d.s("name"), fontWeight = FontWeight.Bold)
            if (d.s("disease") != d.s("name")) Text(d.s("disease"), fontSize = 13.sp, color = Muted)
            Text(status + if (d.s("status") in setOf("overdue", "due", "soon", "upcoming") && d.s("dose").isNotEmpty()) " · " + t(d.s("dose")) else "", fontSize = 14.sp, color = color)
            val given = d.optJSONArray("given").list { getString(it) }
            if (given.isNotEmpty()) Text(t("Given on %s").format(given.joinToString(", ") { dayText(it) }), fontSize = 13.sp)
            if (open) listOf(d.s("controls"), d.s("note")).filter { it.isNotEmpty() }.forEach { Text(it, fontSize = 13.sp, color = Muted) }
            if (open && !d.optBoolean("verified")) Text(t("Check the dates with your vet before relying on them."), fontSize = 12.sp, color = Muted)
        }
        if (d.s("status") in setOf("overdue", "due", "soon", "not_recorded")) {
            Spacer(Modifier.height(8.dp))
            GhostButton({ Ui.sheet = { close -> GiveSheet(m, subject, tag, doses, d.s("vaccine_id"), close) } }) { ButtonText("💉 " + t("Given")) }
        }
    }
}

/** Records a dose on the day it was given. */
@Composable
private fun GiveSheet(m: AppModel, subject: String, tag: String, doses: List<JSONObject>, vaccine: String?, close: () -> Unit) {
    var id by remember { mutableStateOf(vaccine) }
    var date by remember { mutableStateOf(LocalDate.now().toString()) }
    var notes by remember { mutableStateOf("") }
    FormSheet(
        onDismissRequest = close,
        title = { Text("💉 " + t("Vaccination of %s").format(tag)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (vaccine == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    doses.forEach { d -> PickChip(id == d.s("vaccine_id"), { id = d.s("vaccine_id") }, label = { ChipText(d.s("name")) }) }
                } else Text(doses.first { it.s("vaccine_id") == vaccine }.s("name"), fontWeight = FontWeight.Bold)
                DateField(t("Given on"), date, { date = it })
                InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes, such as the brand or batch number")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = { PopButton({ m.giveVaccine(id!!, date, notes, listOf(subject)); close() }, enabled = id != null) { ButtonText(t("Save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** What is due, then the vaccines: the whole farm's by kind of animal, or only one kind's when opened from that kind; from an animal or batch, its own schedule. */
@Composable
fun VaccinesScreen(m: AppModel, page: Page.Vaccines) {
    val plan = m.vaccines ?: return Loading()
    var edit by remember { mutableStateOf<JSONObject?>(null) }
    var kind by remember(page) { mutableStateOf(page.species) }
    val list = plan.optJSONArray("vaccines").list { getJSONObject(it) }
    val kinds = list.flatMap { v -> v.optJSONArray("species").list { getString(it) } }.distinct()
    val own = page.subject
    val due = plan.optJSONArray("subjects").list { getJSONObject(it) }.filter { s ->
        if (page.subject != null) "${s.s("subject_type")}|${s.s("subject_id")}" == page.subject else kind == null || s.s("species_id") == kind
    }.flatMap { s ->
        s.optJSONArray("doses").list { getJSONObject(it) }.filter { it.s("status") in setOf("overdue", "due", "soon") }.map { s to it }
    }.sortedBy { it.second.s("due") }
    LazyColumn(Modifier.fillMaxSize()) {
        // On top, as it narrows both lists below: under the first one, the page would jump when that list gets shorter.
        if (page.species == null) item(key = "kinds") { FlowRow(Modifier.padding(horizontal = 16.dp, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                kinds.forEach { k -> PickChip(kind == k, { kind = if (kind == k) null else k }, label = { ChipText("${speciesIcon(k)} ${t(speciesName(k))}") }) }
            } }
        item {
            Panel("💉 " + t("Due in the next 30 days")) {
                if (due.isEmpty()) Text(t("Nothing is due."), color = Muted)
                due.take(40).forEach { (s, d) ->
                    val (status, color) = doseLook(d)
                    Column(Modifier.fillMaxWidth().clickable { m.open(if (s.s("subject_type") == "batch") Page.Batch(s.s("subject_id")) else Page.Animal(s.s("subject_id"))) }.padding(vertical = 6.dp)) {
                        Text("${speciesIcon(s.s("species_id"))} ${s.s("tag")} · ${d.s("name")}", fontWeight = FontWeight.SemiBold)
                        Text(status, fontSize = 13.sp, color = color)
                    }
                }
                val missing = plan.optJSONArray("no_birth_date").list { getString(it) }.filter { tag -> kind == null || m.quick?.animals.orEmpty().any { it.s("tag") == tag && it.s("species_id") == kind && (page.subject == null || "animal|${it.s("id")}" == page.subject) } }
                if (missing.isNotEmpty()) Text(t("No date of birth, so no chart: %s").format(missing.take(8).joinToString(", ")), fontSize = 13.sp, color = Muted)
            }
            SectionHead(if (own != null) t("Schedule of %s").format(page.label) else page.species?.let { "${speciesIcon(it)} " + t("Vaccines for %s").format(t(speciesName(it))) } ?: t("The farm's vaccines"))
            if (canSetUp(m)) Column(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
                if (own != null) Text(onlyHere(own), fontSize = 13.sp, color = Muted, modifier = Modifier.padding(bottom = 8.dp))
                PopButton({ edit = JSONObject() }) { ButtonText("＋ " + t("Add a vaccine")) }
                Text(t("Hold a vaccine to change it."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
            }
        }
        val shown = vaccineList(plan, kind, own)
        if (shown.isEmpty()) item { Panel { Text(t("No vaccines for this animal yet."), color = Muted) } }
        items(shown, key = { it.s("id") }) { v ->
            Panel {
                Row(Modifier.fillMaxWidth().correctable(m) { edit = v }, verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text((page.species?.let { speciesIcon(it) } ?: v.optJSONArray("species").list { getString(it) }.joinToString("") { speciesIcon(it) }) + " " + v.s("name"), fontWeight = FontWeight.Bold)
                        if (v.s("disease") != v.s("name")) Text(v.s("disease"), fontSize = 13.sp, color = Muted)
                        Text(scheduleLine(v), fontSize = 13.sp)
                        val mark = if (v.s("own").isNotEmpty()) t(when {
                            own?.startsWith("batch|") == true -> if (v.s("own") == "only") "Only in this batch" else "Changed for this batch"
                            else -> if (v.s("own") == "only") "Only for this animal" else "Changed for this animal"
                        }) else if (v.optBoolean("custom")) t("Added by you") else if (v.optBoolean("edited")) t("Changed by you") else ""
                        if (mark.isNotEmpty()) Text(mark, fontSize = 12.sp, color = Muted)
                    }
                    if (canSetUp(m)) Switch(v.optBoolean("enabled"), { m.switchVaccine(v.s("id"), it, own) })
                }
            }
        }
        item { Spacer(Modifier.height(90.dp)) }
    }
    // From one kind's page, a new vaccine is for that kind.
    edit?.let { v -> VaccineForm(m, v, page.species?.let { listOf(it) } ?: m.quick?.species.orEmpty().filter { it.optBoolean("enabled") && !it.s("category").startsWith("fish") }.map { it.s("id") }.ifEmpty { kinds }, kind, own) { edit = null } }
}

/** "First at 42 days (6 weeks) · booster after 28 days · then every 180 days (6 months)" */
fun scheduleLine(v: JSONObject): String = listOfNotNull(
    t("First at %s").format(ageWords(v.optInt("first_age_days"))),
    v.optInt("booster_after_days").takeIf { it > 0 }?.let { t("booster after %s").format(ageWords(it)) },
    v.optInt("repeat_days").takeIf { it > 0 }?.let { t("then every %s").format(ageWords(it)) } ?: t("no repeat"),
    v.s("sex").ifEmpty { null }?.let { t("only %s").format(t(it)) },
).joinToString(" · ")

@Composable
private fun onlyHere(own: String) = t(if (own.startsWith("batch|")) "What you change here counts only for this batch. The others keep their own." else "What you change here counts only for this animal. The others keep their own.")

/** Adds a vaccine, or changes, removes or resets one. */
@Composable
private fun VaccineForm(m: AppModel, v: JSONObject, kinds: List<String>, preset: String?, own: String?, close: () -> Unit) {
    val id = v.s("id").ifEmpty { null }
    fun days(k: String) = v.optInt(k).takeIf { it > 0 }?.toString() ?: ""
    var name by remember { mutableStateOf(v.s("name")) }
    var disease by remember { mutableStateOf(v.s("disease")) }
    var species by remember { mutableStateOf(v.optJSONArray("species").list { getString(it) }.ifEmpty { listOfNotNull(preset) }) }
    var sex by remember { mutableStateOf(v.s("sex")) }
    var first by remember { mutableStateOf(days("first_age_days")) }
    var booster by remember { mutableStateOf(days("booster_after_days")) }
    var repeat by remember { mutableStateOf(days("repeat_days")) }
    var note by remember { mutableStateOf(v.s("note")) }
    val firstDay = first.toIntOrNull()
    @Composable
    fun dayField(value: String, label: String, set: (String) -> Unit) = InputField(value, { set(it.filter(Char::isDigit).take(4)) }, label = { Text(label) }, singleLine = true,
        supportingText = value.toIntOrNull()?.takeIf { it > 0 }?.let { d -> { Text(ageWords(d)) } }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
    FormSheet(
        onDismissRequest = close,
        title = { Text("💉 " + t(if (id == null) "Add a vaccine" else "Change this vaccine")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(name, { name = it.take(120) }, label = { Text(t("Vaccine name")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                InputField(disease, { disease = it.take(160) }, label = { Text(t("Disease it prevents")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (own != null) Text(onlyHere(own), fontSize = 13.sp, color = Muted)
                else Text(t("Which animals get it"), fontSize = 13.sp, color = Muted)
                if (own == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    (kinds + species).distinct().forEach { k -> PickChip(k in species, { species = if (k in species) species - k else species + k }, label = { ChipText("${speciesIcon(k)} ${t(speciesName(k))}") }) }
                }
                if (own == null && id != null) Text(t("The change counts for every animal chosen here.") + " " + t("Animals and batches where you changed it keep their own."), fontSize = 12.sp, color = Muted)
                if (own?.startsWith("animal|") != true) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("" to t("Both sexes"), "female" to t("Females only"), "male" to t("Males only")).forEach { (k, l) -> PickChip(sex == k, { sex = k }, label = { ChipText(l) }) }
                }
                dayField(first, t("Age at the first dose (days)")) { first = it }
                dayField(booster, t("Booster after (days), empty for none")) { booster = it }
                dayField(repeat, t("Then again every (days), empty for never")) { repeat = it }
                InputField(note, { note = it.take(600) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
                Text(t("Ask your vet for the right ages where you live."), fontSize = 12.sp, color = Muted)
                if (own != null) {
                    if (v.s("own") == "only") TextButton({ m.resetVaccine(id!!, own); close() }) { ButtonText("🗑️ " + t("Remove this vaccine"), color = Bad) }
                    else if (v.s("own") == "changed") TextButton({ m.resetVaccine(id!!, own); close() }) { ButtonText("↩️ " + t("Back to the farm's schedule")) }
                } else if (v.optBoolean("custom")) TextButton({ m.resetVaccine(id!!); close() }) { ButtonText("🗑️ " + t("Remove this vaccine"), color = Bad) }
                else if (v.optBoolean("edited")) TextButton({ m.resetVaccine(id!!); close() }) { ButtonText("↩️ " + t("Back to the official schedule")) }
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("name", name.trim()).put("disease", disease.trim()).put("species", JSONArray(species)).put("sex", sex).put("first_age_days", firstDay)
                    .put("booster_after_days", booster.toIntOrNull() ?: 0).put("repeat_days", repeat.toIntOrNull() ?: 0).put("until_age_days", v.optInt("until_age_days").let { if (it > 0 && it < firstDay!!) 0 else it })
                    .put("controls", v.s("controls")).put("note", note.trim()).put("months", v.optJSONArray("months") ?: JSONArray()).put("sources", v.optJSONArray("sources") ?: JSONArray())
                m.saveVaccine(id, b, own)
                close()
            }, enabled = name.isNotBlank() && disease.isNotBlank() && species.isNotEmpty() && firstDay != null && firstDay in 1..3650) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
