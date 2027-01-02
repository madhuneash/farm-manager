package app.farmmanager

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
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
import androidx.compose.material3.Text
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONArray
import org.json.JSONObject
import java.time.LocalDate
import java.time.YearMonth

/*
 * What the records say about doing better: early warnings, what earns its keep, when to sell, deaths, the weather for
 * the animals, the week's report and the next crop. And the farm's business: selling prices, workers and orders.
 */

/** Each page, the engine's path for it, and whether only owners and managers see it. */
enum class Improve(val path: String, val icon: String, val label: String, val sub: String, val manager: Boolean = false) {
    Weekly("weekly", "📊", "Weekly report", "What went well, what didn't, and what to do next."),
    Warnings("warnings", "🚨", "Early warnings", "Eggs, milk, feed or weight below the usual."),
    Weather("animal-weather", "🌦️", "Weather for animals", "Heat, rain and cold in the days ahead."),
    Deaths("deaths", "🕊️", "Deaths", "What they have in common, and what to do."),
    Earners("earners", "🏆", "What earns most", "Which to keep, breed from or sell.", true),
    SellTime("sell-time", "⚖️", "Best time to sell", "When more feed costs more than it adds.", true),
    NextCrop("rotations", "🔄", "What to plant next", "Crops that follow well on each plot."),
    Prices("market", "🏷️", "Selling prices", "What you get, and prices near you.", true),
    Orders("orders", "📦", "Orders and dues", "Who ordered what, and who owes you.", true),
    Workers("workers", "👷", "Workers and wages", "Days worked, pay and what you owe.", true),
}

/** The pages this person may open, in the order given. */
fun allowed(m: AppModel, vararg pages: Improve): List<Improve> = pages.filter { !it.manager || canSetUp(m) }

@Composable
fun OpenRow(icon: String, title: String, sub: String, open: () -> Unit) =
    Row(Modifier.fillMaxWidth().clickable(onClick = open).padding(vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(icon, fontSize = 26.sp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontWeight = FontWeight.SemiBold)
            if (sub.isNotEmpty()) Text(sub, fontSize = 13.sp, color = Muted)
        }
        Chevron()
    }

@Composable
fun ImproveScreen(m: AppModel, p: Page.Improve) {
    val d = m.detail ?: return Loading()
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 90.dp)) {
        when (p.what) {
            Improve.Warnings -> warnings(m, d, p.arg)
            Improve.Earners -> earners(m, d, p.arg)
            Improve.SellTime -> sellTimes(m, d, p.arg)
            Improve.Deaths -> deaths(m, d)
            Improve.Weather -> weather(m, d)
            Improve.Weekly -> weekly(m, d)
            Improve.NextCrop -> nextCrops(m, d, p.arg)
            Improve.Prices -> prices(m, d)
            Improve.Orders -> orders(m, d)
            Improve.Workers -> workers(m, d)
        }
    }
}

private val JSONObject.rows get() = { key: String -> optJSONArray(key).list { getJSONObject(it) } }

@Composable
private fun Steps(steps: List<String>) = steps.forEach { s ->
    Row(Modifier.padding(top = 4.dp)) { Text("•", color = Muted); Spacer(Modifier.width(8.dp)); Text(said(s), fontSize = 14.sp) }
}

/** The colour of good, wait and act. Always beside a word, never alone. */
@Composable
@ReadOnlyComposable
private fun tone(level: String): Color = when (level) { "good", "keep", "breed", "ok" -> Good; "warn", "watch", "soon", "hot", "warm" -> Warn; "alert", "sell", "danger", "heavy" -> Bad; else -> Muted }

private fun open(m: AppModel, r: JSONObject) { taskPage(r)?.let { m.open(it) } }

private fun List<JSONObject>.of(species: String) = filter { species.isEmpty() || it.s("species_id") == species }

// ---------------------------------------------------------------- early warnings

private val signalNames = mapOf("eggs" to ("🥚" to "Eggs"), "milk" to ("🥛" to "Milk"), "feed" to ("🌾" to "Feed"), "weight" to ("⚖️" to "Weight"))

private fun LazyListScope.warnings(m: AppModel, d: JSONObject, species: String) {
    val list = d.rows("warnings").of(species)
    val watched = d.rows("watched")
    if (list.isEmpty()) item {
        if (watched.isEmpty()) Empty(t("Log eggs, milk or feed each day. After about two weeks the app knows what is normal and warns you when something drops."), "🚨")
        else Empty(t("Nothing has dropped. Everything is close to its usual amount."), "✅")
    }
    items(list) { w ->
        Panel {
            Row(Modifier.fillMaxWidth().clickable { open(m, w) }, verticalAlignment = Alignment.CenterVertically) {
                Text(if (w.s("species_id").isEmpty()) "🌾" else speciesIcon(w.s("species_id")), fontSize = 26.sp)
                Spacer(Modifier.width(12.dp))
                Text(w.s("label"), fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                if (taskPage(w) != null) Chevron()
            }
            w.rows("signals").forEach { g ->
                val (icon, name) = signalNames[g.s("what")] ?: ("📉" to "Feed")
                LedgerLine("$icon " + t(name), "−${g.optInt("pct")}%", tone(w.s("level")))
                Text(t(if (g.s("what") == "weight") "Now %s kg, was %s kg" else "Now %s a day, usually %s").format(fmtQty(g.optDouble("recent")), fmtQty(g.optDouble("usual"))), fontSize = 13.sp, color = Muted)
            }
            Spacer(Modifier.height(8.dp))
            MicroHeader(t("Check now"))
            Steps(w.optJSONArray("checks").list { getString(it) })
        }
    }
    val waiting = watched.filter { it.optInt("days_needed") > 0 }
    if (waiting.isNotEmpty() && species.isEmpty()) item {
        Panel(t("Still learning what is normal")) {
            waiting.forEach { x -> Field(x.s("label") + " · " + t(signalNames[x.s("what")]?.second ?: "Feed"), t("%d more days").format(x.optInt("days_needed"))) }
        }
    }
}

// ---------------------------------------------------------------- what earns most

private val verdicts = mapOf("breed" to "⭐ Breed from", "keep" to "✅ Keep", "watch" to "👀 Watch", "sell" to "🔻 Think of selling", "early" to "⏳ Too early to say")
private val spans = listOf(30, 90, 365)

private fun spanName(n: Int) = when (n) { 30 -> t("30 days"); 90 -> t("90 days"); else -> t("1 year") }

/** How far back to look. */
@Composable
private fun SpanTabs(m: AppModel, d: JSONObject) {
    val parts = spans.map { Part("$it", spanName(it), emptyList<JSONObject>(), null) }
    PartTabs("days", parts, parts.firstOrNull { it.id == "${d.optInt("days")}" } ?: parts[0]) { m.improveDays = it.toInt(); m.reload() }
}

private fun LazyListScope.earners(m: AppModel, d: JSONObject, species: String) {
    val cur = d.s("currency")
    item {
        SpanTabs(m, d)
        if (d.optLong("loose_income") > 0) Panel { Text(t("%s of milk and egg money isn't counted for any animal, because no eggs or milk were logged.").format(money(d.optLong("loose_income"), cur)), fontSize = 13.sp, color = Muted) }
    }
    val list = d.rows("items").of(species)
    if (list.isEmpty()) item { Empty(t("Add your animals, then log eggs, milk, sales and costs. The best earners show here."), "🏆") }
    items(list) { e ->
        Panel {
            Column(Modifier.fillMaxWidth().clickable { open(m, e) }) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(speciesIcon(e.s("species_id")), fontSize = 26.sp)
                    Spacer(Modifier.width(12.dp))
                    Text(e.s("label"), fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                    Chevron()
                }
                Text(t(verdicts[e.s("verdict")] ?: ""), color = tone(e.s("verdict")), fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(6.dp))
                val net = e.optLong("net")
                LedgerLine(t(if (net < 0) "Loss" else "Profit"), money(net, cur), if (net < 0) Bad else Good)
                LedgerLine(t("Brought in"), money(e.optLong("income"), cur), strong = false)
                LedgerLine(t("Costs"), money(e.optLong("costs"), cur), strong = false)
                if (e.optInt("head") > 1) LedgerLine(t("For each animal, a month"), money(e.optLong("net_head_month"), cur), strong = false)
                if (e.optLong("cost_per_unit") > 0) LedgerLine(t(when (e.s("unit")) { "egg" -> "Cost of one egg"; "litre" -> "Cost of a litre"; else -> "Cost of a kg" }), money(e.optLong("cost_per_unit"), cur), strong = false)
                Text(said(e.s("why")), fontSize = 13.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
            }
        }
    }
}

// ---------------------------------------------------------------- best time to sell

private val sellWords = mapOf("sell" to "🔻 Sell now", "soon" to "🗓️ Sell soon", "keep" to "✅ Keep feeding", "need" to "✏️ Something is missing")

private fun LazyListScope.sellTimes(m: AppModel, d: JSONObject, species: String) {
    val cur = d.s("currency")
    val list = d.rows("items").of(species)
    if (list.isEmpty()) item { Empty(t("Animals kept for meat, eggs or milk show here, with the day their feed starts to cost more than it brings."), "⚖️") }
    items(list) { x ->
        Panel {
            Row(Modifier.fillMaxWidth().clickable { open(m, x) }, verticalAlignment = Alignment.CenterVertically) {
                Text(speciesIcon(x.s("species_id")), fontSize = 26.sp)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(x.s("label"), fontWeight = FontWeight.Bold)
                    Text(t(sellWords[x.s("verdict")] ?: ""), color = tone(x.s("verdict")), fontWeight = FontWeight.SemiBold)
                }
                Chevron()
            }
            if (x.s("detail").isNotEmpty()) Text(said(x.s("detail")), fontSize = 14.sp, modifier = Modifier.padding(vertical = 4.dp))
            if (x.s("sell_by").isNotEmpty()) LedgerLine(t("Best sold by"), dayText(x.s("sell_by")))
            if (x.optLong("worth") > 0) LedgerLine(t("Worth now"), money(x.optLong("worth"), cur))
            if (x.optLong("day_value") > 0 || x.optLong("day_cost") > 0) {
                LedgerLine(t("A day adds"), money(x.optLong("day_value"), cur), strong = false)
                LedgerLine(t("A day's feed costs"), money(x.optLong("day_cost"), cur), strong = false)
            }
            val needs = x.optJSONArray("needs").list { getString(it) }
            if (needs.isNotEmpty()) {
                MicroHeader(t("To work it out"), Modifier.padding(top = 8.dp))
                needs.forEach { n -> Text("• " + t(when (n) { "price" -> "Say what you get for it"; "feed_price" -> "Log what the feed cost when you buy it"; "weight" -> "Weigh them twice, a week or more apart"; else -> "Log the feed they eat" }), fontSize = 14.sp) }
                if ("price" in needs) ButtonRow(Modifier.padding(top = 8.dp)) { PopButton({ Ui.sheet = { c -> PriceForm(m, x.s("item"), x.s("label"), x.s("unit"), c) } }) { ButtonText("🏷️ " + t("Set the price")) } }
            }
        }
    }
}

// ---------------------------------------------------------------- deaths

/** Bars of one colour, longest first or in their own order, each with its number. */
@Composable
private fun Bars(list: List<JSONObject>, name: (JSONObject) -> String) {
    val top = list.maxOfOrNull { it.optInt("count") }?.coerceAtLeast(1) ?: 1
    list.forEach { x ->
        Column(Modifier.fillMaxWidth().padding(vertical = 3.dp)) {
            LedgerLine(name(x), x.optInt("count").toString(), strong = false)
            Box(Modifier.fillMaxWidth(maxOf(0.01f, x.optInt("count") / top.toFloat())).height(8.dp).clip(RoundedCornerShape(topEnd = 4.dp, bottomEnd = 4.dp)).background(Palette.Steel))
        }
    }
}

@Composable
private fun Insights(list: List<JSONObject>) = list.forEach { i ->
    Row(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
        Text(i.s("icon"), fontSize = 20.sp)
        Spacer(Modifier.width(10.dp))
        Column(Modifier.weight(1f)) {
            Text(said(i.s("title")), fontWeight = FontWeight.SemiBold)
            if (i.s("detail").isNotEmpty()) Text(said(i.s("detail")), fontSize = 13.sp, color = Muted)
        }
    }
}

private fun LazyListScope.deaths(m: AppModel, d: JSONObject) {
    item {
        SpanTabs(m, d)
        Panel {
            LedgerLine(t("Died"), d.optInt("total").toString(), if (d.optInt("total") > 0) Bad else Good)
            LedgerLine(t("Kept in that time"), d.optInt("kept").toString(), strong = false)
            LedgerLine(t("Share that died"), fmtQty(d.optDouble("pct")) + "%", strong = false)
        }
        Panel(t("What the records show")) { Insights(d.rows("patterns")) }
    }
    if (d.optInt("total") > 0) {
        listOf("ages" to "By age", "causes" to "By cause", "places" to "By place").forEach { (k, head) ->
            item { Panel(t(head)) { Bars(d.rows(k)) { said(it.s("name")) } } }
        }
        item {
            Panel(t("By month")) { Bars(d.rows("months").takeLast(12)) { x -> runCatching { YearMonth.parse(x.s("name")).let(::monthText) }.getOrDefault(x.s("name")) } }
        }
        val flocks = d.rows("flocks")
        if (flocks.isNotEmpty()) item {
            Panel(t("By flock or batch")) {
                flocks.forEach { f -> Box(Modifier.clickable { m.open(Page.Batch(f.s("batch_id"))) }.padding(vertical = 6.dp)) { LedgerLine(f.s("label"), t("%d of %d").format(f.optInt("count"), f.optInt("of")), strong = false) } }
            }
        }
    }
}

// ---------------------------------------------------------------- weather for the animals

/**
 * Looks at the weather of another place. The farm's own place, which the watering and the alerts go by, is changed only
 * with its own button.
 */
@Composable
private fun WeatherPlaceForm(m: AppModel, d: JSONObject, close: () -> Unit) {
    var q by rememberSaveable { mutableStateOf("") }
    val session = remember { java.util.UUID.randomUUID().toString() }
    val look = { p: JSONObject, label: String ->
        val name = if (p.s("source") == "pin") "" else listOf(label.ifEmpty { p.s("name") }, p.s("district")).filter { it.isNotEmpty() }.distinct().joinToString(", ")
        val at = { v: Double -> "%.2f".format(java.util.Locale.ROOT, v) }
        m.clearPlaceSearch(); close()
        m.turnTo(Page.Improve(Improve.Weather, "?lat=${at(p.optDouble("latitude"))}&lon=${at(p.optDouble("longitude"))}&name=" + java.net.URLEncoder.encode(name, "UTF-8")))
    }
    LaunchedEffect(q) {
        val x = q.trim()
        val pin = x.replace(" ", "").let { it.length == 6 && it.all(Char::isDigit) }
        val point = x.startsWith("http") || Regex("^-?\\d+(\\.\\d+)?[ ,]+-?\\d").containsMatchIn(x)
        if (!pin && !point && x.length < 3) { m.clearPlaceSearch(); return@LaunchedEffect }
        kotlinx.coroutines.delay(350) // wait until typing pauses
        if (point) m.findPlace(x) else m.suggestPlaces(x, session, if (d.isNull("latitude") || d.isNull("longitude")) "" else "${d.optDouble("latitude")},${d.optDouble("longitude")}")
    }
    FormSheet(
        onDismissRequest = close,
        title = { Text("📍 " + t("Weather in another place")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                PlaceSearchBox(q, { q = it }, m.placeSearching, m.placeSuggestions, m.placeHits, m.placeError,
                    onSuggestion = { sg -> m.pickPlace(sg, session) { look(it, sg.s("main")) } }, onHit = { look(it, "") },
                    onSearch = { if (q.trim().length >= 2) m.findPlace(q) }, onClear = { q = ""; m.clearPlaceSearch() })
                Text(t("This only shows the weather there. Your farm's place, its warnings and its watering stay the same."), fontSize = 13.sp, color = Muted)
                if (canSetUp(m)) GhostButton({ close(); m.loadLand(); Ui.sheet = { shut -> LandDialog(m) { shut(); m.reload() } } }, modifier = Modifier.fillMaxWidth()) { ButtonText("🏡 " + t("Change my farm's place"), "🏡 " + t("My farm's place")) }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

private fun LazyListScope.weather(m: AppModel, d: JSONObject) {
    val days = d.rows("days")
    val other = { Ui.sheet = { close -> WeatherPlaceForm(m, d, close) } }
    if (d.optBoolean("place")) item {
        Panel {
            Text("📍 " + d.s("place_name"), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            Text(t(if (d.optBoolean("elsewhere")) "Another place you looked up" else "Where your farm is"), fontSize = 13.sp, color = Muted)
            Spacer(Modifier.height(8.dp))
            ButtonRow {
                if (d.optBoolean("elsewhere") && d.s("farm_place").isNotEmpty()) GhostButton({ m.turnTo(Page.Improve(Improve.Weather)) }) { ButtonText("🏡 " + t("Back to my farm"), "🏡 " + t("My farm")) }
                GhostButton(other) { ButtonText("🔍 " + t("Change place"), "🔍 " + t("Place")) }
            }
        }
    }
    if (!d.optBoolean("place")) item { Empty(t("Set where your farm is, and the app warns you before heat, heavy rain or cold."), "📍", if (canSetUp(m)) t("Set the place") else null) { m.loadLand(); Ui.sheet = { close -> LandDialog(m) { close(); m.reload() } } } }
    else if (days.isEmpty()) item { Empty(t("No forecast right now. Try again when the phone is online."), "🌦️", t("Try again")) { m.reload() } }
    val warns = d.rows("warnings")
    if (days.isNotEmpty() && warns.isEmpty()) item { Panel { Text("✅ " + t("Nothing in the forecast to worry about for your animals."), fontWeight = FontWeight.SemiBold) } }
    items(warns) { w ->
        Panel {
            Text(mapOf("heat" to "🥵", "rain" to "🌧️", "cold" to "🥶", "wind" to "💨")[w.s("kind")].orEmpty() + " " + said(w.s("title")), fontWeight = FontWeight.Bold, color = tone(w.s("level")))
            Text(said(w.s("detail")), fontSize = 14.sp, color = Muted)
            Spacer(Modifier.height(6.dp))
            MicroHeader(t("Get ready"))
            Steps(w.optJSONArray("steps").list { getString(it) })
        }
    }
    if (days.isNotEmpty()) item {
        Panel(t("The days ahead")) {
            days.forEach { x ->
                Column(Modifier.fillMaxWidth().padding(vertical = 5.dp)) {
                    LedgerLine(dayText(x.s("date")), "${x.optDouble("tmax_c").toInt()}° / ${x.optDouble("tmin_c").toInt()}°")
                    val heat = mapOf("warm" to "🌤️ Warm: keep water full", "hot" to "🥵 Hot for them", "danger" to "🔴 Dangerous heat")[x.s("heat")]
                    val rain = x.optDouble("rain_mm", 0.0)
                    Text(listOfNotNull(heat?.let { t(it) }, if (rain >= 1) "🌧️ ${fmtQty(rain)} mm" else null).joinToString(" · ").ifEmpty { t("Comfortable") }, fontSize = 13.sp, color = if (heat == null && x.s("rain") == "ok") Muted else tone(if (x.s("rain") == "heavy") "heavy" else x.s("heat")))
                }
            }
            if (d.s("source").isNotEmpty()) Text(t("Forecast: %s").format(d.s("source")), fontSize = 12.sp, color = Muted)
        }
    }
}

// ---------------------------------------------------------------- the week

private val weekWords = mapOf("eggs" to "Eggs", "milk" to "Milk", "feed" to "Feed used", "harvest" to "Harvest", "born" to "Born or hatched", "died" to "Died or culled", "sold" to "Sold", "income" to "Income", "spent" to "Spent")

private fun weekLine(m: AppModel, x: JSONObject): String =
    if (x.optBoolean("money")) money(x.optLong("value"), m.farm?.currency ?: "INR") else fmtQty(x.optDouble("value")) + (if (x.s("unit") in setOf("kg", "litres")) " " + t(x.s("unit")) else "")

/** Up or down from the week before; green when that is good news. */
private fun change(x: JSONObject): Pair<String, String> {
    val was = x.optDouble("before"); val now = x.optDouble("value")
    val by = if (was > 0) Math.round(kotlin.math.abs(now / was - 1) * 100) else 0L
    if (by == 0L || now <= 0.0) return "" to "ok"
    val up = now > was
    return (if (up) "▲ " else "▼ ") + by + "%" to when (if (by < 5) "" else x.s("better")) { "" -> "none"; "up" -> if (up) "good" else "warn"; else -> if (up) "warn" else "good" }
}

private fun LazyListScope.weekly(m: AppModel, d: JSONObject) {
    val from = LocalDate.parse(d.s("from"))
    val numbers = d.rows("numbers")
    item {
        val ctx = LocalContext.current
        Panel(t(if (d.optBoolean("running")) "This week so far" else "The week")) {
            Text(shortDay(d.s("from")) + " – " + shortDay(d.s("to")), style = androidx.compose.material3.MaterialTheme.typography.titleLarge)
            ButtonRow(Modifier.padding(top = 8.dp)) {
                GhostButton({ m.turnTo(Page.Improve(Improve.Weekly, from.minusDays(7).toString())) }) { ButtonText("← " + t("Week before"), "← " + t("Before")) }
                if (from.plusDays(7) <= farmToday()) GhostButton({ m.turnTo(Page.Improve(Improve.Weekly, from.plusDays(7).toString())) }) { ButtonText(t("Week after") + " →", t("After") + " →") }
            }
        }
        if (d.optBoolean("empty")) Empty(t("Nothing was logged that week. Log eggs, milk, feed, sales or costs, and the report fills itself."), "📊")
        else Panel(t("In numbers")) {
            numbers.forEach { x ->
                val (move, level) = change(x)
                Column(Modifier.fillMaxWidth().padding(vertical = 5.dp)) {
                    LedgerLine(x.s("icon") + " " + t(weekWords[x.s("key")] ?: x.s("key")), weekLine(m, x))
                    if (move.isNotEmpty()) Text(move + " " + t("against the week before"), fontSize = 13.sp, color = tone(level))
                }
            }
        }
        if (d.rows("good").isNotEmpty()) Panel(t("Went well")) { Insights(d.rows("good")) }
        if (d.rows("bad").isNotEmpty()) Panel(t("Needs a look")) { Insights(d.rows("bad")) }
        val next = d.rows("next")
        if (next.isNotEmpty()) Panel(t("Do next")) {
            next.forEachIndexed { i, r ->
                val target = taskPage(r)
                Row(Modifier.fillMaxWidth().then(if (target != null) Modifier.clickable { m.open(target) } else Modifier).padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("${i + 1}", fontWeight = FontWeight.Bold, fontSize = 20.sp, color = Palette.Steel); Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) { Text(said(r.s("title")), fontWeight = FontWeight.SemiBold); if (r.s("detail").isNotEmpty()) Text(said(r.s("detail")), fontSize = 13.sp, color = Muted) }
                    if (target != null) Chevron()
                }
            }
        }
        if (!d.optBoolean("empty")) ButtonRow(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
            GhostButton({
                shareText(ctx, m.farm?.name ?: "Farm Manager", listOf(shortDay(d.s("from")) + " – " + shortDay(d.s("to"))) + numbers.map { t(weekWords[it.s("key")] ?: it.s("key")) + ": " + weekLine(m, it) } +
                    (d.rows("good") + d.rows("bad")).map { it.s("icon") + " " + said(it.s("title")) })
            }) { ButtonText("↗ " + t("Share this report"), "↗ " + t("Share")) }
        }
    }
}

// ---------------------------------------------------------------- what to plant next

@Composable
private fun CropRow(c: JSONObject) = Row(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
    Text(c.s("icon").ifEmpty { "🌱" }, fontSize = 24.sp)
    Spacer(Modifier.width(12.dp))
    Column(Modifier.weight(1f)) {
        Text(t(c.s("name")) + if (c.optInt("days") > 0) " · " + t("%d days").format(c.optInt("days")) else "", fontWeight = FontWeight.SemiBold)
        c.optJSONArray("reasons").list { getString(it) }.forEach { Text(said(it), fontSize = 13.sp, color = Muted) }
    }
}

private fun LazyListScope.nextCrops(m: AppModel, d: JSONObject, plot: String) {
    val plots = d.rows("plots")
    if (plots.isEmpty()) item { Empty(t("Add a crop plot first. Then the app can say what to plant after it."), "🔄", if (canSetUp(m)) t("Add a plot") else null) { m.openCrops("plots") } }
    plots.forEach { p ->
        item {
            var past by remember { mutableStateOf(plot.isNotEmpty()) }
            Panel(listOf(p.s("name"), p.s("code")).filter { it.isNotEmpty() }.joinToString(" · ")) {
                Text(if (p.s("growing").isEmpty()) t("Nothing is growing here now.") else t("Growing now: %s").format(p.s("growing").split(", ").joinToString(", ") { t(it) }), fontSize = 14.sp)
                if (p.s("free_on").isNotEmpty()) Text(t("Free from about %s").format(dayText(p.s("free_on"))), fontSize = 13.sp, color = Muted)
                val good = p.rows("good")
                if (good.isNotEmpty()) {
                    MicroHeader(t(if (p.optBoolean("trees")) "Good between the rows" else "Good to plant next"), Modifier.padding(top = 10.dp))
                    (if (plot.isEmpty()) good.take(3) else good).forEach { CropRow(it) }
                }
                val bad = p.rows("avoid")
                if (bad.isNotEmpty()) {
                    MicroHeader("⚠️ " + t("Better not now"), Modifier.padding(top = 10.dp))
                    if (plot.isEmpty()) Text(bad.joinToString(", ") { t(it.s("name")) }, fontSize = 14.sp) else bad.forEach { CropRow(it) }
                }
                Text("💡 " + said(p.s("tip")), fontSize = 13.sp, color = Muted, modifier = Modifier.padding(top = 8.dp))
                val grown = p.rows("past")
                if (past && grown.isNotEmpty()) {
                    MicroHeader(t("What grew here"), Modifier.padding(top = 10.dp))
                    grown.forEach { g -> HoldRow(m, g.s("id").isNotEmpty(), t("Remove this crop from the plot's past?"), "past-crops/" + g.s("id")) {
                        LedgerLine(g.s("icon").ifEmpty { "🌱" } + " " + t(g.s("name")), if (g.s("ended_on").isEmpty()) t("Growing") else shortDay(g.s("ended_on")), strong = false)
                    } }
                }
                ButtonRow(Modifier.padding(top = 8.dp)) {
                    if (plot.isEmpty()) GhostButton({ m.open(Page.Improve(Improve.NextCrop, p.s("plot_id"), p.s("code"))) }) { ButtonText(t("All advice")) }
                    if (canSetUp(m)) GhostButton({ Ui.sheet = { c -> PastCropForm(m, p.s("plot_id"), c) } }) { ButtonText("＋ " + t("What grew before"), "＋ " + t("Past crop")) }
                    if (!past && grown.isNotEmpty()) GhostButton({ past = true }) { ButtonText(t("Its past crops"), t("Past")) }
                }
            }
        }
    }
}

/** A line that is taken away by holding it down, after a question. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun HoldRow(m: AppModel, can: Boolean, question: String, path: String, content: @Composable () -> Unit) {
    val haptic = rememberHaptic()
    var asking by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxWidth().then(if (can && canSetUp(m)) Modifier.combinedClickable(onClick = {}, onLongClickLabel = t("Remove"), onLongClick = { haptic(HapticFeedbackType.LongPress); asking = true }) else Modifier).padding(vertical = 6.dp)) { content() }
    if (asking) FormSheet({ asking = false }, title = { Text(question) }, text = {}, confirmButton = { PopButton({ asking = false; m.change(t("Removed")) { a, f -> a.delete("$f/$path") } }) { ButtonText(t("Remove")) } },
        dismissButton = { TextButton({ asking = false }) { ButtonText(t("Cancel")) } })
}

@Composable
private fun PastCropForm(m: AppModel, plot: String, close: () -> Unit) {
    var name by rememberSaveable { mutableStateOf("") }
    var from by rememberSaveable { mutableStateOf("") }
    var to by rememberSaveable { mutableStateOf("") }
    var found by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var id by rememberSaveable { mutableStateOf("") }
    androidx.compose.runtime.LaunchedEffect(name) {
        if (name.length < 2 || id.isNotEmpty()) { found = emptyList(); return@LaunchedEffect }
        kotlinx.coroutines.delay(300)
        found = m.ask { a, f -> a.getJson("$f/crops/find?q=${java.net.URLEncoder.encode(name.trim(), "UTF-8")}") }.optJSONArray("crops").list { getJSONObject(it) }
    }
    FormSheet(close, title = { Text(t("What grew before")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            InputField(name, { name = it.take(60); id = "" }, label = { Text(t("Crop")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            if (found.isNotEmpty()) ChipRow { found.take(5).forEach { c -> PickChip(false, { id = c.s("id"); name = t(c.s("name")) }, label = { ChipText(c.s("icon") + " " + t(c.s("name"))) }) } }
            DateField(t("Harvested on"), to, { to = it }, optional = true)
            DateField(t("Planted on, if you know"), from, { from = it }, optional = true)
        }
    }, confirmButton = {
        PopButton({ m.change(t("Saved")) { a, f -> a.post("$f/plots/$plot/past-crops", JSONObject().put("crop_id", id.ifEmpty { "custom" }).put("name", name.trim()).put("planted_on", from).put("ended_on", to)) }; close() },
            enabled = name.isNotBlank() && to.isNotEmpty()) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

// ---------------------------------------------------------------- selling prices

private fun unitWord(u: String) = t(when (u) { "egg" -> "for one egg"; "litre" -> "for a litre"; else -> "for a kg" })

private fun LazyListScope.prices(m: AppModel, d: JSONObject) {
    val cur = d.s("currency")
    val list = d.rows("items")
    val last = d.optJSONObject("last_check")
    val checking = last?.s("status") == "running"
    item {
        Panel(t("Prices near you")) {
            Text(when {
                checking -> "🔎 " + t("Looking for prices now. This can take up to half an hour.")
                last == null -> t("Not looked for yet.")
                last.s("status") == "failed" -> "⚠️ " + t("The last look didn't work. Try again.")
                last.optInt("found") == 0 -> t("Looked on %s: no recent price found for what you sell.").format(shortDay(last.s("started_at").take(10)))
                else -> t("Looked on %s.").format(shortDay(last.s("started_at").take(10)))
            }, fontSize = 14.sp)
            Text(t("Your laptop looks on the web once a week. Every price shows its market, date and page."), fontSize = 13.sp, color = Muted)
            if (d.optBoolean("can_check") && list.isNotEmpty()) ButtonRow(Modifier.padding(top = 8.dp)) {
                if (checking) GhostButton({ m.reload() }) { ButtonText(t("Refresh")) }
                else PopButton({ m.change(t("Looking for prices… the results arrive with the next sync.")) { a, f -> a.post("$f/market/check", JSONObject()) } }) { ButtonText("🔎 " + t("Look now")) }
            }
        }
    }
    if (list.isEmpty()) item { Empty(t("Add your animals or crops, and what you can sell shows here."), "🏷️") }
    val parts = listOf("animals" to "Animals", "crops" to "Crops").map { (g, n) -> Part(g, n, list.filter { it.s("group") == g }) }.filter { it.rows.isNotEmpty() }
    if (parts.isEmpty()) return
    val part = parts.shown("prices")
    if (parts.size > 1) item { PartTabs("prices", parts, part) }
    items(part.rows) { x -> PriceCard(m, x, cur) }
}

@Composable
private fun PriceCard(m: AppModel, x: JSONObject, cur: String) {
    val ctx = LocalContext.current
    Panel {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(x.s("icon"), fontSize = 26.sp); Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) { Text(itemName(x), fontWeight = FontWeight.Bold); Text(unitWord(x.s("unit")), fontSize = 13.sp, color = Muted) }
        }
        val own = x.optJSONObject("own")
        val sale = x.optJSONObject("sale")
        if (own != null) { LedgerLine(t("You get"), money(own.optLong("price_minor"), cur)); Text(listOf(own.s("market"), shortDay(own.s("price_on"))).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted) }
        if (sale != null) { LedgerLine(t("Your last sale"), money(sale.optLong("price_minor"), cur), strong = own == null); Text(shortDay(sale.s("price_on")), fontSize = 13.sp, color = Muted) }
        x.rows("web").forEach { w ->
            Column(Modifier.fillMaxWidth().clickable { runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(w.s("url")))) } }.padding(vertical = 5.dp)) {
                val was = w.optLong("before_minor"); val now = w.optLong("price_minor")
                LedgerLine(w.s("market"), money(now, cur) + if (was > 0 && was != now) (if (now > was) " ▲" else " ▼") else "", strong = false)
                val span = if (w.optLong("high_minor") > w.optLong("low_minor")) " · " + money(w.optLong("low_minor"), cur) + " – " + money(w.optLong("high_minor"), cur) else ""
                Text(dayText(w.s("price_on")) + span + " · " + t("Open the page"), fontSize = 13.sp, color = Muted)
            }
        }
        if (x.s("advice").isNotEmpty()) Text("💡 " + said(x.s("advice")), fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp))
        ButtonRow(Modifier.padding(top = 8.dp)) { GhostButton({ Ui.sheet = { c -> PriceForm(m, x.s("item"), itemName(x), x.s("unit"), c) } }) { ButtonText("✏️ " + t(if (own == null) "Set my price" else "Change my price"), "✏️ " + t("My price")) } }
    }
}

/** "Chicken eggs" from the item's own parts, so each word is in the chosen language. */
private fun itemName(x: JSONObject): String {
    val (kind, id) = x.s("item").split(":", limit = 2).let { it[0] to it.getOrElse(1) { "" } }
    return when (kind) {
        "eggs" -> t(speciesName(id)) + " · " + t("Eggs")
        "milk" -> t(speciesName(id)) + " · " + t("Milk")
        "live" -> if (id == "chicken" && x.s("name").endsWith("chicken, live weight")) t(x.s("name")) else t(speciesName(id)) + if (isFish(id)) "" else " · " + t("Live weight")
        else -> t(x.s("name"))
    }
}

@Composable
private fun AmountField(label: String, value: String, change: (String) -> Unit, cur: String, note: String = "", picks: String = "") {
    InputField(value, { change(it.take(12)) }, label = { Text("$label ($cur)") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
        modifier = Modifier.fillMaxWidth(), isError = value.isNotBlank() && toMinor(value, cur) == null, supportingText = if (note.isEmpty()) null else ({ Text(note) }), picks = picks)
}

private fun digits(minor: Long, cur: String): String {
    val n = runCatching { java.util.Currency.getInstance(cur).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0)
    return plainNumber(minor / Math.pow(10.0, n.toDouble()))
}

@Composable
fun PriceForm(m: AppModel, item: String, name: String, unit: String, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    var price by rememberSaveable { mutableStateOf("") }
    var buyer by rememberSaveable { mutableStateOf("") }
    val minor = toMinor(price, cur)
    FormSheet(close, title = { Text("🏷️ $name") }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            AmountField(t("What you get") + " " + unitWord(unit), price, { price = it }, cur, picks = "price_kg")
            InputField(buyer, { buyer = it.take(60) }, label = { Text(t("From whom, optional")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "buyer")
        }
    }, confirmButton = {
        PopButton({ m.change(t("Price saved")) { a, f -> a.post("$f/market/prices", JSONObject().put("item", item).put("price_minor", minor).put("market", buyer.trim())) }; close() }, enabled = (minor ?: 0) > 0) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

// ---------------------------------------------------------------- orders and dues

@Composable
private fun CallRow(phone: String, text: String) {
    val ctx = LocalContext.current
    ButtonRow(Modifier.padding(top = 8.dp)) {
        if (phone.isNotEmpty()) GhostButton({ runCatching { ctx.startActivity(Intent(Intent.ACTION_DIAL, Uri.fromParts("tel", phone, null))) } }) { ButtonText("📞 " + t("Call")) }
        GhostButton({ shareText(ctx, "", listOf(text)) }) { ButtonText("💬 " + t("Send a message"), "💬 " + t("Message")) }
    }
}

private fun LazyListScope.orders(m: AppModel, d: JSONObject) {
    val cur = d.s("currency")
    val all = d.rows("orders")
    if (all.isEmpty()) { item { Empty(t("Write down who wants what and by when. The app reminds you, and keeps count of who still owes you."), "📦", "＋ " + t("New order")) { Ui.sheet = { c -> OrderForm(m, null, c) } } }; return }
    item {
        ButtonRow(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) { PopButton({ Ui.sheet = { c -> OrderForm(m, null, c) } }) { ButtonText("＋ " + t("New order")) } }
    }
    val parts = orderParts(all)
    val part = parts.shown("orders")
    item { PartTabs("orders", parts, part) }
    val dues = d.rows("dues")
    if (part.id == "due" && dues.isNotEmpty()) item {
        Panel(t("Still to be paid")) {
            LedgerLine(t("In all"), money(d.optLong("total_owed"), cur), Warn)
            dues.forEach { x ->
                Column(Modifier.padding(top = 10.dp)) {
                    LedgerLine(x.s("customer"), money(x.optLong("owed"), cur))
                    Text(t("Since %s").format(dayText(x.s("since"))), fontSize = 13.sp, color = Muted)
                    CallRow(x.s("phone"), t("Hello %s, a kind reminder: %s is still to be paid to %s. Thank you.").format(x.s("customer"), money(x.optLong("owed"), cur), m.farm?.name.orEmpty()))
                }
            }
        }
    }
    if (part.rows.isEmpty()) item { Empty(t("No orders here now."), "📦") }
    items(part.rows) { o -> OrderCard(m, o, cur) }
}

@Composable
private fun OrderCard(m: AppModel, o: JSONObject, cur: String) {
    val status = o.s("status")
    val web = o.s("id").startsWith("web-") // bought on the website: the shop's own page changes it
    Panel {
        Column(Modifier.fillMaxWidth().clickable { if (web) m.open(Page.ShopOrder(o.s("id"))) else Ui.sheet = { c -> OrderForm(m, o, c) } }) {
            LedgerLine(o.s("customer"), if (o.optLong("amount_minor") > 0) money(o.optLong("amount_minor"), cur) else "")
            Text((if (o.optDouble("qty") > 0) fmtQty(o.optDouble("qty")) + (if (web && o.s("unit").isNotEmpty()) " × " else " ") + (if (o.s("unit").equals(o.s("item"), true)) "" else o.s("unit") + " ") else "") + o.s("item"))
            Text(when (status) { "open" -> t("Due %s").format(dayText(o.s("due_on"))); "delivered" -> "✅ " + t("Delivered %s").format(dayText(o.s("delivered_on"))); else -> t("Cancelled") }, fontSize = 13.sp,
                color = if (status == "open" && o.s("due_on") < farmToday().toString()) Bad else Muted)
            if (o.s("notes").isNotEmpty()) Text(o.s("notes"), fontSize = 13.sp, color = Muted)
        }
        o.rows("payments").forEach { p -> HoldRow(m, !web, t("Remove this payment? Its money entry goes too."), "order-payments/" + p.s("id")) { LedgerLine(t("Paid %s").format(shortDay(p.s("date"))), "+" + money(p.optLong("amount_minor"), cur), Good, strong = false) } }
        if (o.optLong("paid") > 0 && o.optLong("owed") > 0) LedgerLine(t("Still to pay"), money(o.optLong("owed"), cur), Warn)
        if (web) ButtonRow(Modifier.padding(top = 8.dp)) {
            if (status == "open" && o.optDouble("qty") > 0) PopButton({ m.deliverFromList(o.s("id")) }) { ButtonText("🚚 " + t("Mark as delivered"), "🚚 " + t("Handed over")) }
            GhostButton({ m.open(Page.ShopOrder(o.s("id"))) }) { ButtonText("📦 " + t("Open the order"), t("Open")) }
        } else ButtonRow(Modifier.padding(top = 8.dp)) {
            val path = "orders/${o.s("id")}/status"
            if (status == "open") PopButton({ m.change(t("Marked delivered")) { a, f -> a.post("$f/$path", JSONObject().put("status", "delivered")) } }) { ButtonText("🚚 " + t("Delivered")) }
            if (status != "cancelled" && o.optLong("owed") > 0) GhostButton({ Ui.sheet = { c -> PayForm(m, t("Paid by %s").format(o.s("customer")), o.optLong("owed"), "orders/${o.s("id")}/payments", t("Saved as income too."), c) } }) { ButtonText("💵 " + t("Paid")) }
            if (status == "open" && o.optLong("paid") == 0L) GhostButton({ m.change(t("Order cancelled")) { a, f -> a.post("$f/$path", JSONObject().put("status", "cancelled")) } }) { ButtonText(t("Cancel the order"), t("Call off")) }
            if (status != "open") GhostButton({ m.change(t("Open again")) { a, f -> a.post("$f/$path", JSONObject().put("status", "open")) } }) { ButtonText(t("Open again"), t("Reopen")) }
        }
    }
}

private val orderKinds = listOf("eggs" to "Eggs", "milk" to "Milk", "bird_sale" to "Birds", "animal_sale" to "Animals", "meat_sale" to "Meat", "fish_sale" to "Fish", "crop_sale" to "Crops", "honey" to "Honey", "manure" to "Manure", "plant_sale" to "Plants", "other" to "Other")

@Composable
private fun OrderForm(m: AppModel, o: JSONObject?, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    fun was(k: String) = o?.s(k).orEmpty()
    var who by rememberSaveable { mutableStateOf(was("customer")) }
    var phone by rememberSaveable { mutableStateOf(was("phone")) }
    var item by rememberSaveable { mutableStateOf(was("item")) }
    var kind by rememberSaveable { mutableStateOf(was("category")) }
    var qty by rememberSaveable { mutableStateOf(o?.optDouble("qty")?.takeIf { it > 0 }?.let { plainNumber(it) }.orEmpty()) }
    var unit by rememberSaveable { mutableStateOf(was("unit")) }
    var amount by rememberSaveable { mutableStateOf(o?.optLong("amount_minor")?.takeIf { it > 0 }?.let { digits(it, cur) }.orEmpty()) }
    var due by rememberSaveable { mutableStateOf(was("due_on").ifEmpty { farmToday().toString() }) }
    var notes by rememberSaveable { mutableStateOf(was("notes")) }
    var from by rememberSaveable { mutableStateOf(was("stock_key")) }
    var stock by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    LaunchedEffect(Unit) { stock = stockLeft(m, was("id")) }
    val known = m.detail?.optJSONArray("orders").list { getJSONObject(it) }
    val minor = if (amount.isBlank()) 0L else toMinor(amount, cur)
    val n = if (qty.isBlank()) 0.0 else qty.replace(',', '.').toDoubleOrNull()
    FormSheet(close, title = { Text("📦 " + t(if (o == null) "New order" else "Change the order")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            AutoField(who, { v -> who = v; known.firstOrNull { it.s("customer") == v && it.s("phone").isNotEmpty() }?.let { if (phone.isEmpty()) phone = it.s("phone") } }, known.map { it.s("customer") }.distinct(), Modifier.fillMaxWidth(), label = { Text(t("Customer")) }, picks = "buyer")
            InputField(phone, { phone = it.take(20) }, label = { Text(t("Phone, optional")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone), modifier = Modifier.fillMaxWidth())
            PickField(t("What kind"), kind, orderKinds.map { (k, w) -> Choice(k, t(w)) }) { k -> if (item.isBlank() || orderKinds.any { t(it.second) == item }) item = t(orderKinds.first { it.first == k }.second); if (k != kind) from = ""; kind = k; if (unit.isEmpty() && k in setOf("milk", "meat_sale", "fish_sale", "crop_sale", "honey")) unit = if (k == "milk") t("litres") else "kg" }
            InputField(item, { item = it.take(80) }, label = { Text(t("What they ordered")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "order_item")
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(qty, { qty = it.take(10) }, label = { Text(t("How much")) }, singleLine = true, isError = n == null, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.weight(1f), picks = "kg_day")
                InputField(unit, { unit = it.take(12) }, label = { Text(t("Unit")) }, singleLine = true, modifier = Modifier.weight(1f), picks = "unit")
            }
            if (kind in stockedSales) FromStock(stock, kind, from) { from = it }
            AmountField(t("Price of the order"), amount, { amount = it }, cur, picks = "price")
            DateField(t("Wanted on"), due, { due = it }, future = true)
            InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
        }
    }, confirmButton = {
        PopButton({
            val b = JSONObject().put("customer", who).put("phone", phone).put("item", item).put("category", kind.ifEmpty { "other" }).put("qty", n).put("unit", unit).put("amount_minor", minor).put("due_on", due).put("notes", notes).put("stock_key", if (kind in stockedSales) from else "")
            m.change(t("Order saved")) { a, f -> if (o == null) a.post("$f/orders", b) else a.put("$f/orders/${o.s("id")}", b) }; close()
        }, enabled = who.isNotBlank() && item.isNotBlank() && n != null && minor != null) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** Money given or received against what is owed: the whole sum is filled in, and can be less. */
@Composable
private fun PayForm(m: AppModel, title: String, owed: Long, path: String, note: String, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    var amount by rememberSaveable { mutableStateOf(if (owed > 0) digits(owed, cur) else "") }
    var date by rememberSaveable { mutableStateOf(farmToday().toString()) }
    val id = rememberSaveable { java.util.UUID.randomUUID().toString().replace("-", "") }
    val minor = toMinor(amount, cur)
    FormSheet(close, title = { Text(title) }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) { AmountField(t("Amount"), amount, { amount = it }, cur, note, picks = "money"); DateField(t("Day"), date, { date = it }) }
    }, confirmButton = {
        PopButton({ m.change(t("Payment saved")) { a, f -> a.post("$f/$path", JSONObject().put("id", id).put("amount_minor", minor).put("date", date)) }; close() }, enabled = (minor ?: 0) > 0) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

// ---------------------------------------------------------------- workers

private fun LazyListScope.workers(m: AppModel, d: JSONObject) {
    val cur = d.s("currency")
    val list = d.rows("workers")
    if (list.isEmpty()) { item { Empty(t("Add the people who work for you. Mark their days with one tap, and the app works out what you owe."), "👷", "＋ " + t("Add a worker")) { Ui.sheet = { c -> WorkerForm(m, null, c) } } }; return }
    item {
        val month = YearMonth.parse((m.page as? Page.Improve)?.arg?.ifEmpty { null } ?: YearMonth.now().toString())
        ButtonRow(Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
            PopButton({ Ui.sheet = { c -> DayForm(m, list, c) } }) { ButtonText("✅ " + t("Mark a day")) }
            GhostButton({ Ui.sheet = { c -> WorkerForm(m, null, c) } }) { ButtonText("＋ " + t("Add a worker"), "＋ " + t("Worker")) }
        }
        ButtonRow(Modifier.padding(horizontal = 16.dp)) {
            GhostButton({ m.turnTo(Page.Improve(Improve.Workers, month.minusMonths(1).toString())) }) { ButtonText("← " + t("Month before"), "← " + t("Before")) }
            if (month < YearMonth.now()) GhostButton({ m.turnTo(Page.Improve(Improve.Workers, month.plusMonths(1).toString())) }) { ButtonText(t("Month after") + " →", t("After") + " →") }
        }
        SectionHead(monthText(month))
        if (list.all { it.optDouble("month_days", 0.0) == 0.0 && it.rows("payments").isEmpty() }) Text(t("Nothing is marked in this month yet."), color = Muted, modifier = Modifier.padding(horizontal = 16.dp))
    }
    val (gone, here) = list.partition { it.s("left_on").isNotEmpty() && it.s("left_on") < farmToday().toString() }
    val paid = list.flatMap { w -> w.rows("payments").map { w to it } }.sortedByDescending { it.second.s("date") }
    val parts = listOfNotNull(Part("days", "Days worked", here), Part("wages", "Wages", list.filter { it in here || it.optLong("owed") != 0L }),
        Part("paid", "Payments", paid), Part("left", "Left work", gone).takeIf { gone.isNotEmpty() })
    val part = parts.shown("workers")
    item { PartTabs("workers", parts, part) }
    when (part.id) {
        "paid" -> item {
            if (paid.isEmpty()) Empty(t("No payments in this month."), "💵")
            else Panel {
                LedgerLine(t("In all"), money(paid.sumOf { it.second.optLong("amount_minor") }, cur))
                paid.forEach { (w, p) -> HoldRow(m, true, t("Remove this payment? Its money entry goes too."), "worker-payments/" + p.s("id")) {
                    LedgerLine(w.s("name") + " · " + shortDay(p.s("date")), money(p.optLong("amount_minor"), cur), strong = false) } }
            }
        }
        "wages" -> {
            val owed = list.sumOf { maxOf(0L, it.optLong("owed")) }
            if (owed > 0) item { Panel { LedgerLine(t("You owe, in all"), money(owed, cur), Warn) } }
            items(part.rows.map { it as JSONObject }) { w -> WorkerCard(m, w, cur, wages = true) }
        }
        else -> items(part.rows.map { it as JSONObject }) { w -> WorkerCard(m, w, cur, wages = part.id == "left") }
    }
}

/** One worker: the days of the month, or the money. A tap on the name changes the details. */
@Composable
private fun WorkerCard(m: AppModel, w: JSONObject, cur: String, wages: Boolean) = Panel {
    Row(Modifier.fillMaxWidth().clickable { Ui.sheet = { c -> WorkerForm(m, w, c) } }, verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text("👷 " + w.s("name"), fontWeight = FontWeight.Bold)
            Text(money(w.optLong("rate_minor"), cur) + " " + t(if (w.s("pay") == "month") "a month" else "a day") + if (w.s("left_on").isNotEmpty()) " · " + t("left %s").format(shortDay(w.s("left_on"))) else "", fontSize = 13.sp, color = Muted)
        }
        Chevron()
    }
    LedgerLine(t("Days worked"), fmtQty(w.optDouble("month_days")), strong = false)
    if (!wages) {
        val parts = w.rows("days").groupingBy { it.optDouble("part") }.eachCount()
        val half = parts[0.5] ?: 0
        val off = parts[0.0] ?: 0
        if (half > 0) LedgerLine(t("Half day"), "$half", Muted, strong = false)
        if (off > 0) LedgerLine(t("Absent"), "$off", Muted, strong = false)
    }
    LedgerLine(t("Earned"), money(w.optLong("month_earned"), cur), strong = false)
    if (wages) {
        LedgerLine(t("Paid this month"), money(w.optLong("month_paid"), cur), strong = false)
        val owed = w.optLong("owed")
        LedgerLine(t(if (owed < 0) "Paid ahead, in all" else "You owe, in all"), money(kotlin.math.abs(owed), cur), if (owed > 0) Warn else Good)
        ButtonRow(Modifier.padding(top = 8.dp)) {
            PopButton({ Ui.sheet = { c -> PayForm(m, t("Pay %s").format(w.s("name")), maxOf(0, owed), "workers/${w.s("id")}/payments", t("Saved as a labour cost too."), c) } }) { ButtonText("💵 " + t("Pay")) }
            if (w.s("phone").isNotEmpty()) { val ctx = LocalContext.current; GhostButton({ runCatching { ctx.startActivity(Intent(Intent.ACTION_DIAL, Uri.fromParts("tel", w.s("phone"), null))) } }) { ButtonText("📞 " + t("Call")) } }
        }
    }
}

@Composable
private fun WorkerForm(m: AppModel, w: JSONObject?, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    var name by rememberSaveable { mutableStateOf(w?.s("name").orEmpty()) }
    var phone by rememberSaveable { mutableStateOf(w?.s("phone").orEmpty()) }
    var pay by rememberSaveable { mutableStateOf(w?.s("pay") ?: "day") }
    var rate by rememberSaveable { mutableStateOf(w?.optLong("rate_minor")?.takeIf { it > 0 }?.let { digits(it, cur) }.orEmpty()) }
    var from by rememberSaveable { mutableStateOf(w?.s("started_on") ?: farmToday().toString()) }
    var left by rememberSaveable { mutableStateOf(w?.s("left_on").orEmpty()) }
    val minor = toMinor(rate, cur)
    FormSheet(close, title = { Text("👷 " + t(if (w == null) "Add a worker" else "Change the worker")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            InputField(name, { name = it.take(60) }, label = { Text(t("Name")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            InputField(phone, { phone = it.take(20) }, label = { Text(t("Phone, optional")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone), modifier = Modifier.fillMaxWidth())
            Segments(listOf("day", "month"), pay, listOf { t(if (it == "day") "Paid by the day" else "Paid by the month") }, { pay = it })
            AmountField(t(if (pay == "day") "Pay for a day" else "Pay for a month"), rate, { rate = it }, cur, picks = "wage")
            DateField(t("Started on"), from, { from = it })
            if (w != null) DateField(t("Left on, if they left"), left, { left = it }, optional = true)
        }
    }, confirmButton = {
        PopButton({
            val b = JSONObject().put("name", name).put("phone", phone).put("pay", pay).put("rate_minor", minor).put("started_on", from).put("left_on", left).put("notes", w?.s("notes").orEmpty())
            m.change(t("Worker saved")) { a, f -> if (w == null) a.post("$f/workers", b) else a.put("$f/workers/${w.s("id")}", b) }; close()
        }, enabled = name.isNotBlank() && (minor ?: 0) > 0) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** One day for everybody: a full day unless changed. */
@Composable
private fun DayForm(m: AppModel, workers: List<JSONObject>, close: () -> Unit) {
    var date by rememberSaveable { mutableStateOf(farmToday().toString()) }
    val here = workers.filter { it.s("started_on") <= date && (it.s("left_on").isEmpty() || it.s("left_on") >= date) }
    val marked = remember { mutableStateMapOf<String, Double>() }
    fun part(w: JSONObject) = marked[date + w.s("id")] ?: w.rows("days").firstOrNull { it.s("date") == date }?.optDouble("part") ?: 1.0
    FormSheet(close, title = { Text("✅ " + t("Who worked")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            DateField(t("Day"), date, { date = it })
            if (here.isEmpty()) Text(t("Nobody was working for you on that day."), color = Muted)
            here.forEach { w ->
                Column { Text(w.s("name"), fontWeight = FontWeight.SemiBold)
                    Segments(listOf(1.0, 0.5, 0.0), part(w), listOf({ t(if (it == 1.0) "Full day" else if (it == 0.5) "Half day" else "Absent") }, { t(if (it == 1.0) "Full" else if (it == 0.5) "Half" else "Off") }), { marked[date + w.s("id")] = it }) }
            }
        }
    }, confirmButton = {
        PopButton({
            val days = JSONArray(here.map { w ->
                val was = w.rows("days").firstOrNull { it.s("date") == date }
                JSONObject().put("worker_id", w.s("id")).put("date", date).put("part", part(w)).put("extra_minor", was?.optLong("extra_minor") ?: 0L).put("note", was?.s("note").orEmpty())
            })
            m.change(t("Day saved")) { a, f -> a.post("$f/work-days", JSONObject().put("days", days)) }; close()
        }, enabled = here.isNotEmpty()) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** "Dec 2026". */
internal fun monthText(m: YearMonth): String = m.format(java.time.format.DateTimeFormatter.ofPattern("MMM yyyy", L.locale))
