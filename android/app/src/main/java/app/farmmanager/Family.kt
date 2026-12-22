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
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONArray
import org.json.JSONObject

// Families: who bred whom. A flock keeps its rooster and hens (or the flock it was bred from), birds picked out of a
// flock keep that flock's parents, and every possible mate is checked against the family tree.

/** Hen, rooster, drake… or female and male for animals with no word of their own. */
fun sexWord(species: String, sex: String): String = when (species to sex) {
    "chicken" to "female" -> t("Hen"); "chicken" to "male" -> t("Rooster")
    "duck" to "female" -> t("Duck (female)"); "duck" to "male" -> t("Drake")
    else -> t(sex)
}

/** A flock's or litter's parents as they are being chosen. */
data class Parents(val sire: String? = null, val dams: List<String> = emptyList(), val flock: String? = null, val note: String = "") {
    fun put(b: JSONObject): JSONObject = b.put("sire_id", sire ?: "").put("dam_ids", JSONArray(dams)).put("parent_batch_id", flock ?: "").put("sire_note", note.trim())
    val any get() = sire != null || dams.isNotEmpty() || flock != null || note.isNotBlank()

    companion object {
        fun of(b: JSONObject) = Parents(b.s("sire_id").ifEmpty { null }, b.optJSONArray("dam_ids").list { getString(it) }, b.s("parent_batch_id").ifEmpty { null }, b.s("sire_note"))
    }
}

/** Chooses the father, the mothers, or the flock it was bred from, and warns when they are related. */
@Composable
fun ParentsFields(m: AppModel, q: QuickData, species: String, self: String?, p: Parents, change: (Parents) -> Unit) {
    val here = q.animals.filter { it.s("species_id") == species && (it.s("status") !in gone || it.s("id") == p.sire || it.s("id") in p.dams) }
    val males = here.filter { it.s("sex") == "male" }
    val females = here.filter { it.s("sex") == "female" }
    val flocks = q.batches.filter { it.s("species_id") == species && it.s("id") != self }
    if (males.isEmpty() && females.isEmpty()) Text(t("No breeding birds or animals with their own ID yet. Add one with + , or pick one from a flock's Family page."), fontSize = 12.sp, color = Muted)
    if (males.isNotEmpty()) {
        Text(t("Father") + " · " + sexWord(species, "male"), fontSize = 13.sp, color = Muted)
        Picker(males.map { it.getString("id") to animalLabel(it) }, p.sire) { change(p.copy(sire = if (p.sire == it) null else it)) }
    }
    InputField(p.note, { change(p.copy(note = it.take(120))) }, label = { Text(t("Or: a male from elsewhere (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
    if (females.isNotEmpty()) {
        Text(t("Mothers (choose all that laid or gave birth)") + " · " + sexWord(species, "female"), fontSize = 13.sp, color = Muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            females.take(60).forEach { a ->
                val id = a.getString("id")
                PickChip(id in p.dams, { change(p.copy(dams = if (id in p.dams) p.dams - id else p.dams + id)) }, label = { ChipText(animalLabel(a)) })
            }
        }
    }
    if (flocks.isNotEmpty()) {
        Text(t("Or bred from this whole flock"), fontSize = 13.sp, color = Muted)
        Picker(flocks.map { it.getString("id") to batchLabel(it) }, p.flock) { change(p.copy(flock = if (p.flock == it) null else it)) }
    }
    var warn by remember { mutableStateOf("") }
    LaunchedEffect(p.sire, p.dams, p.flock) {
        val sire = p.sire
        warn = if (sire == null) "" else (p.dams + listOfNotNull(p.flock)).firstNotNullOfOrNull { d -> m.relation(d, sire).ifEmpty { null } } ?: ""
    }
    if (warn.isNotEmpty()) Text("⚠️ " + t("These parents are related: %s. Their young may be weak; choose another male if you can.").format(t(warn)), fontSize = 13.sp, color = Warn)
}

/** The Family section of a flock's or an animal's page. */
fun LazyListScope.familySection(m: AppModel, type: String, r: JSONObject, family: JSONObject?) {
    val sp = r.s("species_id")
    fun kin(key: String) = family?.optJSONArray(key).list { getJSONObject(it) }
    val flock = type == "batch"
    item {
        Panel(t("Parents")) {
            family?.s("warning")?.ifEmpty { null }?.let { Text("⚠️ " + t("Its parents are related: %s.").format(t(it)), color = Warn, fontSize = 14.sp) }
            val origin = family?.optJSONObject("origin")
            var known = false
            if (r.s("sire_id").isNotEmpty()) { known = true; LinkRow(t("Father"), r.s("sire_tag")) { m.open(Page.Animal(r.s("sire_id"))) } }
            else if (r.s("sire_note").isNotEmpty()) { known = true; Field(t("Father"), r.s("sire_note")) }
            if (flock) {
                val dams = r.optJSONArray("dam_ids").list { getString(it) }
                val tags = r.s("dam_tags").split(", ")
                dams.forEachIndexed { i, id -> known = true; LinkRow(t("Mother"), tags.getOrElse(i) { "?" }) { m.open(Page.Animal(id)) } }
                if (r.s("parent_batch_id").isNotEmpty()) { known = true; LinkRow(t("Bred from flock"), r.s("parent_batch_tag")) { m.open(Page.Batch(r.s("parent_batch_id"))) } }
            } else if (r.s("dam_id").isNotEmpty()) { known = true; LinkRow(t("Mother"), r.s("dam_tag")) { m.open(Page.Animal(r.s("dam_id"))) } }
            origin?.let { o -> known = true; LinkRow(t("Came out of flock"), kinLabel(o)) { openKin(m, o) } }
            if (!known) Text(t("Not recorded yet. With its parents known, the app can warn you about inbreeding."), fontSize = 14.sp, color = Muted)
            if (canSetUp(m)) { Spacer(Modifier.height(8.dp)); GhostButton({ Ui.sheet = { close -> ParentsForm(m, type, r, close) } }) { ButtonText("👪 " + t("Set the parents")) } }
        }
    }
    item {
        val bred = kin("flocks")
        Panel(t("Bred from it") + " (${bred.size})") {
            if (bred.isEmpty()) Text(t(if (flock) "No flocks bred from this one yet. Choose it as the parent when you add the next flock." else "No flocks bred from it yet."), fontSize = 14.sp, color = Muted)
            bred.forEach { KinRow(m, it, sp) }
        }
    }
    if (flock) item {
        val breeders = kin("breeders")
        Panel(t("Breeders picked from it") + " (${breeders.size})") {
            Text(t("A bird you keep for breeding gets its own ID and leaves the flock's count. Its family comes with it."), fontSize = 13.sp, color = Muted)
            breeders.forEach { KinRow(m, it, sp) }
            if (r.s("status") == "active" && r.optInt("live_count") > 0) { Spacer(Modifier.height(8.dp)); GhostButton({ Ui.sheet = { close -> PickBreeder(m, r, close) } }) { ButtonText("🏅 " + t("Pick a breeder")) } }
        }
    }
    item {
        val mates = kin("mates")
        Panel(t("Possible mates") + " (${mates.size})") {
            if (mates.isEmpty()) Text(t(if (flock) "No breeding males with their own ID here yet." else "No possible mates here yet."), fontSize = 14.sp, color = Muted)
            else Text(t("Unrelated ones first. Avoid the ones marked in red."), fontSize = 13.sp, color = Muted)
            mates.forEach { KinRow(m, it, sp, checked = true) }
        }
    }
}

private fun kinLabel(k: JSONObject) = listOf(k.s("tag"), k.s("name")).filter { it.isNotEmpty() }.joinToString(" · ")
private fun openKin(m: AppModel, k: JSONObject) = m.open(if (k.s("type") == "batch") Page.Batch(k.s("id")) else Page.Animal(k.s("id")))

@Composable
private fun KinRow(m: AppModel, k: JSONObject, species: String, checked: Boolean = false) {
    Row(Modifier.fillMaxWidth().clickable { openKin(m, k) }.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(if (k.s("type") == "batch") "👥" else speciesIcon(species), fontSize = 22.sp)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(kinLabel(k), fontWeight = FontWeight.Bold)
            val about = listOf(if (k.s("type") == "batch") t("%d alive").format(k.optInt("count")) else sexWord(species, k.s("sex")), if (k.s("status") in gone || k.s("status") == "closed") t(k.s("status").replace('_', ' ')) else "")
            Text(about.filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
            if (checked) k.s("relation").let { rel -> Text(if (rel.isEmpty()) "✅ " + t("Not related") else "⛔ " + t(rel), fontSize = 13.sp, color = if (rel.isEmpty()) Good else Bad) }
        }
        Chevron()
    }
}

/** Sets or corrects the parents of a flock or an animal. */
@Composable
private fun ParentsForm(m: AppModel, type: String, r: JSONObject, close: () -> Unit) {
    LaunchedEffect(Unit) { m.loadQuick() }
    val flock = type == "batch"
    var p by remember { mutableStateOf(if (flock) Parents.of(r) else Parents(r.s("sire_id").ifEmpty { null }, listOfNotNull(r.s("dam_id").ifEmpty { null }), null, r.s("sire_note"))) }
    val q = m.quick
    FormSheet(
        onDismissRequest = close,
        title = { Text("👪 " + t("Parents of %s").format(r.s("tag"))) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (q == null) Text(t("Loading…"))
                else if (flock) ParentsFields(m, q, r.s("species_id"), r.s("id"), p) { p = it }
                // An animal has one mother and no parent flock.
                else ParentsFields(m, q.copy(animals = q.animals.filter { it.s("id") != r.s("id") }, batches = emptyList()), r.s("species_id"), null, p) { p = it.copy(dams = it.dams.takeLast(1)) }
            }
        },
        confirmButton = {
            PopButton({
                if (flock) m.saveBatch(r.getString("id"), p.put(JSONObject()))
                else m.saveAnimal(r.getString("id"), JSONObject().put("sire_id", p.sire ?: "").put("dam_id", p.dams.firstOrNull() ?: "").put("sire_note", p.note.trim()))
                close()
            }, enabled = q != null) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Takes one bird or young out of a flock as a breeder with its own ID. */
@Composable
private fun PickBreeder(m: AppModel, b: JSONObject, close: () -> Unit) {
    val sp = b.s("species_id")
    var sex by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(java.time.LocalDate.now().toString()) }
    FormSheet(
        onDismissRequest = close,
        title = { Text("🏅 " + t("Pick a breeder")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("male", "female").forEach { s -> PickChip(sex == s, { sex = s }, label = { ChipText(sexWord(sp, s)) }) }
                }
                InputField(name, { name = it.take(60) }, label = { Text(t("Name or ring number (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                DateField(t("Picked on"), date, { date = it })
                Text(t("Birds from the same flock count as related, so pair it with one from another family."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                m.recordEvent("promote", "batch", b.getString("id"), JSONObject().put("sex", sex).put("nickname", name.trim()), "🏅 " + t("Breeder picked from %s").format(b.s("tag")), date)
                close()
            }, enabled = sex.isNotEmpty()) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
