package app.farmmanager

import android.content.Context
import android.content.Intent
import android.graphics.BitmapFactory
import android.net.Uri
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import androidx.lifecycle.viewModelScope
import java.io.File
import java.io.IOException
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/*
 * The Shop tab: what is on the website and how many, when it expires, the orders, the order agent and the setup.
 * The shop itself runs on the laptop, so that two buyers can never get the last one; this phone works it live over the
 * laptop link and keeps nothing of it, because it holds customers' addresses.
 */

/** The shop as last seen. */
internal class ShopDesk {
    var data by mutableStateOf<JSONObject?>(null)
    var problem by mutableStateOf<String?>(null)
    var unpaired by mutableStateOf(false)
    var view by mutableStateOf("products") // products, orders, log or setup
    var orders by mutableStateOf<List<JSONObject>?>(null)
    var log by mutableStateOf<JSONObject?>(null)
    val pictures = mutableMapOf<String, ImageBitmap>()
    /** Sold on the website and not handed over yet: "batch|id" to how many, and the orders' numbers. */
    var waiting by mutableStateOf<Map<String, Pair<Long, List<String>>>>(emptyMap())
    var waitingAsked = 0L
    var markets by mutableStateOf<JSONObject?>(null)
    val openOrders get() = data?.optInt("open_orders") ?: 0
    val listings get() = data?.optJSONArray("listings").list { getJSONObject(it) }
    fun forget() { data = null; problem = null; unpaired = false; orders = null; log = null; markets = null; pictures.clear(); waiting = emptyMap(); waitingAsked = 0L }
}

/** Asks the laptop for the shop, and for the orders or the log when that is what is shown. */
internal suspend fun AppModel.loadShop() {
    val a = api ?: return
    val f = farm ?: return
    try {
        val d = JSONObject(a.shop("GET", f.id, ""))
        if (farm?.id != f.id) return
        when (shop.view) {
            "orders" -> shop.orders = JSONArray(a.shop("GET", f.id, "/orders")).list { getJSONObject(it) }
            "log" -> shop.log = JSONObject(a.shop("GET", f.id, "/log"))
            "elsewhere" -> if (canSetUp(this)) shop.markets = JSONObject(a.shop("GET", f.id, "/markets"))
        }
        shop.data = d; shop.problem = null; shop.unpaired = false
    } catch (e: ApiError) {
        shop.unpaired = e.code == "not_paired"
        shop.problem = shopError(e.code, e.message)
    } catch (e: IOException) {
        shop.problem = t("No answer. Check the connection and try again.")
    }
}

/** Asks the laptop what is sold and not handed over yet. Out of reach, the line keeps what was last known. */
internal suspend fun AppModel.loadWaiting() {
    val a = api ?: return
    val f = farm ?: return
    val now = System.currentTimeMillis()
    if (now - shop.waitingAsked < 15_000) return
    shop.waitingAsked = now
    val list = try { JSONArray(a.shop("GET", f.id, "/waiting")) } catch (_: ApiError) { return } catch (_: IOException) { return } catch (_: org.json.JSONException) { return }
    if (farm?.id == f.id) shop.waiting = waitingMap(list)
}

internal fun waitingMap(list: JSONArray): Map<String, Pair<Long, List<String>>> = list.list { getJSONObject(it) }.associate { w ->
    val orders = w.optJSONArray("orders")
    w.s("kind") + "|" + w.s("id") to (w.optLong("qty") to (0 until (orders?.length() ?: 0)).map { orders!!.getString(it) })
}

internal fun waitingText(kind: String, qty: Long): String = "🛒 " + when (kind) {
    "animal", "houseplant" -> t("Sold on the website, waiting for handover")
    "store" -> t("%s kg sold on the website, waiting for handover").format(if (qty % 1000 == 0L) (qty / 1000).toString() else (qty / 1000.0).toString())
    else -> t("%d sold on the website, waiting for handover").format(qty)
}

/** Beside the farm's own count, which goes down only when the order is handed over. Nothing is shown when none wait. */
@Composable
internal fun SoldWaiting(m: AppModel, kind: String, id: String, modifier: Modifier = Modifier, inList: Boolean = false) {
    LaunchedEffect(id) { m.viewModelScope.launch { m.loadWaiting() } } // goes on when the farmer turns to another page
    val (qty, orders) = m.shop.waiting["$kind|$id"] ?: return
    val text = waitingText(kind, qty)
    if (inList) Text(text, modifier, fontSize = 13.sp, color = Warn)
    else Panel {
        Text(text, fontWeight = FontWeight.Bold)
        Text(t("They leave the farm's count when the order is handed over.") + " " + orders.joinToString(", "), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(8.dp))
        GhostButton({ m.shop.view = "orders"; m.openTab(Tab.Shop) }) { ButtonText("📦 " + t("Orders")) }
    }
}

private fun shopError(code: String, message: String?): String = when (code) {
    "not_paired" -> t("The website shop runs on your laptop. Pair this phone with it first.")
    "laptop_away" -> t("The shop runs on your laptop, which can't be reached now. Check that it is on, and that the phone is on the same Wi-Fi or Tailscale.")
    else -> said(message.orEmpty())
}

/** Makes a change. A refusal comes back as "error", with "most" when more was asked for than the farm has logged. */
internal suspend fun AppModel.shopSend(method: String, path: String, body: JSONObject? = null): JSONObject = try {
    val text = api!!.shop(method, farm!!.id, path, body).trim()
    if (text.startsWith("[")) JSONObject().put("list", JSONArray(text)) else JSONObject(text.ifEmpty { "{}" })
} catch (e: ApiError) {
    JSONObject().put("error", shopError(e.code, e.message)).apply { if (e.code == "over_logged") put("most", e.most) }
} catch (e: IOException) {
    JSONObject().put("error", t("No answer. Check the connection and try again."))
}

/** One change with nothing to fill in: says how it went, then shows the shop with it. */
internal fun AppModel.shopDo(method: String, path: String, body: JSONObject?, done: String, after: (() -> Unit)? = null) {
    viewModelScope.launch {
        val r = shopSend(method, path, body)
        if (r.has("error")) error = r.s("error") else { message = done; after?.invoke() }
        shopChanged()
    }
}

/** After a change: the shop again, and the order when one is open. */
internal suspend fun AppModel.shopChanged() {
    loadShop()
    if (page is Page.ShopOrder) reload()
}

internal fun AppModel.shopView(view: String) { shop.view = view; viewModelScope.launch { loadShop() } }

// ---------------------------------------------------------------- small pieces

internal val shopIcons = mapOf("produce" to "🥕", "field" to "🌾", "dairy" to "🥛", "eggs" to "🥚", "poultry" to "🐔", "meat" to "🍗", "ornamental" to "🐠", "fish" to "🐟", "puppies" to "🐕",
    "livestock" to "🐐", "honey" to "🍯", "plants" to "🪴", "compost" to "🪱", "bundle" to "🧺", "other" to "🛍️")

private val WHEN get() = DateTimeFormatter.ofPattern("d MMM, h:mm a", L.locale)
private fun at(ms: Long): String = Instant.ofEpochMilli(ms).atZone(ZoneId.systemDefault()).format(WHEN)

/** What a product is sold for: meat, breeding, or to grow out. */
internal fun saleFor(l: JSONObject): String = when {
    l.s("purpose") == "breeding" && l.s("category") == "eggs" -> t("For hatching")
    l.s("purpose") == "breeding" -> t("For breeding")
    l.s("purpose") == "meat" -> t("For meat")
    l.s("stage") in setOf("baby", "young") -> t("To grow out")
    else -> ""
}

/** A line of an order: what and how many, with its weight when it is sold by weight. */
internal fun itemLine(i: JSONObject, cur: String): String {
    val unit = i.s("unit_label")
    if (i.optLong("rate_minor") == 0L) return "${i.optLong("qty")} × ${i.s("title")} ($unit)"
    val g = i.optLong("weighed_g")
    val w = if (g > 0) t("%s weighed").format(poolAmount(g, "g")) else t("about %s").format(poolAmount(i.optLong("unit_g") * i.optLong("qty"), "g"))
    // "each" would read as the weight of one, and the weight is of all of them
    val size = if (unit == "each") "" else "$unit, "
    return "${i.optLong("qty")} × ${i.s("title")} ($size${t(if (i.optLong("qty") > 1) "%s in total, at %s a kg" else "%s at %s a kg").format(w, money(i.optLong("rate_minor"), cur))})"
}

/** An amount of a pool in words: 42, 1.5 kg, 3 litres. */
internal fun poolAmount(n: Long, unit: String): String = when (unit) {
    "g" -> if (n >= 1000) fmtQty(n / 1000.0) + " " + t("kg") else "$n " + t("g")
    "ml" -> if (n >= 1000) fmtQty(n / 1000.0) + " " + t("litres") else "$n " + t("ml")
    else -> "$n"
}

/** The fields the laptop expects back when a product is saved, with [change] made to them. */
internal fun listingBody(l: JSONObject, vararg change: Pair<String, Any?>): JSONObject = JSONObject().apply {
    for (k in listOf("title", "description", "care", "category", "unit_label", "price_minor", "deposit_minor", "tax_bp", "hsn", "max_per_cart", "status", "preorder_on", "subject_type", "subject_id", "reserved_note", "purpose", "stage", "per_kg", "unit_g")) if (l.has(k)) put(k, l.get(k))
    change.forEach { (k, v) -> put(k, v ?: JSONObject.NULL) }
}

@Composable
internal fun ShopPhoto(m: AppModel, id: String, modifier: Modifier) {
    var bmp by remember(id) { mutableStateOf(m.shop.pictures[id]) }
    LaunchedEffect(id) {
        if (bmp != null) return@LaunchedEffect
        val raw = runCatching { m.api!!.bytes("/api/farms/${m.farm!!.id}/shop/photos/$id") }.getOrNull() ?: return@LaunchedEffect
        bmp = BitmapFactory.decodeByteArray(raw, 0, raw.size)?.asImageBitmap()?.also { m.shop.pictures[id] = it }
    }
    val b = bmp
    if (b != null) Image(b, t("Photo"), contentScale = ContentScale.Crop, modifier = modifier) else Box(modifier.background(Palette.CardHigh))
}

internal fun openLink(ctx: Context, url: String) { runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } }

// ---------------------------------------------------------------- the tab

@Composable
fun ShopScreen(m: AppModel) {
    val d = m.shop.data
    val manager = canSetUp(m)
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 90.dp)) {
        if (d == null) {
            if (m.shop.problem == null) item { Loading() }
            else item {
                if (m.shop.unpaired) EmptyState("🛒", m.shop.problem!!, t("Pair with the laptop")) { Ui.parts["settings"] = "sync"; m.open(Page.Settings) }
                else EmptyState("📡", m.shop.problem!!, t("Try again")) { m.refresh() }
            }
            return@LazyColumn
        }
        m.shop.problem?.let { p -> item { Panel { Text("📡 $p", color = Warn) } } }
        if (d.optBoolean("locked")) { item { EmptyState("🔒", t("Customers' details are locked. The farm's owner can enter the recovery key in Website shop on the laptop."), t("Try again")) { m.refresh() } }; return@LazyColumn }
        val front = m.shop.view == "products" // the shop's state and warnings are on its first page only
        if (front) item { ShopState(m, d, manager) }
        val alerts = d.optJSONArray("alerts").list { getJSONObject(it) }
        if (front && alerts.isNotEmpty()) item {
            Panel("👀 " + t("Needs a look")) {
                alerts.forEach { a ->
                    OpenRow(if (a.s("level") == "alert") "🚨" else "⚠️", said(a.s("title")), said(a.s("detail"))) {
                        if (a.s("order_id").isNotEmpty()) m.open(Page.ShopOrder(a.s("order_id"))) else m.shopView("products")
                    }
                }
            }
        }
        when (m.shop.view) {
            "orders" -> shopOrders(m)
            "log" -> shopLog(m)
            "elsewhere" -> if (manager) sellElsewhere(m)
            "setup" -> if (manager) shopSetup(m, d)
            else -> shopProducts(m, d, manager)
        }
    }
}

@Composable
private fun ShopState(m: AppModel, d: JSONObject, manager: Boolean) {
    val ctx = LocalContext.current
    val open = d.optBoolean("open")
    Panel {
        EdgeRow {
            Text(d.s("name"), style = MaterialTheme.typography.titleMedium)
            StatusPill(t(if (open) "Open" else "Closed").uppercase(), if (open) Palette.Green else Palette.Amber)
        }
        Text(t(if (open) "Customers can see and buy." else "Customers see nothing until you open the shop."), color = Muted, fontSize = 13.sp)
        if (d.s("payments") == "sandbox") Text(t("Test payments are on, so no money is taken. A test order still takes from your stock, but never counts as income."), color = Muted, fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp))
        if (!d.optBoolean("running")) Text(t("The website isn't running on the laptop now."), color = Warn, fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp))
        if (!open && manager && m.shop.view != "setup") GhostButton({ m.shopView("setup") }, Modifier.padding(top = 8.dp)) { ButtonText(t("Open the shop")) }
        if (open && !d.optBoolean("local")) GhostButton({ openLink(ctx, d.s("url")) }, Modifier.padding(top = 8.dp)) { ButtonText("↗ " + t("See the shop")) }
    }
}

// ---------------------------------------------------------------- products

private fun androidx.compose.foundation.lazy.LazyListScope.shopProducts(m: AppModel, d: JSONObject, manager: Boolean) {
    val cur = m.farm?.currency ?: "INR"
    d.optJSONObject("sales")?.takeIf { it.optInt("orders") > 0 }?.let { s ->
        item {
            Panel(t("Sold in %d days").format(s.optInt("days"))) {
                LedgerLine(t("Paid"), money(s.optLong("paid_minor"), cur))
                LedgerLine(t("Orders"), s.optInt("orders").toString(), strong = false)
                s.optJSONArray("top").list { getJSONObject(it) }.forEach { x -> LedgerLine("${x.optLong("qty")} × ${x.s("title")}", money(x.optLong("amount_minor"), cur), strong = false) }
                if (s.optInt("tests") > 0) Text(t("%d of these were test orders.").format(s.optInt("tests")), color = Muted, fontSize = 12.sp)
            }
        }
    }
    if (m.shop.listings.isEmpty()) {
        item {
            EmptyState("🛒", t("Nothing is on the website yet. Choose an animal, a crop, eggs or anything else, and say how many to sell."),
                if (manager) "＋ " + t("Sell something") else null) { Ui.sheet = { SellSheet(m, null, it) } }
        }
        return
    }
    val parts = productParts(m.shop.listings).filter { it.rows.isNotEmpty() }
    val part = parts.shown("products")
    if (parts.size > 1) item { PartTabs("products", parts, part) }
    items(part.rows, key = { it.s("id") }) { l -> ProductCard(m, d, l, manager, cur) }
}

@Composable
private fun ProductCard(m: AppModel, d: JSONObject, l: JSONObject, manager: Boolean, cur: String) {
    val ctx = LocalContext.current
    val live = l.s("status") == "live"
    val parts = l.optJSONArray("parts").list { getJSONObject(it) }
    val free = l.optLong("available")
    val photo = l.optJSONArray("photos").list { getString(it) }.firstOrNull()
    val id = l.s("id")
    Panel {
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (photo != null) ShopPhoto(m, photo, Modifier.size(56.dp).clip(RoundedCornerShape(12.dp))) else Text(l.s("icon").ifEmpty { shopIcons[l.s("category")] ?: "🌾" }, fontSize = 32.sp)
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text(l.s("title"), style = MaterialTheme.typography.titleMedium)
                val kg = l.optBoolean("per_kg")
                Text((if (l.optLong("price") > 0) money(l.optLong(if (kg) "rate" else "price"), cur) else t("No price yet")) + " / " + if (kg) t("kg") else l.s("unit_label"), color = Muted, fontSize = 13.sp)
                if (kg && l.optLong("price") > 0) Text(t("About %s, %s").format(poolAmount(l.optLong("unit_g"), "g"), money(l.optLong("price"), cur)) + if (l.s("unit_label") == "each") "" else " / " + l.s("unit_label"), color = Muted, fontSize = 13.sp)
                listOf(t(l.s("stage_name")), saleFor(l)).filter { it.isNotEmpty() }.joinToString(" · ").takeIf { it.isNotEmpty() }?.let { Text(it, fontSize = 13.sp) }
            }
        }
        val (word, dot) = when {
            !live -> "Paused" to Palette.Muted
            l.optBoolean("expired") -> "Expired" to Palette.Red
            l.s("reserved_note").isNotEmpty() -> "Reserved" to Palette.Amber
            free > 0 -> "For sale" to Palette.Green
            else -> "Sold out" to Palette.Amber
        }
        Row(Modifier.padding(vertical = 8.dp)) { StatusPill(t(word).uppercase(), dot, Modifier.clip(RoundedCornerShape(50))) }
        LedgerLine(t("Free to buy"), free.toString())
        if (l.optLong("held") > 0) LedgerLine(t("In carts now"), l.optLong("held").toString(), strong = false)
        if (parts.size == 1 && parts[0].s("kind") != "manual" && l.optLong("on_farm") > l.optLong("stock")) LedgerLine(t("Your records have enough for"), l.optLong("on_farm").toString(), strong = false)
        if (l.optInt("waiting") > 0) LedgerLine(t("Waiting to be told"), l.optInt("waiting").toString(), strong = false)
        if (l.s("preorder_on").isNotEmpty()) LedgerLine(t("Pre-order, ready around"), dayText(l.s("preorder_on")), strong = false)
        else if (l.s("use_by").isNotEmpty()) LedgerLine(t("Best before"), dayText(l.s("use_by")), if (l.optLong("soon") > 0) Warn else Palette.Text, strong = false)
        if (l.optLong("soon") > 0) Text("⏳ " + t("%d expire soon").format(l.optLong("soon")), color = Warn, fontSize = 13.sp)
        if (l.optLong("late") > 0) Text(t("%d more are left out: they would pass their best-before date by your next delivery or pickup day.").format(l.optLong("late")), color = Muted, fontSize = 13.sp)
        if (l.s("why").isNotEmpty()) Text(said(l.s("why")), color = Warn, fontSize = 13.sp)
        if (l.optLong("price") == 0L) Text(t("Customers can't see it until it has a price."), color = Warn, fontSize = 13.sp)
        if (l.s("reserved_note").isNotEmpty()) Text("🔖 " + l.s("reserved_note"), fontSize = 13.sp)
        if (!manager) return@Panel
        Spacer(Modifier.size(8.dp))
        ButtonRow {
            if (parts.size == 1) PopButton({ Ui.sheet = { StockSheet(m, l, it) } }) { ButtonText("🔢 " + t("How many")) }
            GhostButton({ Ui.sheet = { ProductForm(m, l, null, it) } }) { ButtonText("✏️ " + t("Edit")) }
            GhostButton({ m.shopDo("PUT", "/listings/$id", listingBody(l, "status" to if (live) "paused" else "live"), t(if (live) "Taken off the website" else "On the website")) }) { ButtonText(if (live) "⏸️ " + t("Pause") else "▶️ " + t("Put on sale")) }
            if (l.s("reserved_note").isNotEmpty()) GhostButton({ m.shopDo("PUT", "/listings/$id", listingBody(l, "reserved_note" to ""), t("For sale again")) }) { ButtonText(t("Free again")) }
            else GhostButton({ Ui.sheet = { ReserveForm(m, l, it) } }) { ButtonText("🔖 " + t("Reserve")) }
            if (!d.optBoolean("local") && d.optBoolean("open") && live) GhostButton({ shareText(ctx, l.s("title"), listOf(d.s("url").trimEnd('/') + "/p/" + l.s("slug"))) }) { ButtonText("📤 " + t("Share")) }
        }
    }
}

// ---------------------------------------------------------------- orders

private fun androidx.compose.foundation.lazy.LazyListScope.shopOrders(m: AppModel) {
    val all = m.shop.orders
    if (all == null) { item { Loading() }; return }
    if (all.isEmpty()) { item { EmptyState("📦", t("No orders here yet.")) }; return }
    val parts = shopOrderParts(all)
    val part = parts.shown("shop")
    item { PartTabs("shop", parts, part) }
    val list = part.rows
    if (list.isEmpty()) { item { EmptyState("📦", t("No orders here now.")) }; return }
    items(list, key = { it.s("id") }) { o ->
        Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).card().clickable { m.open(Page.ShopOrder(o.s("id"))) }.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("${o.s("number")} · ${o.s("name")}", Modifier.weight(1f), fontWeight = FontWeight.SemiBold)
                Chevron()
            }
            Text(o.optJSONArray("items").list { getJSONObject(it) }.joinToString(", ") { "${it.optLong("qty")} × ${it.s("title")}" }, color = Muted, fontSize = 13.sp)
            LedgerLine(t(o.s("status_label")), money(o.optLong("total_minor"), o.s("currency")))
            Text(if (o.s("mode") == "pickup") "🏠 " + t("Collects from the farm") else "📍 " + addressOf(o).joinToString(", "), color = Muted, fontSize = 13.sp)
            Text(at(o.optLong("created_ms")), color = Muted, fontSize = 12.sp)
        }
    }
}

private val stepNames = mapOf("awaiting_payment" to "Waiting for payment", "paid" to "Payment confirmed", "preparing" to "Preparing", "packed" to "Packed", "out_for_delivery" to "Out for delivery",
    "delivered" to "Delivered", "cancelled" to "Cancelled", "refunded" to "Refunded")

private val steps = mapOf("preparing" to ("🧺" to "Start preparing"), "packed" to ("📦" to "Packed"), "out_for_delivery" to ("🚚" to "Out for delivery"), "delivered" to ("✅" to "Mark as delivered"), "cancelled" to ("✖️" to "Cancel the order"))

/** One website order: move it on, call the customer, take the balance, refund, and what happened so far. */
@Composable
fun ShopOrderScreen(m: AppModel) {
    val o = m.detail?.takeIf { it.has("number") } ?: return Loading()
    val ctx = LocalContext.current
    val cur = o.s("currency")
    val id = o.s("id")
    val left = o.optLong("paid_minor") - o.optLong("refunded_minor")
    val manager = canSetUp(m)
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 40.dp)) {
        item {
            Panel {
                ChipRow {
                    StatusPill(t(o.s("status_label")).uppercase(), Palette.Steel, Modifier.clip(RoundedCornerShape(50)))
                    if (o.optBoolean("test")) StatusPill(t("Test order").uppercase(), Palette.Amber, Modifier.clip(RoundedCornerShape(50)))
                }
                Spacer(Modifier.size(8.dp))
                val over = o.optLong("over_minor")
                if (o.optBoolean("to_weigh")) Text("⚖️ " + t("Weigh it before it leaves. The total is only about right until then."), color = Warn, fontSize = 13.sp)
                if (over > 0) Text(t("It weighed less than was paid for. Refund %s.").format(money(over, cur)), color = Warn, fontSize = 13.sp)
                ButtonRow {
                    if (o.optJSONArray("items").list { getJSONObject(it) }.any { it.optLong("rate_minor") > 0 } && o.s("status") in setOf("paid", "preparing", "packed")) {
                        val go = { Ui.sheet = { WeighForm(m, o, it) } }
                        if (o.optBoolean("to_weigh")) PopButton(go) { ButtonText("⚖️ " + t("Weigh")) } else GhostButton(go) { ButtonText("⚖️ " + t("Weigh again")) }
                    }
                    o.optJSONArray("next").list { getString(it) }.forEach { s ->
                        val (icon, word) = if (s == "delivered" && o.s("mode") == "pickup") "✅" to "Handed over" else steps[s] ?: ("" to s)
                        val check = o.optBoolean("live") && o.s("checked_by").isEmpty() && s in setOf("packed", "out_for_delivery", "delivered")
                        val go = {
                            if (s == "delivered") m.deliver(o)
                            else if (s == "out_for_delivery" || s == "cancelled" || check) Ui.sheet = { StepForm(m, o, s, check, it) }
                            else m.shopDo("POST", "/orders/$id/step", stepBody(s), t("The customer is told"))
                        }
                        if (s != "delivered") GhostButton(go) { ButtonText("$icon ${t(word)}") } else PopButton(go) { ButtonText("$icon ${t(word)}") }
                    }
                    if (manager && o.optLong("owed_minor") > 0 && left > 0) GhostButton({ Ui.sheet = { BalanceForm(m, o, it) } }) { ButtonText("💵 " + t("Take %s").format(money(o.optLong("owed_minor"), cur))) }
                    if (manager && left > 0) GhostButton({ Ui.sheet = { RefundForm(m, o, left, it) } }) { ButtonText("↩️ " + t("Refund")) }
                    if (o.s("invoice").isNotEmpty()) GhostButton({ m.shareInvoice(ctx, id, o.s("invoice")) }) { ButtonText("🧾 " + t("Invoice")) }
                    o.optJSONArray("credits").list { getJSONObject(it) }.forEach { c -> GhostButton({ m.shareInvoice(ctx, id, c.s("number"), credit = true) }) { ButtonText("🧾 " + c.s("number")) } }
                }
            }
        }
        item {
            val pickup = o.s("mode") == "pickup"
            Panel(t(if (pickup) "Collects from the farm" else "Deliver to")) {
                if (!pickup) {
                    val lines = addressOf(o)
                    lines.forEachIndexed { i, l -> Text(l, fontWeight = if (i == 0) FontWeight.SemiBold else null) }
                    val phone = o.optJSONObject("address")?.s("phone").orEmpty().ifEmpty { o.s("phone") }
                    Text(phone, color = Muted)
                    Spacer(Modifier.size(8.dp))
                    ButtonRow {
                        GhostButton({ openLink(ctx, "geo:0,0?q=" + Uri.encode(lines.drop(1).joinToString(", "))) }) { ButtonText("🗺️ " + t("Map")) }
                        if (o.s("status") in setOf("paid", "preparing", "packed", "out_for_delivery", "delivered")) GhostButton({ Ui.sheet = { LabelForm(m, id, o.s("number"), it) } }) { ButtonText("🖨️ " + t("Print address label"), t("Label")) }
                        GhostButton({ shareText(ctx, o.s("number"), lines + phone) }) { ButtonText("📤 " + t("Share the address"), t("Share")) }
                    }
                    Spacer(Modifier.size(8.dp))
                }
                Text(if (o.s("slot_on").isNotEmpty()) dayText(o.s("slot_on")) + ", " + o.s("slot") else t("Arrange a time with them"))
                if (o.s("note").isNotEmpty()) Text("📝 " + o.s("note"), Modifier.padding(top = 4.dp))
                if (o.s("checked_by").isNotEmpty()) Text("🩺 " + t("Health check: %s").format(o.s("checked_by")), color = Good)
            }
        }
        if (o.s("mode") != "pickup" && o.s("status") in setOf("paid", "preparing", "packed", "out_for_delivery", "delivered")) item {
            Panel(t("Shipping")) {
                val known = listOf("Sent with" to o.s("courier"), "Tracking number" to o.s("tracking"), "Bill number" to o.s("bill_no")).filter { it.second.isNotEmpty() }
                known.forEach { (k, v) -> Text(t(k), color = Muted, fontSize = 13.sp); Text(v, fontWeight = FontWeight.SemiBold) }
                if (known.isEmpty()) Text(t("Add the company and number if you send it by courier. The customer sees them in My orders."), color = Muted, fontSize = 13.sp)
                Spacer(Modifier.size(8.dp))
                ButtonRow {
                    GhostButton({ Ui.sheet = { ShippingForm(m, o, it) } }) { ButtonText("🚚 " + t(if (known.isEmpty()) "Add shipping details" else "Change shipping details"), t("Shipping")) }
                    if (o.s("track_url").isNotEmpty()) GhostButton({ openLink(ctx, o.s("track_url")) }) { ButtonText("🔎 " + t("Track it")) }
                }
            }
        }
        item {
            Panel(t("Customer")) {
                Text(o.s("name"), fontWeight = FontWeight.SemiBold)
                Text("${o.s("phone")} · ${o.s("email")}", color = Muted, fontSize = 13.sp)
                Text(t("Billing address"), Modifier.padding(top = 8.dp), color = Muted, fontSize = 13.sp)
                val bill = o.optJSONObject("billing")
                Text(if (bill == null && o.s("mode") != "pickup") t("Same as delivery") else addressOf(o, bill ?: o.optJSONObject("address")).joinToString(", "))
                Spacer(Modifier.size(8.dp))
                ButtonRow {
                    val phone = o.s("phone").filter { it.isDigit() || it == '+' }
                    GhostButton({ runCatching { ctx.startActivity(Intent(Intent.ACTION_DIAL, Uri.fromParts("tel", phone, null))) } }) { ButtonText("📞 " + t("Call")) }
                }
            }
        }
        item {
            Panel(t("Items")) {
                o.optJSONArray("items").list { getJSONObject(it) }.forEach { i ->
                    LedgerLine(itemLine(i, cur), money(i.optLong("line_minor"), cur), strong = false)
                    if (i.optLong("returned_qty") > 0) Text(t("Taken back: %s").format("${i.optLong("returned_qty")}"), color = Muted, fontSize = 13.sp)
                }
                if (o.optLong("fee_minor") > 0) LedgerLine(t("Delivery"), money(o.optLong("fee_minor"), cur), strong = false)
                LedgerLine(t("Total"), money(o.optLong("total_minor"), cur))
                if (o.optLong("credit_minor") > 0) LedgerLine(t("Taken off"), money(-o.optLong("credit_minor"), cur))
                LedgerLine(t("Paid"), money(o.optLong("paid_minor"), cur), Good)
                if (o.optLong("owed_minor") > 0) LedgerLine(t("Still to pay"), money(o.optLong("owed_minor"), cur), Warn)
                if (o.optLong("refunded_minor") > 0) LedgerLine(t("Refunded"), money(o.optLong("refunded_minor"), cur))
            }
        }
        item { Panel(t("What happened")) { Events(o.optJSONArray("events").list { getJSONObject(it) }) {} } }
    }
}

internal fun stepBody(status: String, courier: String = "", tracking: String = "", note: String = "", healthy: Boolean = false, bill: String = ""): JSONObject =
    shipBody(courier, tracking, bill).put("status", status).put("note", note).put("healthy", healthy)

internal fun shipBody(courier: String, tracking: String, bill: String): JSONObject = JSONObject().put("courier", courier).put("tracking", tracking).put("bill_no", bill)

/** Who an order goes to and where, a line for each part: the name first. */
internal fun addressOf(o: JSONObject, a: JSONObject? = o.optJSONObject("address")): List<String> = listOf(a?.s("name").orEmpty().ifEmpty { o.s("name") }, a?.s("line1").orEmpty(), a?.s("line2").orEmpty(),
    "${a?.s("city").orEmpty()} ${a?.s("postcode").orEmpty()}".trim(), a?.s("region").orEmpty()).filter { it.isNotEmpty() }

/** Asks before an order is marked delivered, once nothing is left to weigh, refund or pay. */
internal fun AppModel.deliver(o: JSONObject) {
    val cur = o.s("currency")
    when {
        o.optBoolean("to_weigh") -> Ui.sheet = { WeighForm(this, o, it) }
        o.optLong("over_minor") > 0 -> error = t("It weighed less than was paid for. Refund %s.").format(money(o.optLong("over_minor"), cur))
        o.optLong("owed_minor") > 0 -> if (canSetUp(this)) Ui.sheet = { BalanceForm(this, o, it) } else error = t("%s still pays %s.").format(o.s("name"), money(o.optLong("owed_minor"), cur))
        else -> Ui.sheet = { DeliverForm(this, o, it) }
    }
}

/** The same, from the farm's own order list, which knows a website order only by the id of its line. */
internal fun AppModel.deliverFromList(id: String) {
    viewModelScope.launch {
        val o = shopSend("GET", "/orders/$id")
        if (o.has("error")) error = o.s("error") else deliver(o)
    }
}

@Composable
private fun Events(list: List<JSONObject>, open: (String) -> Unit) = Column {
    list.forEach { e ->
        val order = e.s("order_id")
        Column(Modifier.fillMaxWidth().then(if (order.isNotEmpty()) Modifier.clickable { open(order) } else Modifier).padding(vertical = 6.dp)) {
            Text(listOf(e.s("number"), e.s("note").let { n -> if (n.isEmpty()) t(stepNames[e.s("status")] ?: e.s("status")) else said(n) }).filter { it.isNotEmpty() }.joinToString(" · "))
            Text("${at(e.optLong("at_ms"))} · ${e.s("actor")}", color = Muted, fontSize = 12.sp)
        }
    }
}

/** Fetches the invoice as a PDF and opens the phone's share sheet with it: WhatsApp, print, or any reader. */
private fun AppModel.shareInvoice(ctx: Context, order: String, number: String, credit: Boolean = false) {
    viewModelScope.launch {
        try {
            val raw = api!!.bytes("/api/farms/${farm!!.id}/shop/orders/$order/invoice?pdf=1" + if (credit) "&credit=" + Uri.encode(number) else "")
            val dir = File(ctx.cacheDir, "invoices").apply { deleteRecursively(); mkdirs() } // only ever the last one
            val file = File(dir, number.filter { it.isLetterOrDigit() || it == '-' }.ifEmpty { "invoice" } + ".pdf").apply { writeBytes(raw) }
            val uri = FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", file)
            val send = Intent(Intent.ACTION_SEND).setType("application/pdf").putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            send.clipData = android.content.ClipData.newRawUri("", uri)
            ctx.startActivity(Intent.createChooser(send, number).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        } catch (e: ApiError) { error = shopError(e.code, e.message) } catch (e: Exception) { error = t("The invoice couldn't be opened.") }
    }
}

private var labelPage: android.webkit.WebView? = null // kept until it has been handed to the printer

/** Prints the parcel's address label through Android's own print screen, which can also save it as a PDF. */
internal fun AppModel.printLabel(ctx: Context, order: String, number: String, small: Boolean) {
    viewModelScope.launch {
        try {
            val page = String(api!!.bytes("/api/farms/${farm!!.id}/shop/orders/$order/label?size=" + if (small) "4x6" else "a4"), Charsets.UTF_8)
            val print = ctx.getSystemService(Context.PRINT_SERVICE) as android.print.PrintManager
            labelPage = android.webkit.WebView(ctx).apply {
                settings.blockNetworkLoads = true
                webViewClient = object : android.webkit.WebViewClient() {
                    override fun onPageFinished(view: android.webkit.WebView, url: String?) {
                        val paper = if (small) android.print.PrintAttributes.MediaSize.NA_INDEX_4X6 else android.print.PrintAttributes.MediaSize.ISO_A4
                        val look = android.print.PrintAttributes.Builder().setMediaSize(paper).setMinMargins(android.print.PrintAttributes.Margins.NO_MARGINS).build()
                        runCatching { print.print(number, view.createPrintDocumentAdapter(number), look) }.onFailure { error = t("The label couldn't be printed.") }
                        labelPage = null
                    }
                }
                loadDataWithBaseURL(null, page, "text/html", "utf-8", null)
            }
        } catch (e: ApiError) { error = shopError(e.code, e.message) } catch (e: Exception) { error = t("The label couldn't be printed.") }
    }
}

// ---------------------------------------------------------------- the order agent

private fun androidx.compose.foundation.lazy.LazyListScope.shopLog(m: AppModel) {
    val r = m.shop.log
    if (r == null) { item { Loading() }; return }
    item { Panel { Text(t("Every 15 seconds the agent frees carts that ran out of time, takes expired food off the website, checks payments, looks for late orders and wrong stock, and emails customers."), color = Muted) } }
    if (r.optJSONArray("alerts").list { it }.isEmpty()) item { Panel { Text("✅ " + t("Nothing is late and the stock agrees."), color = Good) } }
    if (!r.optBoolean("email_ready")) item { Panel { Text("✉️ " + t("Email isn't set up on the laptop, so messages wait unsent."), color = Warn) } }
    val events = r.optJSONArray("events").list { getJSONObject(it) }
    item { Panel(t("Latest steps")) { if (events.isEmpty()) Text(t("Orders will show here step by step."), color = Muted) else Events(events.take(40)) { m.open(Page.ShopOrder(it)) } } }
    val mails = r.optJSONArray("emails").list { getJSONObject(it) }
    item {
        Panel(t("Emails to customers")) {
            if (mails.isEmpty()) Text(t("No emails yet."), color = Muted)
            mails.take(40).forEach { e -> MailRow(e) }
        }
    }
}

@Composable
private fun MailRow(e: JSONObject) {
    var open by remember(e.optLong("created_ms")) { mutableStateOf(false) }
    val state = mapOf("sent" to "✅ Sent", "queued" to "⏳ Waiting", "failed" to "⚠️ Not sent")[e.s("status")] ?: e.s("status")
    Column(Modifier.fillMaxWidth().clickable { open = !open }.padding(vertical = 6.dp)) {
        Text(e.s("subject"), fontWeight = FontWeight.SemiBold)
        Text("${e.s("to")} · ${at(e.optLong("created_ms"))} · ${t(state)}", color = Muted, fontSize = 12.sp)
        if (open) Text(e.s("body") + if (e.s("error").isNotEmpty()) "\n\n" + e.s("error") else "", fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp))
    }
}

// ---------------------------------------------------------------- setup

internal val weekdays = listOf("Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday")

private fun androidx.compose.foundation.lazy.LazyListScope.shopSetup(m: AppModel, d: JSONObject) {
    val s = d.optJSONObject("settings") ?: JSONObject()
    val cur = m.farm?.currency ?: "INR"
    val open = d.optBoolean("open")
    item {
        Panel(t("The shop")) {
            LedgerLine(t("Shop name"), "", strong = false); Text(d.s("name"), fontWeight = FontWeight.SemiBold)
            if (s.s("tagline").isNotEmpty()) Text(s.s("tagline"), color = Muted)
            Spacer(Modifier.size(8.dp))
            ButtonRow {
                PopButton({ Ui.sheet = { ShopSettingsForm(m, d, it) } }) { ButtonText("✏️ " + t("Edit")) }
                GhostButton({ Ui.sheet = { OpenShopForm(m, d, it) } }) { ButtonText(t(if (open) "Close the shop" else "Open the shop")) }
            }
        }
    }
    val zones = d.optJSONArray("zones").list { getJSONObject(it) }
    val slots = d.optJSONArray("slots").list { getJSONObject(it) }
    fun save(z: List<JSONObject>, x: List<JSONObject>, done: String) = m.shopDo("PUT", "/delivery", deliveryBody(z, x), done)
    item {
        Panel(t("Where you deliver")) {
            Text(t("Anything not covered here can still be collected from the farm."), color = Muted, fontSize = 13.sp)
            zones.forEachIndexed { i, z ->
                Column(Modifier.padding(vertical = 8.dp)) {
                    Text(z.s("prefixes"), fontWeight = FontWeight.SemiBold)
                    Text(listOfNotNull(categoryName(d, z.s("category")), t("Fee %s").format(money(z.optLong("fee_minor"), cur)), z.optLong("free_minor").takeIf { it > 0 }?.let { t("free above %s").format(money(it, cur)) }).joinToString(" · "), color = Muted, fontSize = 13.sp)
                    ButtonRow {
                        GhostButton({ Ui.sheet = { c -> ZoneForm(m, d, z, { n -> save(zones.toMutableList().also { it[i] = n }, slots, t("Delivery saved")) }, c) } }) { ButtonText("✏️ " + t("Edit")) }
                        GhostButton({ save(zones.filterIndexed { k, _ -> k != i }, slots, t("Removed")) }) { ButtonText("✕ " + t("Remove")) }
                    }
                }
            }
            GhostButton({ Ui.sheet = { c -> ZoneForm(m, d, null, { n -> save(zones + n, slots, t("Delivery saved")) }, c) } }) { ButtonText("＋ " + t("Add an area")) }
        }
    }
    item {
        Panel(t("Delivery and pickup times")) {
            slots.forEachIndexed { i, x ->
                Column(Modifier.padding(vertical = 8.dp)) {
                    Text(t(weekdays[x.optInt("weekday").coerceIn(0, 6)]) + ", ${x.s("from")} – ${x.s("to")}", fontWeight = FontWeight.SemiBold)
                    Text(t(if (x.s("mode") == "pickup") "Pickup or farm visit" else "Delivery") + " · " + t("up to %d orders").format(x.optInt("capacity")), color = Muted, fontSize = 13.sp)
                    ButtonRow {
                        GhostButton({ Ui.sheet = { c -> SlotForm(x, { n -> save(zones, slots.toMutableList().also { it[i] = n }, t("Delivery saved")) }, c) } }) { ButtonText("✏️ " + t("Edit")) }
                        GhostButton({ save(zones, slots.filterIndexed { k, _ -> k != i }, t("Removed")) }) { ButtonText("✕ " + t("Remove")) }
                    }
                }
            }
            GhostButton({ Ui.sheet = { c -> SlotForm(null, { n -> save(zones, slots + n, t("Delivery saved")) }, c) } }) { ButtonText("＋ " + t("Add a time")) }
        }
    }
    item {
        Panel(t("Connections")) {
            listOf("Real payments (Razorpay)" to (d.s("payments") != "sandbox"), "Email" to d.optBoolean("email_ready"), "Sign in with Google" to d.optBoolean("google"), "Sign in with Instagram" to d.optBoolean("instagram"))
                .forEach { (name, on) -> LedgerLine(t(name), t(if (on) "Ready" else "Not set"), if (on) Good else Muted, strong = false) }
            Text(t("Keys are set on the laptop, never here."), color = Muted, fontSize = 13.sp)
        }
    }
}

internal fun categoryName(d: JSONObject, id: String): String =
    if (id.isEmpty()) t("Everything except live animals") else t(d.optJSONArray("categories").list { getJSONObject(it) }.firstOrNull { it.s("id") == id }?.s("name") ?: id)

internal fun deliveryBody(zones: List<JSONObject>, slots: List<JSONObject>): JSONObject = JSONObject()
    .put("zones", JSONArray(zones.map { z -> JSONObject().put("id", "").put("category", z.s("category")).put("prefixes", z.s("prefixes")).put("fee_minor", z.optLong("fee_minor")).put("free_minor", z.optLong("free_minor")) }))
    .put("slots", JSONArray(slots.map { x -> JSONObject().put("id", "").put("mode", x.s("mode")).put("weekday", x.optInt("weekday")).put("from", x.s("from")).put("to", x.s("to")).put("capacity", x.optInt("capacity")) }))
