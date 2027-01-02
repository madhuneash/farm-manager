package app.farmmanager

import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ExpandLess
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.time.LocalDate

/*
 * Alerts, kept apart from Today's tasks and split by what they are about: disease news, vaccination, government
 * help, and what the farm's own records say. Each finding is stored once and shows the day it was published.
 */

/** The parts of the alerts, in the engine's words for them. */
enum class AlertPart(val key: String, val icon: String, val label: String, val short: String) {
    Disease("disease", "🦠", "Disease", "Disease"),
    Vaccination("vaccination", "💉", "Vaccination", "Vaccines"),
    Schemes("scheme", "🏛️", "Subsidies and schemes", "Schemes"),
    Care("care", "🚜", "Farm care", "Care"),
}

/** What a reminder from the engine belongs to; an engine without groups is read by its kind. */
fun groupOf(r: JSONObject): String = r.s("group").ifEmpty {
    when (r.s("kind")) { "note" -> "task"; "disease" -> "disease"; "vaccine_due" -> "vaccination"; "benefit" -> "scheme"; else -> "care" }
}

/** The farmer's own tasks (written here, on the laptop, or by their assistant). */
fun ownTasks(d: JSONObject?): List<JSONObject> = d?.optJSONArray("reminders").list { getJSONObject(it) }.filter { groupOf(it) == "task" }

fun inPart(d: JSONObject?, part: AlertPart): List<JSONObject> = d?.optJSONArray("reminders").list { getJSONObject(it) }.filter { groupOf(it) == part.key }

/** A camp is about vaccination; every other kind of help is a scheme. */
fun partOf(benefit: JSONObject): AlertPart = if (benefit.s("kind") in setOf("vaccination_camp", "health_camp")) AlertPart.Vaccination else AlertPart.Schemes

/** "Published 3 Dec 2026", or when it was found where the source gave no date. */
@Composable
fun publishedLine(f: JSONObject): String {
    val day = f.s("reported_on")
    return if (day.isNotEmpty()) t("Published %s").format(dayText(day)) else t("No date given. Found %s").format(dayText(f.s("found_at").take(10)))
}

/** Newest first: by the published day, or the day found where there is none. */
fun newestFirst(list: List<JSONObject>): List<JSONObject> = list.sortedByDescending { it.s("reported_on").ifEmpty { it.s("found_at").take(10) } }

/** Whether a list on Today is folded away; remembered on this phone. */
object Folds {
    private fun prefs(c: Context) = c.getSharedPreferences("folds", Context.MODE_PRIVATE)
    fun open(c: Context, name: String, default: Boolean) = prefs(c).getBoolean(name, default)
    fun set(c: Context, name: String, open: Boolean) = prefs(c).edit().putBoolean(name, open).apply()
}

/** The heading of a list that folds away. */
@Composable
fun FoldHead(title: String, count: Int, open: Boolean, toggle: () -> Unit) {
    val state = if (open) t("Shown") else t("Folded")
    Row(Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = toggle).semantics { stateDescription = state }.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        FitText(title, modifier = Modifier.weight(1f), style = LocalTextStyle.current.copy(fontWeight = FontWeight.Bold), align = Alignment.CenterStart)
        if (count > 0) Text("$count", fontWeight = FontWeight.Bold, color = Muted)
        Spacer(Modifier.width(6.dp))
        Icon(if (open) Icons.Rounded.ExpandLess else Icons.Rounded.ExpandMore, null, tint = Muted)
    }
}

private const val MOST_TASKS = 4 // Home shows the next few; the Reminders page has them all

/** Today's tasks: only what someone asked to be reminded of, and only what is due. */
@Composable
fun TasksPanel(m: AppModel) {
    var adding by remember { mutableStateOf(false) }
    val now = ownTasks(m.dashboard).filter { it.optInt("days_left") <= 0 }
    Panel(t("Today's tasks") + if (now.isEmpty()) "" else " (${now.size})") {
        val urgent = m.dashboard?.optJSONArray("reminders").list { getJSONObject(it) }.count { it.s("level") == "alert" && it.s("group") != "task" }
        if (now.isEmpty()) Text(if (urgent > 0) t("No tasks of yours for today, but look at the alerts.") else t("No tasks for today.") + " 🌤️", color = Muted)
        now.take(MOST_TASKS).forEach { TaskLine(m, it) }
        if (urgent > 0) Text("🔔 " + t("Urgent alerts: %d").format(urgent), color = Warn, fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold,
            modifier = Modifier.fillMaxWidth().clickable { m.open(Page.Alerts(AlertPart.entries.firstOrNull { p -> m.dashboard?.optJSONArray("reminders").list { getJSONObject(it) }.any { it.s("level") == "alert" && it.s("group") == p.key } } ?: AlertPart.Care)) }.padding(vertical = 8.dp))
        ButtonRow(Modifier.padding(top = 8.dp)) {
            GhostButton({ adding = true }) { ButtonText("＋ " + t("Add a task"), "＋ " + t("Add")) }
            GhostButton({ m.open(Page.Reminders()) }) { ButtonText(t("All reminders") + if (m.openNotes > 0) " (${m.openNotes})" else "") }
        }
    }
    if (adding) NoteForm(m, NoteSubject("farm", "", t("The farm")), null, closing(m) { adding = false })
}

@Composable
private fun TaskLine(m: AppModel, r: JSONObject) {
    val late = r.optInt("days_left") < 0
    Row(Modifier.fillMaxWidth().clickable { m.open(taskPage(r) ?: Page.Reminders(r.s("note_id"))) }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(r.s("title"), fontWeight = FontWeight.SemiBold)
            Text(listOf(whenDue(r.optInt("days_left")), r.s("time")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = if (late) Bad else Muted)
        }
        if (r.s("note_id").isNotEmpty()) {
            Spacer(Modifier.width(8.dp))
            GhostButton({ m.noteDone(JSONObject().put("id", r.s("note_id")).put("title", r.s("title")).put("due_time", r.s("time"))) }) { ButtonText("✔ " + t("Done")) }
        }
    }
}

/** The way into the alerts, at the top of the bell: one line for each part, with how many there are. */
@Composable
fun AlertsPanel(m: AppModel, close: () -> Unit) = Panel(t("Alerts")) {
    AlertPart.entries.forEach { p ->
        val n = inPart(m.dashboard, p).size
        Row(Modifier.fillMaxWidth().clickable(role = Role.Button) { close(); m.open(Page.Alerts(p)) }.padding(vertical = 11.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(p.icon, fontSize = 20.sp)
            Spacer(Modifier.width(10.dp))
            FitText(t(p.label), t(p.short), modifier = Modifier.weight(1f), align = Alignment.CenterStart)
            Text(if (n == 0) t("None") else "$n", fontWeight = if (n == 0) FontWeight.Normal else FontWeight.Bold, color = if (n == 0) Muted else Palette.Text)
            Chevron()
        }
    }
}

/** The alerts, one part at a time. */
@Composable
fun AlertsScreen(m: AppModel, first: AlertPart, tapped: String = "") {
    val d = m.detail ?: return Loading()
    var part by rememberSaveable { mutableStateOf(first) }
    val news = d.optJSONArray("alerts").list { getJSONObject(it) }.filter { it.s("key") !in Ui.hidden }
    val help = d.optJSONArray("benefits").list { getJSONObject(it) }.filter { it.s("key") !in Ui.hidden }
    val due = inPart(m.dashboard, AlertPart.Vaccination).filter { it.s("kind") == "vaccine_due" }
    val care = inPart(m.dashboard, AlertPart.Care)
    fun count(p: AlertPart) = when (p) {
        AlertPart.Disease -> news.size
        AlertPart.Vaccination -> due.size + help.count { partOf(it) == p }
        AlertPart.Schemes -> help.count { partOf(it) == p }
        AlertPart.Care -> care.size
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 90.dp)) {
        item {
            val parts = AlertPart.entries.map { Part(it.name, it.short, emptyList<JSONObject>(), count(it)) }
            PartTabs("alerts", parts, parts.first { it.id == part.name }) { part = AlertPart.valueOf(it) }
        }
        when (part) {
            AlertPart.Disease -> {
                if (news.isEmpty()) item { Empty(t("No disease reported near your farm."), "🦠") }
                items(newestFirst(news).sortedBy { it.s("key") != tapped }, key = { it.s("key") }) { a -> NewsCard(m, a, a.s("key") == tapped) }
            }
            AlertPart.Vaccination -> {
                val camps = newestFirst(help.filter { partOf(it) == part })
                if (due.isEmpty() && camps.isEmpty()) item { Empty(t("No vaccines due and no camps announced."), "💉") }
                items(camps.filter { it.s("key") == tapped }, key = { it.s("key") }) { b -> HelpCard(m, b, true) }
                if (due.isNotEmpty()) item {
                    Panel(t("Due for your animals")) {
                        due.forEach { r -> CareLine(m, r) }
                        Spacer(Modifier.height(6.dp))
                        GhostButton({ m.open(Page.Vaccines()) }) { ButtonText("📋 " + t("Vaccine list")) }
                    }
                }
                if (camps.isNotEmpty()) item { SectionHead(t("Free camps")) }
                items(camps.filter { it.s("key") != tapped }, key = { it.s("key") }) { b -> HelpCard(m, b) }
            }
            AlertPart.Schemes -> {
                val list = newestFirst(help.filter { partOf(it) == part })
                if (list.isEmpty()) item { Empty(t("No subsidies or schemes found yet."), "🏛️") }
                items(list.sortedBy { it.s("key") != tapped }, key = { it.s("key") }) { b -> HelpCard(m, b, b.s("key") == tapped) }
            }
            AlertPart.Care -> {
                if (care.isEmpty()) item { Empty(t("Nothing due."), "🌤️") }
                else item { Panel { care.forEach { r -> CareLine(m, r) } } }
            }
        }
    }
}

@Composable
private fun CareLine(m: AppModel, r: JSONObject) {
    val target = taskPage(r) ?: if (r.s("kind") == "vaccine_due") Page.Vaccines() else null
    Row(Modifier.fillMaxWidth().then(if (target != null) Modifier.clickable { m.open(target) } else Modifier).padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(when (r.s("level")) { "alert" -> "🔴"; "warn" -> "🟠"; else -> "🟢" })
        Spacer(Modifier.width(8.dp))
        Column(Modifier.weight(1f)) {
            Text(said(r.s("title")))
            if (r.s("detail").isNotEmpty()) Text(said(r.s("detail")), fontSize = 13.sp, color = Muted)
            Text(whenDue(r.optInt("days_left")), fontSize = 12.sp, color = Muted)
        }
        if (target != null) Chevron()
    }
}

/** One outbreak: when it was published, where, and what to do. */
@Composable
private fun NewsCard(m: AppModel, a: JSONObject, show: Boolean = false) {
    val own = a.s("origin") == "farm"
    val (near, color) = when {
        own -> t("On your farm") to Bad
        a.s("level") == "alert" -> t("Near your farm") to Bad
        a.s("level") == "warn" -> t("In your state") to Warn
        else -> t("Further away") to Muted
    }
    val missing = a.optJSONArray("unprotected")?.length() ?: 0
    FindingCard(m, a, "🦠 " + a.s("disease"), near, color, a.s("place"), a.s("summary"), a.s("advice"),
        if (missing > 0) t("Not vaccinated against it: %d").format(missing) else "", "alerts", show)
}

private val helpKinds = mapOf("vaccination_camp" to "Vaccination camp", "health_camp" to "Health camp", "scheme" to "Scheme", "subsidy" to "Subsidy",
    "insurance" to "Insurance", "loan" to "Loan", "training" to "Training", "input_supply" to "Free inputs", "other" to "Other help")

/** One camp or scheme: when it was published, what kind it is, its dates and how to apply. */
@Composable
private fun HelpCard(m: AppModel, b: JSONObject, show: Boolean = false) {
    val dates = listOf(
        if (b.s("starts_on").isNotEmpty()) t("from %s").format(dayText(b.s("starts_on"))) else "",
        if (b.s("ends_on").isNotEmpty()) t("until %s").format(dayText(b.s("ends_on"))) else "",
        if (b.s("deadline").isNotEmpty()) t("apply by %s").format(dayText(b.s("deadline"))) else "",
    ).filter { it.isNotEmpty() }.joinToString(" · ")
    FindingCard(m, b, b.s("title"), t(helpKinds[b.s("kind")] ?: "Other help"), Palette.Steel, b.s("place"), b.s("summary"), b.s("how_to"), dates, "benefits", show)
}

@Composable
private fun FindingCard(m: AppModel, f: JSONObject, title: String, mark: String, color: androidx.compose.ui.graphics.Color, place: String, summary: String, todo: String, extra: String, list: String, show: Boolean) {
    var open by rememberSaveable(f.s("key")) { mutableStateOf(show) }
    val ctx = LocalContext.current
    Panel {
        Column(Modifier.fillMaxWidth().clickable { open = !open }) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(if (f.s("origin") == "farm") t("From your records") else publishedLine(f), fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                Text(mark, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = color)
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(title, Modifier.weight(1f).padding(vertical = 4.dp), fontWeight = FontWeight.Bold)
                Icon(if (open) Icons.Rounded.ExpandLess else Icons.Rounded.ExpandMore, null, tint = Muted)
            }
            if (place.isNotEmpty()) Text(place, fontSize = 13.sp, color = Muted)
            if (extra.isNotEmpty()) Text(extra, fontSize = 13.sp)
            if (open) {
                if (summary.isNotEmpty()) Text(summary, Modifier.padding(top = 6.dp), fontSize = 14.sp)
                if (todo.isNotEmpty()) { Spacer(Modifier.height(8.dp)); MicroHeader(t("What to do")); Text(todo, fontSize = 14.sp) }
            }
        }
        if (open) {
            f.optJSONArray("sources").list { getJSONObject(it) }.filter { it.s("url").startsWith("https://") || it.s("url").startsWith("http://") }.forEach { s ->
                Text("🔗 " + s.s("title").ifEmpty { Uri.parse(s.s("url")).host.orEmpty() }, Modifier.fillMaxWidth()
                    .clickable { runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(s.s("url"))).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } }.padding(vertical = 10.dp),
                    fontSize = 13.sp, color = Palette.Steel, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            if (canSetUp(m) && f.s("origin") != "farm") GhostButton({ Ui.undoable(listOf(f.s("key")), t("Hidden")) { m.hideFinding(list, f.s("key")) } }) { ButtonText("✖️ " + t("Hide this")) }
        }
    }
}
