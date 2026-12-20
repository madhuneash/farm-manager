package app.farmmanager

import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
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
    var quickAdd by mutableStateOf(false)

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
