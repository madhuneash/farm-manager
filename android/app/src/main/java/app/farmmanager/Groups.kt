package app.farmmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.time.LocalDate
import java.time.YearMonth

/*
 * How the app is grouped. Each page shows what it is for; everything else is one tap away behind a small picture
 * with its name, the same way on every page. A thing is shown in one place, and other pages only lead to it.
 */

/** One way on: a picture, its name and where it goes. */
class Tool(val icon: String, val label: String, val go: () -> Unit)

/** The tools of a page, side by side: a picture over its name. Long names (Tamil's, or large text) get fewer, wider columns, so none is cut. */
@Composable
fun ToolGrid(tools: List<Tool>, modifier: Modifier = Modifier, narrow: Boolean = false) {
    val names = tools.map { t(it.label) }
    val style = LocalTextStyle.current.merge(TextStyle(fontSize = 12.sp, lineHeight = 15.sp, textAlign = TextAlign.Center))
    val measurer = rememberTextMeasurer(cacheSize = 64)
    val density = LocalDensity.current
    val grow = textColumn(1.dp).value
    val (cell, size, lines) = remember(names, style, density, grow, narrow) {
        fun lines(name: String, at: TextStyle, room: Int): Int? = // null: a word is wider than the column
            if (name.split(' ').any { measurer.measure(it, at, softWrap = false, maxLines = 1).size.width > room }) null
            else measurer.measure(name, at, constraints = Constraints(maxWidth = room)).lineCount
        ((if (narrow) listOf(Triple(54, 1f, 2), Triple(54, .92f, 2), Triple(54, .92f, 3)) else emptyList()) + CELLS).firstNotNullOfOrNull { (cell, size, most) ->
            val at = style.copy(fontSize = style.fontSize * size); val room = with(density) { (cell * grow).dp.roundToPx() }
            val all = names.map { lines(it, at, room) }
            if (all.all { it != null && it <= most }) Triple(cell, size, all.maxOf { it!! }) else null
        } ?: Triple(140, .7f, 3)
    }
    ToolRow(modifier, cell.dp) {
        tools.forEachIndexed { i, x ->
            Column(Modifier.clip(RoundedCornerShape(16.dp)).clickable(onClick = x.go).padding(vertical = 6.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Box(Modifier.size(46.dp).clip(RoundedCornerShape(16.dp)).background(Palette.CardHigh).border(1.dp, Palette.Edge, RoundedCornerShape(16.dp)), Alignment.Center) { Text(x.icon, fontSize = 22.sp) }
                Text(names[i], style = style.copy(fontSize = style.fontSize * size), minLines = lines, maxLines = 3, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp).testTag("caption"))
            }
        }
    }
}

/** Column width, letter size and most lines to try for the names under the pictures, best first. */
private val CELLS = listOf(Triple(68, 1f, 2), Triple(68, .92f, 2), Triple(90, 1f, 2), Triple(90, .9f, 2), Triple(90, .9f, 3), Triple(136, 1f, 3), Triple(136, .85f, 3))

/** A card that stays folded until it is wanted; whether it is open is remembered on this phone. */
@Composable
fun FoldPanel(name: String, title: String, content: @Composable () -> Unit) {
    val ctx = LocalContext.current
    var open by remember { mutableStateOf(Folds.open(ctx, name, false)) }
    Panel {
        FoldHead(title, 0, open) { open = !open; Folds.set(ctx, name, open) }
        if (open) content()
    }
}

private fun tools(m: AppModel, vararg which: Improve): List<Tool> = allowed(m, *which).map { p -> Tool(p.icon, p.label) { m.open(Page.Improve(p)) } }

/** Home's shortcuts: what is wanted often and is on none of the tabs. */
fun shortcuts(m: AppModel): List<Tool> = listOf(
    Tool("💬", "Ask your farm") { m.open(Page.Ask) }, Tool("🩺", "Ask for help") { m.open(Page.Help("", "", "")) }, Tool("📷", "Identify a plant") { m.open(Page.Identify) },
) + tools(m, Improve.Weekly, Improve.Weather, Improve.Orders, Improve.Workers) + Tool("🧭", "All pages") { m.open(Page.All) }

/** Every page of the app, under the tab or subject it belongs to. */
fun allPages(m: AppModel): List<Pair<String, List<Tool>>> = listOf(
    "Animals" to listOf(Tool("🐄", "All animals") { m.openSpecies(null) }, Tool("🐝", "Bees") { m.openSpecies("bees") }, Tool("🏠", "Sheds and ponds") { m.open(Page.Places()) },
        Tool("💉", "Vaccines") { m.open(Page.Vaccines()) }, Tool("🗂️", "Past animals") { m.openPast() }) + tools(m, Improve.Warnings, Improve.Weather, Improve.Deaths),
    "Feed" to listOf(Tool("🌽", "Feed stock") { m.openFeed("feed") }, Tool("🌾", "Fodder") { m.openFeed("fodder") }, Tool("🌿", "Grow your own feed") { m.openFeed("grow") }, Tool("🏷️", "Feed prices") { m.open(Page.Feed) }),
    "Crops" to listOf(Tool("🌱", "Crop plots") { m.openCrops("plots") }, Tool("🪴", "House plants") { m.openCrops("plants") }, Tool("🪱", "Compost") { m.openCrops("compost") },
        Tool("🌳", "Past trees") { m.open(Page.PastTrees()) }, Tool("📷", "Identify a plant") { m.open(Page.Identify) }) + tools(m, Improve.NextCrop),
    "Planning" to listOf(Tool("🗓️", "Coming up") { m.openTab(Tab.Planning) }, Tool("📐", "Plan a farm") { m.newPlan(); m.open(Page.Planner()) }, Tool("🐣", "Plan breeding") { m.open(Page.Breeding) },
        Tool("🔔", "Reminders") { m.open(Page.Reminders()) }) + tools(m, Improve.Weekly, Improve.SellTime),
    "Website shop" to listOfNotNull(Tool("🧺", "Products") { m.shop.view = "products"; m.openTab(Tab.Shop) }, Tool("📦", "Orders") { m.shop.view = "orders"; m.openTab(Tab.Shop) },
        Tool("🤖", "Order agent") { m.shop.view = "log"; m.openTab(Tab.Shop) }, Tool("⚙️", "Shop setup") { m.shop.view = "setup"; m.openTab(Tab.Shop) }.takeIf { canSetUp(m) }),
    "Money and people" to listOfNotNull(Tool("💰", "Money") { m.open(Page.Money()) }.takeIf { canSetUp(m) }) + tools(m, Improve.Earners, Improve.Prices, Improve.Orders, Improve.Workers),
    "Health and alerts" to AlertPart.entries.map { p -> Tool(p.icon, p.label) { m.open(Page.Alerts(p)) } } + Tool("🩺", "Ask for help") { m.open(Page.Help("", "", "")) } + Tool("💬", "Ask your farm") { m.open(Page.Ask) },
)

@Composable
fun AllPagesScreen(m: AppModel) = LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
    items(allPages(m), key = { it.first }) { (head, list) -> Panel(t(head)) { ToolGrid(list) } }
}

/** The pages that help to do better with these animals. */
@Composable
fun BetterSheet(m: AppModel, species: String?, close: () -> Unit) = FormSheet(
    onDismissRequest = close,
    title = { Text("📈 " + t("Do better")) },
    text = {
        Column(Modifier.verticalScroll(rememberScrollState())) {
            allowed(m, *listOfNotNull(Improve.Warnings, Improve.Earners, Improve.SellTime, Improve.Deaths).toTypedArray()).forEach { p ->
                OpenRow(p.icon, t(p.label), t(p.sub)) { close(); m.open(Page.Improve(p, species.orEmpty(), species?.let { t(speciesName(it)) }.orEmpty())) }
            }
        }
    },
    confirmButton = {},
    dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
)

// ---------------------------------------------------------------- money

/** The day the money on Home is counted from: the first of the month eleven months ago. */
fun moneyFrom(d: JSONObject?): String =
    d?.optJSONObject("money")?.optJSONObject("period")?.optString("from")?.ifEmpty { null } ?: YearMonth.now().minusMonths(11).atDay(1).toString()

private val moneyKinds = listOf("" to "All", "running" to "Running costs", "income" to "Income", "setup" to "One-time cost")

/** Home's money, each line opening the entries behind it. */
@Composable
fun MoneyPanel(m: AppModel, totals: JSONObject) {
    val currency = m.farm?.currency ?: "INR"
    val profit = totals.optLong("profit")
    @Composable fun line(label: String, amount: String, color: androidx.compose.ui.graphics.Color, kind: String) =
        Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp)).clickable { m.open(Page.Money(kind)) }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { LedgerLine(label, amount, color) }
            Chevron()
        }
    Panel(t("Money, last 12 months")) {
        line(t("Income"), "+" + money(totals.optLong("income"), currency), Good, "income")
        line(t("Running costs"), "−" + money(totals.optLong("running"), currency), Bad, "running")
        line(t("Profit"), money(profit, currency), if (profit < 0) Bad else Palette.Text, "")
    }
}

/** Every cost and income of the last twelve months, by month. A tap opens one in full. */
@Composable
fun MoneyScreen(m: AppModel, page: Page.Money) {
    val list = (m.detail ?: return Loading()).optJSONArray("entries").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
    var kind by rememberSaveable(page) { mutableStateOf(page.kind) }
    val currency = m.farm?.currency ?: "INR"
    val shown = list.filter { kind.isEmpty() || it.s("kind") == kind }
    fun sum(of: List<JSONObject>) = of.sumOf { if (it.s("kind") == "income") it.optLong("amount_minor") else -it.optLong("amount_minor") }
    fun signed(v: Long) = (if (v < 0) "−" else "+") + money(Math.abs(v), currency)
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 90.dp)) {
        item {
            Panel { ToolGrid(tools(m, Improve.Earners, Improve.Prices, Improve.Orders, Improve.Workers)) }
            ChipRow(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                moneyKinds.forEach { (k, l) -> PickChip(kind == k, { kind = k }, label = { ChipText(t(l)) }) }
            }
            Panel(t("Since %s").format(dayText(m.detail?.s("from").orEmpty()))) {
                val total = sum(shown)
                Text(signed(total), style = MaterialTheme.typography.headlineMedium, color = if (total < 0) Bad else Good, maxLines = 1)
                Text(countOf(shown.size, "entry"), fontSize = 13.sp, color = Muted)
                if (kind.isEmpty() && shown.any { it.s("kind") == "setup" }) Text(t("One-time costs, such as buying animals or building sheds, are in this list but not in Profit."), fontSize = 12.sp, color = Muted)
                ButtonRow(Modifier.padding(top = 8.dp)) { AddHere(m, Quick.Expense); AddHere(m, Quick.Income) }
            }
            if (shown.isEmpty()) Empty(t("Nothing recorded yet."), "💰")
        }
        items(shown.groupBy { it.s("date").take(7) }.toList(), key = { it.first }) { (month, rows) ->
            val head = runCatching { YearMonth.parse(month) }.getOrDefault(YearMonth.from(LocalDate.now()))
            Panel {
                LedgerLine(monthText(head), signed(sum(rows)), Palette.Muted)
                rows.forEach { MoneyLine(m, it, currency, Modifier.padding(vertical = 8.dp), whose = true) }
            }
        }
    }
}
