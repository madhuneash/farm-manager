package app.farmshop

import android.graphics.Bitmap
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.text.TextLayoutResult
import androidx.lifecycle.ViewModelProvider
import androidx.test.core.app.ActivityScenario
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Shops in a real, made-up shop on every shape of screen: finds things, buys them, follows the order. On each page no
 * button, tab or amount may wrap, be cut or run off the side. It needs a test shop running on the computer and a customer in it:
 * `-e shop http://10.0.2.2:18090 -e email buyer@example.com -e password ...`; without them it is skipped. It resizes the
 * display, so it runs only on an emulator. `-e pictures true` keeps a picture of every page.
 */
@RunWith(AndroidJUnit4::class)
class ShopWalkTest {
    @get:Rule val compose = createEmptyComposeRule()
    private val tools = InstrumentationRegistry.getInstrumentation()
    private val args = InstrumentationRegistry.getArguments()
    private val context = tools.targetContext
    private val problems = mutableListOf<String>()
    private lateinit var m: ShopModel
    private var name = ""

    @Test(timeout = 300_000) fun narrow() = walk("narrow", 360, 800)
    @Test(timeout = 300_000) fun small() = walk("small", 320, 568, night = true)
    @Test(timeout = 300_000) fun hugeText() = walk("huge", 320, 640, 2f)
    @Test(timeout = 300_000) fun bigText() = walk("big", 360, 800, 1.3f, night = true)
    @Test(timeout = 300_000) fun sideways() = walk("sideways", 800, 360)
    @Test(timeout = 300_000) fun tablet() = walk("tablet", 800, 1280)

    /** Items that ran out of time stand in the way of checkout. The computer ends the holds when it sees the log line. */
    @Test(timeout = 200_000) fun ranOutOfTime() = on("late", 360, 800) {
        val p = m.products!!.filter { it.optInt("available") > 3 && it.str("category") == "honey" }[0]
        ui { m.add(p, 2) }; ui { m.tab(Page.Cart) }
        see("Held for you")
        Log.i("SHOPTEST", "END-HOLDS")
        see("Expired — reservation released"); at("cart")
        tap("Checkout"); see("Some items ran out of time"); at("popup")
        tap("Re-add to cart")
        wait { !m.late }; ui { if (m.page == Page.Checkout) m.back() }
        see("Held for you"); assertEquals(2, m.count)
        tap("Remove"); see("Your cart is empty")
    }

    private fun walk(name: String, wide: Int, high: Int, text: Float = 1f, night: Boolean = false) = on(name, wide, high, text, night) {
        at("home"); boxes(); down("home", 2); boxes()
        repeat(5) { if (seen.size < 2) { down("home further", 1); boxes() } } // one box can fill the screen when the text is huge
        assertTrue("there are products to compare", seen.size > 1)
        // Something to be handed over by weight, something plain; and something sold out, if there is any.
        val some = m.products!!.filter { it.optInt("available") > 0 }
        val plain = some.filter { it.str("category") in listOf("eggs", "dairy") }.maxBy { it.optInt("available") }; val live = some.first { it.optLong("rate") > 0 && it.optLong("deposit") == 0L }
        ui { m.go(Page.Product(plain.str("slug"))) }; see(plain.str("title")); at("product"); down("product", 3)
        m.products!!.firstOrNull { it.optInt("available") == 0 && !it.optBoolean("reserved") }?.let { ui { m.go(Page.Product(it.str("slug"))) }; see("back"); at("sold out"); ui { m.back() } }
        ui { m.back(); m.go(Page.Product(live.str("slug"))) }; see(live.str("title")); at("by weight")
        tap("Add to cart"); wait { m.count == 1 }
        ui { m.add(plain, 2) }; wait { m.count == 3 }
        ui { m.tab(Page.Cart) }; see("Held for you"); at("cart"); down("cart", 3)
        ui { m.tab(Page.Account) }; at("account signed out"); down("account", 3)
        ui { m.tab(Page.Orders) }; see("Sign in to see your orders"); at("orders signed out")
        // What a guest put in the cart comes along when they sign in.
        ui { m.signIn = {} }; see("Forgot password"); at("sign in"); tap("Create an account"); at("join"); tap("I have an account")
        type("Email", args.getString("email")!!); type("Password", args.getString("password")!!); tap("Sign in", last = true)
        wait { m.me != null && m.count == 3 }
        ui { m.tab(Page.Cart); m.checkout() }; wait { m.page == Page.Checkout }; see("Full name"); Thread.sleep(500)
        type("Full name", "Sample Buyer"); type("Mobile number", "9000000002"); shut(); at("details")
        type("House number and street", "1 Sample Road"); type("Town or city", "Exampleville"); type("PIN code", "600001"); shut(); at("address")
        row("My billing address is the same").performClick(); row("Billing address"); at("two addresses"); row("My billing address is the same").performClick()
        row("I'll collect it from the farm").performClick(); compose.waitForIdle()
        if (has("Pickup or farm visit")) { row("Pickup or farm visit").performClick(); compose.waitForIdle(); Thread.sleep(300); at("times"); compose.onAllNodes(hasText("–", substring = true) and hasClickAction()).onFirst().performClick(); compose.waitForIdle() }
        row("Animals and birds:").performClick(); down("details", 7)
        tap("Continue to payment"); wait { m.paying != null }; see("To pay now"); at("payment")
        tap("Make the test payment fail"); see("still held"); at("payment failed")
        tap("Pay ₹"); wait { m.page is Page.Order }; see("Payment confirmed"); at("order"); down("order", 7)
        assertEquals("the cart is empty after paying", 0, m.items.size)
        tap("See where these came from"); see("· order "); at("came from"); ui { m.back() }
        ui { m.back() }; see("Order "); at("orders")
        ui { m.tab(Page.Account) }; see("Sign out"); at("account")
        // The saved addresses can be changed, and both ways of removing things ask first.
        see("Saved details"); down("saved details", 5)
        tap("Change"); see("Your details"); at("change details"); row("My billing address is the same").performClick(); row("Billing address"); at("change billing"); ui { m.back() }
        ui { m.go(Page.About) }; type("PIN code", "600001"); shut(); tap("Check"); at("about")
        ui { m.tab(Page.Ask) }; see("Hello!"); at("ask"); tap("Where is my order?"); wait { m.chat.size == 2 && !m.asking }; at("answer"); assertTrue(m.chat[1].text.isNotEmpty())
        ui { m.tab(Page.Account) }; tap("Sign out"); wait { m.me == null }; assertEquals("nothing said stays behind", 0, m.chat.size)
    }

    /** Every product's box is the same size, and the ones side by side start at the same height. */
    private val seen = mutableMapOf<Int, androidx.compose.ui.unit.IntSize>()
    private fun boxes() {
        val all = compose.onAllNodesWithTag("product").fetchSemanticsNodes()
        all.filter { it.layoutInfo.isPlaced }.forEach { seen[it.id] = it.size } // one made ready ahead has no size yet
        if (seen.values.distinct().size > 1) problems += "$name: boxes of different sizes ${seen.values.distinct()}"
        // Only what is on the screen: the grid also keeps boxes ready that it has not put anywhere yet.
        val on = all.filter { it.layoutInfo.isPlaced }.map { it.positionInRoot.x.toInt() to it.positionInRoot.y.toInt() }
        val high = all.maxOfOrNull { it.size.height } ?: 0
        if (on.any { a -> on.any { b -> a.first != b.first && a.second != b.second && kotlin.math.abs(a.second - b.second) < high } })
            problems += "$name: boxes side by side are not level, on screen $on, all ${all.map { it.positionInRoot }}"
    }

    private fun shell(c: String) = ParcelFileDescriptor.AutoCloseInputStream(tools.uiAutomation.executeShellCommand(c)).use { it.readBytes().decodeToString() }

    private fun on(name: String, wide: Int, high: Int, text: Float = 1f, night: Boolean = false, what: () -> Unit) {
        assumeTrue("emulator only", Build.HARDWARE in listOf("ranchu", "goldfish"))
        assumeTrue("needs a test shop", args.getString("shop") != null)
        this.name = name
        assertEquals("₹1,25,000", money(12500000, "INR")) // the computer's Java cannot group lakhs, so it is checked here
        context.getSharedPreferences("shop", 0).edit().clear().putString("address", args.getString("shop")).commit()
        try {
            shell("wm size ${wide * 2}x${high * 2}"); shell("wm density 320"); shell("settings put system font_scale $text"); shell("cmd uimode night ${if (night) "yes" else "no"}")
            Thread.sleep(1200)
            ActivityScenario.launch(MainActivity::class.java).use { a ->
                a.onActivity { m = ViewModelProvider(it)[ShopModel::class.java] }
                wait { m.shop != null || m.trouble != null }
                assertTrue("the shop opens: ${m.trouble?.message}", m.shop != null)
                compose.waitForIdle(); what()
            }
        } catch (e: Throwable) { runCatching { at("FAILED") }; throw AssertionError((problems.distinct() + e.toString()).joinToString("\n"), e) }
        finally { shell("wm size reset"); shell("wm density reset"); shell("settings put system font_scale 1.0"); shell("cmd uimode night no") }
        assertTrue(problems.distinct().joinToString("\n", "\n"), problems.isEmpty())
    }

    private fun wait(ok: () -> Boolean) { compose.waitUntil(20_000) { ok() }; compose.waitForIdle() }
    private fun ui(what: () -> Unit) { tools.runOnMainSync(what); wait { !m.busy } }
    private fun words(w: String) = hasText(w, substring = true) or hasContentDescription(w, substring = true)
    private fun has(w: String): Boolean = compose.onAllNodes(words(w)).fetchSemanticsNodes().isNotEmpty()
    private fun see(w: String) = compose.waitUntil("\"$w\" shows", 60_000) { has(w) }.also { compose.waitForIdle(); Thread.sleep(300) }
    private fun shut() { tools.runOnMainSync { android.view.inspector.WindowInspector.getGlobalWindowViews().forEach { it.windowInsetsController?.hide(android.view.WindowInsets.Type.ime()) } }; compose.waitForIdle(); Thread.sleep(500) }
    private fun row(w: String): SemanticsNodeInteraction { val n = compose.onAllNodes(words(w)).onFirst(); runCatching { n.performScrollTo() }; compose.waitForIdle(); return n }
    private fun type(label: String, value: String) { val n = compose.onAllNodes(hasSetTextAction() and hasText(label, substring = true)).onFirst(); runCatching { n.performScrollTo() }; n.performTextReplacement(value); compose.waitForIdle() }
    private fun tap(w: String, last: Boolean = false) {
        see(w)
        val all = compose.onAllNodes(words(w) and hasClickAction()); val n = if (last) all.onLast() else all.onFirst()
        runCatching { n.performScrollTo() }; n.performClick(); compose.waitForIdle(); Thread.sleep(400); wait { !m.busy }
    }
    private fun down(page: String, times: Int) { for (i in 0 until times) {
        val here = compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsProperties.VerticalScrollAxisRange))
        val at = here.fetchSemanticsNodes().indices.filter { here[it].isDisplayed() }.maxByOrNull { here.fetchSemanticsNodes()[it].size.width } ?: return
        val r = here.fetchSemanticsNodes()[at].config[SemanticsProperties.VerticalScrollAxisRange]
        if (r.value() >= r.maxValue()) return
        here[at].performTouchInput { swipe(Offset(centerX, height * 0.55f), Offset(centerX, height * 0.05f), 250) }
        at("$page ${i + 2}")
    } }

    private fun SemanticsNode.button() = generateSequence(this) { it.parent }.any { it.config.getOrNull(SemanticsActions.OnClick) != null && it.config.getOrNull(SemanticsProperties.Role) in listOf(Role.Button, Role.Tab) }

    private fun at(page: String) {
        compose.waitForIdle(); Thread.sleep(250)
        for (node in compose.onAllNodes(SemanticsMatcher.keyIsDefined(SemanticsActions.GetTextLayoutResult), useUnmergedTree = true).fetchSemanticsNodes()) {
            val laid = mutableListOf<TextLayoutResult>()
            tools.runOnMainSync { node.config.getOrNull(SemanticsActions.GetTextLayoutResult)?.action?.invoke(laid) }
            val t = laid.firstOrNull() ?: continue; val w = t.layoutInput.text.text
            if (!node.layoutInfo.isPlaced || node.boundsInRoot.isEmpty || !node.button() && !Regex("[+−-]?₹[\\d,.]+").matches(w)) continue
            val root = generateSequence(node) { it.parent }.last().size.width
            if (t.lineCount > 1) problems += "$name $page: \"$w\" takes ${t.lineCount} lines"
            else if (t.isLineEllipsized(0) || t.multiParagraph.intrinsics.maxIntrinsicWidth > node.size.width + 2) problems += "$name $page: \"$w\" is cut off"
            val slides = generateSequence(node) { it.parent }.any { it.config.getOrNull(SemanticsProperties.HorizontalScrollAxisRange) != null }
            if (!slides && (node.positionInRoot.x < -1 || node.positionInRoot.x + node.size.width > root + 1)) problems += "$name $page: \"$w\" runs off the side"
        }
        if (args.getString("pictures") == "true") tools.uiAutomation.takeScreenshot()?.let { b -> File(File(context.getExternalFilesDir(null), "pictures").apply { mkdirs() }, "$name $page.png".replace(' ', '_')).outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 90, it) } }
    }
}
