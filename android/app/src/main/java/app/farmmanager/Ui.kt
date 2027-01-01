package app.farmmanager

import java.time.LocalDateTime
import org.json.JSONObject
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** One bulk action in the selection bar: an icon, a name, and what it does with the selected ids. */
class BulkAction(val icon: String, val label: String, val run: (List<String>) -> Unit)

/**
 * Screen state that sits above any one screen: the + sheet, long-press selection, and rows hidden while their
 * Undo is offered. Kept apart from AppModel, which holds the farm's data and talks to the engine.
 */
internal object Ui {
    /** True while something is being searched for inside a form: with the keyboard open, the form gives the results its room. */
    var searching by mutableStateOf(false)

    var quickAdd by mutableStateOf(false)
    var quickStart: Quick? = null // the form the + opens with, when a page asked for one
    fun start(q: Quick?) { quickStart = q; quickAdd = true }
    /** The tab picked on each page that splits its list; see Tabs.kt. */
    val parts = androidx.compose.runtime.mutableStateMapOf<String, String>()
    /** The form open over the page. Rows of a list open theirs here, so it stays when the row scrolls away. */
    var sheet by mutableStateOf<(@Composable (close: () -> Unit) -> Unit)?>(null)

    // ---- long-press selection: the list that started it, the ids picked, and what can be done with them
    var selectScope by mutableStateOf("")
    val selected = mutableStateListOf<String>()
    var bulk by mutableStateOf<List<BulkAction>>(emptyList())
    val selecting: Boolean get() = selected.isNotEmpty()

    var allIds by mutableStateOf<List<String>>(emptyList())

    /** Picks or unpicks [id] in the list [scope]; [all] is every id that list shows, for "select all". */
    fun toggle(scope: String, id: String, actions: List<BulkAction>, all: List<String>) {
        if (selectScope != scope) { selected.clear(); selectScope = scope }
        bulk = actions
        allIds = all
        if (id in selected) selected.remove(id) else selected.add(id)
    }

    fun isSelected(scope: String, id: String) = selectScope == scope && id in selected

    fun selectAll() { allIds.filter { it !in selected }.forEach { selected.add(it) } }

    fun clearSelection() { selected.clear(); selectScope = "" }

    /** The one swiped row that is showing its button; opening another closes it. */
    var openRow by mutableStateOf<Any?>(null)

    /** Something was typed or picked on the open page itself, so a stray swipe must not leave it. Forms ask for themselves. */
    var typed = false

    // ---- Undo: a row is hidden at once, and the change is only made once the Undo bar goes without a tap
    val hidden = mutableStateListOf<String>()
    var snack: SnackbarHostState? = null
    var scope: CoroutineScope? = null

    /** Hides [ids] now, shows [message] with Undo, and runs [commit] unless Undo is tapped. */
    fun undoable(ids: List<String>, message: String, commit: () -> Unit) {
        val host = snack
        val sc = scope
        if (host == null || sc == null) { commit(); return }
        hidden.addAll(ids)
        sc.launch {
            val r = host.showSnackbar(message, actionLabel = t("Undo"), withDismissAction = false, duration = SnackbarDuration.Short)
            if (r != SnackbarResult.ActionPerformed) {
                commit()
                delay(4000) // keep the row hidden until the refreshed list no longer has it
            }
            hidden.removeAll(ids)
        }
    }
}

/** One line in the bell. [key] marks an urgent task, which leaves by itself once it is dealt with. */
data class Notice(val id: Long, val icon: String, val title: String, val detail: String, val at: LocalDateTime,
                  val read: Boolean = false, val page: Page? = null, val key: String? = null)

/** The bell's list: urgent tasks, syncs, problems and what was saved. In memory only; nothing is written to storage. */
object Notices {
    val all = mutableStateListOf<Notice>()
    private val dismissed = mutableSetOf<String>()
    private var next = 1L
    val unread: Int get() = all.count { !it.read }

    fun post(icon: String, title: String, detail: String = "", read: Boolean = false, page: Page? = null, key: String? = null) {
        if (key == null && all.firstOrNull()?.let { it.title == title && it.detail == detail } == true) return // said once
        all.add(0, Notice(next++, icon, title, detail, LocalDateTime.now(), read, page, key))
        while (all.size > 50) all.removeAt(all.lastIndex)
    }

    /** Matches the bell to the farm's urgent tasks: new ones come in unread, finished ones go. */
    fun syncUrgent(tasks: List<JSONObject>) {
        fun keyOf(r: JSONObject) = listOf(r.s("kind"), r.s("subject_type"), r.s("subject_id"), r.s("note_id"), r.s("title")).joinToString("|")
        val now = tasks.associateBy(::keyOf)
        all.removeAll { it.key != null && it.key !in now }
        dismissed.retainAll(now.keys)
        val known = all.mapNotNull { it.key }.toSet() + dismissed
        now.filterKeys { it !in known }.entries.reversed().forEach { (k, r) ->
            post(if (r.s("level") == "alert") "🔴" else "🟠", r.s("title"), r.s("detail"), page = taskPage(r), key = k)
        }
    }

    fun markAllRead() { for (i in all.indices) all[i] = all[i].copy(read = true) }
    fun markRead(id: Long) { val i = all.indexOfFirst { it.id == id }; if (i >= 0) all[i] = all[i].copy(read = true) }
    fun dismiss(id: Long) { all.firstOrNull { it.id == id }?.key?.let { dismissed += it }; all.removeAll { it.id == id } }
    fun clear() { all.clear(); dismissed.clear() }
}

/** Keeps one decimal point in an amount: a new point typed into [new] replaces the one that was in [old]. */
fun oneDecimal(old: String, new: String): String {
    if (new.count { it == '.' } < 2) return new
    val typedAt = old.commonPrefixWith(new).length
    val keep = new.indexOf('.', typedAt).takeIf { it >= 0 && it < typedAt + maxOf(1, new.length - old.length) } ?: new.lastIndexOf('.')
    return new.filterIndexed { i, c -> c != '.' || i == keep }
}
