package app.farmshop

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.RadioButtonUnchecked
import androidx.compose.material.icons.filled.Cancel
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** Opens a web page, a phone number or an email in the app for it. Only those: the address may come from the shop. */
fun Context.show(address: String) {
    if (Uri.parse(address).scheme?.lowercase() !in listOf("http", "https", "tel", "mailto")) return
    runCatching { startActivity(Intent(if (address.startsWith("tel:")) Intent.ACTION_DIAL else if (address.startsWith("mailto:")) Intent.ACTION_SENDTO else Intent.ACTION_VIEW, Uri.parse(address))) }
        .onFailure { android.widget.Toast.makeText(this, "No app on this phone can open that", android.widget.Toast.LENGTH_LONG).show() }
}

// ---------- Orders ----------

@Composable
fun NeedSignIn(m: ShopModel, why: String) = Scroll { Empty("🧺", why, "Sign in") { m.signIn = {} } }

@Composable
fun OrdersScreen(m: ShopModel, shop: Shop) {
    val me = m.me ?: return NeedSignIn(m, "Sign in to see your orders")
    Fetched("orders/${me.str("id")}", { m.api!!.list("/orders") }, again = true) { list ->
        Scroll {
            if (list.isEmpty()) Empty("🧺", "No orders yet", "See what's fresh") { m.home() }
            list.forEach { o ->
                Card(onClick = { m.go(Page.Order(o.str("id"))) }) {
                    Line("Order ${o.str("number")}", shop.money(o.optLong("total_minor")), strong = true)
                    Text(o.objects("items").joinToString { it.str("title") }, style = MaterialTheme.typography.bodyMedium)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp), itemVerticalAlignment = Alignment.CenterVertically) { Tag(o.str("status_label"), bad = o.str("status") in listOf("cancelled", "refunded")); Small(moment(o.optLong("created_ms"))) }
                    if (o.str("tracking").isNotEmpty()) Small(listOf(o.str("courier"), o.str("tracking")).filter { it.isNotEmpty() }.joinToString(" "))
                }
            }
        }
    }
}

@Composable
fun OrderScreen(m: ShopModel, shop: Shop, id: String) {
    if (m.me == null) return NeedSignIn(m, "Sign in to see this order")
    val context = LocalContext.current
    var turn by rememberSaveable(id) { mutableIntStateOf(0) }
    Fetched("order/$id/$turn", { m.api!!.get("/orders/" + enc(id)) }, again = true) { o ->
        val pickup = o.str("mode") == "pickup"
        Scroll {
            if (o.optBoolean("test")) Surface(shape = MaterialTheme.shapes.medium, color = MaterialTheme.colorScheme.tertiaryContainer, contentColor = MaterialTheme.colorScheme.onTertiaryContainer) { Text("Test order. No money was taken.", Modifier.fillMaxWidth().padding(12.dp)) }
            Card {
                Heading("Progress")
                steps(o).forEach { s ->
                    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp)) {
                        val stop = s.name == "Cancelled" || s.name == "Refunded"
                        Icon(if (stop) Icons.Default.Cancel else if (s.done) Icons.Default.CheckCircle else Icons.Default.RadioButtonUnchecked, if (s.done) "Done" else "Not yet", tint = if (stop) Bad else if (s.done) Good else Muted)
                        Column { Text(s.name, color = if (s.done) MaterialTheme.colorScheme.onSurface else Muted, fontWeight = if (s.now) FontWeight.Bold else null); if (s.at > 0) Small(moment(s.at)) }
                    }
                }
            }
            Card {
                Heading(if (pickup) "Pickup" else "Delivery")
                Text(if (o.str("slot_on").isEmpty()) "We'll contact you to arrange a time." else "${day(o.str("slot_on"))}, ${o.str("slot")}")
                Sent(m, o)
                Heading(if (pickup) "Your details" else "Delivery address", style = MaterialTheme.typography.titleSmall)
                val a = o.getJSONObject("address")
                Text((listOf(a.str("name").ifEmpty { o.str("name") }) + addressLines(a) + a.str("phone").ifEmpty { o.str("phone") }).joinToString("\n"), style = MaterialTheme.typography.bodyMedium)
                if (!pickup) { Heading("Billing address", style = MaterialTheme.typography.titleSmall); Text(o.optJSONObject("billing")?.let { b -> (listOf(b.str("name").ifEmpty { o.str("name") }) + addressLines(b)).joinToString("\n") } ?: "Same as delivery", style = MaterialTheme.typography.bodyMedium) }
            }
            o.strings("notes").takeIf { it.isNotEmpty() }?.let { Card { Heading("What to expect"); it.forEach { n -> Text(n) } } }
            Card {
                Heading("Items")
                o.objects("items").forEach { i -> Column { Line("${i.optInt("qty")} × ${i.str("title")}", shop.money(i.optLong("line_minor"))); Small(sized(shop, i)); i.optInt("returned_qty").let { if (it > 0) Small(if (it < i.optInt("qty")) "$it taken back" else "Taken back") } } }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                if (o.optLong("fee_minor") > 0) Line("Delivery", shop.money(o.optLong("fee_minor")))
                Line("Total", shop.money(o.optLong("total_minor")), strong = true)
                Line("Paid", shop.money(o.optLong("paid_minor")))
                for ((k, words) in listOf("owed_minor" to "Still to pay", "over_minor" to "To be refunded", "credit_minor" to "Taken off this order", "refunded_minor" to "Refunded")) if (o.optLong(k) > 0) Line(words, shop.money(o.optLong(k)))
                QuietButton("See where these came from", Modifier.fillMaxWidth()) { m.go(Page.Trace(o.str("trace_code"))) }
            }
            val open = { number: String, credit: Boolean ->
                m.act {
                    val raw = m.api!!.bytes("/orders/" + enc(id) + "/invoice?pdf=1" + if (credit) "&credit=" + enc(number) else "", timeout = 60_000)
                    val f = withContext(Dispatchers.IO) { File(context.cacheDir, "invoices").apply { mkdirs() }.let { d -> File(d, number.replace(Regex("[^A-Za-z0-9-]"), "_") + ".pdf").apply { writeBytes(raw) } } }
                    val uri = FileProvider.getUriForFile(context, context.packageName + ".files", f)
                    runCatching { context.startActivity(Intent(Intent.ACTION_VIEW).setDataAndType(uri, "application/pdf").addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)) }.onFailure {
                        context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("application/pdf").putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), "Save the invoice"))
                    }
                }
            }
            if (o.str("invoice").isNotEmpty()) PopButton("Open the invoice", Modifier.fillMaxWidth(), !m.busy) { open(o.str("invoice"), false) }
            o.objects("credits").forEach { c -> QuietButton("Credit note ${c.str("number")}, ${shop.money(c.optLong("amount_minor"))}", Modifier.fillMaxWidth()) { open(c.str("number"), true) } }
            if (o.optBoolean("can_cancel")) {
                var asking by rememberSaveable { mutableStateOf(false) }
                if (!asking) { QuietButton("Cancel this order", Modifier.fillMaxWidth()) { asking = true }; Small("You can cancel until the farm starts to prepare it.") }
                else Card {
                    Heading("Cancel this order?")
                    if (o.optLong("paid_minor") > 0) Text("What you paid goes back the way you paid it.")
                    Buttons {
                        PopButton("Keep it") { asking = false }
                        QuietButton("Cancel the order") { m.act { m.api!!.send("POST", "/orders/" + enc(id) + "/cancel"); m.say("Your order is cancelled"); asking = false; turn++; m.refresh() } }
                    }
                }
            }
        }
    }
}

/** How an order travels: the company, its number to copy, and its own tracking page. */
@Composable
private fun Sent(m: ShopModel, o: JSONObject) {
    val context = LocalContext.current; val courier = o.str("courier"); val number = o.str("tracking")
    if (courier.isNotEmpty()) Text("Sent with $courier", fontWeight = FontWeight.SemiBold)
    if (number.isNotEmpty()) SelectionContainer { Text("Tracking number $number") }
    if (o.str("bill_no").isNotEmpty()) SelectionContainer { Text("Bill number ${o.str("bill_no")}") }
    val page = o.str("track_url")
    if (number.isNotEmpty()) Buttons {
        if (page.isNotEmpty()) PopButton("Track the parcel") { context.show(page) }
        QuietButton("Copy number") { context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Tracking number", number)); m.say("Number copied") }
    }
    if (page.isNotEmpty() && enc(number) !in page) Small("Enter the tracking number on their page.")
}

@Composable
fun TraceScreen(m: ShopModel, code: String) = Fetched("trace/$code", { m.api!!.get("/trace/" + enc(code)) }) { t ->
    Scroll {
        Small("${t.str("farm")} · order ${t.str("number")} · ${moment(t.optLong("created_ms"))}")
        t.objects("items").forEach { i -> Card { Heading(i.str("title")); Small("${i.optInt("qty")} × ${i.str("unit_label")}"); i.objects("origin").let { if (it.isEmpty()) Text("No farm records are linked to this item.") else Facts(it) } } }
        Small("As the farm's records stood when the order was placed.")
    }
}

// ---------- The account and the shop ----------

@Composable
fun AccountScreen(m: ShopModel, shop: Shop) {
    val context = LocalContext.current; val s = shop.o
    var move by rememberSaveable { mutableStateOf(false) }
    Scroll {
        Card {
            val me = m.me
            if (me == null) { Heading("Sign in"); Text("To order, and to see how your orders are getting on.", color = Muted); PopButton("Sign in or create an account", Modifier.fillMaxWidth()) { m.signIn = {} } }
            else { Heading(me.str("name").ifEmpty { "Your account" }); Text(me.str("email"), color = Muted); Buttons { PopButton("My orders") { m.go(Page.Orders) }; QuietButton("Sign out", enabled = !m.busy) { m.signOut() } } }
        }
        m.me?.let { Mine(m, shop, it) }
        Card {
            Heading(shop.name)
            if (s.str("about").isNotEmpty()) Text(s.str("about"))
            if (s.str("address").isNotEmpty()) Text(s.str("address"), color = Muted)
            if (s.str("food_licence").isNotEmpty()) Small("${if (shop.inIndia) "FSSAI" else "Food business"} ${s.str("food_licence")}")
            if (s.str("dog_breeder_reg").isNotEmpty()) Small("Dog breeder registration ${s.str("dog_breeder_reg")}")
            Buttons {
                if (s.str("phone").isNotEmpty()) QuietButton("Call the farm") { context.show("tel:" + s.str("phone")) }
                if (s.str("email").isNotEmpty()) QuietButton("Email the farm") { context.show("mailto:" + s.str("email")) }
            }
            QuietButton("Delivery, refunds, animal care", Modifier.fillMaxWidth()) { m.go(Page.About) }
        }
        if (BuildConfig.SHOP_URL.isEmpty()) Card { Heading("This shop's address"); Text(m.address, color = Muted); QuietButton("Open another shop", Modifier.fillMaxWidth()) { move = true } }
        Small("Farm Shop ${BuildConfig.VERSION_NAME}")
    }
    if (move) Sheet("Open another shop", onClose = { move = false }) { Text("You will be signed out of ${shop.name}, and its cart will be left behind."); AddressForm(m) { move = false } }
}

/** What is saved about the customer, with ways to change it, remove it, or leave altogether. */
@Composable
private fun Mine(m: ShopModel, shop: Shop, me: JSONObject) {
    var open by rememberSaveable { mutableStateOf("") }
    val a = me.optJSONObject("address"); val bill = me.optJSONObject("billing")
    fun words(x: JSONObject, phone: String) = (listOf(x.str("name").ifEmpty { me.str("name") }) + addressLines(x) + phone).filter { it.isNotEmpty() }.joinToString("\n")
    Card {
        Heading("Saved details")
        if (a == null) Text("No address saved yet. Add one now, or at your first order.", color = Muted)
        else {
            Heading("Delivery address", style = MaterialTheme.typography.titleSmall); Text(words(a, a.str("phone").ifEmpty { me.str("phone") }), style = MaterialTheme.typography.bodyMedium)
            Heading("Billing address", style = MaterialTheme.typography.titleSmall); Text(bill?.let { words(it, "") } ?: "Same as delivery", style = MaterialTheme.typography.bodyMedium)
        }
        Buttons {
            PopButton(if (a == null) "Add an address" else "Change") { open = "change" }
            if (a != null || me.str("phone").isNotEmpty()) QuietButton("Remove these details") { open = "forget" }
        }
        Small("Changing these doesn't change orders you have already placed.")
    }
    Card {
        Heading("Privacy")
        Text("Your name, email, phone number and addresses are stored encrypted. Your password can't be read by anyone, not even the farm.", style = MaterialTheme.typography.bodyMedium)
        Text("The farm keeps your orders, and the emails about them, for 3 years as its sales records. After that they go to a locked archive.", style = MaterialTheme.typography.bodyMedium)
        QuietButton("Delete my account", Modifier.fillMaxWidth()) { open = "delete" }
    }
    when (open) {
        "change" -> Sheet("Your details", onClose = { open = "" }) { DetailsForm(m, shop, me) { open = "" } }
        "forget" -> Sheet("Remove these details?", onClose = { open = "" }) {
            Text("Your saved phone number and addresses will be removed. Your account and orders stay, and you can add the details again at any time.")
            Buttons { PopButton("Remove", enabled = !m.busy) { m.act { m.forgetDetails(); open = "" } }; QuietButton("Keep them") { open = "" } }
        }
        "delete" -> Sheet("Delete your account?", onClose = { open = "" }) { DeleteForm(m, me) { open = "" } }
    }
}

@Composable
private fun DeleteForm(m: ShopModel, me: JSONObject, close: () -> Unit) {
    var password by remember { mutableStateOf("") } // never saved
    var sure by rememberSaveable { mutableStateOf(false) }; var wrong by remember { mutableStateOf("") }
    val has = me.optBoolean("has_password")
    val go = go@{
        wrong = if (has && password.isEmpty()) "Enter your password" else if (!has && !sure) "Tick the box to go on" else ""
        if (wrong.isEmpty()) m.act { try { m.deleteAccount(password) } catch (e: Problem) { wrong = e.message!! } }
    }
    Text("You won't be able to sign in any more, and your name, email, phone number, addresses and cart are removed. This can't be undone.")
    Text("The farm must keep a record of what you bought. Those orders stay locked for 3 years, and then only the items, dates and amounts are kept.")
    if (has) Field("Password", password, { password = it; wrong = "" }, secret = true, last = true, fill = ContentType.Password)
    else Tick(sure, { sure = it; wrong = "" }) { Text("Yes, delete my account") }
    if (wrong.isNotEmpty()) Text(wrong, color = Bad)
    PopButton("Delete for good", Modifier.fillMaxWidth(), !m.busy, go)
    QuietButton("Keep my account", Modifier.fillMaxWidth(), onClick = close)
}

@Composable
fun AddressForm(m: ShopModel, done: () -> Unit = {}) {
    var typed by rememberSaveable { mutableStateOf("") }; var wrong by remember { mutableStateOf("") }
    val go = { m.act { try { wrong = ""; m.moveTo(typed); done() } catch (e: Problem) { wrong = e.message!! } } }
    Field("Shop address, such as shop.example.com", typed, { typed = it; wrong = "" }, type = KeyboardType.Uri, last = true, onDone = go)
    if (wrong.isNotEmpty()) Text(wrong, color = Bad)
    PopButton(if (m.busy) "Looking for the shop…" else "Open the shop", Modifier.fillMaxWidth(), !m.busy && typed.isNotBlank(), go)
}

@Composable
fun AboutScreen(m: ShopModel, shop: Shop) = Scroll {
    var pin by rememberSaveable { mutableStateOf("") }; var says by rememberSaveable { mutableStateOf("") }
    val check = { m.act { says = try {
        val d = m.api!!.get("/delivery?postcode=" + enc(pin.trim())).getJSONObject("delivers"); val yes = shop.categories.filter { d.optBoolean(it.str("id")) }.map { it.str("name") }
        if (yes.isEmpty()) "Not yet, but you can collect from the farm." else "Yes: ${yes.joinToString()}. Everything else can be collected from the farm."
    } catch (e: Problem) { e.message!! } } }
    Card {
        Heading("Do we deliver to you?")
        Field(if (shop.inIndia) "PIN code" else "Postcode", pin, { pin = it; says = "" }, type = if (shop.inIndia) KeyboardType.Number else KeyboardType.Text, last = true, onDone = check)
        PopButton("Check", Modifier.fillMaxWidth(), pin.isNotBlank() && !m.busy, check)
        if (says.isNotEmpty()) Text(says)
    }
    for ((k, words) in listOf("refund_policy" to "If something is wrong", "live_fish_policy" to "Live fish", "live_animal_policy" to "Animals and birds")) if (shop.o.str(k).isNotEmpty()) Card { Heading(words); Text(shop.o.str(k)) }
}

@Composable
fun SignInSheet(m: ShopModel, shop: Shop, next: () -> Unit) {
    var view by rememberSaveable { mutableStateOf("in") }
    var name by rememberSaveable { mutableStateOf("") }; var email by rememberSaveable { mutableStateOf("") }; var password by remember { mutableStateOf("") } // never saved
    var wrong by remember { mutableStateOf("") }
    val new = view == "new"
    fun turn(to: String) { view = to; wrong = ""; password = "" }
    val go = go@{
        wrong = if (new && name.isBlank()) "Enter your name" else if (!email.contains('@')) "Enter a valid email address" else if (view == "in" && password.isEmpty()) "Enter your password" else if (new && password.length < 8) "Use 8 or more characters" else ""
        if (wrong.isEmpty()) m.act {
            try {
                if (view == "forgot") { m.api!!.send("POST", "/forgot", JSONObject().put("email", email.trim())); view = "sent" }
                else { m.enter(if (new) "/register" else "/login", JSONObject().put("name", name.trim()).put("email", email.trim()).put("password", password)); m.signIn = null; view = "done" }
            } catch (e: Problem) { wrong = e.message!! }
        }
    }
    // What was waiting for the sign-in goes on once the shop is no longer busy.
    val onward by rememberUpdatedState(next)
    DisposableEffect(Unit) { onDispose { if (view == "done") onward() } }
    Sheet(when (view) { "new" -> "Create an account"; "in" -> "Sign in"; else -> "Forgot password" }, onClose = { m.signIn = null }) {
        if (view == "sent") { Text("If that email has an account here, a link is on its way. It works for an hour."); PopButton("Back", Modifier.fillMaxWidth()) { turn("in") }; return@Sheet }
        if (view == "forgot") Text("We'll email you a link to choose a new password.")
        if (view == "in" && (shop.o.optBoolean("google") || shop.o.optBoolean("instagram"))) Small("Joined with Google or Instagram on the website? Tap Forgot password to choose a password for this app.")
        if (new) Field("Full name", name, { name = it; wrong = "" }, fill = ContentType.PersonFullName)
        Field("Email", email, { email = it; wrong = "" }, type = KeyboardType.Email, last = view == "forgot", fill = ContentType.EmailAddress, onDone = go)
        if (view != "forgot") Field(if (new) "Password (8 or more characters)" else "Password", password, { password = it; wrong = "" }, secret = true, last = true, fill = if (new) ContentType.NewPassword else ContentType.Password, onDone = go)
        if (wrong.isNotEmpty()) Text(wrong, color = Bad)
        PopButton(when (view) { "new" -> "Create account"; "in" -> "Sign in"; else -> "Send the link" }, Modifier.fillMaxWidth(), !m.busy, go)
        if (view == "in") Buttons { QuietButton("Create an account") { turn("new") }; QuietButton("Forgot password") { turn("forgot") } } else QuietButton("I have an account", Modifier.fillMaxWidth()) { turn("in") }
    }
}

// ---------- The assistant ----------

private val IDEAS = listOf("What has a lot of protein?", "Which food has iron?", "Where is my order?", "What is fresh today?")

@Composable
fun AskScreen(m: ShopModel, shop: Shop) {
    var text by rememberSaveable { mutableStateOf("") }
    val list = rememberLazyListState()
    val send = { q: String -> text = ""; m.ask(q) { text = it } }
    LaunchedEffect(m.chat.size, m.asking) { if (m.chat.isNotEmpty()) list.animateScrollToItem(if (m.asking) m.chat.size + 1 else m.chat.size) }
    Box(Modifier.fillMaxSize(), Alignment.TopCenter) {
        Column(Modifier.widthIn(max = 680.dp).fillMaxSize().imePadding()) {
            LazyColumn(Modifier.weight(1f).fillMaxWidth(), list, PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                item {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Bubble(false) { Text("Hello! Ask me what we have, what a food contains, whether we deliver to you, or where your order is."); Small("An automatic assistant. It can make mistakes.") }
                        if (m.chat.isEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) { IDEAS.forEach { q -> Chip(q, false) { send(q) } } }
                    }
                }
                items(m.chat) { said -> Bubble(said.mine) { Text(said.text); said.reply?.let { Reply(m, shop, it, said.asked, send) } } }
                if (m.asking) item { Bubble(false) { Row(Modifier.semantics { liveRegion = LiveRegionMode.Polite }, Arrangement.spacedBy(10.dp), Alignment.CenterVertically) { CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp); Text("Looking it up", color = Muted) } } }
            }
            Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                OutlinedTextField(text, { text = it.take(600) }, Modifier.weight(1f), placeholder = { Text("Your question") }, maxLines = 4, shape = MaterialTheme.shapes.extraLarge,
                    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(imeAction = ImeAction.Send), keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSend = { send(text) }))
                FilledIconButton({ send(text) }, Modifier.size(52.dp), enabled = text.isNotBlank() && !m.asking) { Icon(Icons.AutoMirrored.Filled.Send, "Send") }
            }
        }
    }
}

@Composable
private fun Bubble(mine: Boolean, content: @Composable ColumnScope.() -> Unit) = Row(Modifier.fillMaxWidth(), if (mine) Arrangement.End else Arrangement.Start) {
    val s = MaterialTheme.colorScheme
    Surface(Modifier.padding(start = if (mine) 40.dp else 0.dp, end = if (mine) 0.dp else 16.dp), MaterialTheme.shapes.large, if (mine) s.primary else s.surfaceContainerHigh, if (mine) s.onPrimary else s.onSurface) { Column(Modifier.padding(14.dp), Arrangement.spacedBy(10.dp), content = content) }
}

@Composable
private fun Reply(m: ShopModel, shop: Shop, r: JSONObject, asked: String, send: (String) -> Unit) {
    val has = r.strings("has"); val context = LocalContext.current
    r.objects("products").forEachIndexed { n, p ->
        Card(onClick = { m.go(Page.Product(p.str("slug"))) }) {
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                Photo(m, p, Modifier.size(52.dp).clip(MaterialTheme.shapes.small), sticker = 28.dp)
                Column(Modifier.weight(1f)) { Text(p.str("title"), style = MaterialTheme.typography.titleSmall); has.getOrNull(n)?.takeIf { it.isNotEmpty() }?.let { Small(it, color = Good) }; Small("${shop.price(p)} ${shop.per(p)}") }
            }
            if (p.optLong("available") > 0) QuietButton("Add to cart", Modifier.fillMaxWidth().semantics { contentDescription = "Add ${p.str("title")} to cart" }, !m.busy) { m.add(p, 1) }
        }
    }
    r.objects("orders").forEach { o ->
        Card(onClick = { m.go(Page.Order(o.str("id"))) }) {
            Text(o.str("number"), style = MaterialTheme.typography.titleSmall); Tag(o.str("status")); Text(o.str("items"), style = MaterialTheme.typography.bodyMedium)
            Small(listOf(o.str("total"), o.str("slot"), "${o.str("courier")} ${o.str("tracking")}".trim()).filter { it.isNotEmpty() }.joinToString(" · "))
            if (o.str("track_url").isNotEmpty()) QuietButton("Track the parcel", Modifier.fillMaxWidth()) { context.show(o.str("track_url")) }
        }
    }
    if (r.optBoolean("sign_in") && m.me == null) PopButton("Sign in", Modifier.fillMaxWidth()) { m.signIn = { send(asked) } }
    if (r.optBoolean("figures")) Small("Typical figures from USDA FoodData Central, not tests of this farm's food, and not medical advice.")
}
