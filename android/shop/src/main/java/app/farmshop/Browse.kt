package app.farmshop

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject

/** What is on the shelf: search, the kinds of product, and the products. */
@Composable
fun HomeScreen(m: ShopModel, shop: Shop) {
    var find by rememberSaveable { mutableStateOf("") }
    var category by rememberSaveable { mutableStateOf("") }
    var use by rememberSaveable { mutableStateOf("") }
    var pulling by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val all = m.products ?: return Waiting()
    val hits = all.filter { matches(shop, it, category, use, find) }
    val big = LocalDensity.current.fontScale.coerceIn(1f, 1.6f)
    Every(10_000) { m.refresh() }
    PullToRefreshBox(pulling, { pulling = true; scope.launch { m.refresh(); pulling = false } }, Modifier.fillMaxSize()) {
        LazyVerticalGrid(GridCells.Adaptive(152.dp * big), Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            fun wide(key: String, content: @Composable () -> Unit) = item(key, { GridItemSpan(maxLineSpan) }) { content() }
            if (find.isEmpty() && category.isEmpty() && !shop.o.str("tagline").isEmpty()) wide("hello") {
                Surface(shape = MaterialTheme.shapes.large, color = MaterialTheme.colorScheme.primaryContainer, contentColor = MaterialTheme.colorScheme.onPrimaryContainer) {
                    Row(Modifier.fillMaxWidth().padding(16.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                        Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) { Heading(shop.o.str("tagline")); Text("Live stock from our farm records", style = MaterialTheme.typography.bodySmall) }
                        Sticker("🥕", 44.dp)
                    }
                }
            }
            wide("find") {
                OutlinedTextField(find, { find = it }, Modifier.fillMaxWidth(), placeholder = { Text("Search the shop", maxLines = 1, overflow = TextOverflow.Ellipsis) }, leadingIcon = { Icon(Icons.Default.Search, null) }, singleLine = true, shape = CircleShape,
                    trailingIcon = if (find.isEmpty()) null else ({ IconButton({ find = "" }) { Icon(Icons.Default.Close, "Clear the search") } }))
            }
            wide("kinds") {
                Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).semantics { contentDescription = "Kinds of product" }, Arrangement.spacedBy(8.dp)) {
                    Chip("Everything", category.isEmpty() && use.isEmpty()) { category = ""; use = "" }
                    shop.categories.filter { c -> all.any { it.str("category") == c.str("id") } }.forEach { c -> Chip("${ICONS[c.str("id")]} ${c.str("name")}", category == c.str("id")) { category = c.str("id") } }
                    USES.filter { u -> all.any { use(it) == u.key } }.forEach { (k, name) -> Chip(name, use == k) { use = if (use == k) "" else k } }
                }
            }
            if (hits.isEmpty()) wide("none") { if (all.isEmpty()) Empty("🌾", "Nothing is for sale right now. Please look again soon.") else Empty("🔍", "Nothing matches. Try another word or kind.", "Show everything") { find = ""; category = ""; use = "" } }
            // A line that some of them need is kept free in all of them, so every box is the same size.
            val roomy = hits.any { extra(shop, it).isNotEmpty() }
            items(hits, { it.str("id") }) { p -> ProductCard(m, shop, p, roomy, Modifier.animateItem()) }
        }
    }
}

@Composable
private fun ProductCard(m: ShopModel, shop: Shop, p: JSONObject, roomy: Boolean, modifier: Modifier) {
    val left = p.optLong("available") > 0
    Surface({ m.go(Page.Product(p.str("slug"))) }, modifier.fillMaxWidth().testTag("product"), shape = MaterialTheme.shapes.large, color = MaterialTheme.colorScheme.surfaceContainerLow, border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)) {
        Column {
            Box {
                Photo(m, p, Modifier.fillMaxWidth().aspectRatio(1.35f).alpha(if (left) 1f else 0.55f))
                if (p.str("preorder_on").isNotEmpty()) Box(Modifier.padding(8.dp)) { Tag("Pre-order", sun = true) }
                tags(p).takeIf { it.isNotEmpty() }?.let { Box(Modifier.align(Alignment.BottomStart).padding(8.dp)) { Tag(it.joinToString(" · ")) } }
            }
            Column(Modifier.padding(12.dp), Arrangement.spacedBy(2.dp)) {
                val small = MaterialTheme.typography.bodySmall
                Text(p.str("title"), style = MaterialTheme.typography.titleMedium, minLines = 2, maxLines = 2, overflow = TextOverflow.Ellipsis)
                CardLine(shop.price(p), MaterialTheme.typography.titleLarge)
                CardLine(shop.per(p), small, Muted)
                if (roomy) CardLine(extra(shop, p), small, Muted)
                CardLine(stock(p, brief = true), small.copy(fontWeight = FontWeight.SemiBold), if (left) Good else Bad)
                if (left) PopButton("Add to cart", Modifier.fillMaxWidth().padding(top = 6.dp).semantics { contentDescription = "Add ${p.str("title")} to cart" }, !m.busy) { m.add(p, 1) }
                else QuietButton(if (p.optBoolean("reserved")) "See details" else "Tell me when back", Modifier.fillMaxWidth().padding(top = 6.dp, end = 4.dp, bottom = 4.dp)) { m.go(Page.Product(p.str("slug"))) }
            }
        }
    }
}

/** One line of a product's box. It is always as high as its full-size words, even when they are drawn smaller to fit, or there are none. */
@Composable
private fun CardLine(text: String, style: TextStyle, color: Color = Color.Unspecified) =
    Box(Modifier.fillMaxWidth().height(with(LocalDensity.current) { lineOf(style) }), Alignment.CenterStart) { if (text.isNotEmpty()) OneLine(text, style = style, color = color) }

@Composable
fun Price(shop: Shop, p: JSONObject) = Column {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), itemVerticalAlignment = Alignment.CenterVertically) {
        Text(shop.price(p), style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold, maxLines = 1, softWrap = false)
        Text(shop.per(p), color = Muted, style = MaterialTheme.typography.bodyMedium)
    }
    shop.about(p).takeIf { it.isNotEmpty() }?.let { Small(it) }
}

@Composable
fun ProductScreen(m: ShopModel, shop: Shop, slug: String) = Fetched("p/$slug", { m.api!!.get("/products/" + enc(slug)) }, again = true) { p ->
    var n by rememberSaveable(slug) { mutableIntStateOf(1) }
    var shown by rememberSaveable(slug) { mutableStateOf(p.strings("photos").firstOrNull()) }
    val left = p.optInt("available"); val most = minOf(left, p.optInt("max_per_cart")).coerceAtLeast(1)
    if (n > most) n = most
    val photo = @Composable { modifier: Modifier ->
        Column(modifier, Arrangement.spacedBy(8.dp)) {
            Photo(m, p, Modifier.fillMaxWidth().aspectRatio(1.35f).clip(MaterialTheme.shapes.large), shown, 120.dp, p.str("title"))
            val photos = p.strings("photos")
            if (photos.size > 1) Row(Modifier.horizontalScroll(rememberScrollState()), Arrangement.spacedBy(8.dp)) {
                photos.forEachIndexed { i, id -> Photo(m, p, Modifier.size(64.dp).clip(MaterialTheme.shapes.small).clickable(onClickLabel = "Show photo ${i + 1}") { shown = id }.then(if (id == shown) Modifier.border(3.dp, MaterialTheme.colorScheme.primary, MaterialTheme.shapes.small) else Modifier), id, 30.dp, "Photo ${i + 1}") }
            }
            p.strings("credits").takeIf { it.isNotEmpty() }?.let { Text("Sample picture. " + it.joinToString(" · "), style = MaterialTheme.typography.bodySmall) }
        }
    }
    val words = @Composable {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Tag(shop.category(p.str("category"))); if (p.str("preorder_on").isNotEmpty()) Tag("Pre-order, around ${day(p.str("preorder_on"))}", sun = true); tags(p).forEach { Tag(it) }
        }
        Heading(p.str("title"), style = MaterialTheme.typography.headlineMedium)
        Price(shop, p)
        if (p.optLong("rate") > 0) Small("We weigh it before it leaves. You pay for the real weight, so the price can change a little.")
        if (p.optLong("deposit") > 0) Text("Pay ${shop.money(p.optLong("deposit"))} now to reserve, and the rest when you collect.", style = MaterialTheme.typography.bodyMedium)
        Text(stock(p), color = if (left > 0) Good else Bad, style = MaterialTheme.typography.titleSmall)
        if (p.str("use_by").isNotEmpty()) Small("Best before ${day(p.str("use_by"))}, or later")
        if (left > 0) FlowRow(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Arrangement.spacedBy(8.dp), itemVerticalAlignment = Alignment.CenterVertically) {
            if (most > 1) Counter(n, most, p.str("title")) { n = it }
            PopButton("Add to cart", Modifier.weight(1f).widthIn(min = 150.dp), !m.busy) { m.add(p, n) }
        } else if (!p.optBoolean("reserved") && !p.optBoolean("sold")) NotifyCard(m, p)
        if (p.str("description").isNotEmpty()) Text(p.str("description"), style = MaterialTheme.typography.bodyLarge)
        p.objects("facts").takeIf { it.isNotEmpty() }?.let { Card { Heading("From our farm records"); Facts(it) } }
        p.optJSONObject("nutrition")?.let { Card { Heading("Nutrition in 100 g"); Facts(it.objects("facts")); Small("Typical figures for \"${it.str("food")}\" from USDA FoodData Central. This farm's food was not tested.") } }
        if (p.str("care").isNotEmpty()) Card { Heading("Care"); Text(p.str("care")) }
        shop.policy(p).takeIf { it.isNotEmpty() }?.let { Card { Heading("Good to know"); Text(it, color = Muted) } }
    }
    if (isShort()) Row(Modifier.fillMaxSize().padding(horizontal = 16.dp), Arrangement.spacedBy(16.dp)) {
        photo(Modifier.weight(0.7f).verticalScroll(rememberScrollState()).padding(vertical = 12.dp))
        Column(Modifier.weight(1f).imePadding().verticalScroll(rememberScrollState()).padding(vertical = 12.dp), Arrangement.spacedBy(12.dp)) { words() }
    } else Scroll { photo(Modifier); words() }
}

@Composable
private fun NotifyCard(m: ShopModel, p: JSONObject) = Card {
    var email by rememberSaveable { mutableStateOf(m.me?.str("email").orEmpty()) }
    var done by rememberSaveable { mutableStateOf(false) }
    val send = { m.act { m.api!!.send("POST", "/wait", JSONObject().put("listing_id", p.str("id")).put("email", email.trim())); done = true } }
    if (done) Text("✓ We'll send one email when it's back in stock.") else {
        Heading("Email me when it's back")
        Field("Your email", email, { email = it }, type = KeyboardType.Email, last = true, onDone = send)
        PopButton("Email me", Modifier.fillMaxWidth(), email.contains('@') && !m.busy, send)
    }
}

// ---------- The cart ----------

@Composable
fun Held(m: ShopModel, until: Long, onEnd: () -> Unit = {}) {
    var left by remember(until) { mutableLongStateOf(until - m.now()) }
    LaunchedEffect(until) { while (left > 0) { kotlinx.coroutines.delay(500); left = until - m.now() }; onEnd() }
    Text("Held for you ${clock(left)}", color = if (left < 120_000) Bad else Muted, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
}

@Composable
fun CartScreen(m: ShopModel, shop: Shop) {
    LaunchedEffect(Unit) { m.refresh() }
    Every(10_000) { m.refresh() }
    if (m.items.isEmpty()) return Scroll { Empty("🧺", "Your cart is empty", "See what's fresh") { m.home() } }
    val total = m.cart.optLong("total"); val due = m.cart.optLong("due_now")
    val sum = @Composable {
        Card {
            Line("Items", shop.money(total))
            if (due != total) Line("To pay when you collect", shop.money(total - due))
            Line("To pay now", shop.money(due), strong = true)
            Small((if (m.items.any { it.getJSONObject("product").optLong("rate") > 0 }) "What is sold by weight is weighed before it leaves. You then pay the rest, or get the difference back. " else "") + "Delivery, if any, is added at checkout.")
            PopButton("Checkout", Modifier.fillMaxWidth(), !m.busy) { m.checkout() }
        }
    }
    Scroll { m.items.forEach { key(it.str("id")) { CartItem(m, shop, it) } }; sum() }
}

@Composable
private fun CartItem(m: ShopModel, shop: Shop, i: JSONObject) {
    val p = i.getJSONObject("product"); val qty = i.optInt("qty"); val gone = i.optBoolean("gone"); val late = gone || i.optBoolean("expired")
    val scope = rememberCoroutineScope()
    Card(color = if (late) MaterialTheme.colorScheme.surfaceContainer else MaterialTheme.colorScheme.surfaceContainerLow) {
        Row(Modifier.fillMaxWidth().alpha(if (late) 0.5f else 1f).clickable { m.go(Page.Product(p.str("slug"))) }, Arrangement.spacedBy(12.dp)) {
            Photo(m, p, Modifier.size(64.dp).clip(MaterialTheme.shapes.small), sticker = 34.dp)
            Column(Modifier.weight(1f)) {
                Text(p.str("title"), style = MaterialTheme.typography.titleMedium)
                Small(if (p.optLong("rate") > 0) "About ${weight(p.optLong("unit_g") * qty)}${if (qty > 1) " in total," else ""} at ${shop.money(p.optLong("rate"))} a kg" else "${shop.money(p.getLong("price"))} / ${p.str("unit_label")}")
                if (p.optLong("deposit") > 0) Small("${shop.money(p.optLong("deposit") * qty)} now to reserve")
                Text(shop.money(p.getLong("price") * qty), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, maxLines = 1)
            }
        }
        if (gone) Tag("No longer for sale", bad = true) else if (late) Tag("Expired — reservation released", bad = true) else Held(m, i.getLong("expires_ms")) { scope.launch { m.refresh() } }
        FlowRow(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Arrangement.spacedBy(8.dp), itemVerticalAlignment = Alignment.CenterVertically) {
            if (late) Text("Quantity $qty", color = Muted) else Counter(qty, if (p.optInt("available") < 1) qty else p.optInt("max_per_cart"), p.str("title")) { m.act { m.change(i, "PUT", qty = it) } }
            if (late && !gone) PopButton("Re-add to cart", Modifier.widthIn(min = 120.dp), !m.busy) { m.act { m.change(i, "POST", "/readd"); m.say("${p.str("title")} is held for another ${shop.holdMinutes} minutes") } }
            QuietButton("Remove", Modifier.semantics { contentDescription = "Remove ${p.str("title")}" }, !m.busy) { m.act { m.change(i, "DELETE") } }
        }
    }
}

/** Stands in the way of checkout until each timed-out item is removed or held again. */
@Composable
fun LateSheet(m: ShopModel, shop: Shop) {
    val late = m.items.filter { it.optBoolean("expired") || it.optBoolean("gone") }
    val failed = remember { mutableStateMapOf<String, String>() }
    LaunchedEffect(late.isEmpty()) { if (late.isEmpty()) { m.late = false; if (m.items.isNotEmpty()) m.checkout() } }
    fun each(list: List<JSONObject>, method: String, path: String = "") = m.act {
        for (i in list) try { m.change(i, method, path); failed.remove(i.str("id")) } catch (e: Problem) { failed[i.str("id")] = e.message!!.trimEnd('.') + ". You can remove it and carry on." }
    }
    Sheet("Some items ran out of time", firm = true, onClose = {}) {
        Text("We hold items for ${shop.holdMinutes} minutes. These went back to the shop, so remove them or add them again.")
        late.forEach { i ->
            val p = i.getJSONObject("product")
            Card {
                Line("${i.optInt("qty")} × ${p.str("title")}", shop.money(p.getLong("price") * i.optInt("qty")), strong = true)
                failed[i.str("id")]?.let { Text(it, color = Bad) }
                if (i.optBoolean("gone")) Text("This is no longer for sale.", color = Bad)
                Buttons { if (!i.optBoolean("gone")) PopButton("Re-add to cart", enabled = !m.busy) { each(listOf(i), "POST", "/readd") }; QuietButton("Remove item", enabled = !m.busy) { each(listOf(i), "DELETE") } }
            }
        }
        if (late.size > 1) Buttons { QuietButton("Re-add all", enabled = !m.busy) { each(late.filter { !it.optBoolean("gone") }, "POST", "/readd") }; QuietButton("Remove all", enabled = !m.busy) { each(late, "DELETE") } }
        TextButton({ m.late = false }) { OneLine("Back to my cart", style = MaterialTheme.typography.labelLarge) }
    }
}
