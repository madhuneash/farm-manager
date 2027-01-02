package app.farmmanager

import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.graphics.toPixelMap
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipe
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.swipeRight
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * On-screen tests of the shared gestures and components, using made-up rows only: long-press selection and its
 * bar, bulk actions, swipe actions, Undo, the clear button, type-ahead, bottom sheets and empty states.
 */
@RunWith(AndroidJUnit4::class)
class GestureTest {
    @get:Rule
    val rule = createComposeRule()

    @After
    fun reset() {
        Ui.clearSelection(); Ui.openRow = null; Ui.hidden.clear(); Ui.snack = null; Ui.scope = null
    }

    /** A small reminders list built from the app's own pieces; [done] and [cancelled] record what really ran. */
    private val rows = mutableStateListOf("r1" to "Replace the queen", "r2" to "Deworm the goats", "r3" to "Clean the pond")
    private val done = mutableListOf<String>()
    private val cancelled = mutableListOf<String>()

    private fun showList() = rule.setContent {
        FarmTheme {
            val host = remember { SnackbarHostState() }
            val sc = rememberCoroutineScope()
            Ui.snack = host; Ui.scope = sc
            val all = rows.map { it.first }
            val bulk = listOf(BulkAction("✔", "Done") { ids -> Ui.undoable(ids, "${ids.size} done") { done += ids; rows.removeAll { it.first in ids } } })
            Scaffold(snackbarHost = { SnackbarHost(host) }) { pad ->
                Column(Modifier.padding(pad)) {
                    if (Ui.selecting) Text("${Ui.selected.size} selected")
                    if (Ui.selecting) Ui.bulk.forEach { a -> TextButton({ a.run(Ui.selected.toList()); Ui.clearSelection() }) { Text(a.label) } }
                    rows.filter { it.first !in Ui.hidden }.forEach { (id, name) ->
                        SwipeRow(id,
                            startAction = SwipeAction("✔", "Done", Color(0xFF2E7D32), ask = "Mark this done?", yes = "Yes, done") { Ui.undoable(listOf(id), "Done: $name") { done += id; rows.removeAll { it.first == id } } },
                            endAction = SwipeAction("🗑️", "Cancel", Color(0xFFB3261E), ask = "Cancel this?", yes = "Yes, cancel") { Ui.undoable(listOf(id), "Cancelled: $name") { cancelled += id; rows.removeAll { it.first == id } } },
                        ) { ListCard("notes", id, all, bulk, onOpen = {}) { Text(name) } }
                    }
                }
            }
        }
    }

    @Test
    fun longPressSelectsAndTheBarActsOnEveryPickedRow() {
        showList()
        rule.onNodeWithText("Replace the queen").performTouchInput { longClick() }
        rule.onNodeWithText("1 selected").assertIsDisplayed()
        rule.onNodeWithText("Deworm the goats").performClick() // while selecting, a tap adds the row
        rule.onNodeWithText("2 selected").assertIsDisplayed()
        rule.onNodeWithText("Done").performClick()
        rule.waitUntil(3000) { rule.onAllNodesWithTextCount("Replace the queen") == 0 } // hidden at once
        rule.onNodeWithText("Undo").performClick()
        rule.waitUntil(3000) { rule.onAllNodesWithTextCount("Replace the queen") == 1 } // and back after Undo
        rule.onNodeWithText("Deworm the goats").assertIsDisplayed()
        assertTrue("Undo must stop the change", done.isEmpty())
    }

    @Test
    fun aSwipeOnlyShowsItsButtonAndNoChangesNothing() {
        showList()
        rule.onNodeWithText("Clean the pond").performTouchInput { swipeRight() }
        rule.onNodeWithText("Done").assertIsDisplayed()
        rule.onNodeWithText("Deworm the goats").performTouchInput { swipeLeft() } // opening one row closes the other
        rule.waitUntil(3000) { rule.onAllNodesWithTextCount("Done") == 0 }
        rule.onNodeWithText("Cancel").performClick()
        rule.onNodeWithText("Cancel this?").assertIsDisplayed()
        rule.onNodeWithText("No").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Deworm the goats").assertIsDisplayed()
        assertTrue(done.isEmpty() && cancelled.isEmpty() && Ui.hidden.isEmpty())
    }

    /** Swipes go along the inner tabs, then the record's parts, then the section's pages, and leave the ends to what is around. */
    @Test
    fun swipesMoveAlongTheTabs() {
        val left = mutableListOf<Int>()
        var part by mutableStateOf("Overview")
        Ui.parts.remove("test"); Ui.typed = false
        rule.setContent { FarmTheme { SwipeTabs("page", { by -> if (by > 0) ({ left += by }) else null }) {
            Column {
                Sections(listOf("Overview", "Work"), part) { part = it }
                if (part == "Work") {
                    val parts = listOf(Part("a", "Harvest", listOf(1)), Part("b", "Labour", listOf(1)))
                    PartTabs("test", parts, parts.shown("test"))
                }
                SwipeRow("row", null, SwipeAction("🗑️", "Remove", Color(0xFFB3261E)) {}) { Text("A row", Modifier.fillMaxWidth().height(60.dp)) }
                Text("The page", Modifier.fillMaxWidth().height(300.dp))
            }
        } } }
        fun left(on: String = "The page") { rule.onNodeWithText(on).performTouchInput { swipeLeft() }; rule.waitForIdle() }
        fun right(on: String = "The page") { rule.onNodeWithText(on).performTouchInput { swipeRight() }; rule.waitForIdle() }
        fun list() = Ui.parts["test"]
        right(); assertEquals("Overview", part)
        left(); assertEquals("Work", part)
        left(); assertEquals("b", list())
        assertTrue(left.isEmpty())
        left(); assertEquals(listOf(1), left)
        right(); assertEquals("a", list())
        rule.onNodeWithText("A row").performTouchInput { swipe(center, center - androidx.compose.ui.geometry.Offset(width * 0.25f, 0f), 200) }
        rule.waitForIdle(); rule.onNodeWithText("Remove").assertIsDisplayed(); assertEquals("a", list()) // a short swipe on a row is the row's
        Ui.openRow = null; rule.waitForIdle()
        left("A row"); assertEquals("b", list()) // a long one is for the tabs
        right("A row"); assertEquals("a", list())
        right(); assertEquals("Overview", part)
    }

    /** The page keeps to the finger with the next one beside it; a slow short drag goes back, a slow long one and a quick flick go on. */
    @Test
    fun thePageFollowsTheFinger() {
        val red = Color(0xFFFF0000); val blue = Color(0xFF0000FF); val green = Color(0xFF00FF00)
        val parts = listOf(Part("a", "Harvest", listOf(1)), Part("b", "Labour", listOf(1)))
        val opened = mutableListOf<Int>()
        Ui.parts.remove("test"); Ui.typed = false; Ui.openRow = null
        rule.setContent { FarmTheme { SwipeTabs("page", { by -> if (by > 0) ({ opened += by }) else null }) {
            Column {
                Box(Modifier.fillMaxWidth().height(60.dp).background(green))
                val open = parts.shown("test")
                PartTabs("test", parts, open)
                Box(Modifier.testTag("below").fillMaxWidth().height(300.dp).background(if (open.id == "a") red else blue))
            }
        } } }
        val below = rule.onNodeWithTag("below")
        fun seen(x: Float, y: Float = 0.6f): Color { val p = rule.onRoot().captureToImage().toPixelMap(); val b = below.fetchSemanticsNode().boundsInRoot; return p[(p.width * x).toInt().coerceIn(0, p.width - 1), (if (y == 0f) 30f else b.top + b.height * y).toInt()] }
        fun drag(by: Float) = below.performTouchInput { down(center); repeat(20) { moveBy(androidx.compose.ui.geometry.Offset(width * by / 20, 0f), 30) } }
        fun rest() = below.performTouchInput { repeat(6) { move(40) }; up() }.also { rule.waitForIdle() }

        drag(-0.3f); rule.waitForIdle()
        assertEquals("the old page is still on the left", red, seen(0.3f)); assertEquals("the next one follows on the right", blue, seen(0.9f))
        assertEquals("what is above the tabs stays", green, seen(0.02f, 0f)); assertEquals(green, seen(0.98f, 0f))
        rest(); assertEquals("a", Ui.parts["test"]); assertEquals(red, seen(0.9f))
        drag(-0.6f); rest(); assertEquals("b", Ui.parts["test"]); assertEquals(blue, seen(0.1f))
        below.performTouchInput { swipe(center, center + androidx.compose.ui.geometry.Offset(width * 0.25f, 0f), 90) }; rule.waitForIdle()
        assertEquals("a quick flick is enough", "a", Ui.parts["test"])
        below.performTouchInput { swipeLeft() }; below.performTouchInput { swipeLeft() }; rule.waitForIdle()
        assertEquals("b", Ui.parts["test"]); assertEquals("two quick swipes are two steps", listOf(1), opened)
        drag(-0.2f); rest(); assertEquals("another page opens only once let go", listOf(1), opened)
    }

    @Test
    fun swipeRightMarksDoneOnceUndoIsNotTapped() {
        showList()
        rule.onNodeWithText("Clean the pond").performTouchInput { swipeRight() }
        rule.onNodeWithText("Done").performClick()
        rule.onNodeWithText("Yes, done").performClick()
        rule.onNodeWithText("Done: Clean the pond").assertExists()
        rule.waitUntil(10_000) { done.isNotEmpty() } // the Undo bar times out by itself
        assertEquals(listOf("r3"), done)
        rule.waitUntil(8000) { rule.onAllNodesWithTextCount("Clean the pond") == 0 }
    }

    @Test
    fun swipeLeftCancelsAndUndoBringsItBack() {
        showList()
        rule.onNodeWithText("Deworm the goats").performTouchInput { swipeLeft() }
        rule.onNodeWithText("Cancel").performClick()
        rule.onNodeWithText("Yes, cancel").performClick()
        rule.onNodeWithText("Cancelled: Deworm the goats").assertExists()
        rule.onNodeWithText("Undo").performClick()
        rule.waitUntil(3000) { rule.onAllNodesWithTextCount("Deworm the goats") == 1 }
        rule.mainClock.advanceTimeBy(6000)
        assertTrue(cancelled.isEmpty())
    }

    @Test
    fun clearButtonEmptiesTheBox() {
        var text by mutableStateOf("Lakshmi")
        rule.setContent { FarmTheme { InputField(text, { text = it }, label = { Text("Name") }) } }
        rule.onNodeWithContentDescription("Clear").performClick()
        rule.waitForIdle()
        assertEquals("", text)
        rule.onNodeWithContentDescription("Clear").assertDoesNotExist()
    }

    /** One box: pick one of the usual answers, or type any other straight into it. */
    @Test
    fun usualAnswersDropDownAndAnyOtherIsTyped() {
        Picks.load(org.json.JSONObject("""{"eggs":["5","10","50"]}"""))
        var eggs by mutableStateOf("")
        rule.setContent { FarmTheme { androidx.compose.foundation.layout.Column { InputField(eggs, { eggs = it }, label = { Text("Eggs") }, singleLine = true, picks = "eggs",
            keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Number)) } } }
        fun choose(words: String) { rule.onNodeWithText("Eggs").performClick(); rule.waitForIdle(); rule.onNodeWithText(words).performClick(); rule.waitForIdle() }
        choose("10"); assertEquals("10", eggs)
        val box = rule.onNode(androidx.compose.ui.test.hasSetTextAction())
        box.performTextReplacement("5"); rule.waitForIdle()
        rule.onNodeWithText("50").assertDoesNotExist() // no list while a number is typed: it would take the tap meant for Save
        box.performTextReplacement("57"); rule.waitForIdle(); assertEquals("57", eggs)
        choose("50"); assertEquals("50", eggs)
        choose("Leave empty"); assertEquals("", eggs)
    }

    @Test
    fun aListOfWordsNarrowsToWhatIsTyped() {
        Picks.load(org.json.JSONObject("""{"test_words":["Barn","Byre","Yard"]}"""))
        var place by mutableStateOf("")
        rule.setContent { FarmTheme { InputField(place, { place = it }, label = { Text("Place") }, singleLine = true, picks = "test_words") } }
        rule.onNode(androidx.compose.ui.test.hasSetTextAction()).performTextInput("By"); rule.waitForIdle()
        rule.onNodeWithText("Byre").assertIsDisplayed(); rule.onNodeWithText("Yard").assertDoesNotExist()
        rule.onNodeWithText("Byre").performClick(); rule.waitForIdle()
        assertEquals("Byre", place)
    }

    @Test
    fun typeAheadSuggestsAndFills() {
        var breed by mutableStateOf("")
        rule.setContent { FarmTheme { AutoField(breed, { breed = it }, listOf("Gir", "Sahiwal", "Red Sindhi", "Kangayam"), label = { Text("Breed") }) } }
        rule.onNodeWithText("Breed").performTextInput("ka")
        rule.onNodeWithText("Kangayam").assertIsDisplayed()
        assertEquals(0, rule.onAllNodesWithTextCount("Sahiwal"))
        rule.onNodeWithText("Kangayam").performClick()
        rule.waitForIdle()
        assertEquals("Kangayam", breed)
    }

    @Test
    fun bottomSheetShowsItsTitleAndSaves() {
        var confirmed = false
        rule.setContent { FarmTheme { FormSheet({}, confirmButton = { TextButton({ confirmed = true }) { Text("Save") } }, title = { Text("New reminder") }, text = { Text("Body") }) } }
        rule.onNodeWithText("New reminder").assertIsDisplayed()
        rule.onNodeWithText("Save").performClick()
        assertTrue(confirmed)
    }

    /** A refused entry keeps the form and what was typed, with the reason over it; a saved one closes it. */
    @Test
    fun aRefusedEntryKeepsItsForm() {
        var end = kotlinx.coroutines.CompletableDeferred<Boolean>()
        var open by mutableStateOf(true)
        rule.setContent {
            val sc = rememberCoroutineScope()
            FarmTheme {
                var eggs by remember { mutableStateOf("") }
                if (open) FormSheet({}, confirmButton = { TextButton({ Closing.close(end, sc, { "9000 eggs in a day is not possible" }) { open = false } }) { Text("Save") } },
                    title = { Text("Eggs") }, text = { InputField(eggs, { eggs = it }, label = { Text("How many") }) })
                RefusedBox()
            }
        }
        rule.onNodeWithText("How many").performTextInput("9000")
        rule.onNodeWithText("Save").performClick()
        rule.runOnIdle { assertTrue(open && Closing.waiting); end.complete(false) }
        rule.onNodeWithText("9000 eggs in a day is not possible").assertIsDisplayed()
        rule.onNodeWithText("OK").performClick()
        rule.onNodeWithText("9000").assertIsDisplayed()
        rule.runOnIdle { end = kotlinx.coroutines.CompletableDeferred() }
        rule.onNodeWithText("Save").performClick()
        rule.runOnIdle { assertTrue(open); end.complete(true) }
        rule.runOnIdle { assertTrue(!open && !Closing.waiting) }
    }

    @Test
    fun emptyStateButtonLeadsOn() {
        var added = false
        rule.setContent { FarmTheme { EmptyState("🔔", "No reminders yet.", "＋ Add a reminder") { added = true } } }
        rule.onNodeWithText("No reminders yet.").assertIsDisplayed()
        rule.onNodeWithText("＋ Add a reminder").performClick()
        assertTrue(added)
    }

    private fun androidx.compose.ui.test.junit4.ComposeTestRule.onAllNodesWithTextCount(t: String) =
        onAllNodes(androidx.compose.ui.test.hasText(t)).fetchSemanticsNodes().size

    /** A form with one box, standing over a page; [open] turns false when it closes. */
    private var open by mutableStateOf(true)
    private fun showForm() {
        open = true
        rule.setContent {
            FarmTheme {
                var qty by remember { mutableStateOf("") }
                Text("The page")
                if (open) FormSheet(onDismissRequest = { open = false }, title = { Text("Add stock") },
                    confirmButton = { PopButton({ open = false }) { ButtonText("Save") } }, dismissButton = { TextButton({ open = false }) { ButtonText("Cancel") } },
                    text = { InputField(qty, { qty = it }, label = { Text("How much") }) })
            }
        }
        rule.waitForIdle()
    }

    private fun pullDown() { rule.onNodeWithText("Add stock").performTouchInput { swipe(center, androidx.compose.ui.geometry.Offset(centerX, centerY + 1500f), 200) }; rule.waitForIdle() }
    private fun back() { androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().sendKeyDownUpSync(android.view.KeyEvent.KEYCODE_BACK); rule.waitForIdle() }
    /** A tap on the dimmed page above the form. */
    private fun tapOutside() {
        val ui = androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().uiAutomation
        val now = android.os.SystemClock.uptimeMillis()
        for (a in listOf(android.view.MotionEvent.ACTION_DOWN, android.view.MotionEvent.ACTION_UP)) ui.injectInputEvent(android.view.MotionEvent.obtain(now, now + 40, a, 300f, 260f, 0).apply { source = android.view.InputDevice.SOURCE_TOUCHSCREEN }, true)
        Thread.sleep(600); rule.waitForIdle()
    }

    @Test
    fun aHalfFilledFormIsNotLost() {
        showForm()
        rule.onNodeWithText("How much").performTextInput("25")
        pullDown()
        assertTrue("a drag must not close the form", open)
        rule.onNodeWithText("25").assertExists()
        rule.onNodeWithText("Close without saving?").assertDoesNotExist()
        tapOutside()
        rule.onNodeWithText("Close without saving?").assertIsDisplayed()
        assertTrue(open)
        rule.onNodeWithText("Keep editing").performClick(); rule.waitForIdle()
        rule.onNodeWithText("25").assertIsDisplayed()
        back()
        assertTrue("going back must not close the form", open)
        if (rule.onAllNodesWithText("Close without saving?").fetchSemanticsNodes().isEmpty()) back() // the first one only put the keyboard away
        rule.onNodeWithText("Close without saving?").assertIsDisplayed()
        rule.onNodeWithText("Close").performClick(); rule.waitForIdle()
        assertTrue("closed once the farmer says so", !open)
    }

    @Test
    fun anUntouchedFormClosesAtOnce() {
        showForm(); back()
        assertTrue("going back closes an empty form", !open)
    }

    @Test
    fun aTapOutsideClosesAnUntouchedForm() {
        showForm(); pullDown()
        assertTrue("a drag never closes a form", open)
        tapOutside()
        assertTrue("a tap outside closes an empty form", !open)
        rule.onNodeWithText("Close without saving?").assertDoesNotExist()
    }
}
