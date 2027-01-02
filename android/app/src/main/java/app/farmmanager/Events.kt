package app.farmmanager

import org.json.JSONArray
import org.json.JSONObject

private val eventNames = mapOf(
    "preg_check" to "Pregnancy check", "service" to "Mating", "dry_off" to "Dried off", "weigh" to "Weighed",
    "given_away" to "Given away", "production" to "Production",
)

// Bookkeeping the server keeps for undoing an entry: not for people.
private val hidden = setOf("undo", "created")

/** A heading and one line of plain details for an event from the API. */
fun describeEvent(e: JSONObject): Pair<String, String> {
    val type = e.optString("type")
    val data = e.optJSONObject("data") ?: JSONObject()
    if (type == "production") {
        val product = data.optString("product")
        val qty = fmtQty(data.optDouble("qty"))
        val unit = when (product) { "milk" -> " L"; "eggs" -> " eggs"; else -> "" }
        return product.replaceFirstChar { it.uppercase() }.ifEmpty { "Production" } to "$qty$unit"
    }
    val title = eventNames[type] ?: type.replace('_', ' ').replaceFirstChar { it.uppercase() }
    val parts = mutableListOf<String>()
    for (k in data.keys()) {
        if (k in hidden || k.endsWith("_id") || k.endsWith("_minor")) continue
        val v = data.get(k)
        val text = when {
            k == "offspring" && v is JSONArray -> (0 until v.length()).mapNotNull { v.optJSONObject(it) }
                .joinToString(", ") { o -> listOf(o.optString("nickname"), o.optString("sex")).filter { it.isNotEmpty() }.joinToString(" ") }
            v is JSONArray -> (0 until v.length()).joinToString(", ") { v.opt(it).toString() }
            v is JSONObject -> continue
            v is Double -> fmtQty(v)
            else -> v.toString()
        }
        if (text.isNotBlank() && text != "null") parts += "${k.replace('_', ' ')}: $text"
    }
    return title to parts.joinToString(" · ")
}

/** "Harvest 20 Jan 2027 to 15 Feb 2027 (in 33 days)" from a plot's harvest window. */
fun harvestLine(h: JSONObject): String? {
    val label = t(h.optString("label").ifEmpty { "Harvest" })
    val from = h.optString("from")
    val to = h.optString("to")
    if (from.isEmpty()) return null
    val days = h.optInt("days_left")
    val window = if (to.isNotEmpty() && to != from) t("%s to %s").format(dayText(from), dayText(to)) else dayText(from)
    val wait = when {
        days > 730 -> " (" + t("in about %d years").format(Math.round(days / 365.0).toInt()) + ")"
        days > 0 -> " (" + t("in %d days").format(days) + ")"
        days == 0 -> " (" + t("from today") + ")"
        else -> " (" + t("open now") + ")"
    }
    return "$label $window$wait"
}

/** A fertilizer dose's name; the engine puts the day inside it. */
fun doseName(label: String): String =
    Regex("""Top dressing, day (\d+)""").matchEntire(label)?.let { t("Top dressing, day %d").format(it.groupValues[1].toInt()) } ?: t(label)

/** "Today", "Tomorrow", "In 3 days", "1 day overdue", "4 days overdue". */
fun whenDue(days: Int): String = when {
    days == 0 -> t("Today")
    days == 1 -> t("Tomorrow")
    days > 1 -> t("In %d days").format(days)
    days == -1 -> t("1 day overdue")
    else -> t("%d days overdue").format(-days)
}
