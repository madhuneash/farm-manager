package app.farmmanager

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.net.URLEncoder

// Sell elsewhere: which online markets take each product, whether its photos are right, and the words ready to post.
// The laptop keeps it all and its agent does the checking; the farmer always presses Post in the market itself.

/** What each market also asks for: the detail's name on the laptop, and its question here. */
internal val marketDetails = mapOf(
    "amazon" to listOf("brand" to "Brand", "mrp" to "Maximum retail price printed on the pack", "net_weight" to "Net weight or volume", "barcode" to "Barcode number, if it has one"),
    "indiamart" to listOf("min_order" to "Smallest order"),
)

internal fun marketsBusy(v: JSONObject): Boolean {
    val ask = v.optBoolean("can_ask")
    val ideas = v.optJSONArray("ideas").list { getJSONObject(it) }.flatMap { g -> g.optJSONArray("items").list { getJSONObject(it) } }
    return ideas.any { it.s("status") == "looking" } || v.optJSONArray("products").list { getJSONObject(it) }.any { p ->
        p.s("status") == "looking" || p.optJSONArray("posts").list { getJSONObject(it) }.any { it.optBoolean("writing") || it.optJSONObject("remote")?.s("state") == "sending" } ||
            p.optJSONArray("photos").list { getJSONObject(it) }.any { it.s("status") == "looking" || (ask && it.s("status").isEmpty()) }
    }
}

/** Everything to paste into a market's form, with the credit of any sample picture. */
internal fun marketText(title: String, body: String, details: List<Pair<String, String>>, credits: List<String>): String =
    (listOf(title.trim(), "", body.trim()) + details.filter { it.second.isNotBlank() }.map { (n, v) -> "${n.substringBefore(',')}: ${v.trim()}" } + credits.filter { it.isNotEmpty() }.distinct()).joinToString("\n").trim()

/** Sends something to the laptop and shows the page it answers with. Returns what went wrong, or null. */
internal suspend fun AppModel.marketSend(method: String, path: String, body: JSONObject? = null): String? {
    val r = shopSend(method, path, body)
    if (r.has("error")) return r.s("error")
    if (r.has("markets")) { shop.markets = r; return null }
    return shopSend("GET", "/markets").let { if (it.has("error")) it.s("error") else { shop.markets = it; null } }
}

private fun answerOf(a: String) = when (a) { "yes" -> "✅" to "Can sell"; "no" -> "⛔" to "Not allowed"; else -> "⚠️" to "Check first" }
private fun JSONObject.rows(key: String) = optJSONArray(key).list { getJSONObject(it) }
private fun JSONObject.words(key: String) = optJSONArray(key).list { getString(it) }
private fun JSONObject.verdict(market: String) = rows("verdicts").firstOrNull { it.s("market") == market } ?: JSONObject()
private fun JSONObject.post(market: String) = rows("posts").firstOrNull { it.s("market") == market }

@Composable
private fun LinkText(text: String, url: String) {
    val ctx = LocalContext.current
    Text(text, Modifier.clickable { openLink(ctx, url) }.padding(vertical = 6.dp), fontSize = 13.sp, color = MaterialTheme.colorScheme.primary, textDecoration = TextDecoration.Underline)
}

internal fun LazyListScope.sellElsewhere(m: AppModel) {
    val v = m.shop.markets
    if (v == null) { item { Loading() }; return }
    item(key = "watch") {
        // While the agent works the page asks again by itself.
        LaunchedEffect(v) { if (marketsBusy(v)) { delay(5000); m.marketSend("GET", "/markets") } }
        if (!v.optBoolean("can_ask")) Panel { Text("ℹ️ " + t("The fixed rules are used here. Set up an AI model on the laptop and the agent also checks each product and photo."), fontSize = 13.sp, color = Muted) }
    }
    val parts = listOf(Part("products", "In your shop", v.rows("products")), Part("ideas", "More to sell", v.rows("ideas")), Part("accounts", "Your accounts", v.rows("markets")))
    val part = parts.firstOrNull { it.id == Ui.parts["markets"] } ?: parts[0]
    item(key = "tabs") { PartTabs("markets", parts, part) }
    when (part.id) {
        "products" -> if (part.rows.isEmpty()) item { EmptyState("🌐", t("Put a product in your shop first. Then you can see where else it can be sold.")) }
            else items(part.rows, key = { "p" + it.s("listing_id") }) { MarketProduct(m, v, it) }
        "ideas" -> if (part.rows.isEmpty()) item { EmptyState("🌱", t("Add animals, crops or house plants. Everything that can be sold from them is then listed here.")) }
            else {
                val kinds = listOf("animal" to "Animals", "crop" to "Crops", "houseplant" to "House plants").map { (k, name) -> Part(k, name, part.rows.filter { (if (it.s("kind") == "bees") "animal" else it.s("kind").ifEmpty { "crop" }) == k }) }.filter { it.rows.isNotEmpty() }
                val kind = kinds.firstOrNull { it.id == Ui.parts["ideas"] } ?: kinds[0]
                if (kinds.size > 1) item(key = "ideas") { PartTabs("ideas", kinds, kind) }
                items(kind.rows, key = { "i" + it.s("kind") + it.s("crop") }) { g ->
                Panel((if (g.s("icon").isNotEmpty()) g.s("icon") + " " else "") + (if (g.s("kind").let { it.isEmpty() || it == "crop" }) t("From your %s").format(t(g.s("crop")).lowercase()) else t(g.s("crop")))) { g.rows("items").forEach { Idea(m, v, it) } }
            } }
        else -> items(part.rows, key = { "a" + it.s("id") }) { MarketAccount(m, v, it) }
    }
}

@Composable
private fun MarketProduct(m: AppModel, v: JSONObject, p: JSONObject) = Panel {
    val photos = p.rows("photos")
    Row(verticalAlignment = Alignment.CenterVertically) {
        if (photos.isNotEmpty()) ShopPhoto(m, photos[0].s("id"), Modifier.size(52.dp).clip(RoundedCornerShape(12.dp))) else Text(p.s("icon").ifEmpty { shopIcons[p.s("category")] ?: "🌾" }, fontSize = 30.sp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(p.s("name"), style = MaterialTheme.typography.titleMedium)
            Text(if (p.optLong("price") > 0) money(p.optLong("price"), m.farm?.currency ?: "INR") + " / " + p.s("unit") else t("No price yet"), color = Muted, fontSize = 13.sp)
        }
    }
    if (p.s("take_down").isNotEmpty()) Text("👀 " + said(p.s("take_down")) + " " + t("Take it down where you posted it: %s.").format(v.rows("markets").filter { p.post(it.s("id"))?.s("status") == "posted" }.joinToString(", ") { it.s("name") }), color = Warn, fontSize = 13.sp)
    photos.firstOrNull { it.optJSONObject("check")?.s("match") == "no" }?.let { Text("⛔ " + t("A photo doesn't show this product. It shows: %s").format(it.getJSONObject("check").s("shows")), color = Bad, fontSize = 13.sp) }
    if (photos.isEmpty()) Text("📷 " + t("It has no photo yet. Every market needs one."), color = Warn, fontSize = 13.sp)
    v.rows("markets").forEach { k ->
        val no = p.verdict(k.s("id")).s("answer") == "no"
        Answer(k, p.verdict(k.s("id")))
        if (!no) {
            val status = p.post(k.s("id"))?.s("status")
            val open = { Ui.sheet = { MarketSheet(m, p.s("listing_id"), k.s("id"), it) } }
            val name = when (status) { "posted" -> "✓ " + t("Posted"); "draft", "ready" -> t("Continue"); else -> t("Prepare") }
            Row(Modifier.padding(start = 34.dp, bottom = 6.dp)) { if (status == "posted") GhostButton(open) { ButtonText(name) } else PopButton(open) { ButtonText(name) } }
        }
    }
    AgentSays(m, v, p)
}

@Composable
private fun Answer(market: JSONObject, a: JSONObject) {
    val (icon, word) = answerOf(a.s("answer"))
    Row(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
        Text(market.s("icon"), Modifier.widthIn(min = 34.dp).padding(end = 6.dp), fontSize = 20.sp)
        Column(Modifier.weight(1f)) {
            Text(market.s("name"), fontWeight = FontWeight.SemiBold)
            Text("$icon " + t(word) + ". " + said(a.s("why")), fontSize = 13.sp, color = if (a.s("answer") == "check") Warn else Muted)
            if (a.s("source").startsWith("https://")) LinkText(t("See the rule"), a.s("source"))
        }
    }
}

@Composable
private fun AgentSays(m: AppModel, v: JSONObject, p: JSONObject) {
    if (p.s("status") == "looking") { Text("🔎 " + t("The agent is checking the markets' rules. It can take several minutes."), fontSize = 13.sp, color = Muted); return }
    if (p.s("status") == "failed") Text(t("The agent couldn't check it: %s").format(said(p.s("error"))), color = Warn, fontSize = 13.sp)
    if (p.s("what").isNotEmpty()) Text("🤖 " + p.s("what"), color = Muted, fontSize = 13.sp)
    if (p.words("papers").isNotEmpty()) Text("📄 " + t("Papers to have: %s").format(p.words("papers").joinToString(", ")), fontSize = 13.sp)
    p.words("tips").forEach { Text("• $it", fontSize = 13.sp) }
    p.rows("sources").take(4).filter { it.s("url").startsWith("https://") }.forEach { LinkText(it.s("title").ifEmpty { it.s("url") }, it.s("url")) }
    if (v.optBoolean("can_ask")) GhostButton({
        m.viewModelScope.launch { m.marketSend("POST", "/markets/check", JSONObject().put("name", p.s("name")).put("category", p.s("category")).put("again", true))?.let { m.error = it } }
    }, Modifier.padding(top = 6.dp)) { ButtonText("🔎 " + t(if (p.s("status") == "done") "Check again" else "Ask the agent")) }
}

@Composable
private fun Idea(m: AppModel, v: JSONObject, i: JSONObject) {
    var open by remember(i.s("name")) { mutableStateOf(false) }
    val good = v.rows("markets").filter { i.verdict(it.s("id")).s("answer") != "no" }
    OpenRow(if (open) "▾" else "▸", i.s("name") + if (i.s("needs").isNotEmpty()) " (" + t("needs %s").format(t(i.s("needs"))) + ")" else "", if (good.isEmpty()) t("Not allowed on any of these") else good.joinToString(", ") { it.s("name") }) { open = !open }
    if (!open) return
    v.rows("markets").forEach { Answer(it, i.verdict(it.s("id"))) }
    AgentSays(m, v, i)
    PopButton({ Ui.sheet = { if (i.s("plot_id").isNotEmpty()) SellSheet(m, "plot" to i.s("plot_id"), it) else SellSheet(m, null, it, i) } }, Modifier.padding(vertical = 8.dp)) { ButtonText("＋ " + t("Put it in your shop"), "＋ " + t("Sell it")) }
}

@Composable
private fun MarketAccount(m: AppModel, v: JSONObject, k: JSONObject) = Panel(k.s("icon") + " " + k.s("name")) {
    val done = v.optJSONObject("done")?.words(k.s("id")).orEmpty()
    val steps = k.rows("steps")
    Text(said(k.s("about")), color = Muted, fontSize = 13.sp)
    Text(t("You need:"), Modifier.padding(top = 8.dp), fontWeight = FontWeight.SemiBold)
    k.words("need").forEach { Text("• " + said(it), fontSize = 13.sp) }
    Spacer(Modifier.height(8.dp))
    steps.forEachIndexed { n, s ->
        val on = s.s("id") in done
        val tick = { m.viewModelScope.launch { m.marketSend("PUT", "/markets/steps", JSONObject().put("market", k.s("id")).put("step", s.s("id")).put("done", !on))?.let { m.error = it } }; Unit }
        TickRow(on, { tick() }) {
            Column {
                Text("${n + 1}. " + said(s.s("text")))
                if (s.s("url").isNotEmpty()) LinkText(t("Open the page"), s.s("url"))
            }
        }
    }
    if (k.optJSONArray("connect") != null && v.optBoolean("can_find")) Connection(m, v, k)
    Text(if (done.size >= steps.size) "✅ " + t("Your account is ready.") else t("You make the account yourself, because only you can prove who you are."), Modifier.padding(top = 8.dp), fontSize = 13.sp, color = Muted)
    Text(said(k.s("how")), fontSize = 13.sp, color = Muted)
}

/** The connected account, if there is one. */
internal fun JSONObject.account(market: String) = rows("accounts").firstOrNull { it.s("market") == market }

/** Whether an account is connected, and the forms to connect it. */
@Composable
private fun Connection(m: AppModel, v: JSONObject, k: JSONObject) {
    var open by remember { mutableStateOf("") }
    val a = v.account(k.s("id"))
    val door = v.s("photo_door").isNotEmpty()
    Column(Modifier.padding(top = 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (a != null) {
            Text((if (a.s("error").isEmpty()) "✅ " else "⚠️ ") + t("Connected: %s").format(a.s("name")), fontWeight = FontWeight.SemiBold)
            if (a.s("error").isNotEmpty()) Text(said(a.s("error")) + ". " + t("Connect it again."), color = Warn, fontSize = 13.sp)
            if (!door) Text(t("One thing is missing: the public photo address."), color = Warn, fontSize = 13.sp)
        }
        ButtonRow {
            GhostButton({ open = "keys" }) { ButtonText("🔗 " + t(if (a == null) "Connect for one-press posting" else "Change the connection"), "🔗 " + t("Connect")) }
            if (a != null) GhostButton({ open = "door" }) { ButtonText("🌐 " + t("Photo address")) }
        }
    }
    if (open == "keys") ConnectSheet(m, k, a != null) { open = "" }
    if (open == "door") DoorSheet(m, v.s("photo_door")) { open = "" }
}

/** The codes the farmer copies from the market. They go to the laptop, which keeps them encrypted; the phone keeps nothing. */
@Composable
internal fun ConnectSheet(m: AppModel, k: JSONObject, have: Boolean, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    val keys = remember { mutableStateMapOf<String, String>() }
    var problem by remember { mutableStateOf<String?>(null) }
    var working by remember { mutableStateOf(false) }
    val path = "/markets/accounts/${k.s("id")}"
    fun go(say: String, job: suspend () -> String?) { if (!working) scope.launch { working = true; problem = job(); working = false; if (problem == null) { m.message = say; close() } } }
    FormSheet(close, title = { Text(k.s("icon") + " " + t("Connect %s").format(k.s("name"))) },
        confirmButton = { PopButton({ go(t("%s is connected").format(k.s("name"))) { m.marketSend("PUT", path, JSONObject().put("keys", JSONObject(keys.toMap()))) } }, enabled = !working && k.rows("keys").all { !keys[it.s("id")].isNullOrBlank() }) { ButtonText(t("Check and save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } }, text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                k.rows("connect").forEachIndexed { n, s ->
                    Text("${n + 1}. " + said(s.s("text")), fontSize = 14.sp)
                    if (s.s("url").isNotEmpty()) LinkText(t("Open the page"), s.s("url"))
                }
                k.rows("keys").forEach { f ->
                    InputField(keys[f.s("id")].orEmpty(), { keys[f.s("id")] = it.trim() }, Modifier.fillMaxWidth(), label = { Text(said(f.s("name"))) }, singleLine = true, visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                }
                problem?.let { Text("⚠️ $it", color = Bad) }
                Text(t("These codes are kept encrypted on your laptop and are never shown again. Nothing is posted until you press Post."), color = Muted, fontSize = 13.sp)
                if (have) GhostButton({ go(t("Connection removed")) { m.marketSend("DELETE", path) } }, enabled = !working) { ButtonText(t("Remove the connection"), t("Remove")) }
            }
        })
}

@Composable
internal fun DoorSheet(m: AppModel, now: String, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    var base by remember { mutableStateOf(now) }
    var problem by remember { mutableStateOf<String?>(null) }
    var working by remember { mutableStateOf(false) }
    FormSheet(close, title = { Text("🌐 " + t("Photo address")) },
        confirmButton = { PopButton({ scope.launch { working = true; problem = m.marketSend("PUT", "/markets/photo-door", JSONObject().put("base", base.trim())); working = false; if (problem == null) { m.message = t("Saved"); close() } } }, enabled = !working) { ButtonText(t("Check and save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } }, text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(t("Amazon and Instagram don't take a photo from here: they fetch it from a public address. Your laptop has a small page for that on port 8092. It shows only photos you post, each under a secret address that stops working by itself."), fontSize = 14.sp)
                Text(t("A tunnel makes that one page public, for example Tailscale Funnel. Nothing else of your farm is opened. Your laptop must be on when you post."), fontSize = 14.sp)
                InputField(base, { base = it }, Modifier.fillMaxWidth(), label = { Text(t("Public address")) }, placeholder = { Text("https://") }, supportingText = { Text(t("Leave it empty to turn it off")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri))
                problem?.let { Text("⚠️ $it", color = Bad) }
            }
        })
}

private fun picture(data: String): ImageBitmap? = runCatching { Base64.decode(data.substringAfter(','), Base64.DEFAULT).let { BitmapFactory.decodeByteArray(it, 0, it.size) }?.asImageBitmap() }.getOrNull()

/** One product for one market: its photos, its words, and sending it on its way. */
@Composable
internal fun MarketSheet(m: AppModel, listing: String, market: String, close: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val v = m.shop.markets ?: return
    val p = v.rows("products").firstOrNull { it.s("listing_id") == listing } ?: return
    val k = v.rows("markets").first { it.s("id") == market }
    val d = p.post(market)
    val a = p.verdict(market)
    var problem by remember { mutableStateOf<String?>(null) }
    var working by remember { mutableStateOf(false) }
    var title by remember(d?.s("title")) { mutableStateOf(d?.s("title").orEmpty()) }
    var body by remember(d?.s("body")) { mutableStateOf(d?.s("body").orEmpty()) }
    var url by remember(d?.s("url")) { mutableStateOf(d?.s("url").orEmpty()) }
    val fields = marketDetails[market].orEmpty().filter { it.first != "mrp" || m.inIndia } // only India prints one on every pack
    val kept = d?.optJSONObject("details")
    val details = remember(kept?.toString()) { mutableStateMapOf<String, String>().apply { fields.forEach { (f, _) -> put(f, kept?.s(f).orEmpty()) }
        if (market == "amazon") { put("price", kept?.s("price").orEmpty().ifEmpty { plain(p.optLong("price"), "INR") }); put("offer", kept?.s("offer").orEmpty().ifEmpty { p.optLong("available").toString() }) } } }
    val far = d?.optJSONObject("remote") ?: JSONObject()
    val plan = far.optJSONObject("amazon") ?: JSONObject()
    val mine = v.account(market)
    val can = v.optBoolean("can_find") && k.optJSONArray("connect") != null
    val linked = can && mine != null && mine.s("error").isEmpty()
    val up = d?.s("status") == "posted"
    val door = v.s("photo_door").isNotEmpty()
    val more = remember(plan.toString()) { mutableStateMapOf<String, String>().apply { plan.optJSONObject("more")?.let { o -> o.keys().forEach { put(it, o.s(it)) } } } }
    var kind by remember(plan.s("type")) { mutableStateOf(plan.s("type")) }
    var joining by remember { mutableStateOf("") }
    var sure by remember { mutableStateOf(false) }
    var fixing by remember { mutableStateOf<JSONObject?>(null) }
    var finding by remember { mutableStateOf(false) }
    fun go(job: suspend () -> String?) { if (!working) scope.launch { working = true; problem = null; problem = job(); working = false } }
    val picker = rememberPhotoPicker { photo -> go { m.marketSend("POST", "/listings/$listing/photos", JSONObject().put("data", photo.base64)) } }
    LaunchedEffect(Unit) { if (d == null || d.s("status") == "down") m.marketSend("POST", "/markets/prepare", JSONObject().put("listing_id", listing).put("market", market).put("write", false))?.let { problem = it } }
    LaunchedEffect(v) { if (marketsBusy(v)) { delay(5000); m.marketSend("GET", "/markets") } }
    fixing?.let { x -> return FixPhoto(m, v, x) { fixing = null } }
    if (finding) return OpenPictures(m, p) { finding = false }

    fun filled(status: String) = JSONObject().put("listing_id", listing).put("market", market).put("status", status).put("title", title).put("body", body)
        .put("details", JSONObject(details.toMap())).put("url", url).put("sure", sure)
    suspend fun save(status: String): String? = m.marketSend("PUT", "/markets/posts", filled(status))
    fun checkAmazon(same: String) = go { m.marketSend("POST", "/markets/amazon/check", filled("ready").put("same", same).put("type", kind).put("more", JSONObject(more.toMap()))) }
    suspend fun sharePhoto(app: String?) {
        val id = p.rows("photos").firstOrNull()?.s("id") ?: return
        val uri = withContext(Dispatchers.IO) {
            val f = File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("product.jpg")
            f.writeBytes(m.api!!.bytes("/api/farms/${m.farm!!.id}/shop/photos/$id"))
            FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", f)
        }
        val send = Intent(Intent.ACTION_SEND).setType("image/jpeg").putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        if (app != null && runCatching { ctx.startActivity(Intent(send).setPackage(app)) }.isSuccess) return
        ctx.startActivity(Intent.createChooser(send, t("Share the photo")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
    fun sharing(app: String?) = go { runCatching { sharePhoto(app) }.exceptionOrNull()?.let { t("No answer. Check the connection and try again.") } }

    if (joining == "keys") return ConnectSheet(m, k, mine != null) { joining = "" }
    if (joining == "door") return DoorSheet(m, v.s("photo_door")) { joining = "" }

    FormSheet(close, title = { Text(k.s("icon") + " " + t("Sell on %s").format(k.s("name"))) }, confirmButton = {}, dismissButton = { TextButton(close) { ButtonText(t("Close")) } }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            MicroHeader("1. " + t("Photos"))
            val photos = p.rows("photos")
            if (photos.isEmpty()) Text(t("Add at least one photo of the product."), color = Warn)
            photos.forEach { x -> PhotoVerdict(m, v, x, working, { fixing = x }) { path, method -> go { m.marketSend(method, path, if (method == "DELETE") null else JSONObject()) } } }
            ButtonRow {
                GhostButton({ picker.camera() }, enabled = !working) { ButtonText("📷 " + t("Take a photo")) }
                GhostButton({ picker.gallery() }, enabled = !working) { ButtonText("🖼️ " + t("Choose")) }
                if (v.optBoolean("can_find")) GhostButton({ finding = true }, enabled = !working) { ButtonText("🌍 " + t("Find a free picture"), "🌍 " + t("Free picture")) }
            }
            picker.problem?.let { Text(it, color = Bad) }

            MicroHeader("2. " + t("Words"))
            if (d == null) Text(t("Getting it ready…"), color = Muted) else {
                if (d.optBoolean("writing")) Text("✍️ " + t("The agent is writing. You can wait, or change the words yourself."), fontSize = 13.sp)
                if (d.s("error").isNotEmpty()) Text(said(d.s("error")), color = Warn, fontSize = 13.sp)
                InputField(title, { title = it }, Modifier.fillMaxWidth(), label = { Text(t("Title")) }, supportingText = { Text("${title.length} / ${k.optInt("title_max")}") })
                InputField(body, { body = it }, Modifier.fillMaxWidth(), label = { Text(t("Description")) }, minLines = 3)
                fields.forEach { (f, name) -> InputField(details[f].orEmpty(), { details[f] = it }, Modifier.fillMaxWidth(), label = { Text(t(name)) }, singleLine = true) }
                if (v.optBoolean("can_ask") && !d.optBoolean("writing") && d.s("status") == "draft") GhostButton({ go { m.marketSend("POST", "/markets/prepare", JSONObject().put("listing_id", listing).put("market", market).put("write", true)) } }, enabled = !working) { ButtonText("✍️ " + t("Let the agent write it"), "✍️ " + t("Agent writes it")) }

                MicroHeader("3. " + t("Post it"))
                Text(said(k.s("how")), color = Muted, fontSize = 13.sp)
                if (a.s("answer") == "check") { Text("⚠️ " + said(a.s("why")), color = Warn, fontSize = 13.sp); if (a.s("source").startsWith("https://")) LinkText(t("See the rule"), a.s("source")) }
                TickRow(sure, { sure = it }) { Text(t("I looked at the photo and the market's rules myself")) }
                if (can) Posting(k, p, far, plan, details, more, kind, { kind = it }, linked, door, up, working, mine, { joining = it }, ::checkAmazon)
                problem?.let { Text("⚠️ $it", color = Bad) }
                if (linked && !up) {
                    val ready = far.s("state") == "checked"
                    val idle = !working && far.s("state") != "sending"
                    if (market == "amazon") { if (ready) GhostButton({ checkAmazon(plan.s("same")) }, Modifier.fillMaxWidth(), enabled = idle) { ButtonText("🔎 " + t("Check with Amazon")) } else PopButton({ checkAmazon(plan.s("same")) }, Modifier.fillMaxWidth(), enabled = idle) { ButtonText("🔎 " + t("Check with Amazon")) } }
                    if (market != "amazon" || ready) PopButton({ go { m.marketSend("POST", "/markets/publish", filled("ready")) } }, Modifier.fillMaxWidth(), enabled = idle && (market == "amazon" || door)) { ButtonText("🚀 " + t("Post to %s").format(k.s("name"))) }
                    Text(t("Or do it by hand:"), color = Muted, fontSize = 13.sp)
                }
                if (!up || far.s("state") != "live") ByHand(linked, {
                    go {
                        save("ready") ?: run {
                            val text = marketText(title, body, fields.map { (f, n) -> n to details[f].orEmpty() }, p.rows("photos").map { it.s("credit") })
                            (ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("product", text))
                            m.message = t("Words copied. Paste them into %s.").format(k.s("name"))
                            if (market == "instagram") runCatching { sharePhoto("com.instagram.android") }.exceptionOrNull()?.let { t("No answer. Check the connection and try again.") }
                            else { openLink(ctx, k.s("open")); null }
                        }
                    }
                }, !working) { ButtonText("📋 " + t("Copy and open %s").format(k.s("name")), "📋 " + t("Copy and open")) }
                if (photos.isNotEmpty() && market != "instagram") GhostButton({ sharing(null) }, enabled = !working) { ButtonText("📤 " + t("Share the photo")) }
                InputField(url, { url = it }, Modifier.fillMaxWidth(), label = { Text(t("Link to your post, if you have it")) }, singleLine = true)
                ButtonRow {
                    GhostButton({ go { save("posted").also { if (it == null) m.message = t("Marked as posted") } } }, enabled = !working) { ButtonText("✓ " + t("I posted it")) }
                    if (d.s("status") == "posted") GhostButton({ go { save("down").also { if (it == null) m.message = t("Marked as taken down") } } }, enabled = !working) { ButtonText(t("I took it down")) }
                    else GhostButton({ go { save("draft").also { if (it == null) m.message = t("Saved") } } }, enabled = !working) { ButtonText(t("Save for later")) }
                }
            }
        }
    })
}

/** Copying by hand is the main way only when no account is connected. */
@Composable
private fun ByHand(quiet: Boolean, press: () -> Unit, enabled: Boolean, words: @Composable RowScope.() -> Unit) =
    if (quiet) GhostButton(press, Modifier.fillMaxWidth(), enabled = enabled) { words() } else PopButton(press, Modifier.fillMaxWidth(), enabled = enabled) { words() }

/** Posting from here with the farmer's own account: what the market asks, and how the post stands there. */
@Composable
private fun Posting(k: JSONObject, p: JSONObject, far: JSONObject, plan: JSONObject, details: MutableMap<String, String>, more: MutableMap<String, String>, kind: String, pickKind: (String) -> Unit,
                    linked: Boolean, door: Boolean, up: Boolean, working: Boolean, mine: JSONObject?, join: (String) -> Unit, check: (String) -> Unit) {
    val amazon = k.s("id") == "amazon"
    val name = k.s("name")
    if (up) {
        if (far.s("state") != "live") return
        Text("✅ " + t("It is on %s.").format(name) + if (amazon) " " + t("%d can be bought there.").format(far.optLong("offer")) else "", fontWeight = FontWeight.SemiBold)
        if (far.s("note").isNotEmpty()) Text(said(far.s("note")), color = Muted, fontSize = 13.sp)
        plan.words("issues").forEach { Text("• $it", color = Warn, fontSize = 13.sp) }
        return Text(t(if (amazon) "When your shop has fewer than this, the number on Amazon is lowered by itself. Sales on Amazon don't come back here yet: enter them yourself." else "Instagram lets only you delete a post. Do that in Instagram, then press I took it down."), color = Muted, fontSize = 13.sp)
    }
    if (!linked) {
        Text(if (mine != null) "⚠️ " + said(mine.s("error")) else t("Connect your %s account once, and post from here with one press.").format(name), fontSize = 13.sp)
        return GhostButton({ join("keys") }) { ButtonText("🔗 " + t("Connect %s").format(name)) }
    }
    if (amazon) {
        InputField(details["price"].orEmpty(), { details["price"] = it }, Modifier.fillMaxWidth(), label = { Text(t("Price on Amazon (₹)")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
        InputField(details["offer"].orEmpty(), { details["offer"] = it }, Modifier.fillMaxWidth(), label = { Text(t("How many to offer")) }, supportingText = { Text(t("Your shop has %d").format(p.optLong("available"))) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
        plan.optJSONObject("found")?.takeIf { plan.s("same").isEmpty() }?.let { f ->
            Text(t("This barcode is on Amazon already:") + " " + f.s("title").ifEmpty { f.s("asin") })
            LinkText(t("Open the page"), "https://www.amazon.in/dp/" + f.s("asin"))
            Text(t("Is it exactly the same product and brand?"), fontWeight = FontWeight.SemiBold)
            ButtonRow { GhostButton({ check("yes") }, enabled = !working) { ButtonText(t("Yes, the same")) }; GhostButton({ check("no") }, enabled = !working) { ButtonText(t("No")) } }
        }
        val types = plan.rows("types")
        if (types.isNotEmpty()) PickField(t("What kind of product is it?"), kind, types.map { Choice(it.s("id"), it.s("name")) }, onPick = pickKind)
        val needs = plan.rows("needs")
        if (needs.isNotEmpty()) MicroHeader(t("Amazon also asks"))
        needs.forEach { n ->
            val id = n.s("id")
            val offers = n.rows("options")
            if (offers.isEmpty()) InputField(more[id].orEmpty(), { more[id] = it }, Modifier.fillMaxWidth(), label = { Text(said(n.s("name"))) }, singleLine = true)
            else { if (n.s("name").length > 30) Text(said(n.s("name"))); PickField(if (n.s("name").length > 30) t("Choose") else said(n.s("name")), more[id].orEmpty(), offers.map { Choice(it.s("id"), said(it.s("name"))) }) { more[id] = it } }
            if (n.s("hint").isNotEmpty()) Text(said(n.s("hint")), color = Muted, fontSize = 13.sp)
        }
        val hard = plan.words("hard")
        if (hard.isNotEmpty()) Text(t("Amazon also wants %s. Farm Manager can't ask for these yet: use Seller Central for this product.").format(hard.joinToString()), color = Warn, fontSize = 13.sp)
        if (far.s("state") == "checked") Text("✅ " + t("Amazon finds nothing wrong. You can post it now."), color = Good)
    }
    plan.words("issues").forEach { Text("• $it", color = Warn, fontSize = 13.sp) }
    if (far.s("note").isNotEmpty()) Text(said(far.s("note")), color = if (far.s("state") == "failed") Bad else Muted, fontSize = 13.sp)
    if (!amazon && !door) { Text(t("Set up the public photo address first."), color = Warn, fontSize = 13.sp); GhostButton({ join("door") }) { ButtonText("🌐 " + t("Photo address")) } }
    if (far.s("state") == "sending") Text("⏳ " + t("Posting to %s…").format(name))
}

@Composable
private fun PhotoVerdict(m: AppModel, v: JSONObject, x: JSONObject, working: Boolean, fix: () -> Unit, send: (String, String) -> Unit) {
    val c = x.optJSONObject("check")
    val ask = v.optBoolean("can_ask")
    val (word, tone) = when {
        x.s("status") == "looking" || (ask && x.s("status").isEmpty()) -> "🔎 " + t("The agent is looking at it. It can take several minutes.") to Muted
        x.s("status") == "failed" -> "⚠️ " + t("Couldn't be checked: %s").format(said(x.s("error"))) to Warn
        c == null -> "⚠️ " + t("Not checked yet") to Warn
        c.s("match") == "yes" -> "✅ " + t("Shows the product") to Good
        c.s("match") == "no" -> "⛔ " + t("Wrong picture") to Bad
        else -> "⚠️ " + t("The agent isn't sure") to Warn
    }
    Row {
        ShopPhoto(m, x.s("id"), Modifier.size(88.dp).clip(RoundedCornerShape(12.dp)))
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(word, color = tone, fontWeight = FontWeight.SemiBold)
            if (c != null) {
                Text(t("It shows %s").format(c.s("shows")), fontSize = 13.sp)
                listOf(c.s("why"), c.s("compared")).filter { it.isNotEmpty() }.forEach { Text(it, fontSize = 13.sp, color = Muted) }
                c.words("problems").forEach { Text("• $it", fontSize = 13.sp, color = Warn) }
            }
            if (x.s("credit").isNotEmpty()) Text(t("Sample picture, not yours.") + " " + x.s("credit"), fontSize = 12.sp, color = Muted)
        }
    }
    ButtonRow {
        GhostButton(fix, enabled = !working) { ButtonText("✏️ " + t("Improve")) }
        if (ask && x.s("status").isNotEmpty() && x.s("status") != "looking") GhostButton({ send("/photos/${x.s("id")}/check", "POST") }, enabled = !working) { ButtonText("🔎 " + t("Check")) }
        GhostButton({ send("/photos/${x.s("id")}", "DELETE") }, enabled = !working) { ButtonText("🗑️ " + t("Remove")) }
    }
}

/** Shows a tidied copy beside the photo before it is kept. Every pixel of the product stays the farmer's own. */
@Composable
private fun FixPhoto(m: AppModel, given: JSONObject, x: JSONObject, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    val cutters = (m.shop.markets ?: given).words("cutters") // changes when a key is added here
    val cloud = cutters.firstOrNull { it != "local" }
    val first = x.optJSONObject("check")?.words("fixes").orEmpty().ifEmpty { listOf("square", "bright") }.toSet()
    var want by remember { mutableStateOf(first) }
    var how by remember { mutableStateOf(if ("local" in cutters) "local" else "") } // the cloud costs money, so only when asked for
    var after by remember { mutableStateOf<ImageBitmap?>(null) }
    var note by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var adding by remember { mutableStateOf(false) }
    if (adding) return PictureKeySheet(m) { adding = false }
    suspend fun ask(save: Boolean) = m.shopSend("POST", "/photos/${x.s("id")}/edit", JSONObject().put("square", "square" in want).put("bright", "bright" in want).put("white", "white" in want).put("cut", if ("white" in want) how else "").put("save", save))
    LaunchedEffect(want, how) {
        after = null
        if (want.isEmpty()) return@LaunchedEffect
        busy = true
        val r = ask(false)
        busy = false
        if (r.has("error")) {
            note = r.s("error")
            if ("white" in want && want.size > 1) { note = t("Left as it is: %s").format(r.s("error")); want = want - "white" }
        } else {
            after = withContext(Dispatchers.Default) { picture(r.s("photo")) }
            if (r.optBoolean("cut_off")) note = t("The product runs off the edge of this photo. Take it again from further back for the best result.")
        }
    }
    FormSheet(close, title = { Text("✏️ " + t("Improve the photo")) },
        confirmButton = { PopButton({ scope.launch { busy = true; val r = ask(true); busy = false; if (r.has("error")) note = r.s("error") else { m.marketSend("GET", "/markets"); close() } } }, enabled = after != null && !busy) { ButtonText(t("Use this one")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } }, text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                for ((id, name) in listOf("square" to "Make it square", "bright" to "Brighten it", "white" to "Plain white background")) {
                    val flip = { note = ""; want = if (id in want) want - id else want + id }
                    TickRow(id in want, { flip() }, enabled = !busy) { Text(t(name)) }
                }
                if (cloud != null) GhostButton({ note = ""; how = "cloud"; want = want + "white" }, enabled = !busy) { ButtonText("☁️ " + t("Cut it out with %s (paid)").format(cloud), "☁️ $cloud") }
                else GhostButton({ adding = true }, enabled = !busy) { ButtonText("☁️ " + t("Add a key for a cloud cut-out"), "☁️ " + t("Add a key")) }
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Column(Modifier.weight(1f)) { ShopPhoto(m, x.s("id"), Modifier.fillMaxWidth().aspectRatio(1f).clip(RoundedCornerShape(12.dp))); Text(t("Now"), fontSize = 13.sp) }
                    Column(Modifier.weight(1f)) {
                        after?.let { Image(it, t("After"), Modifier.fillMaxWidth().aspectRatio(1f).clip(RoundedCornerShape(12.dp)), contentScale = ContentScale.Fit); Text(t("After"), fontSize = 13.sp) }
                            ?: Text(if (busy) t(if ("white" in want && how.isNotEmpty()) "Cutting the product out…" else "Working…") else "", color = Muted)
                    }
                }
                if (note.isNotEmpty()) Text("⚠️ $note", color = Warn)
                Text(t("The product itself is never changed, and your first photo stays."), color = Muted, fontSize = 13.sp)
            }
        })
}

@Composable
private fun OpenPictures(m: AppModel, p: JSONObject, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    var word by remember { mutableStateOf(p.s("name").substringBefore(',')) }
    var found by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var note by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    fun look() { scope.launch {
        busy = true; note = ""
        val r = m.shopSend("GET", "/pictures?q=" + URLEncoder.encode(word, "UTF-8"))
        found = r.rows("list"); busy = false
        note = if (r.has("error")) r.s("error") else if (found.isEmpty()) t("No free picture was found. Try a simpler word.") else ""
    } }
    FormSheet(close, title = { Text("🌍 " + t("Free pictures")) }, confirmButton = { PopButton({ look() }, enabled = !busy && word.isNotBlank()) { ButtonText("🔍 " + t("Look")) } }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(t("Openly licensed pictures from Wikimedia Commons that may be used for selling. The maker's name is shown with them. Your own photo is always better: buyers expect to get what they see, and Amazon wants the real product as its main picture."), fontSize = 13.sp, color = Muted)
            InputField(word, { word = it }, Modifier.fillMaxWidth(), label = { Text(t("Look for")) }, singleLine = true)
            if (busy) Text(t("Working…"), color = Muted)
            if (note.isNotEmpty()) Text("⚠️ $note", color = Warn)
            found.forEach { o ->
                Row {
                    remember(o.s("id")) { picture(o.s("thumb")) }?.let { Image(it, o.s("title"), Modifier.size(96.dp).clip(RoundedCornerShape(12.dp)), contentScale = ContentScale.Crop) }
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(o.s("title")); LinkText(o.s("credit"), o.s("page"))
                        GhostButton({ scope.launch { busy = true; val bad = m.marketSend("POST", "/listings/${p.s("listing_id")}/open-photo", JSONObject().put("picture", o.s("id"))); busy = false; if (bad != null) note = bad else close() } }, enabled = !busy) { ButtonText(t("Use it")) }
                    }
                }
            }
        }
    })
}
