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
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.isDisplayed
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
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

    private data class Shape(val name: String, val wide: Int, val high: Int, val text: Float = 1f, val mode: String = "dark", val lang: String = "en", val look: String = "silver")

    @Test(timeout = 170_000) fun smallPhone() = fits(Shape("small", 320, 568))
    @Test(timeout = 170_000) fun narrowPhone() = fits(Shape("narrow", 360, 800, mode = "light"))
    @Test(timeout = 170_000) fun largePhone() = fits(Shape("large", 430, 932))
    @Test(timeout = 170_000) fun bigText() = fits(Shape("big-text", 360, 800, 1.3f))
    @Test(timeout = 170_000) fun hugeTextOnASmallPhone() = fits(Shape("huge-text", 320, 640, 2f, mode = "light"))
    @Test(timeout = 170_000) fun sideways() = fits(Shape("sideways", 800, 360))
    @Test(timeout = 170_000) fun tablet() = fits(Shape("tablet", 800, 1280, mode = "light"))
    @Test(timeout = 170_000) fun tamil() = fits(Shape("tamil", 360, 800, lang = "ta"))
    @Test(timeout = 170_000) fun hindi() = fits(Shape("hindi", 360, 800, mode = "light", lang = "hi"))
    @Test(timeout = 170_000) fun farmScene() = fits(Shape("farm", 360, 800, look = "farm"))

    private fun shell(command: String) =
        ParcelFileDescriptor.AutoCloseInputStream(tools.uiAutomation.executeShellCommand(command)).use { it.readBytes().decodeToString().trim() }

    private fun SemanticsNode.buttonAbove(): Boolean = generateSequence(this) { it.parent }.any {
        it.config.getOrNull(SemanticsActions.OnClick) != null && it.config.getOrNull(SemanticsProperties.Role) in listOf(Role.Button, Role.Tab)
    }

    /** Every button, tab, chip and amount now showing, checked against the rules above. */
    private fun check(place: String) {
        compose.waitForIdle()
        for (node in compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.Text), useUnmergedTree = true).fetchSemanticsNodes()) {
            val words = node.config[SemanticsProperties.Text].joinToString { it.text }
            if (!node.buttonAbove() && !Regex("[+−-]?₹[\\d,.]+").matches(words)) continue
            val root = generateSequence(node) { it.parent }.last().size.width
            if (node.size.width < 8 && words.isNotBlank()) { problems += "$place: \"$words\" is squeezed out"; continue }
            if (node.boundsInRoot.isEmpty) continue // the tab beside this one, waiting for a swipe
            val laid = mutableListOf<TextLayoutResult>()
            tools.runOnMainSync { node.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid) }
            val text = laid.firstOrNull() ?: continue
            if (text.lineCount > 1) problems += "$place: \"$words\" takes ${text.lineCount} lines"
            else if (text.isLineEllipsized(0) || text.multiParagraph.intrinsics.maxIntrinsicWidth > node.size.width + 2) problems += "$place: \"$words\" is cut off"
            if (generateSequence(node) { it.parent }.any { it.config.getOrNull(SemanticsProperties.TestTag) == "species" }) continue // that row is meant to scroll sideways
            if (node.positionInRoot.x < -1 || node.positionInRoot.x + node.size.width > root + 1) problems += "$place: \"$words\" runs off the side"
        }
        if (pictures) tools.uiAutomation.takeScreenshot()?.let { b ->
            val dir = File(context.getExternalFilesDir(null), "fit-pictures").apply { mkdirs() }
            File(dir, place.replace(' ', '_') + ".png").outputStream().use { b.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it) }
        }
    }

    private fun fits(s: Shape) {
        assumeTrue("emulator only", Build.HARDWARE in listOf("ranchu", "goldfish"))
        val farm = JSONObject(tools.context.assets.open("farm.json").use { it.readBytes().decodeToString() })
        val engine = FakeEngine(farm.getJSONObject("replies"))
        try {
            shell("wm size ${s.wide * 2}x${s.high * 2}"); shell("wm density 320"); shell("settings put system font_scale ${s.text}")
            Thread.sleep(1200)
            walk(s, engine, farm.getJSONObject("ids"))
        } finally {
            shell("wm size reset"); shell("wm density reset"); shell("settings put system font_scale 1.0")
            engine.close()
            tools.runOnMainSync { L.lang = "en"; Look.style = "silver"; Look.mode = "system"; Privacy.hidden = false; Ui.clearSelection(); Notices.clear() }
        }
        assertTrue(problems.distinct().joinToString("\n", prefix = "\n"), problems.isEmpty())
    }

    private fun walk(s: Shape, engine: FakeEngine, ids: JSONObject) {
        lateinit var m: AppModel
        tools.runOnMainSync { m = AppModel(context.applicationContext as Application) }
        compose.waitUntil(20_000) { m.phase != Phase.Starting } // its real engine is not built for the emulator
        val farm = engine.replies.getJSONArray("/api/farms").getJSONObject(0)
        tools.runOnMainSync {
            L.lang = s.lang; Look.style = s.look; Look.mode = s.mode; Privacy.hidden = false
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
            val at = nodes.indices.filter { here[it].isDisplayed() }.maxByOrNull { nodes[it].size.width } ?: return
            val range = nodes[at].config[SemanticsProperties.VerticalScrollAxisRange]
            if (range.value() >= range.maxValue()) return
            here[at].performTouchInput { swipe(Offset(centerX, height * 0.8f), Offset(centerX, height * 0.15f), 250) }
            at("$page ${i + 2}") }
        }
        /** The row with [text], after scrolling its list until all of it shows. */
        fun row(text: String): androidx.compose.ui.test.SemanticsNodeInteraction {
            val found = compose.onAllNodesWithText(text, substring = true)
            repeat(12) {
                val n = found.fetchSemanticsNodes().firstOrNull()
                if (n != null && n.boundsInRoot.height >= n.size.height && found.onFirst().isDisplayed()) return found.onFirst()
                val lists = compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange))
                val sizes = lists.fetchSemanticsNodes()
                val at = sizes.indices.filter { i -> lists[i].isDisplayed() }.maxBy { i -> sizes[i].size.width }
                lists[at].performTouchInput { swipe(Offset(centerX, height * 0.7f), Offset(centerX, height * 0.4f), 300) }
                compose.waitForIdle()
            }
            return found.onFirst()
        }
        try {
            scenario.onActivity { it.setContent { FarmTheme { MainScreen(m) } } }
            compose.waitUntil(15_000) { m.dashboard != null && !m.busy }
            compose.waitForIdle(); Thread.sleep(1500); at("today"); down("today", 3)
            press(t("Notifications")); at("bell")
            on { }; tools.sendKeyDownUpSync(android.view.KeyEvent.KEYCODE_BACK); compose.waitForIdle()
            press(t("Hide amounts")); at("amounts hidden")
            assertEquals("the eye hides every amount", 0, compose.onAllNodesWithText("₹", substring = true).fetchSemanticsNodes().size)
            press(t("Show amounts"))

            on { m.openSpecies("cow") }; at("cows")
            row("Kutti").performTouchInput { longClick() }; compose.waitForIdle(); Thread.sleep(300); at("selecting")
            tools.runOnMainSync { Ui.clearSelection() }; compose.waitForIdle()
            row("Kutti").performTouchInput { swipeLeft() }; compose.waitForIdle(); Thread.sleep(300); at("swiped")
            tools.runOnMainSync { Ui.openRow = null }
            on { m.openSpecies(null) }; at("animals"); down("animals", 1)
            on { Ui.quickAdd = true }; at("quick add"); tools.runOnMainSync { Ui.quickAdd = false }
            on { m.openTab(Tab.Feed) }; at("feed"); down("feed", 3)
            on { m.openTab(Tab.Plants) }; at("plants")
            for (view in listOf("plots", "compost", "fodder")) { on { m.openCrops(view) }; at("crops $view") }

            // The pages above the tabs, and every tab inside each of them.
            val feed = m.feedTracks.first().s("id")
            for ((name, page) in listOf("animal" to Page.Animal(ids.s("animal")), "batch" to Page.Batch(ids.s("batch")), "plant" to Page.Plant(ids.s("plant")),
                "plot" to Page.Plot(ids.s("plot")), "hive" to Page.Hive(ids.s("hive")), "store" to Page.Store(ids.s("store")), "feed item" to Page.FeedItem(feed),
                "reminders" to Page.Reminders, "feed prices" to Page.Feed, "identify" to Page.Identify)) {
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
            on { m.open(Page.Settings) }; at("settings"); down("settings", 8)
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
            val input = it.getInputStream().bufferedReader()
            val (method, path) = input.readLine().split(" ")
            var length = 0
            while (true) { val h = input.readLine(); if (h.isNullOrEmpty()) break; if (h.startsWith("content-length:", true)) length = h.substringAfter(":").trim().toInt() }
            repeat(length) { input.read() }
            val found = replies.opt(path) ?: replies.opt(path.substringBefore("?"))
            val body = (if (method != "GET") "{}" else found?.toString() ?: """{"error":"not in the made-up farm"}""").toByteArray()
            it.getOutputStream().apply {
                write("HTTP/1.1 ${if (method != "GET" || found != null) "200 OK" else "404 Not Found"}\r\nContent-Type: application/json\r\nContent-Length: ${body.size}\r\nConnection: close\r\n\r\n".toByteArray())
                write(body); flush()
            }
        }

        override fun close() = socket.close()
    }
}
