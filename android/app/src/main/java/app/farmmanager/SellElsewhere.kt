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
        p.s("status") == "looking" || p.optJSONArray("posts").list { getJSONObject(it) }.any { it.optBoolean("writing") } ||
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
        "ideas" -> if (part.rows.isEmpty()) item { EmptyState("🌱", t("Add a crop on the Crops page. Everything that can be sold from it is then listed here.")) }
            else items(part.rows, key = { "i" + it.s("crop") }) { g ->
                Panel(t("From your %s").format(t(g.s("crop")).lowercase())) { g.rows("items").forEach { Idea(m, v, it) } }
            }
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
    OpenRow(if (open) "▾" else "▸", i.s("name") + if (i.s("needs").isNotEmpty()) " (" + t("needs %s").format(i.s("needs")) + ")" else "", if (good.isEmpty()) t("Not allowed on any of these") else good.joinToString(", ") { it.s("name") }) { open = !open }
    if (!open) return
    v.rows("markets").forEach { Answer(it, i.verdict(it.s("id"))) }
    AgentSays(m, v, i)
    PopButton({ Ui.sheet = { SellSheet(m, "plot" to i.s("plot_id"), it) } }, Modifier.padding(vertical = 8.dp)) { ButtonText("＋ " + t("Put it in your shop"), "＋ " + t("Sell it")) }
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
        Row(Modifier.fillMaxWidth().clickable(onClick = tick), verticalAlignment = Alignment.CenterVertically) {
            Checkbox(on, { tick() })
            Column(Modifier.weight(1f)) {
                Text("${n + 1}. " + said(s.s("text")))
                if (s.s("url").isNotEmpty()) LinkText(t("Open the page"), s.s("url"))
            }
        }
    }
    Text(if (done.size >= steps.size) "✅ " + t("Your account is ready.") else t("You make the account yourself, because only you can prove who you are."), Modifier.padding(top = 8.dp), fontSize = 13.sp, color = Muted)
    Text(said(k.s("how")), fontSize = 13.sp, color = Muted)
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
    val fields = marketDetails[market].orEmpty()
    val kept = d?.optJSONObject("details")
    val details = remember(kept?.toString()) { mutableStateMapOf<String, String>().apply { fields.forEach { (f, _) -> put(f, kept?.s(f).orEmpty()) } } }
    var sure by remember { mutableStateOf(false) }
    var fixing by remember { mutableStateOf<JSONObject?>(null) }
    var finding by remember { mutableStateOf(false) }
    fun go(job: suspend () -> String?) { if (!working) scope.launch { working = true; problem = null; problem = job(); working = false } }
    val picker = rememberPhotoPicker { photo -> go { m.marketSend("POST", "/listings/$listing/photos", JSONObject().put("data", photo.base64)) } }
    LaunchedEffect(Unit) { if (d == null || d.s("status") == "down") m.marketSend("POST", "/markets/prepare", JSONObject().put("listing_id", listing).put("market", market).put("write", false))?.let { problem = it } }
    LaunchedEffect(v) { if (marketsBusy(v)) { delay(5000); m.marketSend("GET", "/markets") } }
    fixing?.let { x -> return FixPhoto(m, v, x) { fixing = null } }
    if (finding) return OpenPictures(m, p) { finding = false }

    suspend fun save(status: String): String? = m.marketSend("PUT", "/markets/posts", JSONObject().put("listing_id", listing).put("market", market).put("status", status).put("title", title).put("body", body)
        .put("details", JSONObject(details.toMap())).put("url", url).put("sure", sure))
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
                Row(Modifier.fillMaxWidth().clickable { sure = !sure }, verticalAlignment = Alignment.CenterVertically) { Checkbox(sure, { sure = it }); Text(t("I looked at the photo and the market's rules myself"), Modifier.weight(1f)) }
                problem?.let { Text("⚠️ $it", color = Bad) }
                PopButton({
                    go {
                        save("ready") ?: run {
                            val text = marketText(title, body, fields.map { (f, n) -> n to details[f].orEmpty() }, p.rows("photos").map { it.s("credit") })
                            (ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("product", text))
                            m.message = t("Words copied. Paste them into %s.").format(k.s("name"))
                            if (market == "instagram") runCatching { sharePhoto("com.instagram.android") }.exceptionOrNull()?.let { t("No answer. Check the connection and try again.") }
                            else { openLink(ctx, k.s("open")); null }
                        }
                    }
                }, Modifier.fillMaxWidth(), enabled = !working) { ButtonText("📋 " + t("Copy and open %s").format(k.s("name")), "📋 " + t("Copy and open")) }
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
                    Row(Modifier.fillMaxWidth().clickable(enabled = !busy, onClick = flip), verticalAlignment = Alignment.CenterVertically) { Checkbox(id in want, { flip() }, enabled = !busy); Text(t(name), Modifier.weight(1f)) }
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
