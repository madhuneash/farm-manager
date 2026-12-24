package app.farmmanager

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONArray
import org.json.JSONObject

// Planning a farm that isn't there yet: the farmer says how much land there is and which animals they want, and the
// engine answers with a blueprint, how many fit, their feed and water, and what to do first.

/** What has been typed in the planner. It lives in the model, so leaving the page loses nothing. */
class PlanForm {
    var name by mutableStateOf("")
    var area by mutableStateOf("")
    var unit by mutableStateOf("cent")
    var bySides by mutableStateOf(false)
    var eastWest by mutableStateOf("")
    var northSouth by mutableStateOf("")
    var road by mutableStateOf("south")
    var coastal by mutableStateOf(false)
    var wet by mutableStateOf(false)
    var rate by mutableStateOf("")
    var feed by mutableStateOf("")
    val counts = mutableStateMapOf<String, String>() // the animals chosen, each with how many; "" = as many as fit
    val systems = mutableStateMapOf<String, String>()

    val feet get() = inFeet(unit)
    private val metre get() = if (feet) FEET else 1.0
    val ready get() = counts.isNotEmpty() && (if (bySides) number(eastWest) != null && number(northSouth) != null else number(area) != null)

    fun json(currency: String) = JSONObject().put("name", name.trim()).put("road", road).put("coastal", coastal).put("wet", wet)
        .put("area_m2", if (bySides) 0.0 else (number(area) ?: 0.0) * unitM2(unit))
        .put("east_west_m", if (bySides) (number(eastWest) ?: 0.0) * metre else 0.0).put("north_south_m", if (bySides) (number(northSouth) ?: 0.0) * metre else 0.0)
        .put("build_rate", Math.round((toMinor(rate, currency) ?: 0L) / metre / metre)).put("feed_rate", toMinor(feed, currency) ?: 0L)
        .put("animals", JSONArray(counts.keys.sorted().map { k -> JSONObject().put("species_id", k).put("system", systems[k] ?: "").put("count", counts[k]?.toIntOrNull() ?: 0) }))

    fun clear(landUnit: String?) {
        name = ""; area = ""; unit = landUnit?.ifEmpty { null } ?: "cent"; bySides = false; eastWest = ""; northSouth = ""; road = "south"
        coastal = false; wet = false; rate = ""; feed = ""; counts.clear(); systems.clear()
    }

    fun fill(p: JSONObject, landUnit: String?, digits: Double) {
        clear(landUnit)
        name = p.s("name"); road = p.s("road").ifEmpty { "south" }; coastal = p.optBoolean("coastal"); wet = p.optBoolean("wet")
        val ew = p.optDouble("east_west_m", 0.0); val ns = p.optDouble("north_south_m", 0.0)
        bySides = ew > 0 && ns > 0
        if (bySides) { eastWest = lengthText(ew, feet); northSouth = lengthText(ns, feet) }
        area = areaInput(p.optDouble("area_m2", 0.0), unit)
        fun price(v: Double) = if (v > 0) plainNumber(Math.round(v / digits * 100) / 100.0) else ""
        rate = price(p.optDouble("build_rate", 0.0) * metre * metre); feed = price(p.optDouble("feed_rate", 0.0))
        p.optJSONArray("animals").list { getJSONObject(it) }.forEach { a ->
            counts[a.s("species_id")] = a.optInt("count").takeIf { it > 0 }?.toString() ?: ""
            systems[a.s("species_id")] = a.s("system")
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
    val u = t(if (f.feet) "ft" else "m")
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel {
                Text(t("Tell the app how much land you have for animals and which ones you want. It draws the farm for you: the sheds, their size and direction, how many animals fit, and how much feed and water they need."), fontSize = 14.sp, color = Muted)
            }
            Panel("1 · " + t("The land for your animals")) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    ChipRow {
                        PickChip(!f.bySides, { f.bySides = false }, label = { ChipText(t("I know the area")) })
                        PickChip(f.bySides, { f.bySides = true }, label = { ChipText(t("I know the sides")) })
                    }
                    if (f.bySides) {
                        InputField(f.eastWest, { f.eastWest = decimal(it) }, label = { Text(t("East to west") + " ($u)") }, singleLine = true, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth())
                        InputField(f.northSouth, { f.northSouth = decimal(it) }, label = { Text(t("North to south") + " ($u)") }, singleLine = true, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth())
                    } else InputField(f.area, { f.area = decimal(it) }, label = { Text(t("Area") + " (${t(unitName(f.unit))})") }, placeholder = { Text("50") }, singleLine = true, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth())
                    ChipRow { areaUnits.forEach { (k, _) -> PickChip(f.unit == k, { f.unit = k }, label = { ChipText(t(unitName(k))) }) } }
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
                        PickChip(k in f.counts, { if (k in f.counts) { f.counts.remove(k); f.systems.remove(k) } else f.counts[k] = "" }, label = { ChipText("${speciesIcon(k)} ${t(speciesName(k))}") })
                    }
                        if (!fishShown) PickChip(false, { fishToo = true }, label = { ChipText("🐟 " + t("Fish") + " …") })
                    }
                    kinds.filter { it in f.counts }.forEach { k ->
                        Text("${speciesIcon(k)} ${t(speciesName(k))}", fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 6.dp))
                        InputField(f.counts[k].orEmpty(), { f.counts[k] = it.filter(Char::isDigit).take(6) }, label = { Text(t("How many")) }, placeholder = { Text(t("As many as fit")) }, singleLine = true,
                            supportingText = { Text(t("Leave empty for as many as fit.")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                        val ways = waysFor(guide, k)
                        if (ways.size > 1) ChipRow { ways.forEach { w -> PickChip((f.systems[k]?.ifEmpty { null } ?: ways.first().s("id")) == w.s("id"), { f.systems[k] = w.s("id") }, label = { ChipText(t(w.s("name"))) }) } }
                    }
                }
            }
            Panel("3 · " + t("Prices near you (optional)")) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    InputField(f.rate, { f.rate = decimal(it) }, label = { Text((if (f.feet) t("Building a square foot of shed") else t("Building a square metre of shed")) + " ($currency)") }, singleLine = true,
                        supportingText = { Text(t("Ask a local builder. Prices differ a lot from place to place.")) }, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth())
                    InputField(f.feed, { f.feed = decimal(it) }, label = { Text(t("A kg of feed") + " ($currency)") }, singleLine = true, keyboardOptions = decimalKeys, modifier = Modifier.fillMaxWidth())
                    InputField(f.name, { f.name = it.take(60) }, label = { Text(t("A name for this plan (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    if (!f.ready) Text(t("Enter the land and choose at least one animal."), fontSize = 13.sp, color = Muted)
                    PopButton({ m.workOutPlan() }, Modifier.fillMaxWidth(), enabled = f.ready && !m.busy) { ButtonText("📐 " + t("Show my farm plan")) }
                }
            }
        }
    }
}

private val planLetters = mapOf("store" to "Feed store", "sick" to "Sick and new animals", "manure" to "Dung heap")

/** What a block is called in the list below the drawing. */
private fun blockName(b: JSONObject): String = when (b.s("kind")) {
    "shed" -> t("%s shed").format(t(speciesName(b.s("species_id"))))
    "pond" -> t("%s pond").format(t(speciesName(b.s("species_id"))))
    else -> t(planLetters[b.s("kind")] ?: b.s("name"))
}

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
    fun kg(v: Double) = "${fmtQty(v)} kg"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel(p.optJSONObject("input")?.s("name")?.ifEmpty { null } ?: t("Your farm plan")) {
                if (!p.optBoolean("fits")) Text("⚠️ " + t("Not everything you asked for fits on this land. The plan shows how many do."), color = Bad, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(bottom = 8.dp))
                Blueprint(p, blocks, feet)
                if (p.optBoolean("assumed")) Text(t("The sides are a guess from the area. Give the real ones for a better drawing."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
            }
            Panel(t("What is where")) {
                blocks.forEach { b ->
                    Row(Modifier.fillMaxWidth().padding(vertical = 5.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text("${b.optInt("number")}", fontWeight = FontWeight.Bold, modifier = Modifier.width(textColumn(28.dp)))
                        Text(b.s("icon"), fontSize = 20.sp)
                        Spacer(Modifier.width(8.dp))
                        Column(Modifier.weight(1f)) {
                            Text(blockName(b) + if (b.optInt("count") > 0) " · %,d".format(b.optInt("count")) else "", fontWeight = FontWeight.SemiBold)
                            val yard = b.optDouble("yard_m", 0.0)
                            Text(sizeText(b.optDouble("length_m"), b.optDouble("width_m"), feet) + (if (yard > 0) " + " + t("yard %s").format(sizeText(b.optDouble("length_m"), yard, feet)) else "") +
                                (if (b.s("kind") == "shed") " · " + t("%s high").format(lengthText(b.optDouble("height_m"), feet) + " " + t(if (feet) "ft" else "m")) else ""), fontSize = 13.sp, color = Muted)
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
                Field(t("Kept in"), t(a.s("system_name")))
                Field(t(if (a.optBoolean("water")) "Ponds" else "Sheds"), "${a.optInt("sheds")}")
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
                if (tot.optLong("feed_cost_month") > 0) MoneyField(t("Feed cost a month"), money(tot.optLong("feed_cost_month"), currency))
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
private fun Advice(title: String, lines: JSONArray?, numbered: Boolean = false) {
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

/** The farm from above, north at the top: sheds with their yards, ponds, store, sick pen and dung heap, to scale. */
@Composable
private fun Blueprint(p: JSONObject, blocks: List<JSONObject>, feet: Boolean) {
    val wide = p.optDouble("east_west_m", 1.0).toFloat().coerceAtLeast(1f)
    val high = p.optDouble("north_south_m", 1.0).toFloat().coerceAtLeast(1f)
    val road = p.optJSONObject("input")?.s("road") ?: "south"
    val measure = rememberTextMeasurer()
    val ink = Palette.Text; val muted = Muted; val ground = Palette.CardHigh; val edge = Palette.EdgeBright; val good = Good; val amber = Warn; val bad = Bad
    val steel = Color(0xFF5B86C4); val water = Color(0xFF2FA8C9); val soil = Color(0xFF8A5A3B)
    val said = t("Blueprint, %1\$s east to west and %2\$s north to south.").format(lengthText(wide.toDouble(), feet), lengthText(high.toDouble(), feet)) + " " +
        blocks.joinToString(", ") { "${it.optInt("number")} ${blockName(it)}" }
    val roadWord = t("Road"); val north = t("N")
    val across = "${lengthText(wide.toDouble(), feet)} " + t(if (feet) "ft" else "m"); val down = "${lengthText(high.toDouble(), feet)} " + t(if (feet) "ft" else "m")
    // The drawing keeps the land's shape, but never grows taller than it can be seen on one screen.
    Canvas(Modifier.fillMaxWidth().aspectRatio((wide / high).coerceIn(0.75f, 3f)).semantics { contentDescription = said }) {
        val small = TextStyle(fontSize = 11.sp, color = muted)
        val pad = 24.dp.toPx()
        val scale = minOf((size.width - 2 * pad) / wide, (size.height - 2 * pad) / high)
        val left = (size.width - wide * scale) / 2
        val top = (size.height - high * scale) / 2
        fun at(x: Float, y: Float) = Offset(left + x * scale, top + y * scale)
        val site = Size(wide * scale, high * scale)
        drawRoundRect(ground, at(0f, 0f), site, CornerRadius(6.dp.toPx()))
        drawRoundRect(edge, at(0f, 0f), site, CornerRadius(6.dp.toPx()), Stroke(1.5.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(14f, 8f))))
        val strip = 14.dp.toPx(); val off = 4.dp.toPx()
        val (roadAt, roadSize) = when (road) {
            "north" -> Offset(left, top - off - strip) to Size(site.width, strip)
            "east" -> Offset(left + site.width + off, top) to Size(strip, site.height)
            "west" -> Offset(left - off - strip, top) to Size(strip, site.height)
            else -> Offset(left, top + site.height + off) to Size(site.width, strip)
        }
        drawRect(muted.copy(alpha = 0.45f), roadAt, roadSize)
        for (b in blocks) {
            val x = b.optDouble("x").toFloat(); val y = b.optDouble("y").toFloat()
            val l = b.optDouble("length_m").toFloat(); val w = b.optDouble("width_m").toFloat(); val yard = b.optDouble("yard_m", 0.0).toFloat()
            val fill = when (b.s("kind")) { "pond" -> water; "store" -> amber; "sick" -> bad; "manure" -> soil; else -> steel }
            if (yard > 0) {
                drawRect(good.copy(alpha = 0.22f), at(x, y + w), Size(l * scale, yard * scale))
                drawRect(good, at(x, y + w), Size(l * scale, yard * scale), style = Stroke(1.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(8f, 6f))))
            }
            drawRect(fill, at(x, y), Size(l * scale, w * scale))
            val label = measure.measure("${b.optInt("number")}", TextStyle(fontSize = 12.sp, color = Color.White, fontWeight = FontWeight.Bold))
            val mid = at(x + l / 2, y + w / 2)
            // A dark disc behind the number keeps it readable on the smallest buildings.
            val r = maxOf(label.size.width, label.size.height) / 2f + 1.dp.toPx()
            drawCircle(Color(0xCC0A1128), r, mid)
            drawText(label, topLeft = Offset(mid.x - label.size.width / 2f, mid.y - label.size.height / 2f))
        }
        if (road == "south" || road == "north") measure.measure(roadWord, TextStyle(fontSize = 10.sp, color = ink)).let { if (it.size.width < roadSize.width) drawText(it, topLeft = Offset(roadAt.x + (roadSize.width - it.size.width) / 2f, roadAt.y + (roadSize.height - it.size.height) / 2f)) }
        // The land's sides, on the edges the road leaves free, and a north mark.
        val wideWords = measure.measure("↑ $north   $across", small)
        drawText(wideWords, topLeft = Offset(left + (site.width - wideWords.size.width) / 2f, if (road == "north") top + site.height + off else top - off - wideWords.size.height))
        val downWords = measure.measure(down, small)
        val dx = if (road == "west") left + site.width + off + downWords.size.height / 2f else left - off - downWords.size.height / 2f
        drawContext.canvas.save()
        drawContext.transform.rotate(-90f, Offset(dx, top + site.height / 2))
        drawText(downWords, topLeft = Offset(dx - downWords.size.width / 2f, top + site.height / 2 - downWords.size.height / 2f))
        drawContext.canvas.restore()
    }
}
