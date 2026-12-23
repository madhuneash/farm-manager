package app.farmmanager

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

/*
 * The Notes tab of an animal, flock, hive, plot, house plant, store or feed item: anything the farmer wants to
 * remember about it. Reminders (NotesPanel) have a day to be done; these don't. The assistant can read them.
 */

private const val LONGEST = 4000

/** The tab's name with how many notes it holds. */
internal fun notesTab(m: AppModel) = "Notes (${m.written.count { it.s("id") !in Ui.hidden }})"

/** The notes on the page's record, newest first, with the one kept on the record itself ([onRecord]) last. */
internal fun LazyListScope.writtenSection(m: AppModel, s: NoteSubject, onRecord: String = "") {
    val shown = m.written.filter { it.s("id") !in Ui.hidden }
    item {
        Panel {
            if (shown.isEmpty() && onRecord.isEmpty()) Text(t("No notes yet. Write down anything worth remembering, such as habits or what the vet said."), fontSize = 14.sp, color = Muted, modifier = Modifier.padding(bottom = 8.dp))
            PopButton({ Ui.sheet = { close -> WrittenForm(m, s, null, close) } }) { ButtonText("📝 " + t("Add a note")) }
        }
    }
    items(shown, key = { it.s("id") }) { n ->
        Panel {
            Column(Modifier.fillMaxWidth().clickable(onClickLabel = t("Edit")) { Ui.sheet = { close -> WrittenForm(m, s, n, close) } }) {
                Text(n.s("text"), fontSize = 15.sp)
                Text(listOf(shortDay(n.s("created_at").take(10)), n.s("created_by_name"), n.s("updated_at").ifEmpty { null }?.let { t("changed %s").format(shortDay(it.take(10))) }.orEmpty())
                    .filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 4.dp))
            }
        }
    }
    if (onRecord.isNotEmpty()) item { Panel { Text(onRecord, fontSize = 15.sp); Text(t("From its details. Change it with Edit at the top."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 4.dp)) } }
}

/** Writes a new note, or changes or removes [n]. */
@Composable
internal fun WrittenForm(m: AppModel, s: NoteSubject, n: JSONObject?, close: () -> Unit) {
    var text by rememberSaveable { mutableStateOf(n?.s("text") ?: "") }
    FormSheet(
        onDismissRequest = close,
        title = { Text((if (n == null) "📝 " + t("New note") else "✏️ " + t("Edit note")) + "\n" + s.label, fontSize = 18.sp) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(text, { text = it.take(LONGEST) }, label = { Text(t("Note")) }, minLines = 4, modifier = Modifier.fillMaxWidth())
                if (n != null) TextButton({
                    close()
                    Ui.undoable(listOf(n.s("id")), "🗑️ " + t("Note removed")) { m.removeWritten(n.s("id")) }
                }) { ButtonText("🗑️ " + t("Remove this note"), color = Bad) }
            }
        },
        confirmButton = { PopButton({ m.saveWritten(n?.s("id"), s, text.trim()); close() }, enabled = text.isNotBlank() && text.trim() != n?.s("text")) { ButtonText(t("Save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
