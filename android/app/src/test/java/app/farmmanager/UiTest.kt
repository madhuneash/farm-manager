package app.farmmanager

import androidx.compose.material3.SnackbarHostState
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Undo and long-press selection: the parts of swipe and bulk actions that decide what really happens. */
class UiTest {
    @After
    fun reset() {
        Ui.clearSelection()
        Ui.hidden.clear()
        Ui.snack = null
        Ui.scope = null
    }

    private suspend fun SnackbarHostState.waitShown() = withTimeout(2000) { while (currentSnackbarData == null) delay(5) }

    @Test
    fun undoKeepsTheChangeFromHappening() = runBlocking {
        val host = SnackbarHostState()
        Ui.snack = host
        Ui.scope = this
        var committed = 0
        Ui.undoable(listOf("r1", "r2"), "2 reminders done") { committed++ }
        host.waitShown()
        assertEquals(listOf("r1", "r2"), Ui.hidden.toList()) // the rows vanish at once
        assertEquals("Undo", host.currentSnackbarData!!.visuals.actionLabel)
        host.currentSnackbarData!!.performAction() // the farmer taps Undo
        withTimeout(2000) { while (Ui.hidden.isNotEmpty()) delay(5) }
        assertEquals(0, committed) // nothing was changed
        assertTrue(Ui.hidden.isEmpty()) // and the rows are back
    }

    @Test
    fun theChangeHappensWhenUndoGoesUntapped() = runBlocking {
        val host = SnackbarHostState()
        Ui.snack = host
        Ui.scope = this
        var committed = 0
        Ui.undoable(listOf("p1"), "Watered") { committed++ }
        host.waitShown()
        host.currentSnackbarData!!.dismiss() // the bar times out
        withTimeout(2000) { while (committed == 0) delay(5) }
        assertEquals(1, committed)
        assertEquals(listOf("p1"), Ui.hidden.toList()) // still hidden while the list refreshes
        withTimeout(6000) { while (Ui.hidden.isNotEmpty()) delay(20) }
    }

    @Test
    fun withNoUndoBarTheChangeHappensAtOnce() {
        var committed = 0
        Ui.undoable(listOf("a"), "x") { committed++ }
        assertEquals(1, committed)
        assertTrue(Ui.hidden.isEmpty())
    }

    @Test
    fun longPressSelectionTogglesSelectsAllAndClears() {
        val all = listOf("a", "b", "c")
        val actions = listOf(BulkAction("✔", "Done") {})
        Ui.toggle("notes", "a", actions, all)
        assertTrue(Ui.selecting)
        assertTrue(Ui.isSelected("notes", "a"))
        assertFalse(Ui.isSelected("plants", "a")) // another list's ids are separate
        Ui.toggle("notes", "b", actions, all)
        Ui.toggle("notes", "a", actions, all) // tapping a picked row unpicks it
        assertEquals(listOf("b"), Ui.selected.toList())
        Ui.selectAll()
        assertEquals(setOf("a", "b", "c"), Ui.selected.toSet())
        assertEquals(1, Ui.bulk.size)
        Ui.toggle("plants", "x", emptyList(), listOf("x")) // starting in another list starts afresh
        assertEquals(listOf("x"), Ui.selected.toList())
        Ui.clearSelection()
        assertFalse(Ui.selecting)
    }

    @Test
    fun bulkActionsGetEveryPickedId() {
        var got: List<String> = emptyList()
        val done = BulkAction("✔", "Done") { got = it }
        Ui.toggle("notes", "n1", listOf(done), listOf("n1", "n2"))
        Ui.toggle("notes", "n2", listOf(done), listOf("n1", "n2"))
        Ui.bulk.single().run(Ui.selected.toList())
        assertEquals(listOf("n1", "n2"), got)
    }
}
