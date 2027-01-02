package app.farmmanager

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.viewModelScope
import java.time.LocalDate
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/*
 * The Shop tab's forms. Each saves to the laptop before it closes: a refusal shows in the form, with everything typed
 * still there, and asking to sell more than the farm has logged opens a warning.
 */

/** A form that saves over the laptop link. [send] returns what to save, or a reason not to under "error". */
@Composable
private fun ShopForm(m: AppModel, title: String, close: () -> Unit, save: String, done: String, danger: Boolean = false, ready: Boolean = true,
                     send: suspend () -> JSONObject, over: ((Long) -> Unit)? = null, content: @Composable () -> Unit) {
    var saving by remember { mutableStateOf(false) }
    var problem by remember { mutableStateOf<String?>(null) }
    FormSheet(close, title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                problem?.let { Text("⚠️ $it", color = Bad) }
                content()
            }
        },
        confirmButton = {
            PopButton({
                saving = true; problem = null
                m.viewModelScope.launch {
                    val r = send()
                    saving = false
                    if (r.has("most") && over != null) over(r.optLong("most"))
                    else if (r.has("error")) problem = r.s("error").ifEmpty { null }
                    else { close(); m.message = if (r.s("meat_wait").isNotEmpty() && r.s("status") == "live") said(r.s("why")) else done; m.shopChanged() }
                }
            }, enabled = ready && !saving, danger = danger) { ButtonText(if (saving) t("Saving…") else save) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

internal fun refuse(why: String) = JSONObject().put("error", why)

/** The warning when more is asked for than the farm has logged. */
@Composable
internal fun OverLogged(most: Long, asked: Long, use: (Long) -> Unit, close: () -> Unit) = AlertDialog(
    onDismissRequest = close, containerColor = Palette.CardHigh, titleContentColor = Palette.Text, textContentColor = Palette.Text,
    title = { Text("⚠️ " + t("More than you have logged")) },
    text = {
        Text(if (most > 0) t("You asked to sell %d, but your records have enough for only %d. Sell %d, or log more on the farm first.").format(asked, most, most)
        else t("Your records have none to sell now. Log it on the farm first, then put it on sale."))
    },
    confirmButton = { if (most > 0) PopButton({ use(most); close() }) { ButtonText(t("Sell %d").format(most)) } else PopButton(close) { ButtonText(t("OK")) } },
    dismissButton = if (most > 0) { { TextButton(close) { ButtonText(t("Change the number")) } } } else null)

@Composable
private fun NumberField(value: String, change: (String) -> Unit, label: String, hint: String = "", decimal: Boolean = false, picks: String = "", first: List<String> = emptyList()) =
    InputField(value, { change(it.filter { c -> c.isDigit() || decimal && (c == '.' || c == ',') }.take(9)) }, Modifier.fillMaxWidth(), label = { Text(label) }, singleLine = true,
        supportingText = if (hint.isEmpty()) null else { { Text(hint) } }, keyboardOptions = KeyboardOptions(keyboardType = if (decimal) KeyboardType.Decimal else KeyboardType.Number), picks = picks, first = first)

@Composable
private fun WordsField(value: String, change: (String) -> Unit, label: String, hint: String = "", max: Int = 200, lines: Int = 1, type: KeyboardType = KeyboardType.Text, picks: String = "", first: List<String> = emptyList()) =
    InputField(value, { change(it.take(max)) }, Modifier.fillMaxWidth(), label = { Text(label) }, singleLine = lines == 1, minLines = lines,
        supportingText = if (hint.isEmpty()) null else { { Text(hint) } }, keyboardOptions = KeyboardOptions(keyboardType = type), picks = picks, first = first)

@Composable
private fun YesChip(on: Boolean, label: String, change: (Boolean) -> Unit) = ChipRow { PickChip(on, { change(!on) }, label = { ChipText((if (on) "✓ " else "") + label) }) }

private fun unitCount(s: String) = s.replace(",", ".").toDoubleOrNull()
internal fun plain(minor: Long, cur: String) = if (minor == 0L) "" else java.math.BigDecimal(minor / minorIn(cur)).setScale(2, java.math.RoundingMode.HALF_UP).stripTrailingZeros().toPlainString()

/** How long a food keeps, and where that figure comes from. */
@Composable
private fun UsualLine(u: JSONObject?) {
    if (u == null || u.optInt("days") == 0) return
    Text("⏳ " + t("Usually keeps %d days %s.").format(u.optInt("days"), t(u.s("where"))) + " " + t(if (u.s("source").isEmpty()) "This is a typical figure." else "From a published guide."), color = Muted, fontSize = 13.sp)
}

// ---------------------------------------------------------------- choosing what to sell

/** Picks what to put on the website: from the farm's records, counted by hand, or a box. [about] is the record it was opened from. */
@Composable
internal fun SellSheet(m: AppModel, about: Pair<String, String>?, close: () -> Unit, idea: JSONObject? = null) {
    var list by remember { mutableStateOf<List<JSONObject>?>(null) }
    var problem by remember { mutableStateOf<String?>(null) }
    var chosen by remember { mutableStateOf<JSONObject?>(null) }
    var box by remember { mutableStateOf(false) }
    var again by remember { mutableStateOf(false) } // the same animals, sold another way too
    var word by remember { mutableStateOf("") }
    DisposableEffect(Unit) {
        val asking = m.viewModelScope.launch {
        if (m.shop.data == null) m.loadShop()
        val r = m.shopSend("GET", "/candidates")
        if (m.shop.data == null || r.has("error")) { problem = r.s("error").ifEmpty { m.shop.problem ?: t("No answer. Check the connection and try again.") }; return@launch }
        var all = r.optJSONArray("list").list { getJSONObject(it) }
        val offer = idea?.optJSONObject("offer")
        if (offer != null) chosen = offer // the farmer counts it: the form opens filled in
        else if (idea != null) {
            val kinds = if (idea.s("from") == "live") listOf("animal", "batch") else listOf(idea.s("from"))
            val ids = idea.optJSONArray("stock_ids").list { getString(it) }
            all = all.filter { val x = it.optJSONObject("source") ?: JSONObject(); x.s("kind") in kinds && x.s("id") in ids && it.s("listing_id").isEmpty() }
            if (all.isEmpty()) problem = t("This can't be sold right now: it may be sick, sold or not old enough.")
            if (all.size == 1) chosen = all[0]
        } else if (about != null) {
            all = all.filter { it.s("subject_id") == about.second || it.optJSONObject("source")?.s("id") == about.second }
            if (all.isEmpty()) problem = t("This can't be sold right now: it may be sick, sold or not old enough.")
            if (all.size == 1) chosen = all[0]
        }
        list = all
        }
        onDispose { asking.cancel() }
    }
    var crop by remember { mutableStateOf(true) } // first ask what is sold from it
    val c = chosen
    if (c != null && crop && c.optJSONObject("source")?.s("kind") == "crop") return ProduceSheet(m, c, close, change = { l -> chosen = JSONObject(c.toString()).put("listing_id", l.s("id")); crop = false }) { chosen = it; crop = false }
    if (c != null) {
        val had = m.shop.listings.firstOrNull { it.s("id") == c.s("listing_id") && c.s("listing_id").isNotEmpty() }
        return key(again) { ProductForm(m, if (again) null else had, c, close, also = if (again) had?.s("title") else null, another = { again = true }) }
    }
    if (box) return BoxForm(m, close)
    FormSheet(close, title = { Text("🛒 " + t("What do you want to sell?")) }, confirmButton = {}, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                problem?.let { Text("⚠️ $it", color = Bad) }
                val all = list
                if (all == null) { if (problem == null) Text(t("Loading…")); return@Column }
                if (about == null && idea == null) {
                    ButtonRow {
                        GhostButton({ chosen = byHand() }) { ButtonText("✍️ " + t("Something I count myself"), "✍️ " + t("My own count")) }
                        if (m.shop.listings.count { it.s("category") != "bundle" } > 1) GhostButton({ box = true }) { ButtonText("🧺 " + t("A box of products")) }
                    }
                    if (all.size > 8) InputField(word, { word = it }, Modifier.fillMaxWidth(), placeholder = { Text("🔍 " + t("Search your farm")) }, singleLine = true)
                }
                val found = all.filter { (it.s("label") + it.s("title")).contains(word.trim(), ignoreCase = true) }
                if (found.isEmpty() && problem == null) Text(t("Nothing matches."), color = Muted)
                found.groupBy { it.s("group") }.forEach { (group, rows) ->
                    MicroHeader(t(group))
                    rows.forEach { x ->
                        val src = x.optJSONObject("source") ?: JSONObject()
                        val sub = when {
                            x.s("listing_id").isNotEmpty() -> t("Already on the website")
                            src.s("kind") == "manual" -> ""
                            x.optLong("on_farm") > 0 -> t("Logged: %s").format(poolAmount(x.optLong("on_farm"), unitOf(src.s("kind"))))
                            else -> said(x.s("why")).ifEmpty { t("None logged yet") }
                        }
                        OpenRow(x.s("icon").ifEmpty { shopIcons[x.s("category")] ?: "🌾" }, x.s("label"), sub) { chosen = x }
                    }
                }
            }
        })
}

/**
 * What is sold from a crop: a coconut tree gives coconuts, but also coir. The usual things are there at once, and the
 * agent looks each plant up once and adds what it finds.
 */
@Composable
internal fun ProduceSheet(m: AppModel, c: JSONObject, close: () -> Unit, change: (JSONObject) -> Unit, next: (JSONObject) -> Unit) {
    val src = c.getJSONObject("source")
    val path = "/plants/${src.s("id")}?crop=${src.s("product")}"
    var v by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf<String?>(null) }
    var what by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    var unit by remember { mutableStateOf("") }
    var one by remember { mutableStateOf("") }
    var asks by remember { mutableStateOf(0) }
    LaunchedEffect(asks) {
        var r = if (asks > 0) m.shopSend("POST", path, JSONObject().put("again", true)) else m.shopSend("GET", path)
        if (asks == 0 && r.optBoolean("can_ask") && r.s("status").isEmpty()) { v = r; r = m.shopSend("POST", path, JSONObject().put("again", false)) }
        while (true) {
            if (r.has("choices")) { v = r; problem = null } else { problem = r.s("error").ifEmpty { t("No answer. Check the connection and try again.") }; break }
            if (r.s("status") != "looking") break
            delay(6000)
            r = m.shopSend("GET", path)
        }
    }
    val d = v
    val choices = d?.optJSONArray("choices").list { getJSONObject(it) }
    val x = choices.firstOrNull { it.s("name") == what } ?: if (what == NEW_PRODUCE) null else choices.firstOrNull()
    val units = (if (x != null) x.optJSONArray("sold") else d?.optJSONArray("units")).list { getJSONObject(it) }
    val u = units.firstOrNull { it.s("label") == unit } ?: units.firstOrNull()
    // A weight the agent guessed isn't used until the farmer has said what one weighs.
    val guess = u?.optBoolean("guess") == true
    val grams = Math.round((one.replace(',', '.').toDoubleOrNull() ?: 0.0) * 1000)
    FormSheet(close, title = { Text(c.s("icon").ifEmpty { "🌾" } + " " + t("Sell from %s").format(t(c.s("title")))) },
        confirmButton = { PopButton({ next(produceCandidate(c, x, if (guess) JSONObject(u.toString()).put("qty", grams) else u!!, units, name.trim())) }, enabled = u != null && (!guess || grams > 0) && (x != null || name.isNotBlank())) { ButtonText(t("Next")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                problem?.let { Text("⚠️ $it", color = Bad) }
                val had = m.shop.listings.filter { l -> l.s("subject_type") == "plot" && l.s("subject_id") == src.s("id") ||
                    l.optJSONArray("parts").list { getJSONObject(it) }.any { it.s("source_id") == src.s("id") && it.s("product") == src.s("product") } }
                if (had.isNotEmpty()) {
                    Text(t("Already on the website"), color = Muted, fontSize = 13.sp)
                    ButtonRow { had.forEach { l -> GhostButton({ change(l) }) { ButtonText("✏️ " + l.s("title")) } } }
                }
                if (d == null) { if (problem == null) Text(t("Loading…")); return@Column }
                PickOrName(t("What do you sell?"), x?.s("name") ?: NEW_PRODUCE, name, choices.map { Choice(it.s("name"), produceName(it.s("name"))) }, NEW_PRODUCE, 50) { id, words -> what = id; name = words; one = "" }
                PickField(t("Sold by"), u?.s("label").orEmpty(), units.map { Choice(it.s("label"), wayName(it.s("label"))) }) { unit = it; one = "" }
                if (guess) (u!!.optLong("qty") / 1000.0).let { g -> NumberField(one, { one = it }, t("What does one weigh? (kg)"), t("The agent guessed %s kg, which isn't checked. Weigh a few of yours.").format(fmtQty(g)), decimal = true, picks = "kg_day", first = listOf(fmtQty(g))) }
                Text(when {
                    x != null && !x.optBoolean("by_hand") -> t("Its stock comes from the harvest you log.") + if (u != null && !guess && !u.s("label").first().isDigit()) " " + t("The weight of one is a usual figure, which you can change next.") else ""
                    x != null && x.s("needs").isNotEmpty() -> t("You count this one yourself. It takes %s.").format(t(x.s("needs")))
                    x != null && x.optBoolean("made") -> t("You count this one yourself, because it is made after the harvest.")
                    else -> t("You count this one yourself.")
                }, color = Muted, fontSize = 13.sp)
                when (d.s("status")) {
                    "looking" -> Text("🔎 " + t("The agent is looking up what %s is sold as. It can take several minutes. You can go on, and what it finds will be here next time.").format(t(d.s("crop"))), fontSize = 13.sp)
                    "done" -> Text("✓ " + t("Looked up by the agent. Check that it fits your farm."), fontSize = 13.sp)
                    "failed" -> Text("⚠️ " + t("The search didn't work: %s").format(t(d.s("error"))), color = Warn, fontSize = 13.sp)
                    else -> if (!d.optBoolean("can_ask")) Text(t("This is the usual list. Set up the AI agent to have each plant looked up."), color = Muted, fontSize = 13.sp)
                }
                val pages = d.optJSONArray("sources").list { getJSONObject(it) }.take(4)
                if (pages.isNotEmpty()) {
                    val open = androidx.compose.ui.platform.LocalUriHandler.current
                    ButtonRow { pages.forEach { p -> TextButton({ runCatching { open.openUri(p.s("url")) } }) { ButtonText("🔗 " + (android.net.Uri.parse(p.s("url")).host ?: p.s("title")).removePrefix("www.")) } } }
                }
                if (d.optBoolean("can_ask") && d.s("status") in setOf("done", "failed")) GhostButton({ asks++ }) { ButtonText("🔎 " + t("Look again")) }
            }
        })
}

internal const val NEW_PRODUCE = "~other"

/** The crop [c] as the product [x] of it, or as something new called [name], sold by [u]. */
internal fun produceCandidate(c: JSONObject, x: JSONObject?, u: JSONObject, units: List<JSONObject>, name: String): JSONObject {
    val out = JSONObject(c.toString()).put("title", x?.s("title") ?: name).put("category", x?.s("category") ?: "produce").put("unit_label", u.s("label")).put("listing_id", "")
    val src = c.getJSONObject("source")
    if (x == null || x.optBoolean("by_hand")) return out.apply {
        remove("ways"); remove("market_minor"); remove("why"); remove("usual")
        x?.optJSONObject("usual")?.let { put("usual", it) }
    }.put("on_farm", 0).put("subject_type", "plot").put("subject_id", src.s("id")).put("source", JSONObject().put("kind", "manual").put("unit", u.s("unit")).put("qty", u.optLong("qty")))
    val first = listOf(u) + units.filter { it.s("label") != u.s("label") && !it.optBoolean("guess") } // the one chosen opens the form
    if (x.optJSONObject("usual") != null) out.put("usual", x.getJSONObject("usual")) else out.remove("usual")
    return out.put("source", JSONObject(src.toString()).put("qty", u.optLong("qty")))
        .put("ways", JSONArray(first.mapIndexed { i, w -> JSONObject().put("id", "u$i").put("name", w.s("label")).put("qty", w.optLong("qty")).put("unit_label", w.s("label")).put("purpose", "").put("per_kg", false) }))
}

private fun byHand() = JSONObject().put("title", "").put("category", "other").put("unit_label", "each").put("source", JSONObject().put("kind", "manual").put("unit", "piece").put("qty", 1))

/** What a kind of stock is counted in. */
internal fun unitOf(kind: String) = when (kind) { "milk" -> "ml"; "crop", "honey", "store" -> "g"; else -> "piece" }

/** How many units of [size] each can be sold from [logged]. */
internal fun mostUnits(logged: Long, size: Long): Long = if (size < 1) 0 else logged / size

// ---------------------------------------------------------------- a product

/** How something is usually sold, in the farmer's language: "25 at a time", "6 eggs", "500 g". */
/** A product's own name where the crop list means the plant: the nut, not the palm; the wood, not trees for wood. */
internal fun produceName(s: String): String = t("$s (product)").takeIf { it != "$s (product)" && L.lang != "en" } ?: t(s)

internal fun wayName(s: String): String {
    val n = Regex("\\d+").find(s)?.value ?: return t(s)
    val unit = Regex("\\d+ (g|kg|ml|litres?)").matchEntire(s)?.groupValues?.get(1)
    return if (unit != null) "$n ${t(unit)}" else {
        val last = Regex("\\d+").findAll(s).last()
        t(s).takeIf { it != s } ?: t(s.replaceRange(last.range, "%s")).format(last.value)
    }
}

/** What animals at a [stage] are sold for: full-grown ones for meat, breeding or to keep, young ones only to grow out. */
internal fun purposesAt(ways: List<JSONObject>, stage: String): List<String> =
    if (ways.any { it.s("stage").isNotEmpty() }) ways.filter { it.s("stage") == stage }.map { it.s("purpose") }.distinct()
    else if (stage == "baby" || stage == "young") listOf("") else listOf("meat", "breeding", "")

/** What grown animals are sold for when that isn't chosen yet: breeding if the farm keeps them as [breeders], otherwise the commonest, meat. */
internal fun purposeFor(can: List<String>, chosen: String, breeders: String): String =
    if (chosen.isNotEmpty() && chosen in can) chosen else if (breeders in can && breeders.isNotEmpty()) breeders else can.firstOrNull().orEmpty()

/** The ways to sell for one stage and purpose. What isn't an animal has neither, and shows them all. */
internal fun waysFor(ways: List<JSONObject>, stage: String, purpose: String): List<JSONObject> =
    if (ways.any { it.s("stage").isNotEmpty() }) ways.filter { it.s("stage") == stage && it.s("purpose") == purpose } else ways

/** A new product from the candidate [c], or changes to [l]. [also] is the product that already sells the same animals. */
@Composable
internal fun ProductForm(m: AppModel, l: JSONObject?, c: JSONObject?, close: () -> Unit, also: String? = null, another: () -> Unit = {}) {
    val d = m.shop.data ?: return close()
    val cur = m.farm?.currency ?: "INR"
    val v = l ?: c!!
    val src = if (l == null) c!!.getJSONObject("source") else null
    val kind = src?.s("kind").orEmpty()
    val logged = kind in setOf("eggs", "milk", "crop", "honey", "store")
    val base = if (unitOf(kind) == "piece") 1 else 1000
    val only = kind == "animal" || kind == "houseplant"
    var live by remember { mutableStateOf(v.s("status") != "paused") }
    var title by remember { mutableStateOf(v.s("title")) }
    var category by remember { mutableStateOf(v.s("category")) }
    var size by remember { mutableStateOf(if (src == null) "" else fmtQty(src.optLong("qty", 1) / base.toDouble())) }
    var unit by remember { mutableStateOf(v.s("unit_label")) }
    var price by remember { mutableStateOf(plain(v.optLong("price_minor"), cur)) }
    var most by remember { mutableStateOf(if (l != null) l.optLong("max_per_cart").toString() else v.optLong("most").takeIf { it > 0 }?.toString() ?: if (kind == "animal") "1" else "10") }
    var all by remember { mutableStateOf(true) }
    var count by remember { mutableStateOf("") }
    var made by remember { mutableStateOf(farmToday().toString()) }
    var keeps by remember { mutableStateOf("") }
    var about by remember { mutableStateOf(v.s("description")) }
    var care by remember { mutableStateOf(v.s("care")) }
    var more by remember { mutableStateOf(false) }
    var deposit by remember { mutableStateOf(plain(v.optLong("deposit_minor"), cur)) }
    var ahead by remember { mutableStateOf(v.s("preorder_on")) }
    var tax by remember { mutableStateOf(if (v.optInt("tax_bp") == 0) "" else fmtQty(v.optInt("tax_bp") / 100.0)) }
    var hsn by remember { mutableStateOf(v.s("hsn")) }
    // How live animals are sold: how grown, for what, and by the animal, the set or the kg.
    val part = l?.optJSONArray("parts").list { getJSONObject(it) }.singleOrNull()
    val animals = maxOf(1L, part?.optLong("qty") ?: 1)
    val ways = remember { (if (src == null) null else c!!.optJSONArray("ways")).list { getJSONObject(it) } }
    val fromFarm = src != null && (c!!.optJSONArray("stages")?.length() ?: 0) > 0
    val names = ((if (fromFarm) c!!.optJSONArray("stages") else l?.optJSONArray("stages")) ?: d.optJSONArray("stages")).list { getJSONObject(it) }
    var stage by remember { mutableStateOf(v.s("stage").ifEmpty { if (fromFarm) "adult" else "" }) }
    var purpose by remember { mutableStateOf(if (fromFarm) purposeFor(purposesAt(ways, stage), "", c!!.s("purpose")) else v.s("purpose")) }
    var way by remember { mutableStateOf(waysFor(ways, stage, purpose).firstOrNull()?.s("id").orEmpty()) }
    var perKg by remember { mutableStateOf(v.optBoolean("per_kg")) }
    var weighs by remember { mutableStateOf((if (l != null) l.optLong("unit_g") / animals else c!!.optLong("weight_g")).let { if (it > 0) fmtQty(it / 1000.0) else "" }) }
    val animal = fromFarm || category == "fish" || d.optJSONArray("categories").list { getJSONObject(it) }.any { it.s("id") == category && it.optBoolean("live") }
    val pieces = if (l != null) part?.s("unit") == "piece" else unitOf(kind) == "piece" && kind != "eggs"
    fun sellAs(id: String) {
        val w = ways.firstOrNull { it.s("id") == id } ?: return
        way = id; perKg = w.optBoolean("per_kg"); unit = w.s("unit_label")
        if (!only) size = fmtQty(w.optLong("qty") / base.toDouble())
    }
    fun sellFor(p: String) { purpose = p; waysFor(ways, stage, p).let { w -> sellAs((w.firstOrNull { it.s("id") == way } ?: w.firstOrNull())?.s("id").orEmpty()) } }
    fun grown(s: String) { val was = purpose; stage = s; sellFor(purposeFor(purposesAt(ways, s), was, c?.s("purpose").orEmpty())) }
    remember { if (fromFarm) sellFor(purpose); 0 } // before byKg is read, or the form would open with a price for each
    val byKg = perKg && pieces && (animal || category == "meat")
    val farmPhoto = c?.s("farm_photo").orEmpty()
    var useFarmPhoto by remember { mutableStateOf(farmPhoto.isNotEmpty()) }
    val had = remember { mutableStateListOf<String>().apply { addAll(l?.optJSONArray("photos").list { getString(it) }) } }
    val new = remember { mutableStateListOf<HelpPhoto>() }
    var over by remember { mutableStateOf<Pair<Long, Long>?>(null) }
    var removing by remember { mutableStateOf(false) }
    val picker = rememberPhotoPicker { new += it }

    val each = ((unitCount(size) ?: 0.0) * base).let { Math.round(it) }
    val can = if (src == null || kind == "manual") 0 else mostUnits(c!!.optLong("on_farm"), if (only) 1 else each)
    val sell = if (all) null else count.toLongOrNull()

    over?.let { (n, asked) -> OverLogged(n, asked, { count = it.toString() }) { over = null } }
    if (removing) return ShopForm(m, "🗑️ " + t("Remove from the shop?"), { removing = false }, t("Remove"), t("Removed from the shop"), danger = true,
        send = { m.shopSend("DELETE", "/listings/${l!!.s("id")}").also { if (!it.has("error")) close() } }) { Text(t("Past orders keep it. Your farm record isn't touched.")) }

    ShopForm(m, "🛒 " + if (l != null) t("Edit %s").format(l.s("title")) else t("Sell on the website"), close, t("Save"), t(if (l != null) "Saved" else if (live) "On the website" else "Saved, not on sale yet"),
        over = { n -> over = n to (sell ?: 0) },
        send = send@{
            val p = if (price.isBlank()) 0L else toMinor(price, cur) ?: return@send refuse(t("Enter an amount of money."))
            val dep = if (deposit.isBlank()) 0L else toMinor(deposit, cur) ?: return@send refuse(t("Enter an amount of money."))
            if (title.isBlank()) return@send refuse(t("Give it a name customers will see."))
            if (src != null && !only && each < 1) return@send refuse(t("Say how much one unit is."))
            if (src != null && kind != "manual" && !only && !all) {
                if (sell == null || sell < 1) return@send refuse(t("Enter how many are for sale."))
                if (sell > can) { over = can to sell; return@send refuse("") }
            }
            if (kind == "manual" && count.toLongOrNull() == null) return@send refuse(t("Enter how many you have."))
            val one = Math.round((unitCount(weighs) ?: 0.0) * 1000)
            if (byKg && one < 1) return@send refuse(t("Enter about how much one weighs, so customers see about what it costs."))
            val body = listingBody(v, "stage" to if (animal) stage else "", "purpose" to if (animal) purpose else ways.firstOrNull { it.s("id") == way }?.s("purpose") ?: if (src == null) v.s("purpose") else "",
                "per_kg" to byKg, "unit_g" to if (animal || byKg) one * (if (l != null) animals else maxOf(1, each)) else 0, "title" to title.trim(), "category" to category, "unit_label" to unit.trim().ifEmpty { "each" }, "price_minor" to p.takeIf { it > 0 }, "deposit_minor" to dep,
                "tax_bp" to Math.round((unitCount(tax) ?: 0.0) * 100).toInt(), "hsn" to hsn.trim(), "max_per_cart" to (most.toLongOrNull() ?: 0), "status" to if (live) "live" else "paused", "preorder_on" to ahead,
                "description" to about.trim(), "care" to care.trim(), "subject_type" to v.s("subject_type"), "subject_id" to v.s("subject_id"), "reserved_note" to v.s("reserved_note"))
            val r = if (l != null) m.shopSend("PUT", "/listings/${l.s("id")}", body) else {
                val from = JSONObject(src.toString()).apply {
                    if (!only) put("qty", each)
                    if (sell != null && kind != "manual") put("sell", sell)
                    keeps.toIntOrNull()?.let { put("shelf_days", it) }
                }
                m.shopSend("POST", "/listings", JSONObject().put("listing", body).put("from", JSONArray().put(from)).put("stock", if (kind == "manual" && (ahead.isNotEmpty() || made == farmToday().toString())) count.toLong() else 0).put("farm_photo", if (useFarmPhoto) farmPhoto else ""))
            }
            if (r.has("error")) return@send r
            // From here it is saved: what fails now is told, without saving it twice.
            val id = l?.s("id") ?: r.s("id")
            if (kind == "manual" && ahead.isEmpty() && made != farmToday().toString() && count.toLong() > 0) m.shopSend("PUT", "/listings/$id/stock", JSONObject().put("units", count.toLong()).put("note", "").put("made_on", made)).let { if (it.has("error")) m.error = it.s("error") }
            new.forEach { x -> m.shopSend("POST", "/listings/$id/photos", JSONObject().put("data", x.base64)).let { if (it.has("error")) m.error = it.s("error") } }
            JSONObject()
        }) {
        YesChip(live, t("Publish to the website")) { live = it }
        WordsField(title, { title = it }, t("Name customers see"), max = 80)
        PickField(t("Kind"), category, d.optJSONArray("categories").list { getJSONObject(it) }.map { Choice(it.s("id"), t(it.s("name"))) }) { category = it }
        if (also != null) Text(t("Shares its stock with %s: when one sells, there are fewer of both.").format(also), color = Muted, fontSize = 13.sp)
        if (animal) {
            MicroHeader(t("How grown are they?"))
            ChipRow { (names.map { it.s("id") to it.s("name") } + if (fromFarm) emptyList() else listOf("" to "Not said")).forEach { (k, n) -> PickChip(stage == k, { grown(k) }, label = { ChipText(t(n)) }) } }
            c?.s("weaned_on")?.takeIf { it.isNotEmpty() && stage == "baby" }?.let { Text(t("Still very young: most farms sell them after weaning, around %s.").format(dayText(it)), color = Warn, fontSize = 13.sp) }
            MicroHeader(t("What are they sold for?"))
            ChipRow { purposesAt(ways, stage).forEach { p -> PickChip(purpose == p, { sellFor(p) }, label = { ChipText(when {
                p == "meat" -> t("For meat"); p == "breeding" -> t("For breeding"); stage == "baby" || stage == "young" -> t("To grow out"); else -> t("To keep, or not said")
            }) }) } }
        }
        val mine = waysFor(ways, stage, purpose)
        if (mine.isNotEmpty()) PickField(t(if (fromFarm) "How do you sell them?" else "How do you sell it?"), way, mine.map { Choice(it.s("id"), wayName(it.s("name"))) }) { sellAs(it) }
        else if (pieces && (animal || category == "meat")) {
            MicroHeader(t("The price is"))
            ChipRow {
                PickChip(!perKg, { perKg = false }, label = { ChipText(t("For one unit")) })
                PickChip(perKg, { perKg = true }, label = { ChipText(t("For a kg")) })
            }
        }
        if (kind == "batch") NumberField(size, { size = it }, t("Animals in one unit"), picks = "count")
        if (src != null && !only && kind != "batch" && kind != "propagation" && kind != "manual") NumberField(size, { size = it }, t(when (unitOf(kind)) { "ml" -> "Litres in one unit"; "g" -> "Kg in one unit"; else -> "Eggs in one pack" }), decimal = base > 1, picks = if (base > 1) "kg_day" else "count", first = ways.map { fmtQty(it.optLong("qty") / base.toDouble()) }.distinct())
        WordsField(unit, { unit = it }, t("Sold as"), t("For example 6 eggs, 1 kg, or each"), max = 40, picks = "shop_unit", first = listOf(v.s("unit_label")).filter { it.isNotEmpty() })
        if (animal || byKg) NumberField(weighs, { weighs = it }, t("Weight of one (kg)"), c?.s("weighed_on")?.takeIf { it.isNotEmpty() }?.let { t("Your last weighing, %s").format(dayText(it)) } ?: t("Weigh a few and enter the average"), decimal = true, picks = "kg_one")
        // How many to sell: chosen by the farmer, never more than is logged.
        if (kind == "manual") {
            NumberField(count, { count = it }, t(if (ahead.isNotEmpty()) "How many can be ordered ahead" else "How many you have"), picks = "count")
            if (ahead.isEmpty()) DateField(t("Made or packed on"), made, { made = it })
        } else if (src != null && !only && also == null) {
            Text(t("Your records have enough for %d.").format(can), fontWeight = FontWeight.SemiBold)
            if (can == 0L && c!!.s("why").isNotEmpty()) Text(said(c.s("why")), color = Warn, fontSize = 13.sp)
            ChipRow {
                PickChip(all, { all = true }, label = { ChipText(t(if (logged) "Sell all I log" else "Sell all of them")) })
                PickChip(!all, { all = false }, label = { ChipText(t("Sell only some")) })
            }
            if (!all) NumberField(count, { count = it }, t("How many to sell"), t("At most %d").format(can), picks = "count", first = listOf(can).filter { it > 0 }.map { it.toString() })
        }
        if (src != null && c!!.optJSONObject("usual") != null) {
            UsualLine(c.optJSONObject("usual"))
            NumberField(keeps, { keeps = it.take(4) }, t("Yours keeps for how many days? (optional)"), t("After that it comes off the website by itself."), picks = "days")
        }
        val market = when {
            l != null -> if (l.isNull("price_minor")) l.optLong(if (l.optBoolean("per_kg")) "rate" else "price") else 0
            byKg && purpose != "breeding" -> c!!.optLong("market_minor")
            else -> 0
        }
        NumberField(price, { price = it }, t(if (byKg) "Price for a kg" else "Price") + " ($cur)", when {
            market > 0 -> t("Empty = your selling price, now %s").format(money(market, cur))
            animal && (!byKg || purpose == "breeding") -> t("Customers see it once it has a price")
            else -> t("Empty = your price from Selling prices, if it has one")
        }, decimal = true, picks = "price", first = if (market > 0) listOf(plain(market, cur)) else emptyList())
        if (byKg) {
            val g = Math.round((unitCount(weighs) ?: 0.0) * 1000) * (if (l != null) animals else maxOf(1, each))
            val rate = (if (price.isBlank()) null else toMinor(price, cur)) ?: market
            Text("⚖️ " + (if (g > 0 && rate > 0) t("Customers see about %s for about %s.").format(money(Math.round(rate * g / 1000.0), cur), poolAmount(g, "g")) + " " else "") + t("You weigh it before it leaves, and the price follows the scale."), color = Muted, fontSize = 13.sp)
        }
        NumberField(most, { most = it.take(4) }, t("Most in one cart"), picks = "cart")
        WordsField(about, { about = it }, t("About it"), max = 2000, lines = 2)
        WordsField(care, { care = it }, t("Care or storage"), max = 2000, lines = 2, picks = "care:$category")
        MicroHeader(t("Photos"))
        if (had.isNotEmpty() || new.isNotEmpty()) ChipRow {
            had.forEach { id -> Column {
                ShopPhoto(m, id, Modifier.size(84.dp).clip(RoundedCornerShape(12.dp)))
                TextButton({ m.viewModelScope.launch { val r = m.shopSend("DELETE", "/photos/$id"); if (r.has("error")) m.error = r.s("error") else { had -= id; m.loadShop() } } }) { ButtonText(t("Remove")) }
            } }
            new.forEach { x -> Column {
                Image(x.picture.asImageBitmap(), t("Photo"), Modifier.size(84.dp).clip(RoundedCornerShape(12.dp)), contentScale = ContentScale.Crop)
                TextButton({ new -= x }) { ButtonText(t("Remove")) }
            } }
        }
        ButtonRow {
            GhostButton(picker.camera) { ButtonText("📷 " + t("Take a photo")) }
            GhostButton(picker.gallery) { ButtonText("🖼️ " + t("Choose from gallery")) }
        }
        picker.problem?.let { Text(it, color = Bad) }
        if (farmPhoto.isNotEmpty()) YesChip(useFarmPhoto, t("Use the farm's own photo")) { useFarmPhoto = it }
        FoldHead(t("Deposit and tax"), 0, more) { more = !more }
        if (more) {
            NumberField(deposit, { deposit = it }, t("Deposit to reserve") + " ($cur)", t("The rest is paid on collection"), decimal = true, picks = "money")
            DateField(t("Pre-order: ready around"), ahead, { ahead = it }, optional = true, future = true)
            NumberField(tax, { tax = it.take(5) }, t("Tax included in the price, %"), decimal = true, picks = "tax")
            if (m.inIndia) WordsField(hsn, { hsn = it }, t("HSN code"), t("The usual code is filled in. Ask your accountant if unsure."), max = 12)
            if (m.inIndia && m.shop.data?.optJSONObject("settings")?.s("tax_number").isNullOrEmpty()) Text(t("GST is shown on invoices only after you add your GSTIN in Setup."), color = Muted, fontSize = 13.sp)
        }
        if (l != null && c != null && c.optJSONArray("ways").list { getJSONObject(it) }.any { it.s("stage").isNotEmpty() }) GhostButton(another) { ButtonText("＋ " + t("Sell these another way too"), "＋ " + t("Another way")) }
        if (l != null) GhostButton({ removing = true }) { ButtonText("🗑️ " + t("Remove from the shop"), color = Bad) }
    }
}

// ---------------------------------------------------------------- stock and expiry

/** How many are for sale, how long it keeps, and what was used at home or broke. */
@Composable
internal fun StockSheet(m: AppModel, l: JSONObject, close: () -> Unit) {
    val p = l.optJSONArray("parts").list { getJSONObject(it) }.first()
    val kind = p.s("kind")
    val manual = kind == "manual"
    val lots = kind in setOf("eggs", "milk", "crop", "honey", "manual") // these are used up and expire; the others are counted on the farm
    val can = l.optLong("on_farm")
    val path = "/listings/${l.s("id")}"
    var all by remember { mutableStateOf(!manual && p.isNull("limit")) }
    var count by remember { mutableStateOf(l.optLong("stock").toString()) }
    var made by remember { mutableStateOf(farmToday().toString()) }
    var over by remember { mutableStateOf<Pair<Long, Long>?>(null) }
    var part by remember { mutableStateOf("") }
    over?.let { (n, asked) -> OverLogged(n, asked, { count = it.toString() }) { over = null } }
    if (part == "out") return TakeOutForm(m, l, p, close)
    if (part == "keeps") return ShelfForm(m, l, p, close)
    ShopForm(m, "🔢 " + t("How many of %s").format(l.s("title")), close, t("Save"), t("Stock updated on the website"),
        over = { n -> over = n to (count.toLongOrNull() ?: 0) },
        send = send@{
            val n = count.toLongOrNull()
            if (!all && n == null) return@send refuse(t("Enter how many are for sale."))
            if (!all && !manual && n!! > can) { over = can to n; return@send refuse("") }
            m.shopSend("PUT", "$path/stock", JSONObject().put("units", if (all) JSONObject.NULL else n).put("note", "").put("made_on", if (manual && (n ?: 0) > l.optLong("stock")) made else ""))
        }) {
        if (!manual) {
            Text(t("Your records have enough for %d.").format(can), fontWeight = FontWeight.SemiBold)
            ChipRow {
                PickChip(all, { all = true }, label = { ChipText(t(if (lots) "Sell all I log" else "Sell all of them")) })
                PickChip(!all, { all = false }, label = { ChipText(t("Sell only some")) })
            }
        }
        if (!all) NumberField(count, { count = it }, t("For sale now (%s)").format(l.s("unit_label")), if (manual) t("You keep this count yourself.") else t("At most %d").format(can), picks = "count", first = listOf(can).filter { it > 0 && !manual }.map { it.toString() })
        if (manual && (count.toLongOrNull() ?: 0) > l.optLong("stock")) DateField(t("The new ones were made on"), made, { made = it })
        if (l.optLong("held") > 0) Text(t("%d of these are in customers' carts.").format(l.optLong("held")), color = Muted, fontSize = 13.sp)
        if (lots) {
            if (p.optInt("shelf_days") > 0) Text("⏳ " + t("Comes off the website after %d days.").format(p.optInt("shelf_days")), color = Muted)
            if (l.s("use_by").isNotEmpty()) Text(t("The oldest is best before %s.").format(dayText(l.s("use_by"))), color = Muted)
            ButtonRow {
                GhostButton({ part = "out" }) { ButtonText("➖ " + t("Used or broken")) }
                GhostButton({ part = "keeps" }) { ButtonText("⏳ " + t("Expiry")) }
            }
        }
    }
}

private val reasons = listOf("Used at home", "Broken or spoiled", "Sold elsewhere", "Given away")

@Composable
private fun TakeOutForm(m: AppModel, l: JSONObject, p: JSONObject, close: () -> Unit) {
    val base = if (p.s("unit") == "piece") 1 else 1000
    val expired = l.optBoolean("expired")
    var qty by remember { mutableStateOf("") }
    var why by remember { mutableStateOf(reasons[0]) }
    ShopForm(m, "➖ " + t(if (expired) "Clear away what expired" else "Used or broken"), close, t("Save"), t("Stock updated on the website"),
        send = send@{
            val n = Math.round((unitCount(qty) ?: 0.0) * base)
            if (!expired && n < 1) return@send refuse(t("Enter how much."))
            m.shopSend("POST", "/listings/${l.s("id")}/out", JSONObject().put("qty", if (expired) 0 else n).put("why", if (expired) "" else why).put("expired", expired))
                .also { it.remove("most") } // here the refusal itself says how much there is
        }) {
        if (expired) Text(t("Everything left is past its date. This takes it out of the count, so your stock is right again."))
        else {
            Text(t("Take out what didn't go to a customer, so the website doesn't sell it. The oldest goes first."), color = Muted)
            NumberField(qty, { qty = it }, t(when (p.s("unit")) { "g" -> "Kg"; "ml" -> "Litres"; else -> "How many" }), decimal = base > 1, picks = if (p.s("unit") == "piece") "count" else "kg_day")
            ChipRow { reasons.forEach { r -> PickChip(why == r, { why = r }, label = { ChipText(t(r)) }) } }
        }
    }
}

@Composable
private fun ShelfForm(m: AppModel, l: JSONObject, p: JSONObject, close: () -> Unit) {
    var days by remember { mutableStateOf(p.optInt("shelf_days").toString()) }
    ShopForm(m, "⏳ " + t("Expiry"), close, t("Save"), t("Saved"), ready = days.toIntOrNull() != null,
        send = { m.shopSend("PUT", "/listings/${l.s("id")}/shelf", JSONObject().put("days", days.toIntOrNull() ?: 0)) }) {
        Text(t("How many days does it stay good, the way you keep it? When the time is over it comes off the website by itself, and it comes back when you log fresh."))
        UsualLine(l.optJSONObject("usual"))
        NumberField(days, { days = it.take(4) }, t("Days"), if (p.s("kind") == "manual") t("0 = it doesn't expire") else "", picks = "days0")
    }
}

@Composable
internal fun ReserveForm(m: AppModel, l: JSONObject, close: () -> Unit) {
    var who by remember { mutableStateOf("") }
    ShopForm(m, "🔖 " + t("Reserve %s").format(l.s("title")), close, t("Reserve"), t("Reserved: nobody else can buy it"), ready = who.isNotBlank(),
        send = { m.shopSend("PUT", "/listings/${l.s("id")}", listingBody(l, "reserved_note" to who.trim())) }) { WordsField(who, { who = it }, t("Who is it kept for?"), picks = "reserved_for") }
}

/** A box: some of several products at one price. It sells out when any of them does. */
@Composable
private fun BoxForm(m: AppModel, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    val can = m.shop.listings.filter { (it.optJSONArray("parts")?.length() ?: 0) == 1 && it.s("preorder_on").isEmpty() }
    val counts = remember { androidx.compose.runtime.mutableStateMapOf<String, String>() }
    var title by remember { mutableStateOf("") }
    var price by remember { mutableStateOf("") }
    var about by remember { mutableStateOf("") }
    ShopForm(m, "🧺 " + t("A box of products"), close, t("Put the box on sale"), t("The box is on the website"), ready = title.isNotBlank(),
        send = send@{
            val from = JSONArray()
            can.forEach { l ->
                val n = counts[l.s("id")]?.toLongOrNull() ?: 0
                val p = l.getJSONArray("parts").getJSONObject(0)
                if (n > 0) from.put(JSONObject().put("pool_id", p.s("pool_id")).put("qty", p.optLong("qty") * n))
            }
            if (from.length() == 0) return@send refuse(t("Put at least one product in the box."))
            val p = toMinor(price, cur)?.takeIf { it > 0 } ?: return@send refuse(t("Enter an amount of money."))
            m.shopSend("POST", "/listings", JSONObject().put("listing", JSONObject().put("title", title.trim()).put("description", about.trim()).put("category", "bundle").put("unit_label", "box").put("price_minor", p).put("max_per_cart", 5).put("status", "live"))
                .put("from", from).put("stock", 0))
        }) {
        WordsField(title, { title = it }, t("Name of the box"), max = 80, picks = "box_name")
        NumberField(price, { price = it }, t("Price") + " ($cur)", decimal = true, picks = "price")
        WordsField(about, { about = it }, t("About it"), max = 2000, lines = 2)
        Text(t("How many of each go in? The box sells out when any of them does."), color = Muted)
        can.forEach { l -> NumberField(counts[l.s("id")].orEmpty(), { counts[l.s("id")] = it }, "${l.s("title")} (${l.s("unit_label")})", picks = "count0") }
    }
}

// ---------------------------------------------------------------- an order

@Composable
internal fun StepForm(m: AppModel, o: JSONObject, status: String, check: Boolean, close: () -> Unit) {
    var courier by remember { mutableStateOf(o.s("courier")) }
    var tracking by remember { mutableStateOf(o.s("tracking")) }
    var bill by remember { mutableStateOf(o.s("bill_no")) }
    var note by remember { mutableStateOf("") }
    var healthy by remember { mutableStateOf(false) }
    val title = when (status) { "packed" -> "Packed"; "out_for_delivery" -> "Out for delivery"; else -> "Cancel the order" }
    ShopForm(m, t(title), close, if (status == "cancelled") t("Cancel the order") else t("Save"), t("The customer is told"), danger = status == "cancelled",
        send = { m.shopSend("POST", "/orders/${o.s("id")}/step", stepBody(status, courier.trim(), tracking.trim(), note.trim(), healthy, bill.trim())) }) {
        if (status == "cancelled") Text(t("This can't be undone. If the customer paid, refund them too."))
        if (status == "out_for_delivery") {
            ShipFields(courier, { courier = it }, tracking, { tracking = it }, bill, { bill = it })
        }
        if (check) {
            Text(t("Look the animals over today before they leave."))
            YesChip(healthy, t("Healthy and fit to travel")) { healthy = it }
        }
        WordsField(note, { note = it }, t("Note for the customer (optional)"), picks = "customer_note")
    }
}

/** How an order was sent. None of it has to be filled in. */
@Composable
private fun ShipFields(courier: String, setCourier: (String) -> Unit, tracking: String, setTracking: (String) -> Unit, bill: String, setBill: (String) -> Unit) {
    WordsField(courier, setCourier, t("Sent with (optional)"), hint = t("For a company in the list, the customer gets a button to its tracking page."), max = 80, picks = "courier")
    WordsField(tracking, setTracking, t("Tracking number (optional)"), max = 80)
    WordsField(bill, setBill, t("Bill or invoice number (optional)"), max = 80)
}

/** Marking an order delivered can't be taken back, so it asks, with the address to check against. */
@Composable
internal fun DeliverForm(m: AppModel, o: JSONObject, close: () -> Unit) {
    val pickup = o.s("mode") == "pickup"
    val check = o.optBoolean("live") && o.s("checked_by").isEmpty()
    var courier by remember { mutableStateOf(o.s("courier")) }
    var tracking by remember { mutableStateOf(o.s("tracking")) }
    var bill by remember { mutableStateOf(o.s("bill_no")) }
    var note by remember { mutableStateOf("") }
    var healthy by remember { mutableStateOf(false) }
    ShopForm(m, "✅ " + t(if (pickup) "Has it been collected?" else "Has it been delivered?"), close, t(if (pickup) "Yes, collected" else "Yes, delivered"), t("The customer is told"), ready = !check || healthy,
        send = { m.shopSend("POST", "/orders/${o.s("id")}/step", stepBody("delivered", courier.trim(), tracking.trim(), note.trim(), healthy, bill.trim())).also { if (!it.has("error")) m.syncNow(quiet = true) } }) {
        Text("${o.s("number")}: " + o.optJSONArray("items").list { getJSONObject(it) }.joinToString(", ") { "${it.optLong("qty")} × ${it.s("title")}" }, fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold)
        Text(if (pickup) o.s("name") else "📍 " + addressOf(o).joinToString(", "))
        if (!pickup) ShipFields(courier, { courier = it }, tracking, { tracking = it }, bill, { bill = it })
        if (check) {
            Text(t("Look the animals over today before they leave."))
            YesChip(healthy, t("Healthy and fit to travel")) { healthy = it }
        }
        WordsField(note, { note = it }, t("Note for the customer (optional)"), picks = "customer_note")
        Text(t("What they bought comes off your farm's stock. This can't be undone."), color = Muted)
    }
}

/** Which paper the address label goes on; then Android's print screen takes over. */
@Composable
internal fun LabelForm(m: AppModel, order: String, number: String, close: () -> Unit) {
    var small by remember { mutableStateOf(false) }
    val ctx = androidx.compose.ui.platform.LocalContext.current
    FormSheet(close, title = { Text("🖨️ " + t("Print address label")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(t("Print it, and paste it on the parcel. It has the customer's address and yours."))
                ChipRow { listOf(false to "Normal paper (A4)", true to "Label printer (4 × 6 inch)").forEach { (k, l) -> PickChip(small == k, { small = k }, label = { ChipText(t(l)) }) } }
            }
        },
        confirmButton = { PopButton({ close(); m.printLabel(ctx, order, number, small) }) { ButtonText(t("Print")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** The company and numbers, added or corrected at any time after payment. */
@Composable
internal fun ShippingForm(m: AppModel, o: JSONObject, close: () -> Unit) {
    var courier by remember { mutableStateOf(o.s("courier")) }
    var tracking by remember { mutableStateOf(o.s("tracking")) }
    var bill by remember { mutableStateOf(o.s("bill_no")) }
    ShopForm(m, "🚚 " + t("Shipping details"), close, t("Save"), t("Saved. The customer can see it"),
        send = { m.shopSend("PUT", "/orders/${o.s("id")}/shipping", shipBody(courier.trim(), tracking.trim(), bill.trim())) }) {
        ShipFields(courier, { courier = it }, tracking, { tracking = it }, bill, { bill = it })
    }
}

@Composable
internal fun BalanceForm(m: AppModel, o: JSONObject, close: () -> Unit) {
    var how by remember { mutableStateOf("cash") }
    ShopForm(m, "💵 " + t("Take the balance"), close, t("Paid in full"), t("Saved as income"),
        send = { m.shopSend("POST", "/orders/${o.s("id")}/balance", JSONObject().put("method", how)) }) {
        Text(t("%s still pays %s.").format(o.s("name"), money(o.optLong("owed_minor"), o.s("currency"))))
        ChipRow { listOf("cash" to "Cash", "upi" to "UPI", "bank" to "Bank transfer").forEach { (k, l) -> PickChip(how == k, { how = k }, label = { ChipText(t(l)) }) } }
    }
}

/** The real weight of what is sold by weight. The price follows it, and the new total shows before saving. */
@Composable
internal fun WeighForm(m: AppModel, o: JSONObject, close: () -> Unit) {
    val cur = o.s("currency")
    val items = o.optJSONArray("items").list { getJSONObject(it) }.filter { it.optLong("rate_minor") > 0 }
    val kg = remember { androidx.compose.runtime.mutableStateMapOf<String, String>().apply { items.forEach { i -> put(i.s("id"), if (i.optLong("weighed_g") > 0) fmtQty(i.optLong("weighed_g") / 1000.0) else "") } } }
    fun grams(i: JSONObject) = Math.round((unitCount(kg[i.s("id")].orEmpty()) ?: 0.0) * 1000)
    ShopForm(m, "⚖️ " + t("Weigh order %s").format(o.s("number")), close, t("Save"), t("Weighed. The customer is told"), ready = items.all { grams(it) > 0 },
        send = { m.shopSend("POST", "/orders/${o.s("id")}/weigh", JSONObject().put("items", JSONArray().apply { items.forEach { put(JSONObject().put("item", it.s("id")).put("grams", grams(it))) } })) }) {
        items.forEach { i ->
            Text("${i.optLong("qty")} × ${i.s("title")}", fontWeight = FontWeight.SemiBold)
            NumberField(kg[i.s("id")].orEmpty(), { kg[i.s("id")] = it }, t("All together, kg"), t("Expected about %s, at %s a kg").format(poolAmount(i.optLong("unit_g") * i.optLong("qty"), "g"), money(i.optLong("rate_minor"), cur)), decimal = true, picks = "kg_one")
        }
        val total = o.optLong("total_minor") + items.sumOf { i -> grams(i).let { g -> if (g > 0) Math.round(i.optLong("rate_minor") * g / 1000.0) - i.optLong("line_minor") else 0 } }
        Text(t("New total %s, was %s").format(money(total, cur), money(o.optLong("total_minor"), cur)), fontWeight = FontWeight.SemiBold)
    }
}

@Composable
internal fun RefundForm(m: AppModel, o: JSONObject, left: Long, close: () -> Unit) {
    val cur = o.s("currency")
    val over = o.optLong("over_minor")
    val open = remember { o.optJSONArray("items").list { getJSONObject(it) }.filter { it.optLong("qty") > it.optLong("returned_qty") } }
    var byItem by remember { mutableStateOf(over == 0L && open.isNotEmpty()) }
    val counts = remember { androidx.compose.runtime.mutableStateMapOf<String, String>() }
    val stays = remember { androidx.compose.runtime.mutableStateMapOf<String, Boolean>() } // not put back in stock
    val back = o.s("status") != "delivered"
    var fee by remember { mutableStateOf(false) }
    var amount by remember { mutableStateOf(plain(if (over > 0) over else left, cur)) }
    var why by remember { mutableStateOf(if (over > 0) t("It weighed less than expected") else "") }
    ShopForm(m, "↩️ " + t("Refund order %s").format(o.s("number")), close, t("Refund"), t("Refund started"), danger = true, ready = why.isNotBlank(),
        send = send@{
            val body = JSONObject().put("reason", why.trim())
            if (byItem) {
                val lines = JSONArray()
                open.forEach { i -> (counts[i.s("id")]?.toLongOrNull() ?: 0).takeIf { it > 0 }?.let { lines.put(JSONObject().put("id", i.s("id")).put("qty", it).put("restock", stays[i.s("id")]?.not() ?: back)) } }
                if (lines.length() == 0 && !fee) return@send refuse(t("Say how many of an item to refund."))
                body.put("lines", lines).put("fee", fee)
            } else body.put("amount_minor", toMinor(amount, cur)?.takeIf { it > 0 } ?: return@send refuse(t("Enter an amount of money.")))
            m.shopSend("POST", "/orders/${o.s("id")}/refund", body)
        }) {
        Text(t(if (o.optBoolean("test")) "This was a test payment, so no real money moves." else "The money goes back the way it was paid."))
        if (over == 0L && open.isNotEmpty()) ChipRow {
            PickChip(byItem, { byItem = true }, label = { ChipText(t("Some or all items")) })
            PickChip(!byItem, { byItem = false }, label = { ChipText(t("An amount of money")) })
        }
        if (byItem) {
            open.forEach { i ->
                val k = i.s("id"); val max = i.optLong("qty") - i.optLong("returned_qty")
                Text(itemLine(i, cur), fontWeight = FontWeight.SemiBold)
                NumberField(counts[k].orEmpty(), { n -> counts[k] = n.toLongOrNull()?.coerceAtMost(max)?.toString() ?: "" }, t("How many to refund"), t("Up to %s").format("$max"))
                YesChip(stays[k]?.not() ?: back, t("Put back in stock")) { stays[k] = !it }
            }
            if (o.optLong("fee_minor") > 0) YesChip(fee, t("Refund the delivery charge too")) { fee = it }
        } else NumberField(amount, { amount = it }, t("Amount") + " ($cur)", decimal = true, picks = "money")
        WordsField(why, { why = it }, t("Why"), picks = "refund_reason")
    }
}

// ---------------------------------------------------------------- setup

private fun settingsBody(d: JSONObject, open: Boolean, name: String = d.s("name"), change: Map<String, Any> = emptyMap()): JSONObject {
    val s = JSONObject((d.optJSONObject("settings") ?: JSONObject()).toString())
    change.forEach { (k, v) -> s.put(k, v) }
    return JSONObject().put("name", name).put("open", open).put("settings", s)
}

@Composable
internal fun OpenShopForm(m: AppModel, d: JSONObject, close: () -> Unit) {
    val open = !d.optBoolean("open")
    ShopForm(m, t(if (open) "Open the shop?" else "Close the shop?"), close, t(if (open) "Open the shop" else "Close the shop"), t(if (open) "The shop is open" else "The shop is closed"), danger = !open,
        send = { m.shopSend("PUT", "/settings", settingsBody(d, open)) }) {
        Text(t(if (open) "Customers can then see your products and buy them." else "Customers then see nothing. Orders already made stay."))
        if (open && m.shop.listings.none { it.s("status") == "live" }) Text(t("Nothing is on sale yet, so customers would see an empty shop."), color = Warn)
        if (open && (d.optJSONArray("zones")?.length() ?: 0) == 0) Text(t("No delivery area is set, so customers can only collect from the farm."), color = Warn)
        if (open && d.s("payments") == "sandbox") Text(t("Test payments are on, so no money is taken. A test order still takes from your stock, but never counts as income."), color = Warn)
    }
}

@Composable
internal fun ShopSettingsForm(m: AppModel, d: JSONObject, close: () -> Unit) {
    val s = d.optJSONObject("settings") ?: JSONObject()
    var name by remember { mutableStateOf(d.s("name")) }
    val words = remember { androidx.compose.runtime.mutableStateMapOf<String, String>().apply {
        for (k in listOf("tagline", "about", "phone", "email", "address", "tax_number", "food_licence", "dog_breeder_reg", "refund_policy", "live_fish_policy", "live_animal_policy", "pack_hours", "dispatch_hours")) put(k, s.s(k))
    } }
    var chat by remember { mutableStateOf(!s.optBoolean("chat_off")) }
    @Composable fun words(key: String, label: String, hint: String = "", lines: Int = 1, type: KeyboardType = KeyboardType.Text, picks: String = "") = WordsField(words[key].orEmpty(), { words[key] = it }, label, hint, if (lines > 1) 2000 else 200, lines, type, picks = picks)
    ShopForm(m, "⚙️ " + t("Shop setup"), close, t("Save"), t("Saved"), ready = name.isNotBlank(),
        send = { m.shopSend("PUT", "/settings", settingsBody(d, d.optBoolean("open"), name.trim(), words.mapValues { (k, v) -> if (k.endsWith("_hours")) v.toIntOrNull() ?: 0 else v.trim() } + ("chat_off" to !chat))) }) {
        WordsField(name, { name = it }, t("Shop name"), max = 80)
        YesChip(chat, t("Assistant for customers")) { chat = it }
        words("tagline", t("Welcome line"))
        words("about", t("About the farm"), lines = 2)
        words("phone", t("Phone customers can call"), type = KeyboardType.Phone)
        words("email", t("Email"), type = KeyboardType.Email)
        words("address", t("Address on invoices"), t("Everyone who opens the shop can see this"), lines = 2)
        words("tax_number", t(if (m.inIndia) "GSTIN" else "VAT or tax number (optional)"))
        words("food_licence", t(if (m.inIndia) "FSSAI number" else "Food business number (optional)"))
        words("dog_breeder_reg", t(if (m.inIndia) "Dog breeder registration" else "Dog breeding licence"), t(if (m.inIndia) "From the State Animal Welfare Board. Needed before puppies can be sold." else "From your local council. Needed before puppies can be sold."))
        words("refund_policy", t("If something is wrong"), lines = 2)
        words("live_fish_policy", t("Live fish terms"), lines = 2)
        words("live_animal_policy", t("Animals and birds terms"), lines = 2)
        words("pack_hours", t("Warn me if not packed within (hours)"), type = KeyboardType.Number, picks = "hours")
        words("dispatch_hours", t("Warn me if not sent within (hours)"), type = KeyboardType.Number, picks = "hours")
    }
}

/** An area that is delivered to. Kept with the others when saved. */
@Composable
internal fun ZoneForm(m: AppModel, d: JSONObject, z: JSONObject?, save: (JSONObject) -> Unit, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    var what by remember { mutableStateOf(z?.s("category").orEmpty()) }
    var pins by remember { mutableStateOf(z?.s("prefixes").orEmpty()) }
    var fee by remember { mutableStateOf(plain(z?.optLong("fee_minor") ?: 0, cur)) }
    var free by remember { mutableStateOf(plain(z?.optLong("free_minor") ?: 0, cur)) }
    FormSheet(close, title = { Text("🚚 " + t("Where you deliver")) }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
        confirmButton = { PopButton({ save(JSONObject().put("category", what).put("prefixes", pins.trim()).put("fee_minor", toMinor(fee, cur) ?: 0).put("free_minor", toMinor(free, cur) ?: 0)); close() }, enabled = pins.any { it.isDigit() }) { ButtonText(t("Save")) } },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                PickField(t("What"), what, listOf(Choice("", t("Everything except live animals"))) + d.optJSONArray("categories").list { getJSONObject(it) }.map { Choice(it.s("id"), t(it.s("name"))) }) { what = it }
                WordsField(pins, { pins = it }, t(if (m.inIndia) "PIN codes, or how they begin" else "Postcodes, or how they begin"), if (m.inIndia) "600, 601204" else "BN, TN22")
                NumberField(fee, { fee = it }, t("Delivery fee") + " ($cur)", decimal = true, picks = "fee")
                NumberField(free, { free = it }, t("Free above") + " ($cur)", decimal = true, picks = "free_above")
            }
        })
}

internal fun isTime(s: String) = Regex("([01]\\d|2[0-3]):[0-5]\\d").matches(s)

@Composable
internal fun SlotForm(x: JSONObject?, save: (JSONObject) -> Unit, close: () -> Unit) {
    var mode by remember { mutableStateOf(x?.s("mode") ?: "delivery") }
    var day by remember { mutableStateOf((x?.optInt("weekday") ?: 6).toString()) }
    var from by remember { mutableStateOf(x?.s("from") ?: "07:00") }
    var to by remember { mutableStateOf(x?.s("to") ?: "09:00") }
    var most by remember { mutableStateOf((x?.optInt("capacity") ?: 20).toString()) }
    FormSheet(close, title = { Text("🕖 " + t("Delivery and pickup times")) }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
        confirmButton = { PopButton({ save(JSONObject().put("mode", mode).put("weekday", day.toInt()).put("from", from).put("to", to).put("capacity", most.toInt())); close() }, enabled = isTime(from) && isTime(to) && from < to && (most.toIntOrNull() ?: 0) > 0) { ButtonText(t("Save")) } },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ChipRow { listOf("delivery" to "Delivery", "pickup" to "Pickup or farm visit").forEach { (k, l) -> PickChip(mode == k, { mode = k }, label = { ChipText(t(l)) }) } }
                PickField(t("Day"), day, weekdays.mapIndexed { i, w -> Choice("$i", t(w)) }) { day = it }
                WordsField(from, { from = it }, t("From (such as 07:00)"), max = 5, picks = "clock")
                WordsField(to, { to = it }, t("To (such as 09:00)"), max = 5, picks = "clock")
                NumberField(most, { most = it.take(3) }, t("Most orders"), picks = "count")
            }
        })
}
