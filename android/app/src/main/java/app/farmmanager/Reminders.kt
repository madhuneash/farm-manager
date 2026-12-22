package app.farmmanager

import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.platform.LocalContext
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.time.LocalDate

/**
 * Reminders people write themselves ("Replace the queen tomorrow at 7"), on an animal, flock, hive, plot,
 * house plant, compost bed or fodder store, or on the farm as a whole. They show on the thing's page, on Today
 * when they are near, on the Reminders page, and as a phone notice at their time. Done, snoozed and cancelled
 * reminders stay in the history.
 */

/** What a reminder can be on, for the form's title and suggestions. */
data class NoteSubject(val type: String, val id: String, val label: String, val species: String = "")

/** Ready-made titles for each kind of thing, most common first. */
fun noteSuggestions(s: NoteSubject): List<String> = when (s.type) {
    "hive" -> listOf("Replace the queen", "Check for queen cells", "Add a super", "Feed sugar syrup", "Treat for mites", "Harvest honey")
    "animal" -> when (s.species) {
        "cow", "buffalo" -> listOf("Pregnancy check", "Deworm", "Vaccinate", "Hoof trim", "Dry off", "Call the vet")
        "goat", "sheep" -> listOf("Deworm", "Vaccinate", "Hoof trim", "Shear", "Pregnancy check", "Call the vet")
        "dog" -> listOf("Vaccinate", "Deworm", "Tick and flea treatment", "Call the vet")
        "horse" -> listOf("Farrier", "Deworm", "Vaccinate", "Teeth check")
        else -> listOf("Deworm", "Vaccinate", "Pregnancy check", "Call the vet")
    }
    "batch" -> listOf("Vaccinate", "Deworm", "Change the litter", "Grade by size", "Clean the water tank", "Sell")
    "plot" -> listOf("Spray", "Weed", "Apply fertilizer", "Check for pests", "Harvest", "Prepare the land")
    "houseplant" -> listOf("Repot", "Prune", "Check for pests", "Take cuttings", "Move to more light")
    "store" -> listOf("Turn the heap", "Check moisture", "Harvest compost", "Seal the pit", "Buy more fodder")
    else -> listOf("Pay the feed supplier", "Renew a licence", "Call the vet", "Service the pump", "Buy feed")
}

private val repeatChoices = listOf("none" to "Once", "daily" to "Every day", "weekly" to "Every week", "monthly" to "Every month", "yearly" to "Every year", "days" to "Every few days")

/** "Tomorrow · 07:00 · every week · for Ravi" */
fun noteWhen(n: JSONObject): String = listOf(
    whenDue(n.optInt("days_left")) + if (n.optInt("days_left") in 2..6 || n.optInt("days_left") < -1) " (${shortDay(n.s("due_on"))})" else "",
    n.s("due_time"),
    when (n.s("repeats")) {
        "none", "" -> ""
        "days" -> t("every %d days").format(n.optInt("repeat_days"))
        else -> t(repeatChoices.toMap()[n.s("repeats")] ?: "").lowercase()
    },
    if (n.s("assigned_name").isNotEmpty()) t("for %s").format(n.s("assigned_name")) else "",
).filter { it.isNotEmpty() }.joinToString(" · ")

/** The reminders on one thing's page: the open ones, with done, snooze and edit, and a button to add one. */
@Composable
fun NotesPanel(m: AppModel, s: NoteSubject) {
    var form by remember { mutableStateOf<JSONObject?>(null) }
    var adding by remember { mutableStateOf(false) }
    val open = m.detailNotes.filter { it.s("status") == "open" }
    Panel {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text("🔔 " + t("Reminders") + if (open.isNotEmpty()) " (${open.size})" else "", fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
            TextButton({ adding = true }) { ButtonText("＋ " + t("Add")) }
        }
        if (open.isEmpty()) Text(t("No reminders. Add one, like \"Replace the queen tomorrow\"."), fontSize = 13.sp, color = Muted)
        open.forEach { n -> NoteRow(m, n, showSubject = false) { form = n } }
    }
    if (adding) NoteForm(m, s, null) { adding = false }
    form?.let { n -> NoteForm(m, s, n) { form = null } }
}

/** One reminder: what, when, and buttons for done and snooze. Without [edit], taps and long-presses go to the card around it. */
@Composable
fun NoteRow(m: AppModel, n: JSONObject, showSubject: Boolean, edit: (() -> Unit)?) {
    var snooze by remember { mutableStateOf(false) }
    val overdue = n.optInt("days_left") < 0
    Column(Modifier.fillMaxWidth().padding(vertical = 4.dp)) {
        Row(Modifier.fillMaxWidth().then(if (edit != null) Modifier.clickable(onClick = edit) else Modifier), verticalAlignment = Alignment.CenterVertically) {
            Text(if (overdue) "🔴" else if (n.optInt("days_left") == 0) "🟠" else "🔔")
            Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f)) {
                Text(n.s("title"), fontWeight = FontWeight.Bold)
                if (showSubject && n.s("subject_type") != "farm") Text(n.s("subject_label"), fontSize = 13.sp)
                Text(noteWhen(n), fontSize = 12.sp, color = if (overdue) Bad else Muted)
                if (n.s("note").isNotEmpty()) Text(n.s("note"), fontSize = 13.sp, maxLines = 3)
            }
        }
        if (n.s("status") == "open") FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.padding(start = 28.dp)) {
            GhostButton({ m.noteDone(n) }) { ButtonText("✔ " + t("Done")) }
            TextButton({ snooze = true }) { ButtonText("⏰ " + t("Later")) }
        }
    }
    if (snooze) SnoozeDialog(n, { snooze = false }) { day, time -> m.snoozeNote(n, day, time) }
}

@Composable
private fun SnoozeDialog(n: JSONObject, close: () -> Unit, pick: (String, String) -> Unit) {
    val today = LocalDate.now()
    FormSheet(
        onDismissRequest = close,
        title = { Text("⏰ " + n.s("title")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf(t("Tomorrow") to 1L, t("In 3 days") .replace("%d", "3") to 3L, t("Next week") to 7L).forEach { (label, d) ->
                    GhostButton({ pick(today.plusDays(d).toString(), n.s("due_time")); close() }, modifier = Modifier.fillMaxWidth()) { ButtonText(label) }
                }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Add a reminder, or change one. [n] is null for a new one. */
@Composable
fun NoteForm(m: AppModel, s: NoteSubject, n: JSONObject?, close: () -> Unit) {
    val today = LocalDate.now()
    var title by rememberSaveable { mutableStateOf(n?.s("title") ?: "") }
    var note by rememberSaveable { mutableStateOf(n?.s("note") ?: "") }
    var day by rememberSaveable { mutableStateOf(n?.s("due_on") ?: today.plusDays(1).toString()) }
    var time by rememberSaveable { mutableStateOf(n?.s("due_time") ?: "") }
    var repeats by rememberSaveable { mutableStateOf(n?.s("repeats")?.ifEmpty { "none" } ?: "none") }
    var every by rememberSaveable { mutableStateOf(n?.optInt("repeat_days")?.takeIf { it > 0 }?.toString() ?: "") }
    var confirmCancel by remember { mutableStateOf(false) }
    val dayOk = runCatching { LocalDate.parse(day) }.isSuccess
    val timeOk = time.isEmpty() || Regex("^([01]\\d|2[0-3]):[0-5]\\d$").matches(time)
    val everyOk = repeats != "days" || (every.toIntOrNull() ?: 0) in 1..366
    val ok = title.isNotBlank() && dayOk && timeOk && everyOk
    FormSheet(
        onDismissRequest = close,
        title = { Text((if (n == null) "🔔 " + t("New reminder") else "✏️ " + t("Edit reminder")) + if (s.type != "farm") "\n" + s.label else "", fontSize = 18.sp) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(title, { title = it.take(120) }, label = { Text(t("Remind me to…")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (n == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    noteSuggestions(s).forEach { sug -> PickChip(title == t(sug), { title = t(sug) }, label = { ChipText(t(sug)) }) }
                }
                Text(t("When") + " · " + t("the time is optional"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf(t("Today") to 0L, t("Tomorrow") to 1L, t("In 3 days").replace("%d", "3") to 3L, t("Next week") to 7L, t("In a month") to 30L).forEach { (label, d) ->
                        val v = today.plusDays(d).toString()
                        PickChip(day == v, { day = v }, label = { ChipText(label) })
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    InputField(day, { day = it.take(10) }, label = { Text(t("Day"), maxLines = 1) }, placeholder = { Text("YYYY-MM-DD") }, singleLine = true, isError = !dayOk, modifier = Modifier.weight(1.4f))
                    InputField(time, { time = it.take(5) }, label = { Text(t("Time"), maxLines = 1) }, placeholder = { Text("07:00") }, singleLine = true, isError = !timeOk,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("06:00", "07:00", "09:00", "17:00", "18:00").forEach { v -> PickChip(time == v, { time = if (time == v) "" else v }, label = { ChipText(v) }) }
                }
                Text(t("Repeat"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    repeatChoices.forEach { (k, l) -> PickChip(repeats == k, { repeats = k }, label = { ChipText(t(l)) }) }
                }
                if (repeats == "days") InputField(every, { every = it.filter(Char::isDigit).take(3) }, label = { Text(t("Every how many days")) }, singleLine = true, isError = !everyOk,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                InputField(note, { note = it.take(1000) }, label = { Text(t("Note (optional)")) }, minLines = 2, modifier = Modifier.fillMaxWidth())
                if (n != null) TextButton({ confirmCancel = true }) { ButtonText("🗑️ " + t("Cancel this reminder"), color = Bad) }
            }
        },
        confirmButton = {
            PopButton({
                val body = JSONObject().put("title", title.trim()).put("note", note.trim()).put("due_on", day).put("due_time", time)
                    .put("repeats", repeats).put("repeat_days", if (repeats == "days") every.toInt() else 0)
                    .put("subject_type", s.type).put("subject_id", s.id)
                m.saveNote(n?.s("id"), body)
                close()
            }, enabled = ok) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    )
    if (confirmCancel && n != null) FormSheet(
        onDismissRequest = { confirmCancel = false },
        title = { Text(t("Cancel this reminder?")) },
        text = { Text(t("It stays in the history, marked cancelled.")) },
        confirmButton = { PopButton({ m.cancelNote(n); confirmCancel = false; close() }) { ButtonText(t("Cancel it")) } },
        dismissButton = { TextButton({ confirmCancel = false }) { ButtonText(t("Keep it")) } },
    )
}

/** Every reminder on the farm: open ones soonest first, then the history. */
@Composable
fun RemindersScreen(m: AppModel) {
    var history by rememberSaveable { mutableStateOf(false) }
    var form by remember { mutableStateOf<JSONObject?>(null) }
    var adding by remember { mutableStateOf(false) }
    val list = m.detailNotes.filter { if (history) it.s("status") != "open" else it.s("status") == "open" }.filter { it.s("id") !in Ui.hidden }
    val ctx = LocalContext.current
    val ids = list.map { it.s("id") }
    fun note(id: String) = list.firstOrNull { it.s("id") == id }
    val done = { ns: List<JSONObject> -> Ui.undoable(ns.map { it.s("id") }, "✅ " + if (ns.size == 1) t("Done: %s").format(ns[0].s("title")) else t("%d reminders done").format(ns.size)) { ns.forEach { m.noteDone(it) } } }
    val cancel = { ns: List<JSONObject> -> Ui.undoable(ns.map { it.s("id") }, "🗑️ " + if (ns.size == 1) t("Cancelled: %s").format(ns[0].s("title")) else t("%d reminders cancelled").format(ns.size)) { ns.forEach { m.cancelNote(it) } } }
    val bulk = if (history) listOf(BulkAction("↗", t("Share")) { sel -> shareText(ctx, t("Reminders"), sel.mapNotNull { note(it)?.let { n -> n.s("title") + " · " + noteWhen(n) } }) })
    else listOf(
        BulkAction("✔", t("Done")) { sel -> done(sel.mapNotNull { note(it) }) },
        BulkAction("🗑️", t("Cancel")) { sel -> cancel(sel.mapNotNull { note(it) }) },
        BulkAction("↗", t("Share")) { sel -> shareText(ctx, t("Reminders"), sel.mapNotNull { note(it)?.let { n -> n.s("title") + " · " + noteWhen(n) } }) },
    )
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Text(t("Notes for yourself and the team, with a day and time."), color = Muted, modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
            // Add goes under the choices where all three have no room side by side.
            EdgeRow(Modifier.padding(horizontal = 16.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    PickChip(!history, { history = false }, label = { ChipText(t("Open")) })
                    PickChip(history, { history = true }, label = { ChipText(t("Done and cancelled")) })
                }
                PopButton({ adding = true }) { ButtonText("＋ " + t("Add")) }
            }
            Spacer(Modifier.height(6.dp))
            if (list.isEmpty()) { if (history) Empty(t("Nothing finished yet."), "🗓️") else Empty(t("No reminders. Add one here or on any animal, hive, plot or plant."), "🔔", "＋ " + t("Add a reminder")) { adding = true } }
        }
        items(list, key = { it.s("id") }) { n ->
            val open = n.s("status") == "open"
            SwipeRow(n.s("id"),
                if (open && !Ui.selecting) SwipeAction("✔️", t("Done"), Palette.Teal, ask = t("Mark this reminder done?"), yes = t("Yes, done")) { done(listOf(n)) } else null,
                if (open && !Ui.selecting) SwipeAction("🗑️", t("Cancel"), Bad, ask = t("Cancel this reminder?"), yes = t("Cancel it")) { cancel(listOf(n)) } else null) {
                ListCard("notes", n.s("id"), ids, bulk, { if (open) form = n else taskPage(n)?.let { m.open(it) } }) {
                    Column(Modifier.weight(1f)) {
                        if (history) {
                            Text((if (n.s("status") == "done") "✅ " else "✖️ ") + n.s("title"), style = MaterialTheme.typography.titleMedium)
                            Text(listOf(n.s("subject_label"), t("due") + " " + shortDay(n.s("due_on")), if (n.s("status") == "done") t("done") + " " + shortDay(n.s("done_at").take(10)) else t("cancelled"))
                                .filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Muted)
                            if (n.s("note").isNotEmpty()) Text(n.s("note"), fontSize = 13.sp)
                        } else NoteRow(m, n, showSubject = true, edit = null)
                        val target = taskPage(n)
                        if (target != null) TextButton({ m.open(target) }) { ButtonText(t("Open %s").format(n.s("subject_label")), fontSize = 13.sp) }
                    }
                }
            }
        }
    }
    if (adding) NoteForm(m, NoteSubject("farm", "", t("The farm")), null) { adding = false }
    form?.let { n -> NoteForm(m, NoteSubject(n.s("subject_type"), n.s("subject_id"), n.s("subject_label")), n) { form = null } }
}
