package app.farmmanager

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Text
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

private val sellerLabel = mapOf("local_dealer" to "🏪 Local dealer", "cooperative" to "🤝 Cooperative", "government" to "🏛️ Government outlet",
    "online" to "🛒 Online shop", "brand" to "🏷️ Brand")

/** Feed suggestions: brands that suit each kind of animal, with prices near the farm and buyers' ratings. */
@Composable
fun FeedScreen(m: AppModel) {
    val d = m.detail
    var hide by remember { mutableStateOf<JSONObject?>(null) }
    val cur = d?.s("currency").orEmpty().ifEmpty { m.farm?.currency ?: "INR" }
    val last = d?.optJSONObject("last_check")
    val running = last?.s("status") == "running"
    val needs = d?.optJSONArray("needs").list { getJSONObject(it) }.associateBy { it.s("species_id") }
    val offers = d?.optJSONArray("offers").list { getJSONObject(it) }
    // One group per kind of animal; an offer for several animals shows under each.
    val groups = sortedMapOf<String, MutableList<JSONObject>>()
    offers.forEach { o ->
        val sp = o.optJSONArray("species").list { getString(it) }.ifEmpty { listOf("other") }
        sp.forEach { groups.getOrPut(it) { mutableListOf() }.add(o) }
    }
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            BackRow(m, "Back")
            Header("🏷️", t("Feed prices"), listOf(t("Feeds that suit your animals, what sellers near you ask, and what buyers say.")), null)
            Panel {
                Text(t("Suggestions, not advice. Every link is checked to name the feed; a price that isn't on the page says so. Confirm with the seller before you buy."),
                    fontSize = 12.sp, color = Color.Gray)
                Spacer(Modifier.height(6.dp))
                val status = when {
                    d == null -> t("Loading…")
                    running -> "⏳ " + t("Checking now… this can take a while on a local model. You can leave this page.")
                    last == null -> if (d.optBoolean("can_check")) t("Not checked yet.") else t("Price checks run on your laptop's local agent: pair this phone with the laptop first.")
                    last.s("status") == "failed" -> "⚠️ " + t("The last check failed") + " (${shortDay(last.s("started_at").take(10))}): " + last.s("error")
                    else -> t("Last checked %s.").format(shortDay(last.s("started_at").take(10))) + " " + last.s("summary")
                }
                Text(status, fontSize = 13.sp)
                if (d?.optBoolean("scheduled") == true) Text(t("Checked every week at %s.").format(d.s("check_at")), fontSize = 12.sp, color = Color.Gray)
                if (canSetUp(m) && d?.optBoolean("can_check") == true) {
                    Spacer(Modifier.height(6.dp))
                    Button({ m.checkFeed() }, enabled = !running && !m.busy) { Text(if (running) "⏳ " + t("Checking…") else "🔄 " + t("Check prices now")) }
                }
            }
            val low = d?.optJSONArray("running_out").list { getJSONObject(it) }
            if (low.isNotEmpty()) Panel("🛒 " + t("Buy soon")) {
                low.forEach { r ->
                    Text(r.s("headline"), fontWeight = FontWeight.Bold, color = Color(0xFFC62828))
                    Text(t("%s left, using about %s a day").format(fmtQty(r.optDouble("on_hand")) + " " + r.s("unit"), fmtQty(r.optDouble("avg_daily_use")) + " " + r.s("unit")),
                        fontSize = 12.sp, color = Color.Gray)
                    Text(if (r.s("suggestion").isNotEmpty()) "👉 " + r.s("suggestion")
                        else if (running) t("Looking for where to buy it…") else t("No suggestion yet: press Check prices now."), fontSize = 13.sp)
                    Spacer(Modifier.height(8.dp))
                }
            }
            if (d != null && offers.isEmpty() && last?.s("status") == "done") Empty(t("Nothing credible found in the last check."))
            ShopsPanel(m)
        }
        groups.forEach { (sp, list) ->
            item(key = "h-$sp") {
                val n = needs[sp]
                Text((if (sp == "other") "🌾 " + t("Other") else speciesIcon(sp) + " " + t(speciesName(sp))),
                    fontWeight = FontWeight.Bold, fontSize = 17.sp, modifier = Modifier.padding(start = 16.dp, top = 12.dp))
                if (n != null && n.optDouble("kg_per_day") > 0) Text(
                    t("%d head · about %s kg of bought feed a day").format(n.optInt("head"), fmtQty(n.optDouble("kg_per_day"))) +
                        if (n.optBoolean("logged")) "" else " (" + t("typical amount") + ")",
                    fontSize = 12.sp, color = Color.Gray, modifier = Modifier.padding(horizontal = 16.dp))
            }
            items(list, key = { "$sp-" + it.s("key") }) { o -> OfferCard(m, o, cur, needs[sp]) { hide = o } }
        }
        item { Spacer(Modifier.height(80.dp)) }
    }
    hide?.let { o ->
        AlertDialog({ hide = null }, title = { Text(t("Hide this suggestion?")) },
            text = { Text(t("It comes back if a later check finds a different price.")) },
            confirmButton = { TextButton({ m.feedAction("dismiss", o.s("key"), null); hide = null }) { Text(t("Hide")) } },
            dismissButton = { TextButton({ hide = null }) { Text(t("Cancel")) } })
    }
}

@Composable
private fun OfferCard(m: AppModel, o: JSONObject, cur: String, need: JSONObject?, onHide: () -> Unit) {
    val ctx = LocalContext.current
    val chosen = !o.isNull("chosen_at")
    val price = o.optLong("price_minor")
    val perKg = o.optLong("per_kg_minor")
    Card(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 5.dp),
        border = if (chosen) BorderStroke(2.dp, Look.primary) else null,
        colors = CardDefaults.cardColors(containerColor = Look.card)) {
        androidx.compose.foundation.layout.Column(Modifier.padding(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(listOf(o.s("brand"), o.s("product")).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                if (chosen) Text("⭐ " + t("Chosen"), fontSize = 12.sp, color = Look.primary, fontWeight = FontWeight.Bold)
                else if (o.optBoolean("pick")) Text("👍 " + t("Best pick"), fontSize = 12.sp, color = Look.primary)
            }
            val sub = listOf(o.s("pack"), o.s("kind").takeIf { it != "other" }.orEmpty()).filter { it.isNotEmpty() }.joinToString(" · ")
            if (sub.isNotEmpty()) Text(sub, fontSize = 12.sp, color = Color.Gray)
            Row(verticalAlignment = Alignment.Bottom) {
                Text(if (price > 0) money(price, cur) else t("Price not given"), fontSize = 22.sp, fontWeight = FontWeight.Bold)
                val prev = o.optLong("prev_price_minor")
                if (prev > 0 && prev != price) Text("  " + (if (price < prev) "▼ " else "▲ ") + t("was %s").format(money(prev, cur)),
                    fontSize = 12.sp, color = if (price < prev) Color(0xFF2E7D32) else Color(0xFFC62828))
            }
            val perLine = buildList {
                if (perKg > 0) add(money(perKg, cur) + "/kg")
                val kg = need?.optDouble("kg_per_day") ?: 0.0
                if (perKg > 0 && kg > 0 && o.optJSONArray("species")?.length() == 1) add(t("about %s a month").format(money(Math.round(perKg * kg * 30), cur)))
            }
            if (perLine.isNotEmpty()) Text(perLine.joinToString(" · "), fontSize = 13.sp)
            if (price > 0 && !o.optBoolean("price_seen")) Text(t("Price not confirmed on the page: ask the seller."), fontSize = 12.sp, color = Color(0xFFC62828))
            Spacer(Modifier.height(4.dp))
            val km = o.optDouble("distance_km").let { if (it.isNaN() || it <= 0) "" else t("about %d km away").format(Math.round(it)) }
            val seller = listOf(sellerLabel[o.s("seller_type")]?.let { t(it) }.orEmpty(), o.s("seller"), o.s("place"), km).filter { it.isNotEmpty() }.joinToString(" · ")
            if (seller.isNotEmpty()) Text(seller, fontSize = 13.sp)
            Text(if (o.optDouble("rating") > 0) "⭐ %.1f".format(o.optDouble("rating")) + (if (o.optInt("reviews") > 0) " (" + t("%d reviews").format(o.optInt("reviews")) + ")" else "")
                else t("No ratings shown"), fontSize = 13.sp)
            if (o.s("review_summary").isNotEmpty()) Text("“" + o.s("review_summary") + "”", fontSize = 12.sp, color = Color.Gray)
            if (o.s("why").isNotEmpty()) Text("✅ " + o.s("why"), fontSize = 13.sp)
            if (o.s("ingredients").isNotEmpty() || o.s("nutrition").isNotEmpty()) {
                var open by remember(o.s("key")) { mutableStateOf(false) }
                TextButton({ open = !open }, contentPadding = PaddingValues(0.dp)) { Text((if (open) "▾ " else "▸ ") + "🧾 " + t("What's in it"), fontSize = 13.sp) }
                if (open) {
                    if (o.s("ingredients").isNotEmpty()) Text(t("Ingredients:") + " " + o.s("ingredients"), fontSize = 12.sp)
                    if (o.s("nutrition").isNotEmpty()) Text(t("Analysis:") + " " + o.s("nutrition"), fontSize = 12.sp)
                }
            } else Text(t("Ingredients not listed on the seller's page"), fontSize = 12.sp, color = Color.Gray)
            val sources = o.optJSONArray("sources").list { getJSONObject(it) }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                if (o.s("contact").isNotEmpty()) TextButton({
                    val c = o.s("contact")
                    val digits = c.filter { it.isDigit() || it == '+' }
                    runCatching { ctx.startActivity(Intent(if (digits.length >= 8) Intent.ACTION_DIAL else Intent.ACTION_VIEW,
                        Uri.parse(if (digits.length >= 8) "tel:$digits" else c))) }
                }) { Text("📞 " + o.s("contact"), fontSize = 12.sp) }
                sources.forEach { s ->
                    TextButton({ runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(s.s("url")))) } }) {
                        Text("🔗 " + s.s("title").ifEmpty { t("source") }.take(30), fontSize = 12.sp)
                    }
                }
            }
            if (o.s("price_on").isNotEmpty()) Text(t("Price seen %s").format(shortDay(o.s("price_on"))), fontSize = 11.sp, color = Color.Gray)
            if (canSetUp(m)) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (chosen) FilledTonalButton({ m.feedAction("choose", o.s("key"), false) }) { Text(t("Unchoose")) }
                else Button({ m.feedAction("choose", o.s("key"), true) }) { Text("⭐ " + t("Choose")) }
                FilledTonalButton({ m.feedAction("to-stock", o.s("key"), null) }) { Text("＋ " + t("Add to my stock")) }
                TextButton(onHide) { Text("✕ " + t("Hide")) }
            }
        }
    }
}

/** Feed shops near the farm on Google Maps, looked up when asked: each look past Google's free allowance costs. */
@Composable
private fun ShopsPanel(m: AppModel) {
    val ctx = LocalContext.current
    val r = m.feedShops
    Panel("📍 " + t("Feed shops near you")) {
        Text(t("Shops on Google Maps around your farm, with their ratings, phone numbers and what customers say."), fontSize = 12.sp, color = Color.Gray)
        if (r == null) {
            Spacer(Modifier.height(6.dp))
            OutlinedButton({ m.findShops() }, enabled = !m.busy) { Text("📍 " + t("Show feed shops near me")) }
            return@Panel
        }
        val shops = r.optJSONArray("shops").list { getJSONObject(it) }
        when {
            !r.optBoolean("available") -> Text(t("Shop lists come from Google Maps and need a Google Maps key on your laptop."), fontSize = 13.sp)
            shops.isEmpty() -> Text(t("Google Maps lists no feed shops near the farm."), fontSize = 13.sp, color = Color.Gray)
        }
        shops.forEach { sh ->
            Spacer(Modifier.height(8.dp))
            Text(sh.s("name") + if (sh.optBoolean("closed")) " · " + t("Closed") else "", fontWeight = FontWeight.Bold)
            val rating = sh.optDouble("rating")
            Text(listOfNotNull(
                if (rating > 0) "⭐ %.1f (%d)".format(rating, sh.optInt("reviews")) else t("No ratings yet"),
                sh.optDouble("distance_km").takeIf { it > 0 }?.let { t("about %s km away").format(fmtQty(it)) },
            ).joinToString(" · "), fontSize = 13.sp)
            if (sh.s("address").isNotEmpty()) Text(sh.s("address"), fontSize = 12.sp, color = Color.Gray)
            sh.optJSONArray("said").list { getJSONObject(it) }.take(2).forEach { x ->
                Text("“" + x.s("text") + "” " + x.s("when"), fontSize = 12.sp, color = Color.DarkGray)
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (sh.s("phone").isNotEmpty()) TextButton({
                    runCatching { ctx.startActivity(Intent(Intent.ACTION_DIAL, Uri.parse("tel:" + sh.s("phone").filter { it.isDigit() || it == '+' }))) }
                }) { Text("📞 " + sh.s("phone")) }
                if (sh.s("maps_url").isNotEmpty()) TextButton({
                    runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(sh.s("maps_url")))) }
                }) { Text("🗺️ " + t("Open in Google Maps")) }
            }
        }
        if (shops.isNotEmpty()) Text(t("Shops, ratings and reviews from Google Maps. Ratings are for the shop, not a feed."), fontSize = 11.sp, color = Color.Gray)
    }
}
