package app.farmmanager

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONArray
import org.json.JSONObject

// Planning a farm that isn't there yet: the farmer says how much land there is and which animals they want, and the
// engine answers with a blueprint, how many fit, their feed and water, and what to do first.

/** What has been typed in the planner. It lives in the model, so leaving the page loses nothing. */
class PlanForm {
    var name by mutableStateOf("")
    var unit by mutableStateOf("cent")
    val pieces = mutableStateListOf(PieceForm()) // the land; pieces that don't touch are planned one by one
    var road by mutableStateOf("south")
    var coastal by mutableStateOf(false)
    var wet by mutableStateOf(false)
    var rate by mutableStateOf("")
    var feed by mutableStateOf("")
    val counts = mutableStateMapOf<String, String>() // the animals chosen, each with how many; "" = as many as fit
    val systems = mutableStateMapOf<String, String>()
    val tiers = mutableStateMapOf<String, Int>() // cages one above another, where the farmer chose

    val feet get() = inFeet(unit)
    private val metre get() = if (feet) FEET else 1.0
    val ready get() = counts.isNotEmpty() && pieces.all { it.ready }

    fun landJson() = JSONArray(pieces.map { it.json(metre, unitM2(unit)) })

    fun json(currency: String) = JSONObject().put("name", name.trim()).put("road", road).put("coastal", coastal).put("wet", wet)
        .put("pieces", landJson())
        .put("build_rate", Math.round((toMinor(rate, currency) ?: 0L) / metre / metre)).put("feed_rate", toMinor(feed, currency) ?: 0L)
        .put("animals", JSONArray(counts.keys.sorted().map { k -> JSONObject().put("species_id", k).put("system", systems[k] ?: "").put("tiers", tiers[k] ?: 0).put("count", counts[k]?.toIntOrNull() ?: 0) }))

    fun clear(landUnit: String?) {
        name = ""; unit = landUnit?.ifEmpty { null } ?: "cent"; pieces.clear(); pieces.add(PieceForm()); road = "south"
        coastal = false; wet = false; rate = ""; feed = ""; counts.clear(); systems.clear(); tiers.clear()
    }

    fun fill(p: JSONObject, landUnit: String?, digits: Double) {
        clear(landUnit)
        name = p.s("name"); road = p.s("road").ifEmpty { "south" }; coastal = p.optBoolean("coastal"); wet = p.optBoolean("wet")
        p.optJSONArray("pieces").list { getJSONObject(it) }.takeIf { it.isNotEmpty() }?.let { l -> pieces.clear(); pieces.addAll(l.map { PieceForm.from(it, feet, unit) }) }
        fun price(v: Double) = if (v > 0) plainNumber(Math.round(v / digits * 100) / 100.0) else ""
        rate = price(p.optDouble("build_rate", 0.0) * metre * metre); feed = price(p.optDouble("feed_rate", 0.0))
        p.optJSONArray("animals").list { getJSONObject(it) }.forEach { a ->
            counts[a.s("species_id")] = a.optInt("count").takeIf { it > 0 }?.toString() ?: ""
            systems[a.s("species_id")] = a.s("system")
            if (a.optInt("tiers") > 0) tiers[a.s("species_id")] = a.optInt("tiers")
        }
    }
}

private val roads = listOf("north" to "North", "east" to "East", "south" to "South", "west" to "West")

@Composable
fun PlannerScreen(m: AppModel) {
    val plan = m.plan
    if (m.planAsking || plan == null) PlanQuestions(m) else PlanResult(m, plan)
}

@Composable
private fun PlanQuestions(m: AppModel) {
    val f = m.planForm
    val currency = m.farm?.currency ?: "INR"
    val guide = m.housing?.optJSONObject("guide") ?: return Loading()
    val decimalKeys = KeyboardOptions(keyboardType = KeyboardType.Decimal)
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel {
                Text(t("Tell the app how much land you have for animals and which ones you want. It draws the farm for you: the sheds, their size and direction, how many animals fit, and how much feed and water they need."), fontSize = 14.sp, color = Muted)
            }
            Panel("1 · " + t("The land for your animals")) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(t("Give the sides as you would measure them with a tape. Land in separate places goes in as separate pieces."), fontSize = 13.sp, color = Muted)
                    ChipRow { areaUnits.forEach { (k, _) -> PickChip(f.unit == k, { f.unit = k }, label = { ChipText(t(unitName(k))) }) } }
                    LandPieces(m, f)
                    Text(t("Which side is the road on?"), fontWeight = FontWeight.Bold)
                    ChipRow { roads.forEach { (k, n) -> PickChip(f.road == k, { f.road = k }, label = { ChipText(t(n)) }) } }
                    Text(t("About the place"), fontWeight = FontWeight.Bold)
                    ChipRow {
                        PickChip(f.coastal, { f.coastal = !f.coastal }, label = { ChipText("🌀 " + t("Near the sea")) })
                        PickChip(f.wet, { f.wet = !f.wet }, label = { ChipText("🌧️ " + t("Water stands in the rains"), "🌧️ " + t("Wet land")) })
                    }
                }
            }
            Panel("2 · " + t("Which animals do you want?")) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    val kinds = guide.optJSONArray("ways").list { getJSONObject(it).s("species") }.distinct()
                    var fishToo by rememberSaveable { mutableStateOf(false) } // two dozen kinds of fish stay behind one chip
                    val fishShown = fishToo || f.counts.keys.any { isFish(it) }
                    ChipRow { kinds.filter { fishShown || !isFish(it) }.forEach { k ->
                        PickChip(k in f.counts, { if (k in f.counts) { f.counts.remove(k); f.systems.remove(k); f.tiers.remove(k) } else f.counts[k] = "" }, label = { ChipText("${speciesIcon(k)} ${t(speciesName(k))}") })
                    }
                        if (!fishShown) PickChip(false, { fishToo = true }, label = { ChipText("🐟 " + t("Fish") + " …") })
                    }
                    kinds.filter { it in f.counts }.forEach { k ->
                        Text("${speciesIcon(k)} ${t(speciesName(k))}", fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 6.dp))
                        InputField(f.counts[k].orEmpty(), { f.counts[k] = it.filter(Char::isDigit).take(6) }, label = { Text(t("How many")) }, placeholder = { Text(t("As many as fit")) }, singleLine = true,
                            supportingText = { Text(t("Leave empty for as many as fit.")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "count")
                        val ways = waysFor(guide, k)
                        if (ways.size > 1) ChipRow { ways.forEach { w -> PickChip((f.systems[k]?.ifEmpty { null } ?: ways.first().s("id")) == w.s("id"), { f.systems[k] = w.s("id"); f.tiers.remove(k) }, label = { ChipText(t(w.s("name"))) }) } }
                        val way = ways.firstOrNull { it.s("id") == f.systems[k] } ?: ways.first()
                        if (way.optInt("max_tiers") > 0) {
                            Text(t("Cages one above another"), fontSize = 14.sp)
                            ChipRow { (1..way.optInt("max_tiers")).forEach { n -> PickChip((f.tiers[k] ?: way.optInt("tiers")) == n, { f.tiers[k] = n }, label = { ChipText(if (n == 1) t("One tier") else t("%d tiers").format(n)) }) } }
                        }
                    }
                }
            }
            Panel("3 · " + t("Prices near you (optional)")) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    InputField(f.rate, { f.rate = decimal(it) }, label = { Text((if (f.feet) t("Building a square foot of shed") else t("Building a square metre of shed")) + " ($currency)") }, singleLine = true,
                        supportingText = { Text(t("Ask a local builder. Prices differ a lot from place to place.")) }, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth(), picks = "build_rate")
                    InputField(f.feed, { f.feed = decimal(it) }, label = { Text(t("A kg of feed") + " ($currency)") }, singleLine = true, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth(), picks = "feed_rate")
                    InputField(f.name, { f.name = it.take(60) }, label = { Text(t("A name for this plan (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "plan_name")
                    if (!f.ready) Text(t("Give the sides of the land and choose at least one animal."), fontSize = 13.sp, color = Muted)
                    PopButton({ m.workOutPlan() }, Modifier.fillMaxWidth(), enabled = f.ready && !m.busy) { ButtonText("📐 " + t("Show my farm plan")) }
                }
            }
        }
    }
}

private val planLetters = mapOf("store" to "Feed store", "sick" to "Sick and new animals", "manure" to "Dung heap")

/** What a block is called in the list below the drawing. */
internal fun blockName(b: JSONObject): String = when (b.s("kind")) {
    "shed" -> t("%s shed").format(t(speciesName(b.s("species_id"))))
    "pond" -> t("%s pond").format(t(speciesName(b.s("species_id"))))
    else -> t(planLetters[b.s("kind")] ?: b.s("name"))
}

/** ", 2 tiers" for cages one above another. */
private fun tiersText(a: JSONObject) = if (a.optInt("tiers") > 0) ", " + (if (a.optInt("tiers") == 1) t("One tier") else t("%d tiers").format(a.optInt("tiers"))) else ""

@Composable
private fun PlanResult(m: AppModel, p: JSONObject) {
    val currency = m.farm?.currency ?: "INR"
    val feet = m.planForm.feet
    val tot = p.optJSONObject("totals") ?: JSONObject()
    val blocks = p.optJSONArray("blocks").list { getJSONObject(it) }
    val animals = p.optJSONArray("animals").list { getJSONObject(it) }
    val built = p.s("built_at").isNotEmpty()
    var adding by remember { mutableStateOf(false) }
    var removing by remember { mutableStateOf(false) }
    val pieces = p.optJSONArray("pieces").list { PlanPiece(getJSONObject(it)) }
    val road = p.optJSONObject("input")?.s("road")?.ifEmpty { null } ?: "south"
    var shown by rememberSaveable { mutableIntStateOf(0) } // the piece seen in 3D and on the photo
    val context = androidx.compose.ui.platform.LocalContext.current
    val model = remember(p, shown) { PlanModel(p, shown.coerceAtMost(pieces.lastIndex), context.resources.getFont(R.font.stickers)) }
    fun kg(v: Double) = "${fmtQty(v)} kg"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel(p.optJSONObject("input")?.s("name")?.ifEmpty { null } ?: t("Your farm plan")) {
                if (!p.optBoolean("fits")) Column(Modifier.padding(bottom = 8.dp)) {
                    Text("⚠️ " + t("Not everything you asked for fits."), color = Bad, fontWeight = FontWeight.SemiBold)
                    animals.filter { it.optInt("asked") > it.optInt("count") }.forEach { Text("${it.s("icon")} ${t(speciesName(it.s("species_id")))}: " + t("room for %1\$,d of the %2\$,d you asked for").format(it.optInt("count"), it.optInt("asked")), fontSize = 14.sp) }
                    if (p.optDouble("needs_m2", 0.0) > 0) Text(t("For all of it you would need about %1\$s; you have %2\$s.").format(areaText(p.optDouble("needs_m2"), m.planForm.unit), areaText(tot.optDouble("site_m2"), m.planForm.unit)), fontSize = 14.sp)
                    val other = p.optJSONArray("instead").list { getJSONObject(it) }
                    if (other.isNotEmpty()) {
                        Text("💡 " + t("Everything fits if you keep them another way:"), fontWeight = FontWeight.SemiBold, fontSize = 14.sp, modifier = Modifier.padding(top = 8.dp))
                        other.forEach { Text(t(speciesName(it.s("species_id"))) + ": " + t(it.s("system_name")) + tiersText(it), fontSize = 14.sp) }
                        GhostButton({ other.forEach { m.planForm.systems[it.s("species_id")] = it.s("system"); m.planForm.tiers[it.s("species_id")] = it.optInt("tiers") }; m.workOutPlan() }, Modifier.fillMaxWidth().padding(top = 6.dp)) { ButtonText(t("Plan it that way")) }
                    }
                }
                pieces.forEachIndexed { i, x ->
                    if (pieces.size > 1) Text(t("Piece %d").format(i + 1) + " · " + areaText(x.area, m.planForm.unit), fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 8.dp))
                    LandDrawing(x, blocks.filter { it.optInt("piece") == i }, feet, road)
                }
                if (p.optBoolean("assumed")) Text(t("Some of the land's shape is a guess. Give all its sides for a better plan."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
            }
            if (pieces.size > 1) {
                SectionHead(t("Which piece to look at"))
                val parts = pieces.indices.map { Part("$it", t("Piece %d").format(it + 1), pieces, null) }
                PartTabs("pieces", parts, parts[shown.coerceIn(parts.indices)]) { shown = it.toInt() }
            }
            Panel("🧊 " + t("How it will look")) { Farm3D(model) }
            Panel("📷 " + t("See it on your own land")) { FarmOnPhoto(m, model, feet) }
            Panel(t("What is where")) {
                blocks.forEach { b ->
                    Row(Modifier.fillMaxWidth().padding(vertical = 5.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text("${b.optInt("number")}", fontWeight = FontWeight.Bold, modifier = Modifier.width(textColumn(28.dp)))
                        Text(b.s("icon"), fontSize = 20.sp)
                        Spacer(Modifier.width(8.dp))
                        Column(Modifier.weight(1f)) {
                            Text(blockName(b) + (if (pieces.size > 1) " · " + t("Piece %d").format(b.optInt("piece") + 1) else "") + if (b.optInt("count") > 0) " · %,d".format(b.optInt("count")) else "", fontWeight = FontWeight.SemiBold)
                            val yard = b.optDouble("yard_m", 0.0)
                            Text(sizeText(b.optDouble("length_m"), b.optDouble("width_m"), feet) + (if (yard > 0) " + " + t("yard %s").format(sizeText(b.optDouble("length_m"), yard, feet)) else "") +
                                (if (b.s("kind") == "shed") " · " + t("%s high").format(lengthText(b.optDouble("height_m"), feet) + " " + t(if (feet) "ft" else "m")) else ""), fontSize = 13.sp, color = Muted)
                            if (b.optInt("tiers") > 0) {
                                val rows = b.optInt("rows")
                                Text((if (rows == 1) t("One row of cages") else t("%d rows of cages").format(rows)) + tiersText(b) + ", " +
                                    (if (b.optDouble("width_m") > 1.5) t("paths %s wide").format((if (feet) "3 " else "0.9 ") + t(if (feet) "ft" else "m")) else t("reached from outside")), fontSize = 13.sp, color = Muted)
                            }
                        }
                    }
                }
                if (blocks.isEmpty()) Text(t("There is no room for a shed on this land."), color = Muted)
            }
        }
        items(animals) { a ->
            Panel("${a.s("icon")} ${t(speciesName(a.s("species_id")))}") {
                val n = a.optInt("count")
                Text("%,d".format(n) + " " + t("fit here"), fontWeight = FontWeight.Bold, fontSize = 20.sp, color = if (n == 0 || a.optInt("asked") > n) Bad else Good)
                if (n == 0) { Text(t("The others use all the land. Ask for fewer of them, or give more land."), fontSize = 13.sp, color = Muted); return@Panel }
                if (a.optInt("asked") > n) Text(t("You asked for %,d.").format(a.optInt("asked")), fontSize = 13.sp, color = Muted)
                Field(t("Kept in"), t(a.s("system_name")) + tiersText(a))
                Field(t(if (a.optBoolean("water")) "Ponds" else "Sheds"), "${a.optInt("sheds")}")
                if (a.optDouble("roam_m2", 0.0) > 0) Field(t("Open ground to run on"), t("%s each").format(surfaceText(a.optDouble("roam_m2"), feet)))
                if (a.optInt("pens") > a.optInt("sheds")) Field(t("Groups to split them into"), "${a.optInt("pens")}")
                if (a.optDouble("feed_kg_day") > 0) Field(t("Feed a day"), kg(a.optDouble("feed_kg_day")))
                if (a.optInt("cycle_days") > 0) Field(t("Feed until they are sold"), kg(a.optDouble("cycle_feed_kg")) + " · " + t("%d days").format(a.optInt("cycle_days")))
                if (a.optDouble("green_kg_day") > 0) Field(t("Green fodder"), kg(a.optDouble("green_kg_day")) + " " + t("a day"))
                if (a.optDouble("dry_kg_day") > 0) Field(t("Dry fodder"), kg(a.optDouble("dry_kg_day")) + " " + t("a day"))
                if (a.optDouble("water_l_day") > 0) Field(t("Drinking and washing water"), "${fmtQty(a.optDouble("water_l_day"))} L " + t("a day"))
                if (a.optDouble("manure_kg_day") > 0) Field(t("Manure"), kg(a.optDouble("manure_kg_day")) + " " + t("a day"))
                if (a.s("first_income").isNotEmpty()) Field(t("First income"), t(a.s("first_income")))
                if (a.s("note").isNotEmpty()) Text(t(a.s("note")), fontSize = 12.sp, color = Muted)
            }
        }
        item {
            Panel("🧮 " + t("The whole farm")) {
                Field(t("Land"), areaText(tot.optDouble("site_m2"), m.planForm.unit))
                if (tot.optDouble("roofed_m2") > 0) Field(t("Under a roof"), surfaceText(tot.optDouble("roofed_m2"), feet))
                if (tot.optDouble("open_m2") > 0) Field(t("Open yards"), surfaceText(tot.optDouble("open_m2"), feet))
                if (tot.optDouble("pond_m2") > 0) Field(t("Ponds"), surfaceText(tot.optDouble("pond_m2"), feet))
                Field(t("Feed a month"), kg(tot.optDouble("feed_kg_month")))
                if (tot.optLong("feed_cost_month") > 0) Field(t("Feed cost a month"), money(tot.optLong("feed_cost_month"), currency))
                if (tot.optDouble("fodder_land_m2") > 0) Field(t("Extra land to grow green fodder"), areaText(tot.optDouble("fodder_land_m2"), m.planForm.unit))
                if (tot.optDouble("water_l_day") > 0) { Field(t("Water a day"), "${fmtQty(tot.optDouble("water_l_day"))} L"); Field(t("Water tank for two days"), "${fmtQty(tot.optDouble("tank_l"))} L") }
                if (tot.optInt("workers") > 0) Field(t("People to look after them"), "${tot.optInt("workers")}")
                if (tot.optLong("build_minor") > 0) MoneyField(t("Building the sheds"), money(tot.optLong("build_minor"), currency))
                Text(if (tot.optLong("build_minor") > 0) t("Only the roofed parts, at the price you gave. Fences, ponds, wells, power and the animals are extra.") else t("Give a local building price to see what the sheds would cost."), fontSize = 12.sp, color = Muted)
            }
            Advice("🧭 " + t("Direction and building"), p.optJSONArray("direction"))
            Advice("↔️ " + t("Distances to keep"), p.optJSONArray("keep"))
            Advice("✅ " + t("What to do first"), p.optJSONArray("steps"), numbered = true)
            Panel {
                Text(t(p.s("note")), fontSize = 12.sp, color = Muted)
                val from = p.optJSONArray("sources").list { getString(it) }.mapNotNull { runCatching { java.net.URI(it).host }.getOrNull() }.distinct()
                if (from.isNotEmpty()) Text(t("From: %s").format(from.joinToString(", ")), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 4.dp))
                Column(Modifier.padding(top = 10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (built) Text("✅ " + t("The sheds of this plan are on your farm."), fontWeight = FontWeight.SemiBold)
                    if (canSetUp(m) && !built) {
                        if (blocks.any { it.s("kind") in setOf("shed", "pond") }) PopButton({ adding = true }, Modifier.fillMaxWidth()) { ButtonText("🏠 " + t("Add these sheds to my farm"), "🏠 " + t("Add the sheds")) }
                        if (p.s("id").isEmpty()) GhostButton({ m.savePlan() }, Modifier.fillMaxWidth()) { ButtonText("💾 " + t("Save this plan")) }
                    }
                    if (!built) GhostButton({ m.planAsking = true }, Modifier.fillMaxWidth()) { ButtonText("✏️ " + t("Change my answers")) }
                    if (p.s("id").isNotEmpty() && canSetUp(m)) GhostButton({ removing = true }, Modifier.fillMaxWidth()) { ButtonText("🗑️ " + t("Remove this plan"), color = Bad) }
                }
            }
        }
    }
    if (adding) FormSheet(
        onDismissRequest = { adding = false },
        title = { Text(t("Add these sheds to your farm?")) },
        text = { Text(t("%d places are added with their sizes, so the app can count who lives there. Do this when you build them. You can change each one later.").format(blocks.count { it.s("kind") in setOf("shed", "pond") })) },
        confirmButton = { PopButton({ adding = false; m.buildPlan() }) { ButtonText(t("Yes, add them")) } },
        dismissButton = { TextButton({ adding = false }) { ButtonText(t("Cancel")) } },
    )
    if (removing) FormSheet(
        onDismissRequest = { removing = false },
        title = { Text(t("Remove this plan?")) },
        text = { Text(t("Sheds already added from it stay on your farm.")) },
        confirmButton = { PopButton({ removing = false; m.removePlan(p.s("id")) }) { ButtonText(t("Yes, remove it")) } },
        dismissButton = { TextButton({ removing = false }) { ButtonText(t("Cancel")) } },
    )
}

@Composable
internal fun Advice(title: String, lines: JSONArray?, numbered: Boolean = false) {
    val list = lines.list { getJSONObject(it) }
    if (list.isEmpty()) return
    Panel(title) {
        list.forEachIndexed { i, l ->
            Row(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
                Text(if (numbered) "${i + 1}" else l.s("icon"), fontWeight = FontWeight.Bold, fontSize = if (numbered) 16.sp else 18.sp, modifier = Modifier.width(textColumn(32.dp)))
                Column(Modifier.weight(1f)) {
                    Text(t(l.s("title")), fontWeight = FontWeight.SemiBold)
                    if (l.s("detail").isNotEmpty()) Text(t(l.s("detail")), fontSize = 13.sp, color = Muted)
                }
            }
        }
    }
}
