package app.farmmanager

import android.app.Application
import android.os.Build
import android.os.ParcelFileDescriptor
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.performImeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.isDisplayed
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipe
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.text.TextLayoutResult
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Walks the app on the shapes of screen people have: small, narrow and large phones, one on its side, a tablet, large
 * text, and Tamil and Hindi. On each, no button, tab or chip may wrap or cut its words, no amount may be cut, and nothing may run
 * off the side. It changes the display's size, so it runs only on an emulator. The farm is invented: assets/farm.json
 * holds the engine's replies for a made-up farm, and [FakeEngine] serves them.
 * Pass `-e pictures true` to keep a picture of every page.
 */
@RunWith(AndroidJUnit4::class)
class FitsEveryScreenTest {
    @get:Rule val compose = createEmptyComposeRule()
    private val tools = InstrumentationRegistry.getInstrumentation()
    private val context = tools.targetContext
    private val problems = mutableListOf<String>()
    private val pictures = InstrumentationRegistry.getArguments().getString("pictures") == "true"

    private data class Shape(val name: String, val wide: Int, val high: Int, val text: Float = 1f, val mode: String = "dark", val lang: String = "en", val look: String = "silver",
                             val buttons: Boolean = false)

    /** The first run: every question, in every shape that gives trouble. */
    @Test(timeout = 300_000) fun welcome() {
        for (s in listOf(Shape("welcome-small", 320, 568, lang = "hi"), Shape("welcome-huge-text", 320, 640, 2f, mode = "light"), Shape("welcome-sideways", 800, 360), Shape("welcome-tamil", 360, 800, lang = "ta"))) fits(s, welcome = true)
    }

    private fun welcomeSteps(s: Shape, m: AppModel, meta: JSONObject) {
        tools.runOnMainSync { L.lang = s.lang; Look.style = s.look; Look.mode = s.mode; m.error = null; m.phase = Phase.Setup; m.setupMeta = meta }
        ActivityScenario.launch(ComponentActivity::class.java).use { scenario ->
            scenario.onActivity { it.setContent { FarmTheme { SetupScreen(m) } } }
            fun tap(words: String) { compose.onAllNodes(hasText(t(words), substring = true) or hasContentDescription(t(words), substring = true)).onFirst().performScrollTo().performClick(); compose.waitForIdle() }
            check("${s.name} 1 language")
            tap("My farm is on a computer"); check("${s.name} 2 pairing"); tap("Back")
            tap("Start my farm")
            compose.onAllNodes(hasSetTextAction()).onFirst().performTextInput("Test farm"); compose.waitForIdle()
            tools.runOnMainSync { android.view.inspector.WindowInspector.getGlobalWindowViews().forEach { it.windowInsetsController?.hide(android.view.WindowInsets.Type.ime()) } }
            Thread.sleep(500); check("${s.name} 3 farm")
            tap("Next"); check("${s.name} 4 animals")
            tap("Cow"); tap("Open my farm"); check("${s.name} 5 chosen")
        }
    }

    @Test(timeout = 300_000) fun smallPhone() = fits(Shape("small", 320, 568))
    @Test(timeout = 300_000) fun narrowPhone() = fits(Shape("narrow", 360, 800, mode = "light"))
    @Test(timeout = 300_000) fun largePhone() = fits(Shape("large", 430, 932))
    @Test(timeout = 300_000) fun bigText() = fits(Shape("big-text", 360, 800, 1.3f))
    @Test(timeout = 300_000) fun hugeTextOnASmallPhone() = fits(Shape("huge-text", 320, 640, 2f, mode = "light"))
    @Test(timeout = 300_000) fun sideways() = fits(Shape("sideways", 800, 360))
    /** With Android's three buttons, which move to the right edge when the phone is held sideways. */
    @Test(timeout = 300_000) fun sidewaysWithButtons() = fits(Shape("sideways-buttons", 800, 360, mode = "light", buttons = true))
    @Test(timeout = 300_000) fun tablet() = fits(Shape("tablet", 800, 1280, mode = "light"))
    @Test(timeout = 300_000) fun tamil() = fits(Shape("tamil", 360, 800, lang = "ta"))
    @Test(timeout = 300_000) fun hindi() = fits(Shape("hindi", 360, 800, mode = "light", lang = "hi"))
    @Test(timeout = 300_000) fun farmScene() = fits(Shape("farm", 360, 800, look = "farm"))

    // The forms, sheets and newer pages, on the shapes that are hardest to fit.
    @Test(timeout = 300_000) fun formsNarrow() = fits(Shape("forms", 360, 800), forms = true)
    @Test(timeout = 300_000) fun formsHugeText() = fits(Shape("forms-huge-text", 320, 640, 2f, mode = "light"), forms = true)
    @Test(timeout = 300_000) fun formsSideways() = fits(Shape("forms-sideways", 800, 360), forms = true)
    @Test(timeout = 300_000) fun formsTamil() = fits(Shape("forms-tamil", 360, 800, mode = "light", lang = "ta"), forms = true)
    @Test(timeout = 300_000) fun formsHindi() = fits(Shape("forms-hindi", 320, 568, lang = "hi"), forms = true)

    // The land card, a new plot, and the entries behind the + and on their pages.
    @Test(timeout = 300_000) fun moreFormsNarrow() = fits(Shape("more", 360, 800), forms = true, more = true)
    @Test(timeout = 300_000) fun moreFormsHugeText() = fits(Shape("more-huge-text", 320, 640, 2f, mode = "light"), forms = true, more = true)
    @Test(timeout = 300_000) fun moreFormsSideways() = fits(Shape("more-sideways", 800, 360), forms = true, more = true)
    @Test(timeout = 300_000) fun moreFormsTamil() = fits(Shape("more-tamil", 360, 800, mode = "light", lang = "ta"), forms = true, more = true)
    @Test(timeout = 300_000) fun moreFormsHindi() = fits(Shape("more-hindi", 320, 568, lang = "hi"), forms = true, more = true)

    // Sheds and ponds, and planning a new farm with its drawing.
    @Test(timeout = 300_000) fun shedsNarrow() = fits(Shape("sheds", 360, 800), forms = true, sheds = true)
    @Test(timeout = 300_000) fun shedsHugeText() = fits(Shape("sheds-huge-text", 320, 640, 2f, mode = "light"), forms = true, sheds = true)
    @Test(timeout = 300_000) fun shedsSideways() = fits(Shape("sheds-sideways", 800, 360), forms = true, sheds = true)
    @Test(timeout = 300_000) fun shedsTamil() = fits(Shape("sheds-tamil", 360, 800, mode = "light", lang = "ta"), forms = true, sheds = true)
    @Test(timeout = 300_000) fun shedsHindi() = fits(Shape("sheds-hindi", 320, 568, lang = "hi"), forms = true, sheds = true)

    // What helps a farmer do better, and the farm's business: orders, workers, prices, and saying an entry.
    @Test(timeout = 300_000) fun improveNarrow() = fits(Shape("improve", 360, 800), forms = true, improve = true)
    @Test(timeout = 300_000) fun improveHugeText() = fits(Shape("improve-huge-text", 320, 640, 2f, mode = "light"), forms = true, improve = true)
    @Test(timeout = 300_000) fun improveSideways() = fits(Shape("improve-sideways", 800, 360), forms = true, improve = true)
    @Test(timeout = 300_000) fun improveTamil() = fits(Shape("improve-tamil", 360, 800, mode = "light", lang = "ta"), forms = true, improve = true)
    @Test(timeout = 300_000) fun improveHindi() = fits(Shape("improve-hindi", 320, 568, lang = "hi"), forms = true, improve = true)

    // The website shop: what is for sale and how many; then the orders, the agent and the setup.
    @Test(timeout = 300_000) fun shopNarrow() = fits(Shape("shop", 360, 800), forms = true, shop = 1)
    @Test(timeout = 300_000) fun shopHugeText() = fits(Shape("shop-huge-text", 320, 640, 2f, mode = "light"), forms = true, shop = 1)
    @Test(timeout = 300_000) fun shopSideways() = fits(Shape("shop-sideways", 800, 360), forms = true, shop = 1)
    @Test(timeout = 300_000) fun shopTamil() = fits(Shape("shop-tamil", 360, 800, mode = "light", lang = "ta"), forms = true, shop = 1)
    @Test(timeout = 300_000) fun shopHindi() = fits(Shape("shop-hindi", 320, 568, lang = "hi"), forms = true, shop = 1)
    // The same products in other online markets.
    @Test(timeout = 300_000) fun marketsNarrow() = fits(Shape("markets", 360, 800), forms = true, shop = 3)
    @Test(timeout = 300_000) fun marketsHugeText() = fits(Shape("markets-huge-text", 320, 640, 2f, mode = "light"), forms = true, shop = 3)
    @Test(timeout = 300_000) fun marketsSideways() = fits(Shape("markets-sideways", 800, 360), forms = true, shop = 3)
    @Test(timeout = 300_000) fun marketsTamil() = fits(Shape("markets-tamil", 360, 800, mode = "light", lang = "ta"), forms = true, shop = 3)
    @Test(timeout = 300_000) fun marketsHindi() = fits(Shape("markets-hindi", 320, 568, lang = "hi"), forms = true, shop = 3)
    @Test(timeout = 300_000) fun shopOrdersNarrow() = fits(Shape("shop-orders", 360, 800), forms = true, shop = 2)
    @Test(timeout = 300_000) fun shopOrdersHugeText() = fits(Shape("shop-orders-huge-text", 320, 640, 2f, mode = "light"), forms = true, shop = 2)
    @Test(timeout = 300_000) fun shopOrdersSideways() = fits(Shape("shop-orders-sideways", 800, 360), forms = true, shop = 2)
    @Test(timeout = 300_000) fun shopOrdersTamil() = fits(Shape("shop-orders-tamil", 360, 800, mode = "light", lang = "ta"), forms = true, shop = 2)
    @Test(timeout = 300_000) fun shopOrdersHindi() = fits(Shape("shop-orders-hindi", 320, 568, lang = "hi"), forms = true, shop = 2)

    private fun shell(command: String) =
        ParcelFileDescriptor.AutoCloseInputStream(tools.uiAutomation.executeShellCommand(command)).use { it.readBytes().decodeToString().trim() }

    private fun SemanticsNode.buttonAbove(): Boolean = generateSequence(this) { it.parent }.any {
        it.config.getOrNull(SemanticsActions.OnClick) != null && it.config.getOrNull(SemanticsProperties.Role) in listOf(Role.Button, Role.Tab)
    }

    /** Every button, tab, chip and amount now showing, checked against the rules above. */
    private fun check(place: String) {
        compose.waitForIdle()
        // the bottom tabs' words are read out in full, so they are found by their layout, not by their text
        val worded = SemanticsMatcher.keyIsDefined(SemanticsProperties.Text) or SemanticsMatcher.keyIsDefined(SemanticsActions.GetTextLayoutResult)
        for (node in compose.onAllNodes(worded, useUnmergedTree = true).fetchSemanticsNodes()) {
            val words = (node.config.getOrNull(SemanticsProperties.Text)?.map { it.text } ?: node.config.getOrNull(SemanticsProperties.ContentDescription) ?: continue).joinToString()
            if (!node.layoutInfo.isPlaced) continue // a row made ready before it is shown has no size yet
            val caption = generateSequence(node) { it.parent }.any { it.config.getOrNull(SemanticsProperties.TestTag) == "caption" }
            if (caption && !node.boundsInRoot.isEmpty) { // the name under a picture may take more lines, but is never cut, nor broken inside a word
                val name = mutableListOf<TextLayoutResult>()
                tools.runOnMainSync { node.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(name) }
                name.firstOrNull()?.let { l ->
                    val wide = (0 until l.lineCount).maxOf { l.getLineRight(it) - l.getLineLeft(it) }
                    if (l.isLineEllipsized(l.lineCount - 1) || l.multiParagraph.didExceedMaxLines || wide > node.size.width + 2 || l.getLineBottom(l.lineCount - 1) > node.size.height + 2) problems += "$place: caption \"$words\" is cut off"
                    else if ((0 until l.lineCount - 1).any { val e = l.getLineEnd(it); e in 1 until words.length && words[e - 1] != ' ' && words[e] != ' ' }) problems += "$place: caption \"$words\" is broken inside a word"
                }
                continue
            }
            if (!node.buttonAbove() && !Regex("[+−-]?₹[\\d,.]+").matches(words)) continue
            val root = generateSequence(node) { it.parent }.last().size.width
            if (node.size.width < 8 && words.isNotBlank()) { problems += "$place: \"$words\" is squeezed out"; continue }
            if (node.boundsInRoot.isEmpty) continue // the tab beside this one, waiting for a swipe
            val laid = mutableListOf<TextLayoutResult>()
            tools.runOnMainSync { node.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid) }
            val text = laid.firstOrNull() ?: continue
            if (text.lineCount > 1) problems += "$place: \"$words\" takes ${text.lineCount} lines"
            else if (text.isLineEllipsized(0) || text.multiParagraph.intrinsics.maxIntrinsicWidth > node.size.width + 2) problems += "$place: \"$words\" is cut off"
            if (generateSequence(node) { it.parent }.any { it.config.getOrNull(SemanticsProperties.TestTag) in setOf("species", "section", "slide") }) continue // that row is meant to scroll sideways
            if (node.positionInRoot.x < -1 || node.positionInRoot.x + node.size.width > root + 1) problems += "$place: \"$words\" runs off the side"
        }
        lined(place)
        if (pictures) tools.uiAutomation.takeScreenshot()?.let { b ->
            val dir = File(context.getExternalFilesDir(null), "fit-pictures").apply { mkdirs() }
            File(dir, place.replace(' ', '_') + ".png").outputStream().use { b.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it) }
        }
    }

    private fun fits(s: Shape, forms: Boolean = false, more: Boolean = false, sheds: Boolean = false, improve: Boolean = false, shop: Int = 0, welcome: Boolean = false) {
        assumeTrue("emulator only", Build.HARDWARE in listOf("ranchu", "goldfish"))
        val farm = JSONObject(tools.context.assets.open("farm.json").use { it.readBytes().decodeToString() })
        val engine = FakeEngine(farm.getJSONObject("replies"))
        try {
            // The buttons sit on the side only when the phone itself is turned, so that shape is an upright screen, rotated.
            shell(if (s.buttons) "wm size ${s.high * 2}x${s.wide * 2}" else "wm size ${s.wide * 2}x${s.high * 2}"); shell("wm density 320"); shell("settings put system font_scale ${s.text}")
            if (s.buttons) { shell("cmd overlay enable-exclusive --category com.android.internal.systemui.navbar.threebutton"); shell("cmd window user-rotation lock 1") }
            Thread.sleep(1200)
            if (welcome) {
                lateinit var m: AppModel
                tools.runOnMainSync { m = AppModel(context.applicationContext as Application) }
                compose.waitUntil(20_000) { m.phase != Phase.Starting }
                tools.runOnMainSync { m.api = Api(engine.url, "test") }
                welcomeSteps(s, m, engine.replies.getJSONObject("/api/meta"))
            } else walk(s, engine, farm.getJSONObject("ids"), forms, more, sheds, improve, shop)
        } finally {
            if (s.buttons) { shell("cmd window user-rotation lock 0"); shell("cmd window user-rotation free"); shell("cmd overlay enable-exclusive --category com.android.internal.systemui.navbar.gestural") }
            shell("wm size reset"); shell("wm density reset"); shell("settings put system font_scale 1.0")
            engine.close()
            tools.runOnMainSync { L.lang = "en"; Look.style = "silver"; Look.mode = "system"; Ui.clearSelection(); Notices.clear() }
        }
        assertTrue(problems.distinct().joinToString("\n", prefix = "\n"), problems.isEmpty())
    }

    /** Things side by side start at the same height, and a tick box is level with the first line of its words. */
    private fun lined(place: String) {
        fun shown(m: SemanticsMatcher) = compose.onAllNodes(m, useUnmergedTree = true).fetchSemanticsNodes().filter { it.layoutInfo.isPlaced && !it.boundsInRoot.isEmpty && it.boundsInRoot.height >= it.size.height - 1 }
        fun named(n: SemanticsNode): String = (listOf(n) + n.children).firstNotNullOfOrNull { c -> c.config.getOrNull(SemanticsProperties.Text)?.joinToString { it.text } } ?: "?"
        for (group in listOf(shown(SemanticsMatcher.keyIsDefined(SemanticsProperties.EditableText)), shown(SemanticsMatcher.expectValue(SemanticsProperties.Role, androidx.compose.ui.semantics.Role.Button)).filter { it.size.height in 90..130 }))
            for (a in group) for (b in group) {
                if (a.parent?.id != b.parent?.id || b.positionInRoot.x < a.positionInRoot.x + a.size.width) continue
                val tops = a.positionInRoot.y - b.positionInRoot.y
                // Buttons of different heights may share a middle line instead, as in the top bar; fields may not.
                val middles = if (a.config.contains(SemanticsProperties.EditableText)) tops else tops + (a.size.height - b.size.height) / 2f
                val off = minOf(kotlin.math.abs(tops), kotlin.math.abs(middles))
                if (off > 2 && off < 60) problems += "$place: \"${named(a)}\" and \"${named(b)}\" side by side are $off px out of line"
            }
        for (box in shown(SemanticsMatcher.expectValue(SemanticsProperties.TestTag, "tick"))) {
            val words = generateSequence(box.parent) { it.parent }.firstNotNullOfOrNull { p -> p.children.firstOrNull { it.config.contains(SemanticsProperties.Text) } } ?: continue
            val laid = mutableListOf<TextLayoutResult>()
            tools.runOnMainSync { words.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid) }
            val line = laid.firstOrNull() ?: continue
            val off = kotlin.math.abs(box.positionInRoot.y + box.size.height / 2f - (words.positionInRoot.y + (line.getLineTop(0) + line.getLineBottom(0)) / 2))
            if (off > 4) problems += "$place: the tick box of \"${named(words)}\" is $off px off its first line"
        }
    }

    private fun walk(s: Shape, engine: FakeEngine, ids: JSONObject, forms: Boolean, more: Boolean, sheds: Boolean, improve: Boolean, shop: Int) {
        lateinit var m: AppModel
        tools.runOnMainSync { m = AppModel(context.applicationContext as Application) }
        compose.waitUntil(20_000) { m.phase != Phase.Starting } // its real engine is not built for the emulator
        val farm = engine.replies.getJSONArray("/api/farms").getJSONObject(0)
        tools.runOnMainSync {
            L.lang = s.lang; Look.style = s.look; Look.mode = s.mode
            m.api = Api(engine.url, "test"); m.error = null
            m.pickFarm(Farm(farm.getString("id"), farm.getString("name"), farm.getString("currency"), farm.getString("role")))
        }
        val scenario = ActivityScenario.launch(ComponentActivity::class.java)
        fun at(page: String) = check("${s.name} $page")
        fun on(block: () -> Unit) { tools.runOnMainSync(block); compose.waitUntil(15_000) { !m.busy }; compose.waitForIdle() }
        fun press(name: String) { compose.onAllNodesWithContentDescription(name).onFirst().performClick(); compose.waitForIdle() }
        /** Looks further down the page, up to [times] screens. */
        fun down(page: String, times: Int) { repeat(times) { i ->
            val here = compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange))
            val nodes = here.fetchSemanticsNodes()
            val front = compose.onAllNodes(androidx.compose.ui.test.isRoot()).fetchSemanticsNodes().last().id // an open sheet, or else the page
            fun inFront(n: SemanticsNode) = generateSequence(n) { it.parent }.last().id == front
            val at = nodes.indices.filter { here[it].isDisplayed() && inFront(nodes[it]) }.maxByOrNull { nodes[it].size.width } ?: return
            val range = nodes[at].config[SemanticsProperties.VerticalScrollAxisRange]
            if (range.value() >= range.maxValue()) return
            here[at].performTouchInput { swipe(Offset(centerX, height * 0.8f), Offset(centerX, height * 0.15f), 250) }
            at("$page ${i + 2}") }
        }
        /** The row with [text], after scrolling its list until all of it shows. */
        fun row(text: String): androidx.compose.ui.test.SemanticsNodeInteraction {
            val found = compose.onAllNodes(hasText(text, substring = true) or hasContentDescription(text, substring = true))
            repeat(30) { // a long list at twice the text size
                val n = found.fetchSemanticsNodes().firstOrNull()
                // A row can be taller than the page shows at twice the text size: then most of the page is enough.
                if (n != null && n.boundsInRoot.height >= minOf(n.size.height.toFloat(), generateSequence(n) { it.parent }.last().size.height * 0.3f) && found.onFirst().isDisplayed()) return found.onFirst()
                val lists = compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange))
                val sizes = lists.fetchSemanticsNodes()
                val at = sizes.indices.filter { i -> lists[i].isDisplayed() }.maxBy { i -> sizes[i].size.width }
                lists[at].performTouchInput { swipe(Offset(centerX, height * 0.7f), Offset(centerX, height * 0.4f), 300) }
                compose.waitForIdle()
            }
            return found.onFirst()
        }
        fun planningTab() {
            on { m.openTab(Tab.Planning) }; compose.waitUntil(5_000) { m.planning != null }; Thread.sleep(500)
            at("planning"); down("planning", 4)
            assertTrue("what is coming is listed", row("Harvest: Well side").isDisplayed())
            on { Ui.quickAdd = true }; at("planning add"); tools.runOnMainSync { Ui.quickAdd = false }; compose.waitForIdle()
        }
        tools.runOnMainSync { listOf("qr", "problems", "growing", "tips", "waterings", "plans").forEach { Folds.set(context, it, true) } } // what is folded, unfolded
        try {
            scenario.onActivity { it.setContent { FarmTheme { MainScreen(m) } } }
            compose.waitUntil(15_000) { m.dashboard != null && !m.busy }
            if (forms) {
                // Sideways, a form's buttons wait for the keyboard to close, as they do for a farmer.
                fun closeKeyboard() {
                    if (s.wide <= s.high) return
                    tools.runOnMainSync { android.view.inspector.WindowInspector.getGlobalWindowViews().forEach { it.windowInsetsController?.hide(android.view.WindowInsets.Type.ime()) } }
                    compose.waitForIdle(); Thread.sleep(500)
                }
                fun tap(words: String) {
                    val said = hasText(t(words), substring = true) or hasContentDescription(t(words), substring = true) // a short form keeps its full words there
                    if (compose.onAllNodes(said).fetchSemanticsNodes().none { it.layoutInfo.isPlaced }) row(t(words)) // further down, or made ready there but not shown yet
                    val n = compose.onAllNodes(said)
                    // The last one that can be tapped; on the same page, one in view goes before one hidden behind the bottom bar.
                    fun which(): Int {
                        val all = n.fetchSemanticsNodes()
                        fun SemanticsNode.root() = generateSequence(this) { it.parent }.last().id
                        // A list gets its next row ready before showing it: that one is not on the page yet.
                        val can = all.indices.filter { all[it].layoutInfo.isPlaced }.filter { all[it].buttonAbove() || all[it].config.getOrNull(SemanticsActions.OnClick) != null }
                        val end = can.lastOrNull() ?: return -1
                        return can.lastOrNull { all[it].boundsInRoot.height > 0f && all[it].root() == all[end].root() } ?: end
                    }
                    val i = which()
                    assertTrue("no button \"$words\"", i >= 0)
                    runCatching { n[i].performScrollTo() }
                    // The round + button floats over the bottom of a page: what is under it is scrolled clear first, as a farmer would.
                    fun last() = n.fetchSemanticsNodes().getOrNull(which())
                    var moved = false
                    for (go in 1..4) {
                        val x = last() ?: break
                        if (generateSequence(x) { it.parent }.none { it.config.getOrNull(SemanticsProperties.TestTag) == "page" } || x.positionInRoot.y <= 0.6f * generateSequence(x) { it.parent }.last().size.height) break
                        val was = x.positionInRoot.y; moved = true
                        compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange) and hasAnyAncestor(hasTestTag("page"))).onFirst().performTouchInput { swipe(Offset(centerX, height * 0.6f), Offset(centerX, height * 0.4f), 300) }
                        compose.waitForIdle()
                        if (last()?.positionInRoot?.y == was) break // the end of the page
                    }
                    if (moved) Thread.sleep(900) // Android ignores a tap while a page is still springing back
                    n[which()].performClick(); compose.waitForIdle(); Thread.sleep(500)
                }
                /** Answers the [n]th drop-down: with one of its answers, or by typing another. */
                fun say(n: Int, words: String, other: Boolean = false, look: String = "") {
                    val b = compose.onAllNodes(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.DropdownList))[n]
                    runCatching { b.performScrollTo() }; b.performClick(); compose.waitForIdle(); Thread.sleep(300)
                    if (other) { b.performTextReplacement(words); compose.waitForIdle(); closeKeyboard(); return }
                    if (look.isNotEmpty()) at(look)
                    val item = compose.onAllNodes(hasText(words) and androidx.compose.ui.test.hasClickAction() and !SemanticsMatcher.keyIsDefined(SemanticsProperties.EditableText)).onLast()
                    runCatching { item.performScrollTo() }; item.performClick(); compose.waitForIdle(); Thread.sleep(300)
                }
                fun shut() {
                    closeKeyboard()
                    val n = compose.onAllNodesWithText(t("Cancel")).fetchSemanticsNodes().size
                    if (n > 0) compose.onAllNodesWithText(t("Cancel"))[n - 1].performClick() else compose.onAllNodesWithText(t("Close")).onFirst().performClick()
                    compose.waitForIdle(); Thread.sleep(300)
                }
                fun top() { for (i in 1..8) {
                    val lists = compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange) and hasAnyAncestor(hasTestTag("page")))
                    val n = lists.fetchSemanticsNodes().firstOrNull() ?: break
                    if (n.config[SemanticsProperties.VerticalScrollAxisRange].value() <= 0f) break
                    lists.onFirst().performTouchInput { swipe(Offset(centerX, height * 0.2f), Offset(centerX, height * 0.9f), 120) }; compose.waitForIdle()
                } }
                fun tab(words: String) {
                    top()
                    val tabs = compose.onAllNodes(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Tab) and hasAnyAncestor(hasTestTag("page")))
                    fun find() = tabs.fetchSemanticsNodes().indexOfFirst { n -> generateSequence(listOf(n)) { l -> l.flatMap { it.children }.ifEmpty { null } }.flatten().any { x ->
                        (x.config.getOrNull(SemanticsProperties.Text)?.any { t(words) in it.text } ?: false) || (x.config.getOrNull(SemanticsProperties.ContentDescription)?.any { t(words) in it } ?: false) } }
                    var i = find()
                    // Under a tall heading on a small screen the tabs start further down: a few swipes bring them clear of the bottom bar.
                    for (n in 1..4) {
                        val low = tabs.fetchSemanticsNodes().getOrNull(i)?.let { x -> x.positionInRoot.y > 0.55f * generateSequence(x) { it.parent }.last().size.height } ?: true
                        if (!low) break
                        compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange) and hasAnyAncestor(hasTestTag("page"))).onFirst().performTouchInput { swipe(Offset(centerX, height * 0.7f), Offset(centerX, height * 0.35f), 300) }
                        compose.waitForIdle(); i = find()
                    }
                    assertTrue("no tab \"$words\"", i >= 0)
                    runCatching { tabs[i].performScrollTo() }; compose.waitForIdle(); Thread.sleep(250) // a tap on a row that is still sliding only stops it
                    tabs[i].performClick(); compose.waitForIdle()
                    // Android ignores a tap while the page is still springing back from top(): tap once more when it is still.
                    if (find().let { n -> n >= 0 && tabs.fetchSemanticsNodes()[n].config.getOrNull(SemanticsProperties.Selected) == false }) { Thread.sleep(1200); tabs[find()].performClick(); compose.waitForIdle() }
                    find().takeIf { it >= 0 }?.let { n -> assertTrue("tab \"$words\" did not open", tabs.fetchSemanticsNodes()[n].config.getOrNull(SemanticsProperties.Selected) != false) }
                }
                fun add(words: String, name: String, scroll: Int = 2) {
                    on { Ui.quickAdd = true }; compose.waitUntil(10_000) { m.quick != null }; compose.waitForIdle(); Thread.sleep(400)
                    tap(words); at(name); down(name, scroll); shut(); tools.runOnMainSync { Ui.quickAdd = false }; compose.waitForIdle()
                }
                if (shop > 0) {
                    on { m.openTab(Tab.Shop) }; compose.waitUntil(10_000) { m.shop.data != null }; compose.waitForIdle()
                    fun form(name: String, scroll: Int, f: @androidx.compose.runtime.Composable (() -> Unit) -> Unit) { on { Ui.sheet = f }; Thread.sleep(500); at(name); down(name, scroll) }
                    fun listing(title: String) = m.shop.listings.first { it.s("title") == title }
                    if (shop == 1) {
                        at("products"); down("products", 9)
                        form("how many", 2) { StockSheet(m, listing("Chicken eggs"), it) }
                        tap("Sell only some"); say(0, "50", look = "drop-down"); at("how many chosen"); tap("Save")
                        assertTrue("warns above what is logged", compose.onAllNodesWithText(t("More than you have logged"), substring = true).fetchSemanticsNodes().isNotEmpty()); at("warning")
                        compose.onAllNodesWithText(t("Sell %d").format(13)).onFirst().performClick(); compose.waitForIdle()
                        assertTrue("the most there is", compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.EditableText)).fetchSemanticsNodes().any { it.config[SemanticsProperties.EditableText].text == "13" })
                        tap("Used or broken"); at("used"); shut()
                        form("expiry", 1) { StockSheet(m, listing("Chicken eggs"), it) }; tap("Expiry"); at("expiry days"); shut()
                        form("own count", 1) { StockSheet(m, listing("Cow ghee"), it) }; say(0, "9", other = true); at("own count more"); shut()
                        form("edit product", 6) { ProductForm(m, listing("Chicken eggs"), null, it) }; tap("Deposit and tax"); down("edit product tax", 3); shut()
                        form("reserve", 0) { ReserveForm(m, listing("Guppy"), it) }; shut()
                        form("sell", 0) { SellSheet(m, null, it) }; compose.waitUntil(10_000) { compose.onAllNodesWithText("Hill flock", substring = true).fetchSemanticsNodes().isNotEmpty() }; at("sell list"); down("sell list", 4); shut()
                        form("sell again", 0) { SellSheet(m, null, it) }; compose.waitUntil(10_000) { compose.onAllNodesWithText("Hill flock", substring = true).fetchSemanticsNodes().isNotEmpty() }
                        tap("A box of products"); at("box"); down("box", 4); shut()
                        form("sell crop", 0) { SellSheet(m, null, it) }; compose.waitUntil(10_000) { compose.onAllNodesWithText("Well side", substring = true).fetchSemanticsNodes().isNotEmpty() }
                        compose.onAllNodesWithText("Well side", substring = true).onFirst().performScrollTo().performClick()
                        compose.waitUntil(10_000) { compose.onAllNodesWithText(t("What do you sell?"), substring = true).fetchSemanticsNodes().isNotEmpty() }; compose.waitForIdle(); at("what from a crop"); down("what from a crop", 2)
                        say(1, wayName("bunch of 5")); assertTrue("asks for the weight", compose.onAllNodesWithText(t("What does one weigh? (kg)"), substring = true).fetchSemanticsNodes().isNotEmpty()); at("weight of one"); down("weight of one", 2)
                        say(0, t("Coir pith"), look = "what from a crop list"); assertTrue("coir is counted by hand", compose.onAllNodesWithText(t("a coir fibre machine"), substring = true).fetchSemanticsNodes().isNotEmpty()); at("coir pith")
                        tap("Next"); assertTrue("the form opened for coir", compose.onAllNodesWithText(t("How many you have"), substring = true).fetchSemanticsNodes().isNotEmpty()); at("new coir product"); shut()
                        form("new flock", 0) { SellSheet(m, null, it) }; compose.waitUntil(10_000) { compose.onAllNodesWithText("Hill flock", substring = true).fetchSemanticsNodes().isNotEmpty() }
                        compose.onAllNodesWithText("Hill flock", substring = true).onFirst().performScrollTo().performClick(); compose.waitForIdle(); Thread.sleep(400)
                        assertTrue("the form opened", compose.onAllNodesWithText(t("Publish to the website"), substring = true).fetchSemanticsNodes().isNotEmpty()); at("new product"); down("new product", 5)
                        assertTrue("grown birds open with a price for a kg", compose.onAllNodesWithText(t("Price for a kg"), substring = true).fetchSemanticsNodes().isNotEmpty())
                        tap("Chicks"); assertTrue("chicks are only to grow out", compose.onAllNodesWithText(t("For meat")).fetchSemanticsNodes().isEmpty()); at("sell chicks")
                        tap("Adults"); assertTrue("grown birds are for meat first", compose.onAllNodesWithText(t("Price for a kg"), substring = true).fetchSemanticsNodes().isNotEmpty()); tap("For breeding"); at("sell breeders"); shut()
                        form("edit goat", 5) { ProductForm(m, m.shop.listings.first { x -> x.optBoolean("per_kg") }, null, it) }; shut()
                        on { Ui.quickAdd = true }; at("shop add"); on { Ui.quickAdd = false; m.shop.data = JSONObject(m.shop.data.toString()).put("listings", org.json.JSONArray()).put("alerts", org.json.JSONArray()).put("open", false) }; at("empty shop"); down("empty shop", 2)
                    } else if (shop == 3) {
                        on { m.shopView("elsewhere") }; compose.waitUntil(10_000) { m.shop.markets != null }; at("elsewhere"); down("elsewhere", 4)
                        for (x in listOf("ideas", "accounts")) { on { Ui.parts["markets"] = x }; at("markets $x"); if (x == "ideas") compose.onAllNodesWithText("▸").onFirst().performClick(); compose.waitForIdle(); at("$x open"); down("markets $x", 3) }
                        on { Ui.parts["markets"] = "ideas"; Ui.parts["ideas"] = "houseplant" }; at("markets plant ideas")
                        val made = m.shop.markets!!.getJSONArray("ideas").getJSONObject(0).getJSONArray("items").let { a -> (0 until a.length()).map { a.getJSONObject(it) } }.first { it.has("offer") }
                        form("sell counted", 1) { SellSheet(m, null, it, made) }
                        on { Ui.parts.remove("markets"); Ui.parts.remove("ideas") }
                        val ghee = m.shop.markets!!.getJSONArray("products").getJSONObject(0).s("listing_id")
                        form("sell ghee", 9) { MarketSheet(m, ghee, "amazon", it) }
                        tap("Improve"); at("improve photo"); down("improve photo", 2); compose.onAllNodesWithText(t("Cancel")).onFirst().performClick(); compose.waitForIdle()
                        tap("Find a free picture"); at("free pictures"); shut(); on { Ui.sheet = null }
                        for (k in m.shop.markets!!.getJSONArray("markets").let { a -> (0 until a.length()).map { a.getJSONObject(it) } }.filter { it.has("connect") }) { form("connect ${k.s("id")}", 4) { ConnectSheet(m, k, true, it) }; shut() }
                        form("photo address", 2) { DoorSheet(m, "", it) }; shut()
                        form("picture key", 0) { PictureKeySheet(m, it) }; compose.waitUntil(10_000) { compose.onAllNodesWithText(t("Check and save"), substring = true).fetchSemanticsNodes().isNotEmpty() }; at("picture key add"); down("picture key add", 2); shut()
                    } else {
                        on { m.shopView("orders") }; compose.waitUntil(10_000) { m.shop.orders != null }; at("orders"); down("orders", 2)
                        for (x in listOf("ready", "way", "delivered", "off")) { on { Ui.parts["shop"] = x }; at("orders $x") }; on { Ui.parts.remove("shop") }
                        on { m.open(Page.ShopOrder("order-live")) }; at("order"); down("order", 4)
                        val o = m.detail!!
                        form("health check", 1) { StepForm(m, o, "packed", true, it) }; shut()
                        form("sent", 1) { StepForm(m, o, "out_for_delivery", false, it) }; shut()
                        form("cancel", 0) { StepForm(m, o, "cancelled", false, it) }; compose.onAllNodesWithText(t("Cancel")).onFirst().performClick(); compose.waitForIdle(); tools.runOnMainSync { Ui.sheet = null }
                        form("balance", 0) { BalanceForm(m, o, it) }; shut()
                        form("weigh", 0) { WeighForm(m, o, it) }; say(0, "3.4", other = true); at("weigh typed"); shut()
                        form("refund", 1) { RefundForm(m, o, 341000, it) }; shut()
                        on { m.back() }
                        on { m.open(Page.ShopOrder("web-1")) }; compose.waitUntil(10_000) { m.detail?.optString("id") == "order-home" }; at("order to send"); down("order to send", 4)
                        val home = m.detail!!
                        form("delivered", 2) { DeliverForm(m, home, it) }; shut()
                        form("collected", 1) { DeliverForm(m, o, it) }; shut()
                        form("shipping", 1) { ShippingForm(m, home, it) }; shut()
                        form("label", 0) { LabelForm(m, "order-home", "W1003", it) }; shut()
                        on { m.back() }
                        on { m.shopView("log") }; compose.waitUntil(10_000) { m.shop.log != null }; at("agent"); down("agent", 3)
                        on { m.shopView("setup") }; at("setup"); down("setup", 5)
                        val d = m.shop.data!!
                        form("settings", 6) { ShopSettingsForm(m, d, it) }; shut()
                        form("close shop", 0) { OpenShopForm(m, d, it) }; shut()
                        form("area", 1) { ZoneForm(m, d, null, {}, it) }; shut()
                        form("time", 1) { SlotForm(null, {}, it) }; shut()
                        on { m.shop.data = null; m.shop.unpaired = true; m.shop.problem = t("The website shop runs on your laptop. Pair this phone with it first.") }; at("not paired")
                        on { m.shop.unpaired = false; m.shop.problem = t("The shop runs on your laptop, which can't be reached now. Check that it is on, and that the phone is on the same Wi-Fi or Tailscale.") }; at("laptop away")
                    }
                    return
                }
                if (improve) {
                    row(t("Say what you did")); at("today say"); down("today", 6)
                    for (p in Improve.entries) {
                        on { m.open(Page.Improve(p)) }; assertTrue("${p.path} has its answer", m.detail != null); at(p.path); down(p.path, 5)
                        when (p) {
                            Improve.Prices -> { top(); row(t("Village shop").takeIf { L.lang == "en" } ?: "Village shop"); tap("Change my price"); at("price form"); shut() }
                            Improve.Orders -> { top(); tap("New order"); at("order form"); down("order form", 3); shut(); top(); row("🚚 " + t("Delivered")).performClick(); compose.waitForIdle(); Thread.sleep(400); at("delivered"); compose.waitUntil(15_000) { compose.onAllNodesWithText(t("Marked delivered")).fetchSemanticsNodes().isEmpty() } }
                            Improve.Workers -> { top(); tap("Mark a day"); at("day form"); down("day form", 1); shut(); on { Ui.parts["workers"] = "paid" }; at("worker payments"); on { Ui.parts["workers"] = "wages" }; at("worker wages"); top(); tap("💵 Pay"); at("pay form"); shut(); top(); tap("Add a worker"); at("worker form"); down("worker form", 2); shut() }
                            Improve.Weather -> {
                                top(); assertTrue("the weather names its place", row("Sampletown").isDisplayed()); tap("Change place"); at("weather place"); shut()
                                on { m.turnTo(Page.Improve(p, "?lat=11.41&lon=76.70&name=Hillview")) }; assertTrue("another place", row("Hillview").isDisplayed()); at("weather elsewhere")
                                tap("Back to my farm"); compose.waitUntil(5_000) { !m.busy }; compose.waitForIdle(); assertEquals(Page.Improve(p), m.page)
                            }
                            Improve.NextCrop -> { on { m.open(Page.Improve(p, ids.s("plot"), "PLT-01")) }; at("plot rotation"); down("plot rotation", 4); top(); tap("What grew before"); at("past crop form"); shut(); on { m.back() } }
                            else -> {}
                        }
                        on { m.back() }
                    }
                    // Speaking, with a stand-in for the microphone: it stays through a pause, counts down when quiet, and the button goes on.
                    lateinit var ears: Listener
                    Listener.stand = { l -> ears = l; object : Mic { override fun open(language: String, onPhone: Boolean) {}; override fun end() { ears.result("ate 5 kg today") }; override fun close() {} } }
                    try {
                        tools.runOnMainSync { Ui.sheet = { c -> SayForm(m, true, c) } }; compose.waitForIdle(); Thread.sleep(400); at("say listening")
                        tools.runOnMainSync { ears.result("Hill flock") }; Thread.sleep(600); compose.waitForIdle(); assertTrue("a pause does not end it", ears.on); at("say paused")
                        Thread.sleep(5_500); compose.waitForIdle(); assertTrue("still listening", ears.on); at("say counting down")
                        tap("I have finished"); compose.waitUntil(5_000) { !ears.on }; Thread.sleep(500); at("say finished")
                    } finally { Listener.stand = null }
                    tools.runOnMainSync { Ui.sheet = null }; compose.waitForIdle(); Thread.sleep(300)
                    tools.runOnMainSync { Ui.sheet = { c -> SayForm(m, false, c) } }; compose.waitForIdle(); Thread.sleep(400); at("say")
                    compose.onAllNodes(hasSetTextAction()).onFirst().performTextInput("Hill flock ate 5 kg today"); compose.waitForIdle(); Thread.sleep(900); at("say typed"); closeKeyboard(); tap("Next")
                    compose.waitUntil(5_000) { compose.onAllNodesWithText(t("Is this right?")).fetchSemanticsNodes().isNotEmpty() }; at("say check"); down("say check", 3)
                    tap("🌾"); at("say kinds"); down("say kinds", 3); tap("🧺"); at("say harvest"); down("say harvest", 2); tap("🧺"); tap("💉"); at("say vaccine")
                    tools.runOnMainSync { Ui.sheet = null }; compose.waitForIdle()
                    // A tapped notice opens what it is about, and back goes to the main page.
                    fun alert(kind: String, id: String, want: Page) { on { m.phase = Phase.Main; m.alert = AlertLink(kind, id, ids.s("farm")); m.followAlert() }; assertEquals(want, m.page); at("alert $kind"); on { m.back() }; assertEquals(null, m.page) }
                    alert("plot", ids.s("plot"), Page.Plot(ids.s("plot"))); alert("disease", "none", Page.Alerts(AlertPart.Disease, "none")); alert("reminder", "none", Page.Reminders("none"))
                    on { m.openTab(Tab.Animals) }; at("animals tools"); on { m.showAnimals("chicken", false) }; at("animals ages"); on { m.showAnimals("cow", false) }; at("cow ages"); on { m.showAnimals(null, false) }; at("all ages"); on { m.showAnimals(null, true) }; at("animals past"); assertTrue("only those that left", m.animals.list { getJSONObject(it) }.all { it.s("status") != "active" }); on { m.showAnimals(null, false) }
                    on { m.openTab(Tab.Today) }; row(t("Profit").uppercase()).performClick(); compose.waitUntil(10_000) { m.detail != null }; compose.waitForIdle()
                    assertEquals(Page.Money, m.page); at("money spent"); row("Layer feed, 2 bags").performSemanticsAction(SemanticsActions.OnClick); compose.waitForIdle(); Thread.sleep(400); at("money entry"); shut(); on { m.back() }
                    return
                }
                if (sheds) {
                    on { m.open(Page.Places()) }; at("list"); down("list", 2)
                    on { m.open(Page.Place(ids.s("place"))) }; at("shed"); down("shed", 3)
                    tab("Money"); at("shed money"); down("shed money", 1); tab("Notes"); at("shed notes"); top()
                    tap("Edit"); at("edit shed"); down("edit shed", 4); shut(); on { m.back() }
                    planningTab(); on { m.open(Page.Breeding) }; compose.waitUntil(5_000) { m.breedGuide != null }; at("breeding questions")
                    on { m.breedForm.choose("country_chicken"); m.breedForm.per = "month" }; tap("Country chicken"); at("breeding animals"); tap("🐐"); assertEquals("goat", m.breedForm.kind); tap("Every month"); at("breeding how often"); tap("Every 6 months"); assertEquals("half", m.breedForm.per)
                    on { m.breedForm.sell = "20" }; tap("I know my own results"); at("breeding own"); down("breeding own", 4)
                    on { m.workOutBreeding() }; compose.waitUntil(5_000) { !m.breedAsking }; at("breeding plan"); down("breeding plan", 16); on { m.back() }
                    on { m.open(Page.Planner()) }; at("questions"); down("questions", 6)
                    on { m.planForm.pieces[0].apply { shape = "l"; ew = "160"; ns = "140"; cutEw = "80"; cutNs = "60"; things.add(ThingForm()) }; m.planForm.pieces.add(PieceForm().apply { shape = "walk"; steps[0].m = "100" }); m.planForm.counts["chicken"] = "300"; m.planForm.counts["cow"] = "" }; top(); Thread.sleep(1200); at("answered"); down("answered", 14); on { m.back() }
                    on { m.open(Page.Planner(ids.s("plan"))) }; at("plan"); row(t("Higher")); at("plan in 3D"); top()
                    // A photo of the land, with marks on it as the farmer would leave them.
                    val ground = android.graphics.Bitmap.createBitmap(1200, 900, android.graphics.Bitmap.Config.ARGB_8888).apply { eraseColor(android.graphics.Color.rgb(122, 140, 84)) }
                    val marks = listOf(294f to 351f, 560f to 350f, 567f to 367f, 887f to 365f, 1066f to 405f, 65f to 414f)
                    on { m.landPhoto = LandPhoto.start(ground, PlanModel(m.plan!!, 0, tools.targetContext.resources.getFont(R.font.stickers))).also { p -> marks.forEachIndexed { i, (x, y) -> p.marks[i] = android.graphics.PointF(x, y) } } }; Thread.sleep(800)
                    down("plan", 30)
                    tap("Add these sheds to my farm"); at("add sheds"); shut()
                    tap("Remove this plan"); at("remove plan"); shut()
                    return
                }
                if (more) {
                    on { Ui.quickAdd = true }; compose.waitUntil(10_000) { m.quick != null }; Thread.sleep(400); at("menu"); down("menu", 6)
                    tools.runOnMainSync { Ui.quickAdd = false }; compose.waitForIdle()
                    add("Medicine or deworming", "treatment"); add("Water test", "water"); add("Weight", "weight", 1); add("Heat seen", "heat", 0); add("Pregnancy check", "preg check", 0)
                    add("Move to another place", "move", 0); add("Money received", "income", 1); add("New house plant", "new plant", 1); add("New shed, pen or pond", "place", 3)
                    on { m.open(Page.Help("", "", "")) }; at("help anything"); tap("Animal or crop"); at("help animals"); compose.onAllNodes(hasText("🐖", substring = true)).onFirst().performScrollTo().performClick(); compose.waitForIdle(); at("help pig"); on { m.back() }
                    on { m.open(Page.Help("animal", ids.s("animal"), "COW-0001 · Lakshmi")) }
                    tools.runOnMainSync { m.helpPhotos = List(2) { HelpPhoto(android.graphics.Bitmap.createBitmap(90, 90, android.graphics.Bitmap.Config.ARGB_8888).apply { eraseColor(0xFF557733.toInt()) }, "") } }
                    compose.waitUntil(5_000) { compose.onAllNodesWithContentDescription(t("Remove")).fetchSemanticsNodes().size == 2 }
                    Thread.sleep(700); at("help"); down("help", 14)
                    assertEquals("the photos stay until the question is sent", 2, m.helpPhotos.size)
                    top(); assertEquals(2, compose.onAllNodesWithContentDescription(t("Remove")).fetchSemanticsNodes().size)
                    top(); row(t("Delete this question")); tap("Delete this question"); at("delete question"); shut()
                    row("White spots on the ear").performClick(); compose.waitForIdle(); at("help unread"); down("help unread", 4); on { m.back() }
                    on { m.openCrops("plots") }; at("land card")
                    on { Ui.sheet = { c -> PlotDialog(m, c) } }; compose.waitUntil(5_000) { compose.onAllNodesWithText(t("Use all of it")).fetchSemanticsNodes().isNotEmpty() }
                    tap("Use all of it"); at("new plot"); down("new plot", 2); shut()
                    on { m.open(Page.Plot(ids.s("plot"))) }; tap("Edit"); at("edit plot"); down("edit plot", 1); shut(); on { m.back() }
                    on { m.open(Page.Animal(ids.s("animal"))) }; tab("Health"); at("health"); tab("Money"); at("money"); on { m.back() }
                    on { m.open(Page.Hive(ids.s("hive"))) }; at("hive"); tap("Split"); at("split hive"); shut(); top(); tap("Edit"); at("edit hive"); down("edit hive", 2); shut(); on { m.back() }
                    on { m.open(Page.Store(ids.s("store"))) }; tap("Edit"); at("edit store"); down("edit store", 2); shut(); on { m.back() }
                    // Every bit of land in plots: the card says so, and a new plot gets the notice instead of the form.
                    engine.replies.getJSONObject("/api/farms/${ids.s("farm")}/land").let { l -> l.put("used_area_m2", l.getDouble("total_area_m2")).put("free_area_m2", 0).put("full", true) }
                    on { m.openTab(Tab.Today) }; on { m.openCrops("plots") }; on { m.refresh() }; compose.waitUntil(10_000) { landFull(m.landInfo) }
                    top(); at("land full")
                    on { Ui.sheet = { c -> PlotDialog(m, c) } }; compose.waitUntil(5_000) { compose.onAllNodesWithText(t("Total land area is exhausted"), substring = true).fetchSemanticsNodes().isNotEmpty() }
                    at("exhausted"); shut()
                    return
                }
                add("New bee box", "new hive"); add("New flock or batch", "new flock", 3); add("A death", "death")
                on { m.openSpecies("chicken") }
                add("New breeding bird", "new breeder")
                on { m.open(Page.Batch(ids.s("batch"))) }
                tab("Notes"); at("notes"); row("Bought from the neighbour."); at("notes list"); top(); row(t("Add a note")); tap("Add a note"); at("new note"); compose.onAllNodes(hasSetTextAction()).onFirst().performTextInput("Two hens limp"); at("new note typed"); shut()
                row("Bought from the neighbour.").performClick(); compose.waitForIdle(); Thread.sleep(300); at("edit note"); shut()
                top(); tab("Family"); at("family"); down("family", 4)
                assertTrue("a relative is marked", compose.onAllNodesWithText("⛔", substring = true).fetchSemanticsNodes().isNotEmpty())
                top(); tap("Set the parents"); at("parents"); down("parents", 2); shut()
                tab("Health"); at("chart"); down("chart", 3)
                top(); tap("Record a vaccination"); at("give"); shut()
                tab("Work log"); at("work log"); down("work log", 1)
                for (q in listOf(Quick.Labour, Quick.Illness, Quick.VetVisit, Quick.Cleaning)) {
                    on { Ui.sheet = { c -> QuickAdd(m, quickContext(m)!!, q, c) } }; compose.waitUntil(10_000) { m.quick != null }; at("log ${q.name}"); down("log ${q.name}", 1); shut()
                }
                tab("Labour"); at("labour log"); tab("All"); at("history")
                row(t("Tap an entry to open it. Hold it to change or delete it.")); compose.onAllNodesWithText("Heat", substring = true).fetchSemanticsNodes()
                val rows = compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsActions.OnLongClick) and hasAnyAncestor(hasTestTag("page")))
                for (i in 1..6) { if (rows.onFirst().run { isDisplayed() && fetchSemanticsNode().boundsInRoot.height > 40f }) break; compose.onRoot().performTouchInput { swipe(Offset(centerX, height * 0.7f), Offset(centerX, height * 0.45f), 300) }; compose.waitForIdle() }
                rows.onFirst().performClick(); compose.waitForIdle(); Thread.sleep(400); at("entry"); assertTrue("the entry says more than its row", compose.onAllNodesWithText(t("Change or delete"), substring = true).fetchSemanticsNodes().isNotEmpty()); shut()
                rows.onFirst().performTouchInput { longClick() }; compose.waitForIdle(); Thread.sleep(400); at("correct")
                tap("Delete this entry"); at("delete entry"); shut(); shut()
                on { m.back() }
                on { m.open(Page.Vaccines("chicken", "batch|" + ids.s("batch"), "CHK-26-B001")) }; at("own vaccines"); down("own vaccines", 2)
                assertTrue("only this flock's kind of vaccines", compose.onAllNodesWithText("🐄", substring = true).fetchSemanticsNodes().isEmpty())
                top(); row("Hatchery vaccine").performTouchInput { longClick() }; compose.waitForIdle(); Thread.sleep(300); at("batch vaccine"); down("batch vaccine", 2); shut()
                assertTrue("no other record's urgent task above it", compose.onAllNodesWithText("Replace the queen", substring = true).fetchSemanticsNodes().isEmpty())
                on { m.back() }
                on { m.open(Page.Vaccines("cow", "animal|" + ids.s("animal"), "COW-26-0001")) }; at("animal schedule"); down("animal schedule", 1)
                top(); row("Vet camp vaccine").performTouchInput { longClick() }; compose.waitForIdle(); Thread.sleep(300); at("animal vaccine"); down("animal vaccine", 2); shut()
                on { m.back() }
                on { m.open(Page.Vaccines()) }; at("vaccines"); 
                val cows = compose.onAllNodes(hasText(t(speciesName("cow")), substring = true) and hasAnyAncestor(hasTestTag("page")) and SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Tab))
                cows.onFirst().performClick(); compose.waitForIdle(); at("vaccines cow")
                assertTrue("the kinds stay in view after one is picked", cows.onFirst().isDisplayed())
                cows.onFirst().performClick(); compose.waitForIdle(); down("vaccines", 1)
                assertTrue("a batch's own vaccine stays out of the farm's list", compose.onAllNodesWithText("Hatchery vaccine", substring = true).fetchSemanticsNodes().isEmpty())
                top(); row(t("Add a vaccine")); tap("Add a vaccine"); at("add vaccine"); down("add vaccine", 2); shut()
                on { m.back() }
                on { m.open(Page.Plant(ids.s("plant"))) }; tab("Work log"); at("plant log"); on { Ui.sheet = { c -> PlantWorkForm(m, "harvest", c) } }; at("plant harvest"); down("plant harvest", 1); shut()
                on { Ui.sheet = { c -> PlantWorkForm(m, "labour", c) } }; at("plant labour"); down("plant labour", 1); shut(); on { m.back() }
                on { m.open(Page.Plot(ids.s("plot"))) }; tab("Crops"); at("plot crops"); down("plot crops", 3)
                top(); row(t("Hold a crop to change or remove it.")); row(t("Add another crop").takeIf { compose.onAllNodesWithText(it, substring = true).fetchSemanticsNodes().isNotEmpty() } ?: t("Add a crop"))
                tap(if (compose.onAllNodesWithText(t("Add another crop"), substring = true).fetchSemanticsNodes().isNotEmpty()) "Add another crop" else "Add a crop")
                compose.onAllNodesWithText(t("Type any crop, tree or plant")).onFirst().performTextInput("teak")
                compose.waitUntil(5_000) { compose.onAllNodesWithText("Tectona", substring = true).fetchSemanticsNodes().isNotEmpty() }
                at("crop search"); compose.onAllNodes(hasSetTextAction()).onFirst().performImeAction(); Thread.sleep(700); at("crop results"); compose.onAllNodesWithText("Tectona", substring = true).onFirst().performClick(); compose.waitForIdle(); Thread.sleep(600)
                compose.waitUntil(5_000) { compose.onAllNodesWithText(t("Rice (paddy)"), substring = true).fetchSemanticsNodes().isNotEmpty() } // the advice
                at("crop chosen"); down("crop chosen", 4); shut()
                on { Ui.quickAdd = true }; tap("Log work"); at("log work"); down("log work", 1)
                tap("Coconut"); assertTrue("coconuts are counted", compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.EditableText)).fetchSemanticsNodes().any { it.config[SemanticsProperties.EditableText].text.equals(t("nuts"), true) }); at("log nuts"); down("log nuts", 2)
                tap("Marigold"); row(t("The AI agent found this weight. Weigh a few of yours and correct it.")); at("log guess"); tap("Teak")
                assertTrue("tonnes need no weight of one", compose.onAllNodesWithText(t("About what one weighs (kg)"), substring = true).fetchSemanticsNodes().isEmpty()); at("log tonnes"); shut(); tools.runOnMainSync { Ui.quickAdd = false }
                top(); tab("Work log"); at("plot log"); row("From the first two rows").performClick(); compose.waitForIdle(); Thread.sleep(400); at("log entry")
                assertTrue("its cost shows with the harvest", compose.onAllNodesWithText("Labour for picking and loading", substring = true).fetchSemanticsNodes().isNotEmpty()); shut()
                tab("Labour"); at("plot labour"); down("plot labour", 1); assertTrue("labour lists only labour", compose.onAllNodesWithText("From the first two rows", substring = true).fetchSemanticsNodes().isEmpty())
                top(); tap("Log work"); row(t("How many people")); at("log labour"); down("log labour", 1); shut()
                tab("Irrigation"); at("plot irrigation"); tab("All"); at("plot all work"); top()
                tab("Money"); row("Labour for picking and loading").performClick(); compose.waitForIdle(); Thread.sleep(400); at("cost entry"); shut()
                top(); tab("Trees"); at("trees"); down("trees", 4)
                on { Ui.parts["tree ages"] = "yielding" }; top(); at("trees yielding")
                assertTrue("the old trees are a group of their own", row("2001").isDisplayed())
                tap("Age and stage"); at("tree age"); shut()
                tap("More planted"); at("more trees"); down("more trees", 2); shut()
                on { Ui.parts.remove("tree ages") }
                on { Ui.quickAdd = true }; tap("Trees died or replaced"); at("trees died"); tap("Another plant"); down("trees died", 3); shut(); tools.runOnMainSync { Ui.quickAdd = false }
                on { m.open(Page.PastTrees()) }; at("past trees"); down("past trees", 2)
                assertTrue("lost trees keep their cause", compose.onAllNodesWithText("Stem borer", substring = true).fetchSemanticsNodes().isNotEmpty())
                on { m.back() }
                on { m.back() }
                on { m.openTab(Tab.Feed) }; on { m.open(Page.FeedItem(m.feedTracks.first().s("id"))) }; tap("Edit"); at("edit feed"); down("edit feed", 1); shut(); down("feed page", 2)
                top(); row(t("Notes") + " ("); tap("Notes"); row("Bought from the neighbour."); at("feed notes")
                on { m.back() }; on { m.open(Page.FeedItem(m.feedTracks.first { it.s("unit") == "bag" }.s("id"))) }; at("bag feed")
                assertTrue("no other record's urgent task above a feed", compose.onAllNodesWithText("Replace the queen", substring = true).fetchSemanticsNodes().isEmpty())
                down("bag feed", 3); top(); tap("Used"); at("feed used")
                say(0, "5")
                assertTrue("says what is left", compose.onAllNodesWithText(t("Leaves %s in store.").format("170 kg"), substring = true).fetchSemanticsNodes().isNotEmpty())
                at("feed used typed"); down("feed used", 3); shut()
                on { m.back() }; on { m.openSpecies("chicken") }
                on { Ui.quickAdd = true }; tap("A death"); tap("Choose a day"); at("calendar")
                return
            }
            compose.waitForIdle(); Thread.sleep(1500); at("today"); down("today", 7)
            press(t("Notifications")); at("bell"); down("bell", 2)
            on { }; tools.sendKeyDownUpSync(android.view.KeyEvent.KEYCODE_BACK)
            compose.waitUntil(5_000) { compose.onAllNodesWithText(t("Mark all read")).fetchSemanticsNodes().isEmpty() } // else it covers every page after it

            on { m.openSpecies("cow") }; at("cows")
            row("Kutti").performTouchInput { longClick() }; compose.waitForIdle(); Thread.sleep(300); at("selecting")
            tools.runOnMainSync { Ui.clearSelection() }; compose.waitForIdle()
            row("Kutti").performTouchInput { swipeLeft() }; compose.waitForIdle(); Thread.sleep(300); at("swiped")
            tools.runOnMainSync { Ui.openRow = null }
            on { m.openSpecies(null) }; at("animals"); down("animals", 1)
            on { Ui.quickAdd = true }; at("quick add"); tools.runOnMainSync { Ui.quickAdd = false }
            on { m.openTab(Tab.Feed) }; at("feed"); down("feed", 3)
            on { m.openFeed("fodder") }; at("fodder"); on { m.openFeed("grow") }; at("grow feed"); on { m.openFeed("feed") }
            for (view in listOf("plots", "plants", "compost")) { on { m.openCrops(view) }; at("crops $view") }
            planningTab()

            // However far a swipe goes, it stays in the main tab.
            for (tab in listOf(Tab.Today, Tab.Feed, Tab.Planning)) for (by in listOf(-1, 1)) {
                on { m.openTab(tab) }
                repeat(if (tab == Tab.Today) 2 else 7) {
                    compose.onAllNodes(androidx.compose.ui.test.isRoot()).onFirst().performTouchInput { swipe(Offset(width * (0.5f - 0.3f * by), height * 0.7f), Offset(width * (0.5f + 0.3f * by), height * 0.7f), 120) }
                    compose.waitForIdle(); tools.runOnMainSync { Ui.openRow = null }
                }
                assertEquals("a swipe left the main tab", tab, m.tab)
            }
            on { m.openTab(Tab.Today) }

            // The pages above the tabs, and every tab inside each of them.
            val feed = m.feedTracks.first().s("id")
            for ((name, page) in listOf("animal" to Page.Animal(ids.s("animal")), "batch" to Page.Batch(ids.s("batch")), "plant" to Page.Plant(ids.s("plant")),
                "plot" to Page.Plot(ids.s("plot")), "hive" to Page.Hive(ids.s("hive")), "store" to Page.Store(ids.s("store")), "feed item" to Page.FeedItem(feed),
                "reminders" to Page.Reminders(), "feed prices" to Page.Feed, "identify" to Page.Identify, "vaccine list" to Page.Vaccines(), "past trees" to Page.PastTrees(), "help list" to Page.Help("crops", "", "Crops"), "disease alerts" to Page.Alerts(AlertPart.Disease),
                "vaccination alerts" to Page.Alerts(AlertPart.Vaccination), "schemes" to Page.Alerts(AlertPart.Schemes), "money" to Page.Money, "all pages" to Page.All, "farm care" to Page.Alerts(AlertPart.Care))) {
                on { m.open(page) }; at(name)
                val tabs = compose.onAllNodes(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Tab) and hasAnyAncestor(hasTestTag("page")))
                for (i in 1 until tabs.fetchSemanticsNodes().size) {
                    if (i >= tabs.fetchSemanticsNodes().size) break
                    runCatching { tabs[i].performScrollTo() }
                    tabs[i].performClick(); at("$name tab $i")
                }
                if (tabs.fetchSemanticsNodes().isNotEmpty()) { runCatching { tabs[0].performScrollTo() }; tabs[0].performClick() }
                down(name, 1)
                on { m.back() }
            }
            on { m.open(Page.Settings) }
            settingsParts.forEach { p -> on { Ui.parts["settings"] = p.id }; at("settings ${p.id}"); down("settings ${p.id}", 4) }
            on { Ui.parts["settings"] = "ai" }
            // The AI card once a key is saved, then a conversation with a reminder in it.
            tools.runOnMainSync { m.aiHasKey = true; m.aiModels = listOf("gpt-6-luna", "gpt-6.3-astra"); m.aiService = AiService.OpenAI; m.aiUsage = 12 to 100; m.aiName = "OpenAI" }
            on { m.back() }; on { m.open(Page.Settings) } // from the top again: row() only looks further down
            row(t("Test connection")).assertIsDisplayed(); at("ai key"); tools.runOnMainSync { m.aiHasKey = false; m.aiService = AiService.Gemini }
            on { m.back() }; on { m.open(Page.Settings) }; row(t("Check and save")).assertIsDisplayed(); at("ai no key")
            on { m.open(Page.Ask) }; at("ask")
            on { m.farmTalk = listOf(JSONObject().put("role", "user").put("text", t("Remind me to clean the shed tomorrow")),
                JSONObject().put("role", "assistant").put("text", t("Reminder added")).put("entry", t("We used 5 kg of feed today")).put("reminders", org.json.JSONArray().put(JSONObject().put("title", "Clean the shed").put("due_on", "2026-12-31").put("due_time", "07:00").put("about", "")))) }
            at("ask answered"); down("ask answered", 3); on { m.farmTalk = emptyList() }
        } catch (e: Throwable) {
            runCatching { at("stopped here") }
            throw AssertionError("On ${s.name}: ${e.message}\nFound so far:\n" + problems.distinct().joinToString("\n"), e)
        } finally { scenario.close() }
    }

    /** Answers the app's reads from saved replies, and every change with an empty object. */
    private class FakeEngine(val replies: JSONObject) : AutoCloseable {
        private val socket = ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))
        val url = "http://127.0.0.1:${socket.localPort}"
        private val farm = replies.getJSONArray("/api/farms").getJSONObject(0).getString("id")

        init { thread(isDaemon = true) { while (true) { val c = try { socket.accept() } catch (e: java.io.IOException) { break }; thread(isDaemon = true) { runCatching { answer(c) } } } } }

        private fun answer(c: java.net.Socket) = c.use {
            val input = it.getInputStream().bufferedReader(Charsets.ISO_8859_1) // one character a byte, as Content-Length counts
            val (method, path) = input.readLine().split(" ")
            var length = 0
            while (true) { val h = input.readLine(); if (h.isNullOrEmpty()) break; if (h.startsWith("content-length:", true)) length = h.substringAfter(":").trim().toInt() }
            repeat(length) { input.read() }
            val found = replies.opt(path) ?: replies.opt(path.substringBefore("?"))
            val body = (if (method != "GET" && listOf("/say", "/check", "/farm-plans/land", "/farm-plans/photo", "/breeding/plan").none { path.endsWith(it) }) "{}" else found?.toString() ?: """{"error":"not in the made-up farm"}""").toByteArray()
            it.getOutputStream().apply {
                write("HTTP/1.1 ${if (method != "GET" || found != null) "200 OK" else "404 Not Found"}\r\nContent-Type: application/json\r\nContent-Length: ${body.size}\r\nConnection: close\r\n\r\n".toByteArray())
                write(body); flush()
            }
        }

        override fun close() = socket.close()
    }
}
