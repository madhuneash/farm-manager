package app.farmmanager

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

/*
 * The Feed tab: each feed's stock, how fast it goes (from what was logged as used, or from the animals'
 * typical amounts when nothing was), when it runs out, what each animal eats against the usual amount,
 * the monthly cost, and a chart of the last 30 days with the forecast. Buying and using are one tap away.
 */

private val AlertRed: Color @Composable @ReadOnlyComposable get() = Bad

@Composable
fun FeedTabScreen(m: AppModel) {
    val feeds = m.feedTracks
    var move by remember { mutableStateOf<Pair<JSONObject, String>?>(null) }
    LazyColumn(Modifier.fillMaxSize()) {
        if (m.feedView == "fodder") { storesList(m, "fodder"); item { Spacer(Modifier.height(90.dp)) }; return@LazyColumn }
        if (m.feedView == "grow") { item { DiyFeedsPanel(m); if (m.diyFeeds?.optJSONArray("feeds")?.length() ?: 0 == 0) Empty(t("Nothing recorded yet."), "🌿"); Spacer(Modifier.height(90.dp)) }; return@LazyColumn }
        item {
            Panel {
                val low = feeds.count { it.optBoolean("low") }
                val monthly = feeds.sumOf { it.optLong("monthly_cost_minor") }
                Text(
                    when {
                        feeds.isEmpty() -> t("Add the feeds you buy, then log what you use each day. The app shows how long each lasts and warns before it runs out.")
                        low > 0 -> "⚠️ " + t("%d of %d feeds are running low.").format(low, feeds.size)
                        else -> "✅ " + t("All %d feeds have enough for now.").format(feeds.size)
                    }, fontSize = 14.sp,
                )
                if (monthly > 0) Text(t("Feed costs about %s a month.").format(money(monthly, feeds.first { it.optLong("monthly_cost_minor") > 0 }.s("currency"))),
                    fontSize = 13.sp, color = Muted)
            }
        }
        item { SwitchesPanel(m) }
        val parts = listOf(Part("all", "All", feeds), Part("low", "Running low", feeds.filter { it.optBoolean("low") || it.optDouble("on_hand") <= 0 })).filled()
        val part = parts.shown("feeds")
        if (parts.useful()) item { PartTabs("feeds", parts, part) }
        items(part.rows, key = { it.s("id") }) { f ->
            FeedCard(m, f, onMove = { dir -> move = f to dir }, onOpen = { m.open(Page.FeedItem(f.s("id"))) })
        }
        item { Spacer(Modifier.height(90.dp)) }
    }
    move?.let { (f, dir) -> FeedMoveDialog(m, f, dir, close = closing(m) { move = null }) }
}

@Composable
private fun FeedCard(m: AppModel, f: JSONObject, onMove: (String) -> Unit, onOpen: () -> Unit) {
    Panel {
        Column(Modifier.clickable(onClick = onOpen)) {
            FeedSummary(f)
            Text(todayLine(f), fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp))
        }
        Spacer(Modifier.height(6.dp))
        ButtonRow {
            PopButton({ onMove("out") }) { ButtonText("➖ " + t("Used")) }
            if (f.optDouble("on_hand", 0.0) < 0) GhostButton({ Ui.sheet = { c -> CountFeedForm(m, f, c) } }) { ButtonText("⚖️ " + t("Count it again"), "⚖️ " + t("Count")) }
            GhostButton({ onMove("in") }) { ButtonText("➕ " + t("Bought")) }
        }
    }
}

/** More was used than was bought: what is really there now puts it right. */
@Composable
private fun CountFeedForm(m: AppModel, f: JSONObject, close: () -> Unit) {
    var have by rememberSaveable { mutableStateOf("") }
    val n = have.replace(',', '.').toDoubleOrNull()
    FormSheet(onDismissRequest = close, title = { Text("⚖️ " + f.s("name")) }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(t("More was used than was bought. How much is there now?"))
            InputField(have, { have = it.take(9) }, label = { Text(t("What you have now") + " (" + t(f.s("unit")) + ")") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
        }
    }, confirmButton = { PopButton({ m.feedMove(f.s("id"), JSONObject().put("direction", "in").put("qty", Math.round((n!! - f.optDouble("on_hand")) * 1000) / 1000.0).put("date", farmToday().toString()).put("note", "Counted again"), f.s("name")); close() },
        enabled = n != null && n >= 0) { ButtonText(t("Save")) } }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** Name, what it is for, what's left (marked "about" when estimated), days left and the monthly cost. */
@Composable
private fun FeedSummary(f: JSONObject) {
    val unit = f.s("unit")
    val est = !f.isNull("estimated_on_hand") && f.has("estimated_on_hand")
    val left = if (est) f.optDouble("estimated_on_hand") else f.optDouble("on_hand")
    val sp = f.s("species_id")
    val days = if (f.isNull("days_left") || !f.has("days_left")) null else f.optDouble("days_left")
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text("🌾 " + f.s("name"), fontWeight = FontWeight.Bold, fontSize = 17.sp, color = Look.ink, modifier = Modifier.weight(1f))
        when {
            left <= 0 -> Badge(t("Run out"), AlertRed)
            f.optBoolean("low") -> Badge(t("Low"), AlertRed)
        }
    }
    Text(listOfNotNull(if (sp.isNotEmpty()) "${speciesIcon(sp)} ${t(speciesName(sp))}" else t("all animals"),
        f.optInt("head").takeIf { it > 0 }?.let { t("%d animals").format(it) }).joinToString(" · "), fontSize = 13.sp, color = Muted)
    Spacer(Modifier.height(4.dp))
    FlowRow(horizontalArrangement = Arrangement.spacedBy(16.dp), itemVerticalAlignment = Alignment.Top) {
        Column {
            Text((if (est) t("about") + " " else "") + feedAmount(f, left), fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = Look.ink)
            Text(if (est) t("probably left today") else t("in store"), fontSize = 11.sp, color = Muted)
            if (!isKg(unit) && kgPerUnit(f) > 0) Text("${feedQty(left)} ${t(unit)}", fontSize = 13.sp, color = Muted)
        }
        if (days != null) Column {
            Text(t("%d days").format(days.toInt()), fontSize = 20.sp, fontWeight = FontWeight.Bold, color = if (f.optBoolean("low")) AlertRed else Look.ink)
            Text(f.s("runs_out_on").takeIf { it.isNotEmpty() }?.let { t("runs out about %s").format(shortDay(it)) } ?: t("left"), fontSize = 11.sp, color = Muted)
        }
        if (f.optLong("monthly_cost_minor") > 0) Column {
            Text(money(f.optLong("monthly_cost_minor"), f.s("currency")), fontSize = 20.sp, fontWeight = FontWeight.Bold, color = Look.ink)
            Text(t("a month"), fontSize = 11.sp, color = Muted)
        }
    }
}

@Composable
private fun Badge(text: String, color: Color) {
    Text(text, color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 6.dp).background(color, RoundedCornerShape(8.dp)).padding(horizontal = 8.dp, vertical = 2.dp))
}

/** How the daily use was worked out, in one line. */
private fun basisLine(f: JSONObject): String {
    val unit = f.s("unit")
    val rate = feedAmount(f, f.optDouble("avg_daily_use"))
    val sp = f.s("species_id")
    val lines = mutableListOf<String>()
    when (f.s("use_basis")) {
        "logs" -> lines += t("Using about %s a day, from what was logged as used.").format(rate)
        "estimate" -> lines += t("No use logged: about %s a day is the usual amount for %d %s.").format(rate, f.optInt("head"), if (sp.isEmpty()) t("animals") else t(speciesName(sp)).lowercase())
        else -> lines += when {
            unit != "kg" && f.optDouble("kg_per_unit", 0.0) <= 0 -> t("Set how many kg are in one %s, and the app can work out how long it lasts.").format(t(unit))
            f.optDouble("on_hand") <= 0 -> t("None in store. Log what you buy to start the count.")
            else -> t("No animals are set to eat it yet, so its use can't be worked out. Choose them with Edit.")
        }
    }
    if (f.has("estimated_on_hand") && !f.isNull("estimated_on_hand"))
        lines += t("Use not logged since %s: about %s taken off as probably used.").format(shortDay(f.s("not_logged_since")),
            feedAmount(f, f.optDouble("on_hand") - f.optDouble("estimated_on_hand")))
    return lines.joinToString(" ")
}

/**
 * The stock level over the last 30 days and the forecast: logged days solid, days with use not logged
 * dashed, the forecast dotted, deliveries as dots, and a line at today. One series, one axis.
 */
@Composable
private fun FeedChart(f: JSONObject, height: Int) {
    val days = f.optJSONArray("days").list { getJSONObject(it) }
    if (days.size < 2) return
    val levels = days.map { it.optDouble("level") }
    val kinds = days.map { it.s("kind") }
    val bought = days.map { it.optDouble("in") > 0 }
    val todayIdx = kinds.indexOf("forecast").let { if (it == -1) days.size - 1 else it - 1 }
    val max = (levels.maxOrNull() ?: 1.0).coerceAtLeast(0.05) * 1.1
    val color = if (f.optBoolean("low")) AlertRed else Look.primary
    val grid = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)
    val todayLine = MaterialTheme.colorScheme.outline
    val ring = MaterialTheme.colorScheme.surface
    val desc = t("Stock of %s: %s now").format(f.s("name"), feedAmount(f, levels[todayIdx]))
    Column {
        Canvas(Modifier.fillMaxWidth().height(height.dp).semantics { contentDescription = desc }) {
            val w = size.width
            val h = size.height
            val x = { i: Int -> i * w / (days.size - 1) }
            val y = { v: Double -> (h - 4.dp.toPx()) * (1 - (v / max).toFloat()) + 2.dp.toPx() }
            for (g in listOf(0.0, 0.5, 1.0)) drawLine(grid, Offset(0f, y(max / 1.1 * g)), Offset(w, y(max / 1.1 * g)), 1.dp.toPx())
            drawLine(todayLine, Offset(x(todayIdx), 0f), Offset(x(todayIdx), h), 1.dp.toPx(),
                pathEffect = PathEffect.dashPathEffect(floatArrayOf(4f, 6f)))
            var start = 0
            for (i in 1..days.size) {
                if (i == days.size || kinds[i] != kinds[start]) {
                    val from = maxOf(0, start - 1)
                    val p = Path()
                    for (k in from until i) if (k == from) p.moveTo(x(k), y(levels[k])) else p.lineTo(x(k), y(levels[k]))
                    val effect = when (kinds[start]) {
                        "estimated" -> PathEffect.dashPathEffect(floatArrayOf(14f, 10f))
                        "forecast" -> PathEffect.dashPathEffect(floatArrayOf(4f, 9f))
                        else -> null
                    }
                    drawPath(p, color.copy(alpha = if (kinds[start] == "forecast") 0.7f else 1f),
                        style = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round, pathEffect = effect))
                    start = i
                }
            }
            bought.forEachIndexed { i, b ->
                if (b) {
                    drawCircle(ring, 5.dp.toPx(), Offset(x(i), y(levels[i])))
                    drawCircle(color, 3.5f.dp.toPx(), Offset(x(i), y(levels[i])))
                }
            }
        }
        Row {
            Text(shortDay(days.first().s("date")), fontSize = 10.sp, color = Muted, modifier = Modifier.weight(1f))
            Text(t("today"), fontSize = 10.sp, color = Muted)
            Spacer(Modifier.weight(1f))
            if (kinds.last() == "forecast") Text(shortDay(days.last().s("date")), fontSize = 10.sp, color = Muted)
        }
        Text("── " + t("logged") + "   ╌╌ " + t("estimated") + "   ┈┈ " + t("forecast") + "   ● " + t("bought"), fontSize = 10.sp, color = Muted)
    }
}

/** One feed's page: the bigger chart, the numbers behind it, and its recent deliveries and use. */
@Composable
fun FeedItemDetail(m: AppModel, id: String) {
    val f = m.feedTracks.firstOrNull { it.s("id") == id }
    var move by remember { mutableStateOf<String?>(null) }
    var edit by remember { mutableStateOf(false) }
    var section by rememberSaveable(id) { mutableStateOf("Overview") }
    LazyColumn(Modifier.fillMaxSize()) {
        if (f == null) {
            item { Panel { Text(t("Loading…")) } }
            return@LazyColumn
        }
        item {
            Panel {
                FeedSummary(f)
                Spacer(Modifier.height(8.dp))
                FeedChart(f, height = 180)
                Spacer(Modifier.height(6.dp))
                Text(basisLine(f), fontSize = 13.sp)
                Text(todayLine(f), fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp))
                ButtonRow(Modifier.padding(top = 8.dp)) {
                    PopButton({ move = "out" }) { ButtonText("➖ " + t("Used")) }
                    GhostButton({ move = "in" }) { ButtonText("➕ " + t("Bought")) }
                    if (canSetUp(m)) GhostButton({ edit = true }) { ButtonText("✏️ " + t("Edit")) }
                }
            }
        }
        item {
            val names = listOf("Overview", notesTab(m))
            Sections(names, names.first { it.startsWith(section) }) { section = it.substringBefore(" (") }
        }
        if (section == "Notes") {
            writtenSection(m, NoteSubject("stock", f.s("id"), f.s("name")))
            item { Spacer(Modifier.height(90.dp)) }
            return@LazyColumn
        }
        item {
            Panel("📊 " + t("The numbers")) {
                val unit = f.s("unit")
                val rows = mutableListOf<Pair<String, String>>()
                rows += t("Bought in the last 30 days") to feedAmount(f, f.optDouble("bought_last_30_days"))
                rows += t("Logged as used in the last 30 days") to feedAmount(f, f.optDouble("used_last_30_days"))
                if (f.optDouble("monthly_use") > 0) rows += t("Use a month at this rate") to feedAmount(f, f.optDouble("monthly_use"))
                if (f.optDouble("per_head_per_day") > 0) rows += t("Each animal a day") to "${f.optDouble("per_head_per_day")} kg"
                if (f.optDouble("typical_per_head_per_day") > 0) rows += t("Usual amount a day") to "${f.optDouble("typical_per_head_per_day")} kg"
                if (f.optLong("price_per_unit_minor") > 0) rows += t("Last price paid") to money(f.optLong("price_per_unit_minor"), f.s("currency")) + "/${t(unit)}" +
                    (if (!isKg(unit) && kgPerUnit(f) > 0) " (" + money(Math.round(f.optLong("price_per_unit_minor") / kgPerUnit(f)), f.s("currency")) + "/kg)" else "")
                rows.forEach { (k, v) ->
                    Row(Modifier.padding(vertical = 2.dp)) { Text(k, fontSize = 13.sp, color = Muted, modifier = Modifier.weight(1f)); Text(v, fontSize = 13.sp, fontWeight = FontWeight.Bold) }
                }
                val per = f.optDouble("per_head_per_day")
                val usual = f.optDouble("typical_per_head_per_day")
                if (f.s("use_basis") == "logs" && per > 0 && usual > 0) {
                    val r = per / usual
                    val note = when {
                        r > 1.25 -> t("More than usual: check for waste, spills or rats.")
                        r < 0.75 -> t("Less than usual: check the animals are eating well.")
                        else -> t("About the usual amount.")
                    }
                    Spacer(Modifier.height(4.dp))
                    Text(note, fontSize = 13.sp)
                }
            }
        }
        item {
            Panel("🧾 " + t("Recent entries")) {
                val moves = f.optJSONArray("recent_moves").list { getJSONObject(it) }
                if (moves.isEmpty()) Text(t("Nothing logged yet."), fontSize = 13.sp, color = Muted)
                else HoldHint(m)
                moves.forEach { mv -> MoveRow(m, f, mv) }
            }
        }
        item { Spacer(Modifier.height(90.dp)) }
    }
    if (f != null) move?.let { FeedMoveDialog(m, f, it, close = closing(m) { move = null }) }
    if (f != null && edit) StockDialog(m, item = f, close = closing(m) { edit = false })
}

/** Bought in bags, used in kg: "1 bag (50 kg)", "5 kg". */
private fun moveAmount(f: JSONObject, mv: JSONObject): String {
    val whole = "${feedQty(mv.optDouble("qty"))} ${t(f.s("unit"))}"
    val kg = mv.optDouble("kg", 0.0)
    return if (kg <= 0) whole else if (mv.s("direction") == "in") "$whole (${feedQty(kg)} kg)" else "${feedQty(kg)} kg"
}

/** One delivery or use: a tap opens all of it, a long press opens it to be changed or deleted. */
@Composable
private fun MoveRow(m: AppModel, f: JSONObject, mv: JSONObject) {
    val inn = mv.s("direction") == "in"
    val cur = m.farm?.currency ?: "INR"
    val what = (if (inn) "➕ " + t("Bought") else "➖ " + t("Used")) + " " + moveAmount(f, mv)
    val change = { Ui.sheet = { close -> MoveSheet(m, f, mv, what, close) } }
    val open = { Ui.sheet = { close -> EntrySheet(m, what, listOf(t("Day") to dayText(mv.s("date")), t("Feed") to f.s("name"), t("For") to mv.s("who"),
        t("Cost") to (mv.optLong("cost_minor").takeIf { it > 0 }?.let { money(it, cur) } ?: "")), mv.s("note"), mv.s("created_by_name"), close, change = change) } }
    Row(Modifier.fillMaxWidth().entryRow(m, open, change).padding(vertical = 8.dp)) {
        Text(shortDay(mv.s("date")), fontSize = 13.sp, color = Muted, modifier = Modifier.width(textColumn(64.dp)))
        Column(Modifier.weight(1f)) {
            Text(what, fontSize = 14.sp)
            listOf(mv.s("who"), mv.s("note")).filter { it.isNotEmpty() }.takeIf { it.isNotEmpty() }?.let { Text(it.joinToString(" · "), fontSize = 12.sp, color = Muted) }
        }
        if (mv.optLong("cost_minor") > 0) Text(money(mv.optLong("cost_minor"), cur), fontSize = 14.sp)
    }
}

@Composable
private fun MoveSheet(m: AppModel, f: JSONObject, mv: JSONObject, what: String, close: () -> Unit) {
    val inn = mv.s("direction") == "in"
    val cur = m.farm?.currency ?: "INR"
    var asking by remember { mutableStateOf(false) }
    if (asking) return AskDelete(what + " · " + dayText(mv.s("date")), close) { m.editMove(mv.s("id"), null); close() }
    val inKg = !inn && mv.optDouble("kg", 0.0) > 0
    val was = plainNumber(if (inKg) mv.optDouble("kg") else Math.round(mv.optDouble("qty") * 10000) / 10000.0)
    var qty by remember { mutableStateOf(was) }
    var price by remember { mutableStateOf(mv.optLong("cost_minor").takeIf { it > 0 }?.let { minorText(it, cur) } ?: "") }
    var date by remember { mutableStateOf(mv.s("date")) }
    var note by remember { mutableStateOf(mv.s("note")) }
    val q = qty.replace(',', '.').toDoubleOrNull()
    val minor = if (price.isBlank()) 0L else toMinor(price, cur)
    FormSheet(
        onDismissRequest = close,
        title = { Text("✏️ " + (if (inn) t("Bought") else t("Used")) + ": " + f.s("name")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                DateField(t("Day"), date, { date = it })
                InputField(qty, { qty = it.take(10) }, label = { Text(t("How much") + " (${if (inKg) "kg" else t(f.s("unit"))})") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = if (inKg) "kg_day" else "count")
                if (inn) InputField(price, { price = it.take(12) }, label = { Text(t("Price paid, optional") + " ($cur)") }, singleLine = true, isError = minor == null,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "money")
                InputField(note, { note = it.take(200) }, label = { Text(t("Notes")) }, modifier = Modifier.fillMaxWidth())
                TextButton({ asking = true }) { ButtonText("🗑️ " + t("Delete this entry"), color = Bad) }
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("date", date).put("note", note.trim())
                if (qty != was) b.put(if (inKg) "kg" else "qty", q)
                if (inn) b.put("cost_minor", minor)
                m.editMove(mv.s("id"), b); close()
            }, enabled = q != null && q > 0 && minor != null) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/**
 * Log feed used, or a delivery with what was paid (owners and managers; saved as a running cost). Feed kept in
 * bags is entered in kg or bags. Use can be for one flock or animal ([ate] is already chosen when the form was
 * opened from its page), and for the days that were missed.
 */
@Composable
fun FeedMoveDialog(m: AppModel, f: JSONObject, dir: String, ate: String? = null, close: () -> Unit) {
    val out = dir == "out"
    val unit = f.s("unit")
    val bags = !isKg(unit)
    val known = kgPerUnit(f)
    var inKg by rememberSaveable { mutableStateOf(!bags || (out && (known > 0 || unit.lowercase() in sacks))) }
    var qty by rememberSaveable { mutableStateOf("") }
    var weight by rememberSaveable { mutableStateOf("") }
    var price by rememberSaveable { mutableStateOf("") }
    var date by rememberSaveable { mutableStateOf(farmToday().toString()) }
    var who by rememberSaveable { mutableStateOf(ate.orEmpty()) }
    var missed by rememberSaveable { mutableStateOf(false) }
    if (out && m.quick == null) androidx.compose.runtime.LaunchedEffect(Unit) { m.loadQuick() }
    val cur = m.farm?.currency ?: "INR"
    val q = qty.replace(',', '.').toDoubleOrNull()
    val minor = if (price.isBlank()) 0L else toMinor(price, cur)
    val per = if (known > 0) known else weight.replace(',', '.').toDoubleOrNull() ?: 0.0
    val eaters = if (out) feedEaters(m, f) else emptyList()
    // The days since use was last logged, up to the chosen day.
    val first = f.s("not_logged_since").takeIf { out && it.isNotEmpty() }?.let { runCatching { java.time.LocalDate.parse(it).plusDays(1) }.getOrNull() }
    val gap = first?.let { java.time.temporal.ChronoUnit.DAYS.between(it, java.time.LocalDate.parse(date)).toInt() + 1 } ?: 0
    val days = if (missed && gap in 2..31) gap else 1
    // Everything is compared in the unit being typed.
    val factor = if (inKg && bags) per else 1.0
    val have = f.optDouble("on_hand", 0.0) * factor
    val left = q?.let { have - it * days }
    val short = out && left != null && factor > 0 && left < -0.01
    val typed = if (inKg) "kg" else t(unit)
    FormSheet(
        onDismissRequest = close,
        title = { Text((if (out) "➖ " + t("Used") else "➕ " + t("Bought")) + ": " + f.s("name")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (bags) Segments(listOf(true, false), inKg, listOf { if (it) "kg" else t(unit) }, { if (it != inKg) { inKg = it; qty = "" } })
                InputField(qty, { qty = it.take(10) }, label = { Text(t(if (days > 1) "How much each day" else "How much") + " ($typed)") }, singleLine = true, isError = short,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "kg_day")
                if (out) {
                    val quick = amountsToTap(f, who, eaters, inKg)
                    if (quick.isNotEmpty()) ChipRow { quick.forEach { (l, v) -> PickChip(q == v, { qty = plainNumber(v) }, label = { ChipText("${t(l)}: ${feedQty(v)} $typed") }) } }
                }
                if (inKg && bags && known <= 0) InputField(weight, { weight = it.take(8) }, label = { Text(t("Kg in one %s").format(t(unit))) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), supportingText = { Text(t("Asked only once.")) }, picks = "bag_kg")
                if (out && q != null && q > 0 && factor > 0 && left != null) Text(
                    if (short) "⚠️ " + t("Only %s in store. Log what you bought first.").format("${feedQty(have)} $typed")
                    else t("Leaves %s in store.").format("${feedQty(maxOf(0.0, left))} $typed"),
                    fontSize = 13.sp, color = if (short) Bad else Muted)
                if (!out && canSetUp(m)) InputField(price, { price = it.take(12) }, label = { Text(t("Price paid, optional") + " ($cur)") },
                    singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(),
                    supportingText = { Text(t("Saved as a running cost.")) }, isError = minor == null, picks = "money")
                if (eaters.size > 1) PickField(t("Who ate it"), who, eaters.map { it.choice }) { who = it }
                DateField(t("Day"), date, { date = it })
                if (gap in 2..31) PickChip(missed, { missed = !missed }, label = { ChipText((if (missed) "✓ " else "") + t("Same for all %d days since %s").format(gap, shortDay(first.toString())), t("All %d missed days").format(gap)) })
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("direction", dir).put("date", date)
                if (inKg && bags) { b.put("kg", q); if (known <= 0) b.put("bag_kg", per) } else b.put("qty", q)
                if (days > 1) b.put("from", first.toString())
                if (who.contains('|')) b.put("link_type", who.substringBefore('|')).put("link_id", who.substringAfter('|'))
                if (!out && (minor ?: 0) > 0) b.put("cost_minor", minor)
                m.feedMove(f.s("id"), b, "${feedQty(q!! * days)} $typed ${f.s("name")}"); close()
            }, enabled = q != null && q > 0 && minor != null && factor > 0 && !short) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Units that hold feed by weight, so its use is entered in kg from the start. */
private val sacks = setOf("bag", "bags", "sack", "sacks", "bale", "bales", "packet", "packets", "quintal", "ton", "tonne")

private fun isKg(unit: String) = unit.lowercase() in setOf("kg", "kgs")

/** What one bag weighs: 1 for feed kept in kg, 0 when it isn't known. */
internal fun kgPerUnit(f: JSONObject): Double = if (isKg(f.s("unit"))) 1.0 else f.optDouble("kg_per_unit", 0.0).coerceAtLeast(0.0)

/** Small amounts keep two decimals: 0.25 kg is a day's feed for a few quails. */
internal fun feedQty(v: Double): String = if (kotlin.math.abs(v) < 10) plainNumber(Math.round(v * 100) / 100.0) else fmtQty(Math.round(v * 10) / 10.0)

/** An amount of a feed, in kg whenever its weight is known. */
internal fun feedAmount(f: JSONObject, qty: Double): String =
    kgPerUnit(f).let { if (it > 0) "${feedQty(qty * it)} kg" else "${feedQty(qty)} ${t(f.s("unit"))}" }

/** Who a feed can be logged for: everything it is for, or one flock or animal; with how many there are. */
internal class Eater(val choice: Choice, val head: Int)

private fun feedEaters(m: AppModel, f: JSONObject): List<Eater> {
    val sp = f.s("species_id")
    val q = m.quick ?: return emptyList()
    val eats = if (sp.isEmpty()) emptySet() else f.s("also_for").split(",").filter { it.isNotEmpty() }.toSet() + sp
    val batches = q.batches.filter { (sp.isEmpty() || it.s("species_id") in eats) && it.s("status") != "incubating" }
    val animals = q.animals.filter { it.s("status") !in gone && (sp.isEmpty() || it.s("species_id") in eats) }
    // A feed for no one kind can still be logged for one kind.
    val kinds = if (eats.size != 1) (batches + animals).map { it.s("species_id") }.distinct() else emptyList()
    return listOf(Eater(Choice("", if (eats.size != 1) t("All the animals") else t("All: %s").format(t(speciesName(sp)))), 0)) +
        kinds.map { Eater(Choice("species|$it", t("All: %s").format(t(speciesName(it)))), 0) } +
        batches.map { Eater(Choice("batch|" + it.s("id"), batchLabel(it), t("Groups")), it.optInt("live_count")) } +
        animals.map { Eater(Choice("animal|" + it.s("id"), animalLabel(it), t("Animals")), 1) }
}

/** The usual amount for whoever is eating, and what was logged last time, to fill in with one tap. */
private fun amountsToTap(f: JSONObject, who: String, eaters: List<Eater>, inKg: Boolean): List<Pair<String, Double>> {
    val per = kgPerUnit(f)
    if (per <= 0) return emptyList()
    val shown = { kg: Double -> if (inKg) Math.round(kg * 100) / 100.0 else Math.round(kg / per * 100) / 100.0 }
    val head = eaters.firstOrNull { it.choice.id == who }?.head ?: 0
    val usual = if (who.isEmpty()) f.optDouble("typical_daily_use", 0.0) * per else f.optDouble("typical_per_head_per_day", 0.0) * head
    val last = f.optJSONArray("recent_moves").list { getJSONObject(it) }.firstOrNull {
        it.s("direction") == "out" && (if (who.isEmpty()) it.s("link_type") !in setOf("batch", "animal") else it.s("link_type") + "|" + it.s("link_id") == who)
    }?.let { it.optDouble("qty") * per } ?: 0.0
    return listOf("Usual" to shown(usual), "Last time" to shown(last)).filter { it.second > 0 }.distinctBy { it.second }
}

/** What was logged as used today, or that nothing was. */
private fun todayLine(f: JSONObject): String {
    val now = farmToday().toString()
    val used = f.optJSONArray("recent_moves").list { getJSONObject(it) }.filter { it.s("direction") == "out" && it.s("date") == now }.sumOf { it.optDouble("qty") }
    return if (used > 0) "✅ " + t("Logged today: %s").format(feedAmount(f, used)) else "📝 " + t("Nothing logged today yet.")
}
