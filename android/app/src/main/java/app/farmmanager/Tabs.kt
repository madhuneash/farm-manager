package app.farmmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import java.time.LocalDate
import org.json.JSONObject

// A long list split by where each thing stands: orders to pack, on the way, delivered; reminders that are late, for today, coming.
// The number beside each name says how many are there, so the farmer sees what waits without opening it.

/** One tab over a list: its id, its name in English, and what it holds. [count] is null while that is not known yet. */
class Part<out T>(val id: String, val name: String, val rows: List<T>, val count: Int? = rows.size)

/** The tab to show on [page]: the one picked, or else the first with something in it. */
internal fun <T> List<Part<T>>.shown(page: String): Part<T> = firstOrNull { it.id == Ui.parts[page] } ?: firstOrNull { it.rows.isNotEmpty() } ?: first()

/** Leaves out the tabs with nothing in them; the first always stays. */
internal fun <T> List<Part<T>>.filled(): List<Part<T>> = filterIndexed { i, p -> i == 0 || p.rows.isNotEmpty() }

/** Whether tabs would help: not when there is only one, or when "all" and the other are the same. */
internal fun <T> List<Part<T>>.useful(): Boolean = size > 2 || size == 2 && this[0].rows.size != this[1].rows.size

/** The tabs over a list: one row, slimmer than the pages of the section above it, that slides sideways where it does not fit. */
@Composable
internal fun PartTabs(page: String, parts: List<Part<*>>, open: Part<*>, pick: (String) -> Unit = { Ui.parts[page] = it }) {
    SwipesAlong(parts.map { it.id }, open.id, parts = false, pick)
    Column(Modifier.padding(bottom = 6.dp)) { SlideRow(open.id, 4) { mark -> parts.forEach { p -> PartTab(p, p.id == open.id, if (p.id == open.id) mark else Modifier, pick) } } }
}

@Composable
private fun PartTab(p: Part<*>, on: Boolean, modifier: Modifier, pick: (String) -> Unit) {
    val haptic = rememberHaptic()
    Column(modifier.width(IntrinsicSize.Max).widthIn(min = 48.dp).heightIn(min = 44.dp)
        .selectable(on, role = Role.Tab) { if (!on) haptic(HapticFeedbackType.SegmentTick); pick(p.id) }.padding(horizontal = 8.dp),
        verticalArrangement = Arrangement.SpaceBetween, horizontalAlignment = Alignment.CenterHorizontally) {
        Spacer(Modifier.height(2.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
            Text(t(p.name), maxLines = 1, softWrap = false, style = MaterialTheme.typography.labelLarge,
                fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, color = if (on) Palette.Text else Muted)
            p.count?.let { Text("$it", maxLines = 1, softWrap = false, style = MaterialTheme.typography.labelMedium, color = Muted) }
        }
        Box(Modifier.fillMaxWidth().height(2.dp).background(if (on) Palette.EdgeBright else Color.Transparent, RoundedCornerShape(topStart = 2.dp, topEnd = 2.dp)))
    }
}

// ---------------------------------------------------------------- how each list is split

/** The website's orders by stage. What still needs work is oldest first, so the one to do next is on top. */
internal fun shopOrderParts(all: List<JSONObject>): List<Part<JSONObject>> {
    fun of(vararg s: String) = all.filter { it.s("status") in s }
    val unpaid = of("awaiting_payment")
    return listOfNotNull(Part("pack", "To pack", of("paid", "preparing").sortedBy { it.optLong("created_ms") }), Part("ready", "Packed", of("packed").sortedBy { it.optLong("created_ms") }),
        Part("way", "On the way", of("out_for_delivery").sortedBy { it.optLong("created_ms") }), Part("delivered", "Delivered", of("delivered")),
        Part("unpaid", "Not paid", unpaid).takeIf { unpaid.isNotEmpty() }, Part("off", "Cancelled", of("cancelled", "refunded")))
}

/** The farm's own order book: to deliver, delivered but not fully paid, finished, called off. */
internal fun orderParts(all: List<JSONObject>): List<Part<JSONObject>> {
    val due = all.filter { it.s("status") == "delivered" && it.optLong("owed") > 0 }
    return listOf(Part("deliver", "To deliver", all.filter { it.s("status") == "open" }), Part("due", "To be paid", due),
        Part("done", "Finished", all.filter { it.s("status") == "delivered" && it !in due }), Part("off", "Cancelled", all.filter { it.s("status") == "cancelled" }))
}

/** Reminders by day; what is late comes first. */
internal fun reminderParts(all: List<JSONObject>, today: String = LocalDate.now().toString()): List<Part<JSONObject>> {
    val (open, done) = all.partition { it.s("status") == "open" }
    return listOf(Part("late", "Late", open.filter { it.s("due_on") < today }), Part("today", "Today", open.filter { it.s("due_on") == today }),
        Part("coming", "Coming up", open.filter { it.s("due_on") > today }), Part("done", "Done", done))
}

/** Plots by what grows there, and first those with work to do today. */
internal fun plotParts(all: List<JSONObject>): List<Part<JSONObject>> = listOf(Part("all", "All", all),
    Part("care", "Work today", all.filter { it.s("water_status") == "water_today" || it.optInt("due_doses") > 0 })) +
    listOf("growing" to "Growing", "planned" to "Planned", "harvested" to "Harvested", "fallow" to "Empty").map { (s, n) -> Part(s, n, all.filter { it.s("status") == s }) }

/** What is for sale, what customers can't buy now, and what the farmer took off the website. */
internal fun productParts(all: List<JSONObject>): List<Part<JSONObject>> {
    val (live, paused) = all.partition { it.s("status") == "live" }
    val (sale, out) = live.partition { it.optLong("available") > 0 && !it.optBoolean("expired") && it.s("reserved_note").isEmpty() && it.optLong("price") > 0 }
    return listOf(Part("sale", "For sale", sale), Part("out", "Can't be bought", out), Part("paused", "Paused", paused))
}
