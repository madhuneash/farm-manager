package app.farmmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import java.time.LocalDate
import org.json.JSONObject

// A long list split by where each thing stands: orders to pack, on the way, delivered; reminders that are late, for today, coming.
// The number over each name says how many are there, so the farmer sees what waits without opening it.

/** One tab over a list: its id, its name in English, and what it holds. [count] is null while that is not known yet. */
class Part<out T>(val id: String, val name: String, val rows: List<T>, val count: Int? = rows.size)

/** The tab to show on [page]: the one picked, or else the first with something in it. */
internal fun <T> List<Part<T>>.shown(page: String): Part<T> = firstOrNull { it.id == Ui.parts[page] } ?: firstOrNull { it.rows.isNotEmpty() } ?: first()

/** Leaves out the tabs with nothing in them; the first always stays. */
internal fun <T> List<Part<T>>.filled(): List<Part<T>> = filterIndexed { i, p -> i == 0 || p.rows.isNotEmpty() }

/** Whether tabs would help: not when there is only one, or when "all" and the other are the same. */
internal fun <T> List<Part<T>>.useful(): Boolean = size > 2 || size == 2 && this[0].rows.size != this[1].rows.size

/** The tabs over a list. They wrap where they must, or with [slide] stay on one row that slides sideways. */
@Composable
internal fun PartTabs(page: String, parts: List<Part<*>>, open: Part<*>, slide: Boolean = false, pick: (String) -> Unit = { Ui.parts[page] = it }) {
    if (slide) Column(Modifier.padding(vertical = 6.dp)) { SlideRow(open.id, 6) { mark -> parts.forEach { p -> PartTab(p, p.id == open.id, if (p.id == open.id) mark else Modifier, pick) } } }
    else FlowRow(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        parts.forEach { p -> PartTab(p, p.id == open.id, Modifier, pick) }
    }
}

@Composable
private fun PartTab(p: Part<*>, on: Boolean, modifier: Modifier, pick: (String) -> Unit) {
    val haptic = rememberHaptic()
    val shape = RoundedCornerShape(14.dp)
    Column(modifier.widthIn(min = 60.dp).heightIn(min = 52.dp).clip(shape).background(if (on) Palette.CardHigh else Color.Transparent)
        .border(if (on) 2.dp else 1.dp, if (on) Palette.EdgeBright else Palette.Edge, shape)
        .selectable(on, role = Role.Tab) { if (!on) haptic(HapticFeedbackType.SegmentTick); pick(p.id) }.padding(horizontal = 10.dp, vertical = 6.dp),
        verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
        p.count?.let { Text("$it", style = MaterialTheme.typography.titleMedium, color = if (it > 0) Palette.Text else Muted) }
        val style = MaterialTheme.typography.labelMedium.copy(fontWeight = if (on) FontWeight.Bold else FontWeight.Medium)
        FitText(t(p.name), style = style, color = if (on) Palette.Text else Muted)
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
