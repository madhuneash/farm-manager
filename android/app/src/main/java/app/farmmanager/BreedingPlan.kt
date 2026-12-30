package app.farmmanager

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

// Planning breeding: the farmer says which animal and how many to sell in a month, quarter, half-year or year, and the engine works back to the
// parents, the eggs or matings, the brooder, the room, the feed and a month-by-month chart.

/** What has been typed in the breeding planner. It lives in the model, so leaving the page loses nothing. */
class BreedForm {
    var kind by mutableStateOf("")
    var sell by mutableStateOf("")
    var per by mutableStateOf("month")
    var weeks by mutableStateOf("")
    var females by mutableStateOf("")
    var feed by mutableStateOf("")
    val own = mutableStateMapOf<String, String>() // the farmer's own results, by the engine's names

    fun choose(id: String) { if (id != kind) { kind = id; weeks = ""; females = ""; own.clear() } }

    fun json(currency: String) = JSONObject().put("kind", kind).put("sell", sell.toIntOrNull() ?: 0).put("per", per).put("sale_days", 7 * (weeks.toIntOrNull() ?: 0))
        .put("females_per_male", females.toIntOrNull() ?: 0).put("feed_rate", toMinor(feed, currency) ?: 0L)
        .also { j -> own.forEach { (k, v) -> v.replace(',', '.').toDoubleOrNull()?.let { j.put(k, it) } } }

    /** Back to what was asked last time; [digits] is how many minor units make one of the currency. */
    fun fill(j: JSONObject, digits: Double) {
        fun whole(k: String, by: Int = 1) = j.optInt(k).takeIf { it > 0 }?.let { "${it / by}" } ?: ""
        kind = j.s("kind"); sell = whole("sell").ifEmpty { whole("sell_month") }; per = j.s("per").ifEmpty { "month" }; weeks = whole("sale_days", 7); females = whole("females_per_male")
        feed = j.optLong("feed_rate").takeIf { it > 0 }?.let { plainNumber(it / digits) } ?: ""
        own.clear(); ownResults("").forEach { (k, _) -> if (j.optDouble(k, 0.0) > 0) own[k] = plainNumber(j.optDouble(k)) }
    }
}

/** How often the farmer sells: the engine's name, the choice in the list, and the words after a number. */
private val periods = listOf(Triple("month", "Every month", "every month"), Triple("quarter", "Every 3 months", "every 3 months"), Triple("half", "Every 6 months", "every 6 months"), Triple("year", "Every year", "every year"))

private val groups = listOf("poultry" to "Poultry", "livestock" to "Livestock", "bees" to "Bees", "fish_edible" to "Fish and prawns for food", "fish_ornamental" to "Aquarium fish")

/** The farmer's own results, by the engine's names, in the words that suit the animal. */
private fun ownResults(mode: String) = listOf("eggs_year" to "Eggs from one hen in a year", "hatch_pct" to "Chicks from 100 eggs set",
    "litters_year" to when (mode) { "fish" -> "Times one female spawns in a year"; "bees" -> "New colonies from one colony in a year"; else -> "Times one mother gives birth in a year" },
    "young_born" to if (mode == "fish") "Young from one spawning" else "Young born each time",
    "loss_pct" to if (mode == "bees") "New colonies that die before you sell them, of 100" else "Young that die before you sell them, of 100").filter { mode != "bees" || it.first != "young_born" }

@Composable
fun BreedingScreen(m: AppModel) {
    val plan = m.breedPlan
    if (m.breedAsking || plan == null) BreedQuestions(m) else BreedResult(m, plan)
}

@Composable
private fun BreedQuestions(m: AppModel) {
    val f = m.breedForm
    val kinds = m.breedGuide?.optJSONArray("kinds").list { getJSONObject(it) }.ifEmpty { return Loading() }
    val kind = kinds.firstOrNull { it.s("id") == f.kind } ?: kinds.first()
    val currency = m.farm?.currency ?: "INR"
    val digits = KeyboardOptions(keyboardType = KeyboardType.Number)
    val decimals = KeyboardOptions(keyboardType = KeyboardType.Decimal)
    val mode = kind.s("mode")
    var mine by remember { mutableStateOf(f.own.isNotEmpty()) }
    val usualLoss = Math.round(1000 * (1 - (1 - kind.optDouble("brood_loss_pct") / 100) * (1 - kind.optDouble("grow_loss_pct") / 100))) / 10.0
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(t("Say what you want to sell and how often. The app works back to the parents, young, room and feed you need."), fontSize = 14.sp, color = Muted)
                    PickField(t("Animal"), kind.s("id"), groups.flatMap { (g, words) -> kinds.filter { it.s("group") == g }.map { Choice(it.s("id"), "${it.s("icon")} ${t(it.s("name"))}", t(words)) } }) { f.choose(it) }
                    InputField(f.sell, { f.sell = it.filter(Char::isDigit).take(6) }, label = { Text(t("How many to sell")) }, singleLine = true, keyboardOptions = digits, modifier = Modifier.fillMaxWidth(), picks = "count")
                    PickField(t("How often"), f.per, periods.map { Choice(it.first, t(it.second)) }) { f.per = it }
                    InputField(f.weeks, { f.weeks = it.filter(Char::isDigit).take(3) }, label = { Text(t("Age when you sell them, in weeks")) }, singleLine = true,
                        supportingText = { Text(t("Usually %s").format(kind.optInt("sale_days") / 7)) }, keyboardOptions = digits, modifier = Modifier.fillMaxWidth(), picks = "weeks", first = listOf(plainNumber(kind.optInt("sale_days") / 7.0)))
                    if (mode != "bees" && kind.optInt("males_each") == 0) InputField(f.females, { f.females = it.filter(Char::isDigit).take(2) }, label = { Text(t("Females with each male")) }, singleLine = true,
                        supportingText = { Text(t("Usually %s").format(kind.optInt("females_per_male"))) }, keyboardOptions = digits, modifier = Modifier.fillMaxWidth(), picks = "females", first = listOf(kind.optInt("females_per_male").toString()))
                    InputField(f.feed, { f.feed = decimal(it) }, label = { Text(t("A kg of feed") + " ($currency)") }, singleLine = true, keyboardOptions = decimals, modifier = Modifier.fillMaxWidth(), picks = "feed_rate")
                    ChipRow { PickChip(mine, { mine = !mine; if (!mine) f.own.clear() }, label = { ChipText("📒 " + t("I know my own results")) }) }
                    if (mine) {
                        Text(t("Leave empty for the usual figures. Your own counts make the plan far better."), fontSize = 13.sp, color = Muted)
                        ownResults(mode).forEach { (k, words) ->
                            val usual = if (k == "loss_pct") usualLoss else kind.optDouble(k, 0.0)
                            if (usual > 0) InputField(f.own[k].orEmpty(), { v -> decimal(v).let { if (it.isEmpty()) f.own.remove(k) else f.own[k] = it } }, label = { Text(t(words)) }, singleLine = true,
                                supportingText = { Text(t("Usually %s").format(plainNumber(usual))) }, keyboardOptions = decimals, modifier = Modifier.fillMaxWidth(), picks = ownKeys[k] ?: k, first = listOf(plainNumber(usual)))
                        }
                    }
                    PopButton({ f.kind = kind.s("id"); m.workOutBreeding() }, Modifier.fillMaxWidth(), enabled = (f.sell.toIntOrNull() ?: 0) > 0 && !m.busy) { ButtonText("🧮 " + t("Show my breeding plan"), "🧮 " + t("Show my plan")) }
                }
            }
        }
    }
}

/** Stages of life, youngest first: one hue in five steps, checked against both card colours. */
private val stageSteps: List<Color>
    @Composable get() = (if (SchemeIsDark) listOf(0xFF1F5FB4, 0xFF357FD4, 0xFF5FA0EA, 0xFF92C2F6, 0xFFCBE1FB) else listOf(0xFF84B9F3, 0xFF5A9FEA, 0xFF3383DA, 0xFF2063B3, 0xFF123F7A)).map { Color(it) }

private fun whole(v: Int) = "%,d".format(v)
private fun kilos(v: Double) = when { v <= 0 -> "0 kg"; v < 0.1 -> fmtQty(Math.round(v * 10_000) / 10.0) + " g"; v < 10 -> fmtQty(Math.round(v * 100) / 100.0) + " kg"; else -> "%,.0f kg".format(v) }

@Composable
private fun BreedResult(m: AppModel, p: JSONObject) {
    val currency = m.farm?.currency ?: "INR"
    val feet = inFeet(m.landInfo?.optString("area_unit"))
    val asked = p.getJSONObject("input"); val kind = p.getJSONObject("kind"); val parents = p.getJSONObject("parents")
    val cycle = p.getJSONObject("cycle"); val tot = p.getJSONObject("totals"); val hatching = p.optBoolean("hatching")
    val stages = p.optJSONArray("stages").list { getJSONObject(it) }
    val fish = kind.s("mode") == "fish"; val bees = kind.s("mode") == "bees"
    val every = t(periods.first { it.first == asked.s("per") }.third)
    val often = t(periods.first { it.first == asked.s("per") }.second) // the same words at the start of a line
    val females = parents.optInt("females"); val males = parents.optInt("males"); val sets = parents.optInt("sets"); val setOf = asked.optInt("females_per_male")
    val each = kind.optInt("males_each")
    fun area(o: JSONObject, k: String) = surfaceText(o.optDouble(k), feet)
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel("${p.s("icon")} ${t(kind.s("name"))}") {
                Text(t("To sell %1\$s %2\$s").format(whole(asked.optInt("sell")), every), fontWeight = FontWeight.Bold, fontSize = 20.sp, modifier = Modifier.padding(bottom = 4.dp))
                if (bees) Line(t("Strong colonies to divide"), whole(females)) else {
                    Line(t("Females"), whole(females), if (sets > 0) t("%1\$s sets, each with %2\$s females and 1 male").format(whole(sets), setOf) else if (each > 0) t("%s males for every female").format(each) else t("1 male for every %s females").format(setOf))
                    Line(t("Males"), whole(males))
                }
                if (hatching) {
                    Line(t("Eggs to set each week"), whole(cycle.optInt("eggs_week")), t("%1\$s %2\$s, from about %3\$s laid").format(whole(cycle.optInt("eggs")), every, whole(cycle.optInt("eggs_laid"))))
                    Line(t("Eggs the incubator must hold"), whole(cycle.optInt("incubator_eggs")), if (cycle.optInt("broody_hens") > 0) t("or %s broody hens sitting at a time").format(whole(cycle.optInt("broody_hens"))) else "")
                } else if (fish) Line(t("Spawnings needed"), whole(cycle.optInt("matings")), often + ". " + t("One gives about %s young.").format(whole(asked.optDouble("young_born").toInt())))
                else if (!bees) Line(t("Matings"), whole(cycle.optInt("matings")), often)
                Line(when { bees -> t("New colonies"); hatching || fish -> t("Hatched"); else -> t("Born") }, whole(cycle.optInt("young")), often + ". " + t("%s of 100 die before the sale.").format(plainNumber(asked.optDouble("loss_pct"))))
                Line(t("First sale after"), t("%d weeks").format((tot.optInt("first_sale_days") + 6) / 7), when { hatching -> t("after the first eggs are set"); fish -> t("after the first spawning"); bees -> t("after the first colonies are divided"); else -> t("after the first mating") })
                Line(t("Feed a month"), kilos(tot.optDouble("feed_kg_month")))
                Line(t("Feed for each one sold"), kilos(tot.optDouble("feed_each_kg")), t("The parents' feed is included."))
                if (tot.optLong("feed_cost_month") > 0) {
                    Line(t("Feed cost a month"), money(tot.optLong("feed_cost_month"), currency))
                    Line(t("Feed cost for each one sold"), money(tot.optLong("feed_cost_each"), currency))
                }
                if (tot.optDouble("covered_m2") > 0) Line(t("Under a roof"), area(tot, "covered_m2"))
                if (tot.optDouble("open_m2") > 0) Line(t("Open ground"), area(tot, "open_m2"))
                if (tot.optDouble("water_m2") > 0) Line(t("Pond or tank surface"), area(tot, "water_m2"))
                if (tot.optDouble("water_l_day") > 0) Line(t("Drinking water a day"), "%,.0f L".format(tot.optDouble("water_l_day")))
                if (sets > 0 && parents.optInt("can_sell") > asked.optInt("sell")) Note(t("Whole sets give a little more: up to %1\$s %2\$s.").format(whole(parents.optInt("can_sell")), every))
                if (!bees) Note(t("The parents must be about %d weeks old to start. If you buy them younger, add that wait to the first sale.").format((parents.optInt("first_breed_days") + 6) / 7))
            }
            Panel("📅 " + t("Month by month")) {
                Text(when { hatching -> t("Counted from the first eggs set. From month %d it repeats."); fish -> t("Counted from the first spawning. From month %d it repeats."); bees -> t("Counted from the first division. From month %d it repeats."); else -> t("Counted from the first matings. From month %d it repeats.") }.format(tot.optInt("full_month")), fontSize = 13.sp, color = Muted)
                BreedChart(p, stages, hatching, fish, bees)
            }
            Panel("🌾 " + t("Feed for each stage of life")) {
                if (hatching) Line(t("Eggs in the incubator"), whole(cycle.optInt("incubator_eggs")), t("%d days").format(kind.optInt("carry_days")))
                stages.forEach { s ->
                    Line(t(s.s("name")).replaceFirstChar { it.uppercase() }, t("%s at a time").format(whole(s.optInt("count"))), t("Day %1\$d to %2\$d").format(s.optInt("from_days"), s.optInt("to_days")) + ". " +
                        t("Each eats %1\$s in this stage, all of them %2\$s a month.").format(kilos(s.optDouble("each_kg")), kilos(s.optDouble("month_kg"))) + "\n" + t(s.s("feed")))
                }
                Line(if (bees) t("Colonies to divide") else t("Parents"), whole(females + males), t("%s of feed a month").format(kilos(tot.optDouble("parents_feed_kg_month"))))
                if (kind.s("species") in setOf("rabbit", "goat", "sheep", "cow", "buffalo", "horse")) Note(t("Green and dry fodder come on top of this."))
            }
            Panel("🏠 " + t("Room they need")) {
                p.optJSONArray("spaces").list { getJSONObject(it) }.forEach { s ->
                    val young = s.s("id") == "brooder"; val open = s.optDouble("open_m2") > 0
                    Line(when { s.s("id") == "parents" -> if (bees) t("Colonies to divide") else t("Parents"); young -> if (fish) t("Newly hatched") else t("Brooder"); else -> if (bees) t("New colonies") else t("Growing young") },
                        area(s, if (bees) "open_m2" else "covered_m2"),
                        t("For %s").format(whole(s.optInt("count"))) + ": " + when { bees -> t("open ground for the boxes"); s.optBoolean("water") -> t("pond or tank surface"); young -> t("warm floor"); s.optInt("tiers") > 0 -> t("cages, one above another"); else -> t("under a roof") } +
                            (if (open && !bees) "\n" + t("%s of open ground").format(area(s, "open_m2")) else "") +
                            if (s.optDouble("set_m2", 0.0) > 0) "\n" + t("Each set: %s").format(area(s, "set_m2")) + (if (s.optDouble("set_open_m2", 0.0) > 0) " + " + t("%s of open ground").format(area(s, "set_open_m2")) else "") else "")
                }
                if (hatching) {
                    Line(t("Feeder in the brooder"), if (feet) "${fmtQty(Math.round(cycle.optDouble("brooder_feeder_cm") / 3.048) / 10.0)} " + t("ft") else "${cycle.optInt("brooder_feeder_cm")} " + t("cm"))
                    Line(t("Drinkers in the brooder"), whole(cycle.optInt("brooder_drinkers")))
                    if (cycle.optInt("nest_boxes") > 0) Line(t("Nest boxes"), whole(cycle.optInt("nest_boxes")))
                }
                if (!fish && !bees) Note(t("Paths between cages and pens are extra."))
            }
            Panel("🧬 " + t("Keep the family healthy")) {
                if (bees) Line(t("Old colonies to replace each year"), whole(parents.optInt("new_females_year"))) else {
                    Line(t("New females each year"), whole(parents.optInt("new_females_year")), t("The plan already keeps enough young females for this."))
                    Line(t("New males each year"), whole(parents.optInt("new_males_year")))
                    Note(t("Never use a son or brother as the new male. Swap males between sets, or bring them from another farm."))
                }
                Note(t(kind.s("note")))
            }
            Advice("🧰 " + t("What else you need"), kind.optJSONArray("needs"))
            val vaccines = p.optJSONArray("vaccines").list { getJSONObject(it) }
            if (vaccines.isNotEmpty()) Panel("💉 " + t("Vaccines before they are sold")) { vaccines.forEach { v -> Line(v.s("name"), t("Day %d").format(v.optInt("age_days")), v.s("disease").takeIf { it != v.s("name") }.orEmpty()) } }
            Advice("✅ " + t("What to do first"), p.optJSONArray("steps"), numbered = true)
            Panel {
                Text(t(p.s("note")), fontSize = 12.sp, color = Muted)
                val from = kind.optJSONArray("sources").list { java.net.URI(getString(it)).host }.distinct()
                Text(if (from.isEmpty()) t("These are typical values without a checked source.") else t("Some figures come from: %s. The rest are typical values.").format(from.joinToString(", ")), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
                PopButton({ m.breedAsking = true }, Modifier.fillMaxWidth().padding(top = 10.dp)) { ButtonText("✏️ " + t("Change my answers")) }
            }
        }
    }
}

@Composable
private fun Note(words: String) = Text(words, fontSize = 13.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))

/** One line of a card: its name at the left edge, its figure at the right edge, and any detail full width below. Every line on these cards is this one, so they line up. */
@Composable
private fun Line(name: String, figure: String, detail: String = "") = Column(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(name, Modifier.weight(1f).alignByBaseline())
        Text(figure, Modifier.widthIn(max = (LocalConfiguration.current.screenWidthDp * 0.46f).dp).alignByBaseline(), fontWeight = FontWeight.Bold, textAlign = TextAlign.End, style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"))
    }
    if (detail.isNotEmpty()) Text(detail, fontSize = 13.sp, color = Muted, lineHeight = 18.sp)
}

/** The young on the farm each month, stacked by age with the youngest at the bottom. Tap a bar for its figures; the same figures are listed below. */
@Composable
private fun BreedChart(p: JSONObject, stages: List<JSONObject>, hatching: Boolean, fish: Boolean, bees: Boolean) {
    val months = p.optJSONArray("months").list { getJSONObject(it) }
    var picked by remember(p) { mutableIntStateOf(months.lastIndex) }
    val max = months.maxOf { it.optInt("alive") }.coerceAtLeast(1)
    val steps = stageSteps
    val base = MaterialTheme.colorScheme.outlineVariant
    val mark = MaterialTheme.colorScheme.onSurface
    fun named(x: JSONObject) = if (x.optInt("to") > x.optInt("month")) t("Months %1\$d to %2\$d").format(x.optInt("month"), x.optInt("to")) else t("Month %d").format(x.optInt("month"))
    fun sold(x: JSONObject) = t("%s sold").format(whole(x.optInt("sold")))
    fun told(x: JSONObject): String {
        val born = whole(x.optInt("born")); val mated = whole(x.optInt("mated"))
        return when { hatching -> t("%1\$s eggs set, %2\$s hatched").format(whole(x.optInt("eggs")), born); fish -> t("%s hatched").format(born); bees -> t("%1\$s colonies divided, %2\$s new ones").format(mated, born); else -> t("%1\$s matings, %2\$s born").format(mated, born) } +
            "\n" + (if (bees) t("%1\$s new colonies on the farm, %2\$s of feed") else t("%1\$s young on the farm, %2\$s of feed")).format(whole(x.optInt("alive")), kilos(x.optDouble("feed_kg")))
    }
    val sel = months[picked]
    FlowRow(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        stages.forEachIndexed { i, s ->
            Row(verticalAlignment = Alignment.CenterVertically) {
                Spacer(Modifier.size(11.dp).background(steps[i % steps.size], RoundedCornerShape(3.dp)))
                Text(" " + t(s.s("name")).replaceFirstChar { it.uppercase() }, fontSize = 12.sp)
            }
        }
    }
    Text(whole(max), fontSize = 11.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
    val desc = named(sel) + ": " + sold(sel) + ", " + told(sel)
    Canvas(Modifier.fillMaxWidth().height(150.dp).semantics { contentDescription = desc }.pointerInput(p) {
        detectTapGestures { at -> picked = (at.x / (size.width / months.size)).toInt().coerceIn(0, months.lastIndex) }
    }) {
        val slot = size.width / months.size
        val bar = (slot * 0.66f).coerceAtMost(40.dp.toPx())
        val gap = 2.dp.toPx()
        val foot = size.height - 4.dp.toPx()
        for (g in listOf(0f, 0.5f, 1f)) drawLine(base, Offset(0f, foot * (1 - g)), Offset(size.width, foot * (1 - g)), 1.dp.toPx())
        months.forEachIndexed { j, x ->
            val left = slot * j + (slot - bar) / 2
            val heads = x.optJSONArray("stages").list { getInt(it) }
            val top = heads.indexOfLast { it > 0 }
            var under = 0
            heads.forEachIndexed { i, n ->
                if (n <= 0) return@forEachIndexed
                val low = foot * (1 - under.toFloat() / max)
                under += n
                val h = (foot * n / max - if (i == top) 0f else gap).coerceAtLeast(1f)
                val r = if (i == top) 4.dp.toPx().coerceAtMost(h) else 0f
                val color = steps[i % steps.size]
                drawRoundRect(color, Offset(left, low - h), Size(bar, h), CornerRadius(r, r))
                if (r > 0 && h > r) drawRect(color, Offset(left, low - h + r), Size(bar, h - r)) // square below
            }
            if (j == picked) drawRect(mark, Offset(left, size.height - 2.dp.toPx()), Size(bar, 2.dp.toPx()))
        }
    }
    Line(named(sel), sold(sel), told(sel))
    Text(t("Tap a bar to see its figures."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(bottom = 6.dp))
    months.forEach { x -> HorizontalDivider(color = base); Line(named(x), sold(x), told(x)) }
}
