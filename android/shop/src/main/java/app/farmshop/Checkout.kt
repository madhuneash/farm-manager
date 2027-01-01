package app.farmshop

import android.annotation.SuppressLint
import android.content.Intent
import android.net.Uri
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.mapSaver
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import org.json.JSONObject

private val ADDRESS = listOf("name", "phone", "line1", "line2", "city", "region", "postcode")
private val Boxes = mapSaver<androidx.compose.runtime.snapshots.SnapshotStateMap<String, String>>({ it.toMap() }, { m -> mutableStateMapOf<String, String>().apply { m.forEach { (k, v) -> put(k, v as String) } } })

@Composable
private fun rememberAddress(from: JSONObject?) = rememberSaveable(saver = Boxes) { mutableStateMapOf<String, String>().apply { ADDRESS.forEach { put(it, from?.str(it).orEmpty()) } } }

/** Who it is for, where it goes and when; then on to paying. */
@Composable
fun CheckoutScreen(m: ShopModel, shop: Shop) = Fetched("delivery", { m.api!!.get("/delivery").objects("slots") }) { slots ->
    val me = m.me ?: return@Fetched
    if (m.items.isEmpty()) return@Fetched Empty("🧺", "Your cart is empty", "See what's fresh") { m.home() }
    var name by rememberSaveable { mutableStateOf(me.str("name")) }
    var email by rememberSaveable { mutableStateOf(me.str("email")) }
    var phone by rememberSaveable { mutableStateOf(me.str("phone")) }
    var note by rememberSaveable { mutableStateOf("") }
    var mode by rememberSaveable { mutableStateOf("delivery") }
    // One address is enough for most people. "ship": it goes somewhere else; "bill": the invoice does.
    val saved = me.optJSONObject("address"); val billing = me.optJSONObject("billing")
    var other by rememberSaveable { mutableStateOf(if (billing == null) "" else if (saved?.str("name").isNullOrEmpty()) "bill" else "ship") }
    val first = rememberAddress(if (other == "ship") billing else saved)
    val second = rememberAddress(if (other == "ship") saved else billing)
    var slot by rememberSaveable { mutableStateOf("") }
    var terms by rememberSaveable { mutableStateOf(false) }
    var fishTerms by rememberSaveable { mutableStateOf(false) }
    var delivers by remember { mutableStateOf<JSONObject?>(null) }
    var wrong by remember { mutableStateOf("") }
    val products = m.items.map { it.getJSONObject("product") }
    val fish = products.any { it.str("category") == "ornamental" }; val live = products.any { shop.isLive(it) && it.str("category") != "ornamental" }
    val offered = times(slots, mode, products.map { it.str("preorder_on") }.max())
    val arranged = slots.none { it.str("mode") == mode }
    val away = mode == "delivery" && other.isNotEmpty()
    val pin = (if (mode == "delivery" && other == "ship") second else first)["postcode"].orEmpty()
    LaunchedEffect(pin, mode) {
        delivers = null
        if (mode != "delivery" || wrongAddress(mapOf("line1" to "x", "city" to "x", "postcode" to pin), shop.inIndia).isNotEmpty()) return@LaunchedEffect
        kotlinx.coroutines.delay(400)
        delivers = try { m.api!!.get("/delivery?postcode=" + enc(pin)).optJSONObject("delivers") } catch (_: Problem) { null }
    }
    val cannot = delivers?.let { d -> products.filter { !d.optBoolean(it.str("category")) }.map { it.str("title") } }.orEmpty()

    fun send() {
        wrong = when {
            name.isBlank() -> "Enter your full name"
            !email.contains('@') -> "Enter a valid email address"
            phone.count { it.isDigit() } < 7 -> "Enter a phone number we can call"
            else -> wrongAddress(first, shop.inIndia).ifEmpty {
                if (!away) "" else if (second["name"].isNullOrBlank()) "Enter the name for the second address" else wrongAddress(second, shop.inIndia)
            }.ifEmpty {
                when {
                    mode == "delivery" && cannot.isNotEmpty() -> "We can't deliver ${cannot.joinToString()} there. Choose pickup, or take it out of the cart."
                    !arranged && slot.isEmpty() -> "Choose a day and time"
                    fish && !fishTerms -> "Please accept the live fish terms"
                    live && !terms -> "Please accept the live animal terms"
                    else -> ""
                }
            }
        }
        if (wrong.isNotEmpty()) return
        fun box(a: Map<String, String>, who: Boolean) = JSONObject().apply { ADDRESS.filter { who || it != "name" && it != "phone" }.forEach { put(it, a[it].orEmpty().trim()) } }
        val body = JSONObject().put("name", name.trim()).put("email", email.trim()).put("phone", phone.trim())
            .put("address", if (away && other == "ship") box(second, true) else box(first, false))
            .put("billing", if (!away) JSONObject.NULL else if (other == "ship") box(first, false) else box(second, true).put("phone", ""))
            .put("mode", mode).put("slot_id", slot.substringBefore('|')).put("slot_on", slot.substringAfter('|', "")).put("note", note.trim()).put("accept_live", fish || live)
        m.act {
            try {
                val r = m.api!!.send("POST", "/checkout", body)
                m.loadMe(); m.paying = r
            } catch (e: Problem) { if (e.code == "expired") { m.loadCart(); m.late = true; m.back() } else wrong = e.message!! }
        }
    }

    Scroll {
        Card {
            Heading("You")
            Field("Full name", name, { name = it; wrong = "" }, fill = ContentType.PersonFullName)
            Field("Email", email, { email = it; wrong = "" }, type = KeyboardType.Email, fill = ContentType.EmailAddress)
            Field("Mobile number", phone, { phone = it; wrong = "" }, type = KeyboardType.Phone, fill = ContentType.PhoneNumber)
        }
        Card {
            Heading("How you get it")
            for ((k, words) in listOf("delivery" to "Have it delivered", "pickup" to "I'll collect it from the farm"))
                Row(Modifier.fillMaxWidth().selectable(mode == k, role = Role.RadioButton) { mode = k; slot = ""; wrong = "" }.heightIn(min = 48.dp), verticalAlignment = Alignment.CenterVertically) { RadioButton(mode == k, null, Modifier.padding(12.dp)); Text(words) }
            if (arranged) Small("We'll contact you to arrange the ${if (mode == "pickup") "pickup or farm visit" else "delivery"}.")
            else if (offered.isEmpty()) Text("No times are free in the next two months. Please call us.", color = Bad)
            else Pick(if (mode == "pickup") "Pickup or farm visit" else "Delivery time", offered.map { (k, words) -> "${k.first}|${k.second}" to words }, slot) { slot = it; wrong = "" }
        }
        Card {
            Heading(if (mode == "pickup") "Your address, for the invoice" else if (other == "ship") "Billing address" else if (other == "bill") "Delivery address" else "Address")
            AddressBoxes(first, shop.inIndia, !away) { wrong = "" }
            if (mode == "delivery") {
                Tick(other != "ship", { other = if (it) "" else "ship" }) { Text("Deliver to this address") }
                Tick(other != "bill", { other = if (it) "" else "bill" }) { Text("My billing address is the same") }
            }
        }
        if (away) Card {
            Heading(if (other == "ship") "Deliver to" else "Billing address")
            Field("Full name", second["name"].orEmpty(), { second["name"] = it; wrong = "" })
            if (other == "ship") Field("Their mobile number (optional)", second["phone"].orEmpty(), { second["phone"] = it }, type = KeyboardType.Phone)
            AddressBoxes(second, shop.inIndia, true) { wrong = "" }
        }
        if (mode == "delivery" && delivers != null) { if (cannot.isEmpty()) Text("✓ We deliver there.", color = Good) else Text("We can't deliver ${cannot.joinToString()} there. Choose pickup, or take ${if (cannot.size > 1) "them" else "it"} out of the cart.", color = Bad) }
        Field("Note for the farm (optional)", note, { note = it.take(300) }, last = true, lines = 3)
        if (fish) Tick(fishTerms, { fishTerms = it; wrong = "" }) { Text("Live fish: " + shop.o.str("live_fish_policy"), Modifier.padding(vertical = 8.dp), style = MaterialTheme.typography.bodyMedium) }
        if (live) Tick(terms, { terms = it; wrong = "" }) { Text("Animals and birds: " + shop.o.str("live_animal_policy"), Modifier.padding(vertical = 8.dp), style = MaterialTheme.typography.bodyMedium) }
        if (wrong.isNotEmpty()) Text(wrong, color = Bad, style = MaterialTheme.typography.titleSmall)
        PopButton("Continue to payment", Modifier.fillMaxWidth(), !m.busy) { send() }
    }
}

/** The saved delivery and billing addresses, changed without placing an order. */
@Composable
fun DetailsForm(m: ShopModel, shop: Shop, me: JSONObject, done: () -> Unit) {
    var name by rememberSaveable { mutableStateOf(me.str("name")) }; var phone by rememberSaveable { mutableStateOf(me.str("phone")) }
    val to = rememberAddress(me.optJSONObject("address")); val bill = rememberAddress(me.optJSONObject("billing"))
    var same by rememberSaveable { mutableStateOf(me.optJSONObject("billing") == null) }; var wrong by remember { mutableStateOf("") }
    Field("Full name", name, { name = it; wrong = "" }, fill = ContentType.PersonFullName)
    Field("Mobile number", phone, { phone = it; wrong = "" }, type = KeyboardType.Phone, fill = ContentType.PhoneNumber)
    Heading("Delivery address")
    AddressBoxes(to, shop.inIndia, false) { wrong = "" }
    Field("Who receives it, if not you", to["name"].orEmpty(), { to["name"] = it; wrong = "" })
    Field("Their mobile number (optional)", to["phone"].orEmpty(), { to["phone"] = it; wrong = "" }, type = KeyboardType.Phone, last = same)
    Tick(same, { same = it; wrong = "" }) { Text("My billing address is the same") }
    if (!same) {
        Heading("Billing address")
        Field("Name on the bill", bill["name"].orEmpty(), { bill["name"] = it; wrong = "" })
        AddressBoxes(bill, shop.inIndia, true) { wrong = "" }
    }
    if (wrong.isNotEmpty()) Text(wrong, color = Bad, style = MaterialTheme.typography.titleSmall)
    PopButton("Save", Modifier.fillMaxWidth(), !m.busy) {
        wrong = when {
            name.isBlank() -> "Enter your full name"
            phone.count { it.isDigit() } < 7 -> "Enter a phone number we can call"
            else -> wrongAddress(to, shop.inIndia).ifEmpty { if (same) "" else wrongAddress(bill, shop.inIndia) }
        }
        fun box(a: Map<String, String>) = JSONObject().apply { ADDRESS.forEach { put(it, a[it].orEmpty().trim()) } }
        if (wrong.isEmpty()) m.act {
            try { m.saveDetails(JSONObject().put("name", name.trim()).put("phone", phone.trim()).put("address", box(to)).put("billing", if (same) JSONObject.NULL else box(bill).put("phone", ""))); done() }
            catch (e: Problem) { wrong = e.message!! }
        }
    }
}

@Composable
private fun AddressBoxes(a: MutableMap<String, String>, inIndia: Boolean, last: Boolean, changed: () -> Unit) {
    @Composable fun box(key: String, label: String, type: KeyboardType = KeyboardType.Text, fill: ContentType? = null, end: Boolean = false) = Field(label, a[key].orEmpty(), { a[key] = it; changed() }, type = type, fill = fill, last = end)
    box("line1", "House number and street", fill = ContentType.AddressStreet)
    box("line2", "Area or landmark (optional)")
    box("city", "Town or city", fill = ContentType.AddressLocality)
    box("region", "State", fill = ContentType.AddressRegion)
    box("postcode", if (inIndia) "PIN code" else "Postcode", if (inIndia) KeyboardType.Number else KeyboardType.Text, ContentType.PostalCode, last)
}

/** A drop-down of set answers. */
@Composable
fun Pick(label: String, options: List<Pair<String, String>>, chosen: String, onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    ExposedDropdownMenuBox(open, { open = it }) {
        OutlinedTextField(options.firstOrNull { it.first == chosen }?.second.orEmpty(), {}, Modifier.fillMaxWidth().menuAnchor(ExposedDropdownMenuAnchorType.PrimaryNotEditable), readOnly = true, singleLine = true, label = { Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis) }, shape = MaterialTheme.shapes.medium, trailingIcon = { ExposedDropdownMenuDefaults.TrailingIcon(open) })
        ExposedDropdownMenu(open, { open = false }) { options.forEach { (k, words) -> DropdownMenuItem({ Text(words) }, { onPick(k); open = false }) } }
    }
}

// ---------- Paying ----------

@Composable
fun PaySheet(m: ShopModel, shop: Shop, r: JSONObject) {
    val order = r.getJSONObject("order"); val page = r.getJSONObject("payment"); val test = page.str("provider") == "sandbox"
    val total = order.optLong("total_minor"); val due = order.optLong("due_now_minor")
    var wrong by remember { mutableStateOf("") }
    var window by remember { mutableStateOf(false) }
    fun finish(body: JSONObject) = m.act { try { if (!m.paid(order, body)) wrong = "The payment didn't go through. Your items are still held, so you can try again." } catch (e: Problem) { wrong = e.message!! } }
    Sheet("Payment", onClose = { if (!m.busy) m.paying = null }) {
        Card {
            order.objects("items").forEach { i -> Line("${i.optInt("qty")} × ${i.str("title")}" + weighed(shop, i).let { if (it.isEmpty()) "" else ", $it" }, shop.money(i.optLong("line_minor"))) }
            if (order.str("mode") == "delivery") Line("Delivery", shop.money(order.optLong("fee_minor")))
            Line("Total", shop.money(total)); if (due != total) Line("When you collect", shop.money(total - due))
            Line("To pay now", shop.money(due), strong = true)
        }
        m.held.minOfOrNull { it.getLong("expires_ms") }?.let { Held(m, it) }
        if (wrong.isNotEmpty()) Text(wrong, color = Bad)
        PopButton("Pay ${shop.money(due)}" + if (test) " (test)" else "", Modifier.fillMaxWidth(), !m.busy) { wrong = ""; if (test) finish(JSONObject().put("result", "paid")) else window = true }
        if (test) QuietButton("Make the test payment fail", Modifier.fillMaxWidth(), !m.busy) { wrong = ""; finish(JSONObject().put("result", "fail")) }
        else Small("UPI, cards and netbanking, taken by Razorpay. We never see your card.")
    }
    if (window) PayWindow(m.api!!.base, payPage(shop, order, page)) { out ->
        window = false
        if (out.optString("payment").isNotEmpty()) finish(JSONObject().put("razorpay_payment_id", out.getString("payment")).put("razorpay_signature", out.optString("signature")))
        else if (out.optString("error").isNotEmpty()) wrong = out.getString("error")
        // Closed by hand: the bank may have taken the money all the same, so ask the shop how things stand.
        else m.act { val o = m.api!!.get("/orders/" + order.getString("id")); if (o.str("status") != "awaiting_payment") { m.paying = null; m.loadCart(); m.home(); m.go(Page.Orders); m.go(Page.Order(o.getString("id"))) } }
    }
}

/** Razorpay's own payment window, in a page of its own. It answers by going to an address only this app understands. */
fun payPage(shop: Shop, order: JSONObject, page: JSONObject): String {
    val options = JSONObject().put("key", page.str("key")).put("order_id", page.str("order_id")).put("amount", page.optLong("amount")).put("currency", page.str("currency")).put("name", shop.name)
        .put("description", "Order " + order.str("number")).put("prefill", JSONObject().put("name", order.str("name")).put("email", order.str("email")).put("contact", order.str("phone")))
        .put("theme", JSONObject().put("color", "#1f5134")).put("webview_intent", true)
    return """<!DOCTYPE html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"></head><body><script src="https://checkout.razorpay.com/v1/checkout.js"></script><script>
var out=function(o){location.href="farmshop-pay:"+encodeURIComponent(JSON.stringify(o))};
if(!window.Razorpay)out({error:"The payment page couldn't load. Check the internet and try again."});
else{var o=${options.toString().replace("<", "\\u003c")};o.handler=function(r){out({payment:r.razorpay_payment_id,signature:r.razorpay_signature})};o.modal={ondismiss:function(){out({})}};new Razorpay(o).open()}
</script></body></html>"""
}

/** Which app a link inside the payment page opens: a UPI app, or nothing for anything odd. */
fun isPayApp(scheme: String?) = scheme != null && scheme.lowercase() !in listOf("http", "https", "file", "content", "javascript", "data", "about", "blob")

@SuppressLint("SetJavaScriptEnabled")
@Composable
private fun PayWindow(base: String, html: String, onEnd: (JSONObject) -> Unit) {
    val end by rememberUpdatedState(onEnd)
    Dialog({ end(JSONObject()) }, DialogProperties(usePlatformDefaultWidth = false, dismissOnClickOutside = false)) {
        AndroidView(factory = { context ->
            val frame = FrameLayout(context); var over = false
            fun window(): WebView = WebView(context).apply {
                settings.javaScriptEnabled = true; settings.domStorageEnabled = true; settings.setSupportMultipleWindows(true); settings.javaScriptCanOpenWindowsAutomatically = true
                settings.allowFileAccess = false; settings.allowContentAccess = false
                webViewClient = object : WebViewClient() {
                    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                        val u = request.url
                        if (u.scheme == "farmshop-pay") { if (!over) { over = true; end(runCatching { JSONObject(Uri.decode(u.encodedSchemeSpecificPart)) }.getOrDefault(JSONObject())) }; return true }
                        if (!isPayApp(u.scheme)) return false
                        runCatching {
                            // Only an app that is meant to be opened from a web page, whatever the page asks for.
                            val i = if (u.scheme == "intent") Intent.parseUri(u.toString(), Intent.URI_INTENT_SCHEME) else Intent(Intent.ACTION_VIEW, u)
                            i.addCategory(Intent.CATEGORY_BROWSABLE); i.component = null; i.selector = null; i.flags = Intent.FLAG_ACTIVITY_NEW_TASK
                            context.startActivity(i)
                        }.onFailure { android.widget.Toast.makeText(context, "That payment app isn't on this phone", android.widget.Toast.LENGTH_LONG).show() }
                        return true
                    }
                }
                webChromeClient = object : WebChromeClient() { // a bank's page opens over the payment page, and goes when it closes itself
                    override fun onCreateWindow(view: WebView, isDialog: Boolean, isUserGesture: Boolean, resultMsg: android.os.Message): Boolean {
                        val w = window(); frame.addView(w, FrameLayout.LayoutParams(-1, -1)); (resultMsg.obj as WebView.WebViewTransport).webView = w; resultMsg.sendToTarget(); return true
                    }
                    override fun onCloseWindow(w: WebView) { frame.removeView(w); w.destroy() }
                }
            }
            frame.addView(window().apply { loadDataWithBaseURL("$base/", html, "text/html", "utf-8", null) }, FrameLayout.LayoutParams(-1, -1)); frame
        }, Modifier.fillMaxSize().safeDrawingPadding(), onRelease = { f -> (0 until f.childCount).map { f.getChildAt(it) as WebView }.forEach { it.destroy() } })
    }
}
