package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

/*
 * The Planning tab: everything about the future in one place. The planners first, then the farm plans kept, then
 * what the next three months hold (worked out by the engine). 
 */

private val soonKinds = mapOf("note" to ("🔔" to "Reminder"), "birth_due" to ("🍼" to "Birth"), "hatch_due" to ("🐣" to "Eggs hatching"),
    "vaccine_due" to ("💉" to "Vaccine"), "harvest_due" to ("🧺" to "Harvest"))

/** What is coming, under the headings of how soon it is. Empty headings are left out. */
fun soonGroups(list: List<JSONObject>): List<Pair<String, List<JSONObject>>> = list.groupBy {
    when { it.optInt("days_left") <= 7 -> "In the next 7 days"; it.optInt("days_left") <= 30 -> "In the next 30 days"; else -> "Later" }
}.toList()

@Composable
fun PlanningScreen(m: AppModel) {
    val d = m.planning ?: return Loading()
    val plans = d.optJSONArray("plans").list { getJSONObject(it) }
    val soon = d.optJSONArray("coming_up").list { getJSONObject(it) }
    var kind by remember { mutableStateOf("") }
    val kinds = soonKinds.keys.filter { k -> soon.any { it.s("kind") == k } }
    val shown = soon.filter { kind !in kinds || it.s("kind") == kind }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 90.dp)) {
        item {
            Panel(t("Make a plan")) {
                ToolGrid(listOf(
                    Tool("📐", "Plan a farm") { m.newPlan(); m.open(Page.Planner()) }, Tool("🐣", "Plan breeding") { m.open(Page.Breeding) }, Tool("🔔", "Reminders") { m.open(Page.Reminders()) },
                ) + allowed(m, Improve.NextCrop, Improve.SellTime).map { p -> Tool(p.icon, p.label) { m.open(Page.Improve(p)) } })
            }
        }
        if (plans.isNotEmpty()) item {
            FoldPanel("plans", "🗺️ " + t("Your farm plans") + " (${plans.size})") {
                plans.forEach { p ->
                    OpenRow("🗺️", p.s("name"), shortDay(p.s("created_at").take(10)) + if (p.s("built_at").isNotEmpty()) " · " + t("sheds added") else "") { m.open(Page.Planner(p.s("id"))) }
                }
            }
        }
        item {
            SectionHead(t("Coming up in %d days").format(d.optInt("days")))
            if (kinds.size > 1) ChipRow(Modifier.padding(horizontal = 16.dp)) {
                PickChip(kind !in kinds, { kind = "" }, label = { ChipText(t("All")) })
                kinds.forEach { k -> PickChip(kind == k, { kind = if (kind == k) "" else k }, label = { ChipText(soonKinds[k]!!.first + " " + t(soonKinds[k]!!.second)) }) }
            }
            if (soon.isEmpty()) Empty(t("Nothing coming up yet. Births, vaccines, harvests and your reminders show here."), "🗓️")
        }
        items(soonGroups(shown), key = { it.first }) { (head, list) ->
            Panel(t(head)) { list.forEach { r -> SoonRow(m, r) } }
        }
    }
}

@Composable
private fun SoonRow(m: AppModel, r: JSONObject) {
    val (icon, name) = soonKinds[r.s("kind")] ?: ("🗓️" to "")
    val target = taskPage(r) ?: when (r.s("kind")) { "vaccine_due" -> Page.Vaccines(); "note" -> Page.Reminders(); else -> null }
    Row(Modifier.fillMaxWidth().then(if (target != null) Modifier.clickable { m.open(target) } else Modifier).padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(icon, fontSize = 20.sp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(r.s("title"), fontWeight = FontWeight.SemiBold)
            Text(listOf(whenDue(r.optInt("days_left")), shortDay(r.s("date")), r.s("time"), if (name.isEmpty()) "" else t(name)).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Muted)
            if (r.s("detail").isNotEmpty()) Text(r.s("detail"), fontSize = 13.sp)
        }
        if (target != null) Chevron()
    }
}
