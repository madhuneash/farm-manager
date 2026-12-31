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
 * what the next three months hold (worked out by the engine). And the list of every page, for Today.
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
                OpenRow("📐", t("Plan a farm"), t("Your land and animals in. Sheds, room, feed and first steps out.")) { m.newPlan(); m.open(Page.Planner()) }
                OpenRow("🐣", t("Plan breeding"), t("Say what you want to sell each month. See the parents, eggs, room and feed you need.")) { m.open(Page.Breeding) }
                OpenRow("🔔", t("Reminders"), t("Your own jobs for any day ahead.") + if (m.openNotes > 0) " (${m.openNotes})" else "") { m.open(Page.Reminders()) }
            }
        }
        item { Panel(t("Decide what is next")) { allowed(m, Improve.NextCrop, Improve.SellTime, Improve.Weekly).forEach { ImproveRow(m, it) } } }
        if (plans.isNotEmpty()) item {
            Panel(t("Your farm plans")) {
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

private fun pages(m: AppModel, vararg which: Improve): List<Pair<String, () -> Unit>> = allowed(m, *which).map { p -> p.icon + " " + t(p.label) to { m.open(Page.Improve(p)) } }

/** Every page of the app under the tab it belongs to, so nothing has to be hunted for. Folded until it is wanted. */
@Composable
fun AllPagesPanel(m: AppModel) {
    val ctx = LocalContext.current
    var open by remember { mutableStateOf(Folds.open(ctx, "pages", false)) }
    Panel {
        FoldHead("🧭 " + t("Find any page"), 0, open) { open = !open; Folds.set(ctx, "pages", open) }
        if (!open) { Text(t("Everything in the app, group by group."), fontSize = 13.sp, color = Muted); return@Panel }
        val groups: List<Pair<String, List<Pair<String, () -> Unit>>>> = listOf(
            "Animals" to listOf("🐄 " + t("All animals") to { m.openSpecies(null) }, "🐝 " + t("Bees") to { m.openSpecies("bees") }, "🏠 " + t("Sheds and ponds") to { m.open(Page.Places()) },
                "💉 " + t("Vaccines") to { m.open(Page.Vaccines()) }, "🗂️ " + t("Past animals") to { m.openPast() }) + pages(m, Improve.Warnings, Improve.Weather, Improve.Deaths),
            "Feed" to listOf("🌽 " + t("Feed stock") to { m.openFeed("feed") }, "🌾 " + t("Fodder") to { m.openFeed("fodder") }, "🏷️ " + t("Feed prices") to { m.open(Page.Feed) }),
            "Crops" to listOf("🌱 " + t("Crop plots") to { m.openCrops("plots") }, "🪴 " + t("House plants") to { m.openCrops("plants") }, "🪱 " + t("Compost") to { m.openCrops("compost") },
                "🌳 " + t("Past trees") to { m.open(Page.PastTrees()) }, "📷 " + t("Identify a plant") to { m.open(Page.Identify) }) + pages(m, Improve.NextCrop),
            "Planning" to listOf("🗓️ " + t("Coming up") to { m.openTab(Tab.Planning) }, "📐 " + t("Plan a farm") to { m.newPlan(); m.open(Page.Planner()) }, "🐣 " + t("Plan breeding") to { m.open(Page.Breeding) },
                "🔔 " + t("Reminders") to { m.open(Page.Reminders()) }) + pages(m, Improve.Weekly, Improve.SellTime),
            "Website shop" to listOfNotNull("🧺 " + t("Products") to { m.shop.view = "products"; m.openTab(Tab.Shop) }, "📦 " + t("Orders") to { m.shop.view = "orders"; m.openTab(Tab.Shop) },
                "🤖 " + t("Order agent") to { m.shop.view = "log"; m.openTab(Tab.Shop) }, ("⚙️ " + t("Shop setup") to { m.shop.view = "setup"; m.openTab(Tab.Shop) }).takeIf { canSetUp(m) }),
            "Money and people" to pages(m, Improve.Earners, Improve.Prices, Improve.Orders, Improve.Workers),
            "Questions" to listOf("💬 " + t("Ask your farm") to { m.open(Page.Ask) }),
            "Health and alerts" to AlertPart.entries.map { p -> p.icon + " " + t(p.short) to { m.open(Page.Alerts(p)) } } + ("🩺 " + t("Ask for help") to { m.open(Page.Help("", "", "")) }),
        )
        groups.filter { it.second.isNotEmpty() }.forEach { (head, list) ->
            MicroHeader(t(head), Modifier.padding(top = 12.dp, bottom = 6.dp))
            ButtonRow { list.forEach { (label, go) -> GhostButton(go) { ButtonText(label) } } }
        }
    }
}
