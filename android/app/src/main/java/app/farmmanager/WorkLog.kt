package app.farmmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.YearMonth
import java.time.format.DateTimeFormatter
import org.json.JSONObject

// The work on a plot, split by kind: harvests, labour, fertilizer, irrigation and the rest, each with its last six months.

private val workKinds = listOf("harvest" to "Harvest", "labour" to "Labour", "fertilizer" to "Fertilizer", "watering" to "Irrigation", "spray" to "Spraying", "weeding" to "Weeding",
    "pruning" to "Pruning", "ploughing" to "Ploughing", "sowing" to "Sowing", "trees" to "Trees", "note" to "Notes")

/** A cost of the plot rather than an entry of work. */
internal fun isMoney(e: JSONObject) = e.has("amount_minor")

/**
 * Each entry in its tab, newest first. The first four tabs always show, so it is clear they can be logged.
 * Labour paid for as a cost of the plot, without an entry of work, counts as labour too.
 */
internal fun workParts(logs: List<JSONObject>, spent: List<JSONObject>): List<Part<JSONObject>> {
    val paid = spent.filter { it.s("kind") == "running" && it.s("category") == "labour" && it.s("source_event_id").isEmpty() && it.isNull("voided_at") }
    fun kind(l: JSONObject) = if (isMoney(l)) "labour" else if (l.s("type") == "observation") "note" else l.s("type")
    val all = (logs + paid).sortedByDescending { it.s("date") }
    return workKinds.map { (id, name) -> Part(id, name, all.filter { kind(it) == id }) }.filterIndexed { i, p -> i < 4 || p.rows.isNotEmpty() } + Part("all", "All", all)
}

/** What was done in each of the last six months. [unit] is the crop's own unit, "money", "kg", "litres" or "times". */
internal class WorkMonths(val unit: String, val months: List<Pair<YearMonth, Double>>) { val total = months.sumOf { it.second } }

internal fun workMonths(kind: String, rows: List<JSONObject>, now: YearMonth = YearMonth.now()): WorkMonths {
    fun n(l: JSONObject, vararg k: String) = (l.optJSONObject("data") ?: JSONObject()).let { d -> k.firstNotNullOfOrNull { d.optDouble(it, 0.0).takeIf { v -> v > 0 } } ?: 0.0 }
    val kg = { l: JSONObject -> n(l, "qty_kg", "kg") }
    val cost = { l: JSONObject -> if (isMoney(l)) l.optLong("amount_minor").toDouble() else n(l, "cost_minor") }
    val litres = { l: JSONObject -> n(l, "litres") }
    val units = rows.map { it.optJSONObject("data")?.optString("unit").orEmpty().ifEmpty { "kg" } }.toSet()
    val (unit, of) = when {
        kind == "harvest" && units.size == 1 && "kg" !in units -> units.first() to { l: JSONObject -> n(l, "qty") }
        kind == "harvest" || kind in setOf("fertilizer", "feed") && rows.any { kg(it) > 0 } -> "kg" to kg
        kind == "milk" -> "litres" to { l: JSONObject -> n(l, "qty") }
        kind == "eggs" -> "eggs" to { l: JSONObject -> n(l, "qty") }
        kind in setOf("labour", "vet_visit", "medicine", "vaccination") && rows.any { cost(it) > 0 } -> "money" to cost
        kind == "watering" && rows.any { litres(it) > 0 } -> "litres" to litres
        else -> "times" to { _: JSONObject -> 1.0 }
    }
    return WorkMonths(unit, (5L downTo 0L).map { now.minusMonths(it) }.map { m -> m to rows.filter { it.s("date").startsWith(m.toString()) }.sumOf(of) })
}

/** The last six months of one kind of work: the total, and a bar for each month. */
@Composable
internal fun WorkChart(kind: String, rows: List<JSONObject>, currency: String) {
    val w = workMonths(kind, rows)
    if (w.total <= 0) return
    val max = w.months.maxOf { it.second }
    val names = DateTimeFormatter.ofPattern("MMM", L.locale)
    val say = { v: Double -> if (w.unit == "money") money(v.toLong(), currency) else "${fmtQty(v)} ${t(w.unit)}" }
    val desc = w.months.joinToString { (m, v) -> "${m.format(names)} ${say(v)}" }
    Panel {
        MicroHeader(t("Last 6 months"))
        FitText(say(w.total), style = MaterialTheme.typography.headlineSmall.copy(fontWeight = FontWeight.Bold), align = Alignment.CenterStart)
        Row(Modifier.fillMaxWidth().height(72.dp).padding(top = 8.dp).semantics { contentDescription = desc }, horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.Bottom) {
            w.months.forEach { (_, v) ->
                Box(Modifier.weight(1f).fillMaxHeight(), contentAlignment = Alignment.BottomCenter) {
                    if (v > 0) Box(Modifier.fillMaxWidth().fillMaxHeight((v / max).toFloat().coerceAtLeast(0.04f)).background(Palette.Steel, RoundedCornerShape(topStart = 4.dp, topEnd = 4.dp)))
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 3.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            w.months.forEach { (m, _) -> Box(Modifier.weight(1f)) { FitText(m.format(names), style = MaterialTheme.typography.labelSmall.copy(textAlign = TextAlign.Center), color = Muted) } }
        }
    }
}
