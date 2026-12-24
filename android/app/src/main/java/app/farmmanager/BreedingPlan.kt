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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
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
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

// Planning breeding: the farmer says which animal and how many to sell each month, and the engine works back to the
// parents, the eggs or matings, the brooder, the room, the feed and a month-by-month chart.

/** What has been typed in the breeding planner. It lives in the model, so leaving the page loses nothing. */
class BreedForm {
    var kind by mutableStateOf("")
    var sell by mutableStateOf("")
    var weeks by mutableStateOf("")
    var females by mutableStateOf("")
    var feed by mutableStateOf("")
    val own = mutableStateMapOf<String, String>() // the farmer's own results, by the engine's names

    fun choose(id: String) { if (id != kind) { kind = id; weeks = ""; females = ""; own.clear() } }

    fun json(currency: String) = JSONObject().put("kind", kind).put("sell_month", sell.toIntOrNull() ?: 0).put("sale_days", 7 * (weeks.toIntOrNull() ?: 0))
        .put("females_per_male", females.toIntOrNull() ?: 0).put("feed_rate", toMinor(feed, currency) ?: 0L)
        .also { j -> own.forEach { (k, v) -> v.replace(',', '.').toDoubleOrNull()?.let { j.put(k, it) } } }

    /** Back to what was asked last time; [digits] is how many minor units make one of the currency. */
    fun fill(j: JSONObject, digits: Double) {
        fun whole(k: String, by: Int = 1) = j.optInt(k).takeIf { it > 0 }?.let { "${it / by}" } ?: ""
        kind = j.s("kind"); sell = whole("sell_month"); weeks = whole("sale_days", 7); females = whole("females_per_male")
        feed = j.optLong("feed_rate").takeIf { it > 0 }?.let { plainNumber(it / digits) } ?: ""
        own.clear(); ownResults.forEach { (k, _) -> if (j.optDouble(k, 0.0) > 0) own[k] = plainNumber(j.optDouble(k)) }
    }
}

private val ownResults = listOf("eggs_year" to "Eggs from one hen in a year", "hatch_pct" to "Chicks from 100 eggs set", "litters_year" to "Times one mother gives birth in a year",
    "young_born" to "Young born each time", "loss_pct" to "Young that die before you sell them, of 100")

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
    var mine by remember { mutableStateOf(f.own.isNotEmpty()) }
    val usualLoss = Math.round(1000 * (1 - (1 - kind.optDouble("brood_loss_pct") / 100) * (1 - kind.optDouble("grow_loss_pct") / 100))) / 10.0
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(t("Say what you want to sell every month. The app works back to the parents, eggs, brooder, room and feed you need."), fontSize = 14.sp, color = Muted)
                    ChipRow { kinds.forEach { k -> PickChip(k === kind, { f.choose(k.s("id")) }, label = { ChipText("${speciesIcon(k.s("species"))} ${t(k.s("name"))}") }) } }
                    InputField(f.sell, { f.sell = it.filter(Char::isDigit).take(6) }, label = { Text(t("How many do you want to sell each month?")) }, singleLine = true, keyboardOptions = digits, modifier = Modifier.fillMaxWidth())
                    InputField(f.weeks, { f.weeks = it.filter(Char::isDigit).take(2) }, label = { Text(t("Age when you sell them, in weeks")) }, singleLine = true,
                        supportingText = { Text(t("Usually %s").format(kind.optInt("sale_days") / 7)) }, keyboardOptions = digits, modifier = Modifier.fillMaxWidth())
                    InputField(f.females, { f.females = it.filter(Char::isDigit).take(2) }, label = { Text(t("Females with each male")) }, singleLine = true,
                        supportingText = { Text(t("Usually %s").format(kind.optInt("females_per_male"))) }, keyboardOptions = digits, modifier = Modifier.fillMaxWidth())
                    InputField(f.feed, { f.feed = decimal(it) }, label = { Text(t("A kg of feed") + " ($currency)") }, singleLine = true, keyboardOptions = decimals, modifier = Modifier.fillMaxWidth())
                    ChipRow { PickChip(mine, { mine = !mine; if (!mine) f.own.clear() }, label = { ChipText("📒 " + t("I know my own results")) }) }
                    if (mine) {
                        Text(t("Leave empty for the usual figures. Your own counts make the plan far better."), fontSize = 13.sp, color = Muted)
                        ownResults.forEach { (k, words) ->
                            val usual = if (k == "loss_pct") usualLoss else kind.optDouble(k, 0.0)
                            if (usual > 0) InputField(f.own[k].orEmpty(), { v -> decimal(v).let { if (it.isEmpty()) f.own.remove(k) else f.own[k] = it } }, label = { Text(t(words)) }, singleLine = true,
                                supportingText = { Text(t("Usually %s").format(plainNumber(usual))) }, keyboardOptions = decimals, modifier = Modifier.fillMaxWidth())
                        }
                    }
                    PopButton({ f.kind = kind.s("id"); m.workOutBreeding() }, Modifier.fillMaxWidth(), enabled = (f.sell.toIntOrNull() ?: 0) > 0 && !m.busy) { ButtonText("🥚 " + t("Show my breeding plan"), "🥚 " + t("Show my plan")) }
                }
            }
        }
    }
}

/** Stages of life, youngest first: one hue in five steps, checked against both card colours. */
private val stageSteps: List<Color>
    @Composable get() = (if (SchemeIsDark) listOf(0xFF1F5FB4, 0xFF357FD4, 0xFF5FA0EA, 0xFF92C2F6, 0xFFCBE1FB) else listOf(0xFF84B9F3, 0xFF5A9FEA, 0xFF3383DA, 0xFF2063B3, 0xFF123F7A)).map { Color(it) }

private fun whole(v: Int) = "%,d".format(v)
private fun kilos(v: Double) = (if (v < 10) fmtQty(v) else "%,.0f".format(v)) + " kg"

@Composable
private fun BreedResult(m: AppModel, p: JSONObject) {
    val currency = m.farm?.currency ?: "INR"
    val feet = inFeet(m.landInfo?.optString("area_unit"))
    val asked = p.getJSONObject("input"); val kind = p.getJSONObject("kind"); val parents = p.getJSONObject("parents")
    val cycle = p.getJSONObject("cycle"); val tot = p.getJSONObject("totals"); val hatching = p.optBoolean("hatching")
    val stages = p.optJSONArray("stages").list { getJSONObject(it) }
    val setOf = asked.optInt("females_per_male")
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel("${p.s("icon")} ${t(kind.s("name"))}") {
                Text(t("To sell %s every month").format(whole(asked.optInt("sell_month"))), fontWeight = FontWeight.Bold, fontSize = 20.sp)
                Field(t("Parents"), t("%1\$s females and %2\$s males").format(whole(parents.optInt("females")), whole(parents.optInt("males"))) + "\n" +
                    if (parents.optInt("sets") > 0) t("%1\$s sets, each with %2\$s females and 1 male").format(whole(parents.optInt("sets")), setOf) else t("1 male for every %s females").format(setOf))
                if (hatching) {
                    Field(t("Eggs to set each week"), whole(cycle.optInt("eggs_week")) + "\n" + t("%1\$s a month, from about %2\$s laid").format(whole(cycle.optInt("eggs_month")), whole(cycle.optInt("eggs_laid_month"))))
                    Field(t("The incubator must hold"), t("%s eggs").format(whole(cycle.optInt("incubator_eggs"))) + if (cycle.optInt("broody_hens") > 0) "\n" + t("or %s broody hens sitting at a time").format(whole(cycle.optInt("broody_hens"))) else "")
                } else Field(t("Matings each month"), whole(cycle.optInt("matings_month")))
                Field(if (hatching) t("Hatched each month") else t("Born each month"), whole(cycle.optInt("young_month")))
                Field(t("First sale"), t("%d weeks").format((tot.optInt("first_sale_days") + 6) / 7) + " " + if (hatching) t("after the first eggs are set") else t("after the first mating"))
                Field(t("Feed a month"), kilos(tot.optDouble("feed_kg_month")))
                Field(t("Feed for each one sold"), kilos(tot.optDouble("feed_each_kg")))
                Field(t("Under a roof"), surfaceText(tot.optDouble("covered_m2"), feet))
                if (tot.optDouble("open_m2") > 0) Field(t("Open ground"), surfaceText(tot.optDouble("open_m2"), feet))
                Field(t("Drinking water a day"), "%,.0f L".format(tot.optDouble("water_l_day")))
                if (tot.optLong("feed_cost_month") > 0) {
                    MoneyField(t("Feed cost a month"), money(tot.optLong("feed_cost_month"), currency))
                    MoneyField(t("Feed cost for each one sold"), money(tot.optLong("feed_cost_each"), currency))
                }
                if (parents.optInt("sets") > 0 && parents.optInt("can_sell") > asked.optInt("sell_month")) Note(t("Whole sets give a little more: up to %s a month.").format(whole(parents.optInt("can_sell"))))
                Note(t("The parents must be about %d weeks old to start. If you buy them younger, add that wait to the first sale.").format((parents.optInt("first_breed_days") + 6) / 7))
            }
            Panel("📅 " + t("Month by month")) {
                Text((if (hatching) t("Counted from the first eggs set. From month %d it repeats every month.") else t("Counted from the first matings. From month %d it repeats every month.")).format(tot.optInt("full_month")), fontSize = 13.sp, color = Muted)
                BreedChart(p, stages, hatching)
            }
            Panel("🌾 " + t("Feed for each stage of life")) {
                if (hatching) Stage(t("Eggs in the incubator"), t("%d days").format(kind.optInt("carry_days")), t("%s eggs").format(whole(cycle.optInt("incubator_eggs"))))
                stages.forEach { s ->
                    Stage(t(s.s("name")), t("Day %1\$d to %2\$d").format(s.optInt("from_days"), s.optInt("to_days")),
                        t("%1\$s at a time. Each eats %2\$s in this stage, all of them %3\$s a month.").format(whole(s.optInt("count")), kilos(s.optDouble("each_kg")), kilos(s.optDouble("month_kg"))) + "\n" + t(s.s("feed")))
                }
                Stage(t("Parents"), whole(parents.optInt("females") + parents.optInt("males")), kilos(tot.optDouble("parents_feed_kg_month")) + " " + t("a month"))
                if (kind.s("species") in setOf("rabbit", "goat", "sheep")) Note(t("Green and dry fodder come on top of this."))
            }
            Panel("🏠 " + t("Room they need")) {
                p.optJSONArray("spaces").list { getJSONObject(it) }.forEach { s ->
                    val roof = surfaceText(s.optDouble("covered_m2"), feet)
                    val open = s.optDouble("open_m2")
                    val set = s.optDouble("set_m2", 0.0)
                    Stage(when (s.s("id")) { "parents" -> t("Parents"); "brooder" -> t("Brooder"); else -> t("Growing young") }, whole(s.optInt("count")),
                        (if (s.s("id") == "brooder") t("%s of warm floor").format(roof) else if (s.optInt("tiers") > 0) t("%s of cages, one above another").format(roof) else t("%s under a roof").format(roof)) +
                            (if (open > 0) "\n" + t("%s of open ground").format(surfaceText(open, feet)) else "") +
                            if (set > 0) "\n" + t("Each set: %s").format(surfaceText(set, feet)) + (if (s.optDouble("set_open_m2", 0.0) > 0) " + " + t("%s of open ground").format(surfaceText(s.optDouble("set_open_m2"), feet)) else "") else "")
                }
                if (hatching) {
                    Field(t("Feeder in the brooder"), if (feet) "${fmtQty(Math.round(cycle.optDouble("brooder_feeder_cm") / 3.048) / 10.0)} " + t("ft") else "${cycle.optInt("brooder_feeder_cm")} " + t("cm"))
                    Field(t("Drinkers in the brooder"), whole(cycle.optInt("brooder_drinkers")))
                    if (cycle.optInt("nest_boxes") > 0) Field(t("Nest boxes"), whole(cycle.optInt("nest_boxes")))
                }
                Note(t("Paths between cages and pens are extra."))
            }
            Panel("🧬 " + t("Keep the family healthy")) {
                Text(t("Each year, replace about %1\$s females and %2\$s males as they grow old. The plan already keeps enough young females for this.").format(whole(parents.optInt("new_females_year")), whole(parents.optInt("new_males_year"))))
                Note(t("Never use a son or brother as the new male. Swap males between sets, or bring them from another farm."))
                Note(t(kind.s("note")))
            }
            Advice("🧰 " + t("What else you need"), kind.optJSONArray("needs"))
            val vaccines = p.optJSONArray("vaccines").list { getJSONObject(it) }
            if (vaccines.isNotEmpty()) Panel("💉 " + t("Vaccines before they are sold")) { vaccines.forEach { v -> Stage(v.s("name"), t("From day %d").format(v.optInt("age_days")), v.s("disease").takeIf { it != v.s("name") }.orEmpty()) } }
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

/** One line of a list: a name, a short figure at the right edge, and the detail below. */
@Composable
private fun Stage(name: String, figure: String, detail: String) = Column(Modifier.fillMaxWidth().padding(vertical = 5.dp)) {
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(name, fontWeight = FontWeight.SemiBold)
        Text(figure, color = Muted)
    }
    if (detail.isNotEmpty()) Text(detail, fontSize = 13.sp, color = Muted)
}

/** The young on the farm each month, stacked by age with the youngest at the bottom. Tap a bar for its figures; the same figures are listed below. */
@Composable
private fun BreedChart(p: JSONObject, stages: List<JSONObject>, hatching: Boolean) {
    val months = p.optJSONArray("months").list { getJSONObject(it) }
    var picked by remember(p) { mutableIntStateOf(months.lastIndex) }
    val max = months.maxOf { it.optInt("alive") }.coerceAtLeast(1)
    val steps = stageSteps
    val base = MaterialTheme.colorScheme.outlineVariant
    val mark = MaterialTheme.colorScheme.onSurface
    fun told(x: JSONObject) = (if (hatching) t("%1\$s eggs set, %2\$s hatched").format(whole(x.optInt("eggs")), whole(x.optInt("born"))) else t("%1\$s matings, %2\$s born").format(whole(x.optInt("mated")), whole(x.optInt("born")))) +
        "\n" + t("%1\$s young on the farm, %2\$s sold, %3\$s of feed").format(whole(x.optInt("alive")), whole(x.optInt("sold")), kilos(x.optDouble("feed_kg")))
    val sel = months[picked]
    FlowRow(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        stages.forEachIndexed { i, s ->
            Row(verticalAlignment = Alignment.CenterVertically) {
                Spacer(Modifier.size(11.dp).background(steps[i % steps.size], RoundedCornerShape(3.dp)))
                Text(" " + t(s.s("name")), fontSize = 12.sp)
            }
        }
    }
    Text(whole(max), fontSize = 11.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
    val desc = t("Month %d").format(picked + 1) + ": " + told(sel)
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
    Text(t("Month %d").format(picked + 1), fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 4.dp))
    Text(told(sel), fontSize = 13.sp)
    Text(t("Tap a bar to see the month."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(bottom = 6.dp))
    months.forEachIndexed { i, x ->
        Row(Modifier.fillMaxWidth().padding(vertical = 4.dp)) {
            Text("${i + 1}", fontWeight = FontWeight.Bold, modifier = Modifier.width(textColumn(32.dp)))
            Text(told(x), fontSize = 13.sp, color = Muted, modifier = Modifier.weight(1f))
        }
    }
}
