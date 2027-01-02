package app.farmshop

import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Currency
import java.util.Locale
import org.json.JSONObject

// How prices, dates, products and orders read. No screens here, so all of it is tested on the computer.

fun money(minor: Long, currency: String): String {
    val c = runCatching { Currency.getInstance(currency) }.getOrNull() ?: return "$minor $currency"
    val f = NumberFormat.getCurrencyInstance(if (currency == "INR") Locale.forLanguageTag("en-IN") else Locale.getDefault())
    f.currency = c
    val unit = Math.pow(10.0, c.defaultFractionDigits.toDouble()).toLong()
    f.minimumFractionDigits = if (minor % unit == 0L) 0 else c.defaultFractionDigits
    f.maximumFractionDigits = c.defaultFractionDigits
    return f.format(java.math.BigDecimal(minor).divide(java.math.BigDecimal(unit))).replace("\u00a0", "")
}

fun day(iso: String): String = runCatching { LocalDate.parse(iso).format(DateTimeFormatter.ofPattern("EEE d MMM yyyy")) }.getOrDefault(iso)
fun moment(ms: Long): String = Instant.ofEpochMilli(ms).atZone(ZoneId.systemDefault()).format(DateTimeFormatter.ofPattern("d MMM, h:mm a"))

/** Time left, rounded up, as 19:59. */
fun clock(ms: Long): String { val s = (maxOf(0, ms) + 999) / 1000; return "%02d:%02d".format(Locale.ROOT, s / 60, s % 60) }

fun weight(g: Long): String = if (g < 1000) "$g g" else java.math.BigDecimal(g).divide(java.math.BigDecimal(1000)).setScale(2, java.math.RoundingMode.HALF_UP).stripTrailingZeros().toPlainString() + " kg"

val ICONS = mapOf("produce" to "🥕", "field" to "🌾", "dairy" to "🥛", "eggs" to "🥚", "poultry" to "🐔", "meat" to "🍗", "ornamental" to "🐠", "fish" to "🐟", "puppies" to "🐕",
    "livestock" to "🐐", "honey" to "🍯", "plants" to "🪴", "compost" to "🪱", "bundle" to "🧺", "other" to "🛍️")
val USES = mapOf("meat" to "For meat", "breeding" to "For breeding", "grow" to "To grow out")

/** What the shop says about itself, once for the whole app. */
class Shop(val o: JSONObject) {
    val name = o.str("name")
    val currency = o.str("currency")
    val inIndia = o.str("country") == "IN"
    val inBritain = o.str("country") in setOf("GB", "IE")
    val holdMinutes = o.optInt("hold_minutes", 20)
    val categories = o.objects("categories")
    fun category(id: String) = categories.firstOrNull { it.str("id") == id }?.str("name").orEmpty()
    fun money(minor: Long) = money(minor, currency)
    private fun live(id: String) = categories.firstOrNull { it.str("id") == id }?.optBoolean("live") == true

    /** Handed over alive, so its terms must be accepted. */
    fun isLive(p: JSONObject) = live(p.str("category")) || p.str("category") == "fish" && p.str("purpose") == "breeding"
    fun price(p: JSONObject) = money(p.optLong("rate").takeIf { it > 0 } ?: p.getLong("price"))
    fun per(p: JSONObject) = if (p.optLong("rate") == 0L) "/ ${p.str("unit_label")}" else if (live(p.str("category")) || p.str("category") == "fish") "/ kg live weight" else "/ kg"
    fun about(p: JSONObject) = if (p.optLong("rate") == 0L) "" else "About ${weight(p.optLong("unit_g"))}, ${money(p.getLong("price"))} ${p.str("unit_label")}"
    fun policy(p: JSONObject) = if (p.str("category") == "ornamental") o.str("live_fish_policy") else if (isLive(p)) o.str("live_animal_policy") else ""
}

fun icon(p: JSONObject) = p.str("icon").ifEmpty { ICONS[p.str("category")] ?: "🌾" }
fun use(p: JSONObject) = if (p.str("category") == "eggs") "" else p.str("purpose").ifEmpty { if (p.optBoolean("grow_out")) "grow" else "" }
fun useName(p: JSONObject) = if (p.str("category") == "eggs" && p.str("purpose").isNotEmpty()) "For hatching" else USES[use(p)].orEmpty()
fun tags(p: JSONObject) = listOf(p.str("stage"), useName(p)).filter { it.isNotEmpty() }

/** The line of a product's box that only some have: what one weighs and costs, or how many others are holding the last ones. */
fun extra(shop: Shop, p: JSONObject): String {
    val held = p.optLong("awaiting_payment")
    return if (p.optLong("available") <= 0 && held > 0) "$held awaiting payment" else if (p.optLong("rate") > 0) "About ${weight(p.optLong("unit_g"))}, ${shop.money(p.getLong("price"))}" else ""
}

/** What is left, and only when nothing is: how many others are holding, unless [brief]. */
fun stock(p: JSONObject, brief: Boolean = false): String {
    val n = p.optLong("available")
    if (n > 0) return if (p.str("preorder_on").isNotEmpty()) (if (n > 100) "Open for pre-order" else "$n left to pre-order") else "$n in stock"
    if (p.optBoolean("sold")) return "Sold"
    val held = p.optLong("awaiting_payment")
    return (if (p.optBoolean("reserved")) "Reserved" else "Out of stock") + if (held > 0 && !brief) " · $held awaiting payment" else ""
}

fun matches(shop: Shop, p: JSONObject, category: String, use: String, find: String): Boolean {
    val all = listOf(p.str("title"), p.str("description"), shop.category(p.str("category")), p.str("stage"), useName(p)).joinToString(" ").lowercase()
    return (category.isEmpty() || p.str("category") == category) && (use.isEmpty() || use(p) == use) && find.lowercase().split(Regex("\\s+")).all { it in all }
}

/** What an ordered item weighed, or about what it will. */
fun weighed(shop: Shop, i: JSONObject): String {
    val rate = i.optLong("rate_minor"); if (rate == 0L) return ""
    val real = i.optLong("weighed_g")
    return (if (real > 0) "${weight(real)} weighed" else "about ${weight(i.optLong("unit_g") * i.optLong("qty"))}") + (if (i.optLong("qty") > 1) " in total," else "") + " at ${shop.money(rate)} a kg"
}

/** What one of an ordered item is, and its weight. "each" says nothing beside a weight. */
fun sized(shop: Shop, i: JSONObject): String {
    val w = weighed(shop, i)
    return listOf(if (w.isNotEmpty() && i.str("unit_label") == "each") "" else i.str("unit_label"), w).filter { it.isNotEmpty() }.joinToString(", ")
}

/** The steps an order goes through, each with when it happened (0: not yet) and whether it is done. */
data class Step(val name: String, val at: Long, val done: Boolean, val now: Boolean)

fun steps(o: JSONObject): List<Step> {
    val pickup = o.str("mode") == "pickup"; val status = o.str("status"); val ended = status == "cancelled" || status == "refunded"
    val at = o.objects("events").filter { it.str("kind") == "status" }.associate { it.str("status") to it.optLong("at_ms") }
    val flow = if (pickup) listOf("paid", "preparing", "packed", "delivered") else listOf("paid", "preparing", "packed", "out_for_delivery", "delivered")
    val all = listOf("awaiting_payment") + (if (ended) flow.filter { it in at } + status else flow)
    val names = mapOf("awaiting_payment" to "Order placed", "paid" to "Payment confirmed", "preparing" to if (o.optBoolean("live")) "Preparing and health check" else "Preparing",
        "packed" to if (pickup) "Packed, ready for pickup" else "Packed", "out_for_delivery" to "Out for delivery", "delivered" to if (pickup) "Collected" else "Delivered", "cancelled" to "Cancelled", "refunded" to "Refunded")
    return all.mapIndexed { n, s -> Step(names.getValue(s), at[s] ?: 0, s in at || !ended && n < all.indexOf(status), s == status) }
}

fun addressLines(a: JSONObject) = listOf(a.str("line1"), a.str("line2"), "${a.str("city")} ${a.str("postcode")}".trim(), a.str("region")).filter { it.isNotEmpty() }

/** The delivery or pickup times on offer from [later] on, soonest first: what to send, and how it reads. */
fun times(slots: List<JSONObject>, mode: String, later: String): List<Pair<Pair<String, String>, String>> =
    slots.filter { it.str("mode") == mode }.flatMap { s -> s.strings("dates").filter { it >= later }.map { Triple(it, s.str("from"), s) } }
        .sortedWith(compareBy({ it.first }, { it.second })).take(40).map { (d, _, s) -> (s.str("id") to d) to "${day(d)}, ${s.str("from")}–${s.str("to")}" }

/** What is wrong with the details typed at checkout, or "" when they can be sent. */
fun wrongAddress(a: Map<String, String>, inIndia: Boolean): String = when {
    a["line1"].isNullOrBlank() -> "Enter the house number and street"
    a["city"].isNullOrBlank() -> "Enter the town or city"
    inIndia && !Regex("\\s*[1-9]\\d{2}\\s?\\d{3}\\s*").matches(a["postcode"].orEmpty()) -> "Enter a 6-digit PIN code"
    a["postcode"].isNullOrBlank() -> "Enter your postcode"
    else -> ""
}
