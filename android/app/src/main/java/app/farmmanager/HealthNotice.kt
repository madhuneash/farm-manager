package app.farmmanager

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import org.json.JSONObject
import java.time.LocalDate
import java.time.LocalTime

/**
 * The farm's health and help notices, from this phone's own engine (the laptop's nightly check reaches it by
 * sync). Each thing is told once: an outbreak, a camp or scheme, a feed that runs out, a vaccine that comes due
 * (and once more if it goes overdue). What was told is remembered, so a check that finds the same again stays quiet;
 * it is all on the Alerts page. Shown between 6 am and 10 pm; what the night found comes together in the morning.
 */
object HealthNotice {
    private const val CHANNEL = "health"
    private const val PREFS = "health-notice"

    suspend fun check(context: Context, api: Api) {
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return
        val hour = LocalTime.now().hour
        if (hour < 6 || hour >= 22) return // found at night: kept for the morning update
        if (api.session == null) api.newSession()
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val farms = api.farms()

        val news = mutableListOf<String>()
        val camps = mutableListOf<String>()
        val schemes = mutableListOf<String>()
        val vaccines = mutableListOf<String>()
        val feed = mutableListOf<String>()
        // Told once, ever: findings keep their key however often the check comes back with them.
        val told = Told(prefs.getStringSet("alerts", emptySet())!! + prefs.getStringSet("benefits", emptySet())!! + prefs.getStringSet("told", emptySet())!!)
        // Told once each time they come up: forgotten when the vaccine is given or the feed is bought.
        val feedBefore = prefs.getStringSet("feed-items", emptySet())!!
        val dueBefore = prefs.getStringSet("vaccines", emptySet())!!
        val feedNow = mutableSetOf<String>()
        val dueNow = mutableSetOf<String>()
        var urgent = false
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            api.healthAlerts(farm).getJSONArray("alerts").list { getJSONObject(it) }.forEach { a ->
                if (!told.first(farm + "|" + a.optString("key"))) return@forEach
                news += "🦠 " + alertLine(a)
                if (a.optString("level") == "alert") urgent = true
            }
            api.healthBenefits(farm).getJSONArray("benefits").list { getJSONObject(it) }.forEach { b ->
                if (!told.first(farm + "|" + b.optString("key"))) return@forEach
                if (partOf(b) == AlertPart.Vaccination) camps += "💉 " + benefitLine(b) else schemes += "🏛️ " + benefitLine(b)
            }
            // Feeds that run out within 3 days, each with the feed to buy and where, from the latest price check.
            val low = runCatching { api.getObject("/api/farms/$farm/feed").optJSONArray("running_out").list { getJSONObject(it) } }.getOrNull()
            if (low == null) feedNow += feedBefore.filter { it.startsWith("$farm|") }
            low?.forEach { r ->
                val key = farm + "|" + r.optString("item_id")
                feedNow += key
                if (key !in feedBefore) feed += "🛒 " + r.optString("headline") + r.optString("suggestion").let { if (it.isBlank()) "" else ". $it" }
            }
            api.healthPlan(farm).getJSONArray("due").list { getJSONObject(it) }.forEach { g ->
                val late = g.optBoolean("overdue")
                val days = java.time.temporal.ChronoUnit.DAYS.between(LocalDate.now(), LocalDate.parse(g.getString("due")))
                if (!late && days > 7) return@forEach
                val keys = g.getJSONArray("subjects").list { "$farm|${g.optString("vaccine_id")}|${getString(it)}|$late" }
                dueNow += keys
                if (keys.all { it in dueBefore }) return@forEach
                val tags = g.getJSONArray("tags")
                val who = if (tags.length() == 1) tags.getString(0) else "${tags.length()} ${if (g.getJSONArray("subjects").getString(0).startsWith("batch")) "groups" else "animals"}"
                val whenText = when { late -> "overdue"; days == 0L -> "today"; days == 1L -> "tomorrow"; else -> "in $days days" }
                vaccines += "💉 ${g.optString("name")} for $who ($whenText): against ${g.optString("disease")}"
            }
        }
        val all = news + feed + vaccines + camps + schemes
        if (all.isNotEmpty()) {
            val parts = listOfNotNull(
                if (news.isNotEmpty()) plural(news.size, "disease alert") else null,
                if (feed.isNotEmpty()) plural(feed.size, "feed running out", "feeds running out") else null,
                if (vaccines.isNotEmpty()) plural(vaccines.size, "vaccine due", "vaccines due") else null,
                if (camps.isNotEmpty()) plural(camps.size, "free camp") else null,
                if (schemes.isNotEmpty()) plural(schemes.size, "subsidy or scheme", "subsidies or schemes") else null)
            show(context, 2, "New: " + parts.joinToString(", "), all, urgent || feed.isNotEmpty())
        }
        // Kept only after the notice is out, so a failure on the way tells it next time.
        prefs.edit().putStringSet("told", told.keys).putStringSet("feed-items", feedNow).putStringSet("vaccines", dueNow)
            .remove("alerts").remove("benefits").remove("feed").remove("day").apply()
    }

    /** The findings already told. [first] is true once for each key. */
    internal class Told(before: Set<String>) {
        val keys = before.toMutableSet()
        fun first(key: String) = keys.add(key)
    }

    private fun plural(n: Int, one: String, many: String = one + "s") = "$n ${if (n == 1) one else many}"

    private fun benefitLine(b: JSONObject): String {
        var line = b.optString("title")
        val place = b.optString("place").split(",", "(", ";").first().trim()
        if (place.isNotBlank() && !line.contains(place, ignoreCase = true)) line += " ($place)"
        val until = b.optString("ends_on")
        val deadline = b.optString("deadline")
        if (until.isNotBlank()) line += ", until " + shortDate(until)
        if (deadline.isNotBlank()) line += ", apply by " + shortDate(deadline)
        return line
    }

    private fun shortDate(d: String): String = try {
        LocalDate.parse(d).format(java.time.format.DateTimeFormatter.ofPattern("d MMM"))
    } catch (e: Exception) { d }

    private fun alertLine(a: JSONObject): String {
        if (a.optString("origin") == "farm") return a.optString("summary")
        val place = a.optString("place").ifBlank { "your area" }
        val missing = a.optJSONArray("unprotected")?.length() ?: 0
        return "${a.optString("disease")} reported in $place" + if (missing > 0) ": $missing not vaccinated against it" else ""
    }

    private fun show(context: Context, id: Int, title: String, lines: List<String>, urgent: Boolean) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, "Farm health and help", NotificationManager.IMPORTANCE_HIGH).apply {
            description = "New disease reports near the farm, vaccines due, free camps, subsidies and schemes, and feed running out. Each is told once."
        })
        val open = PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP), PendingIntent.FLAG_IMMUTABLE)
        val n = Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_notice)
            .setContentTitle(title)
            .setContentText(lines.first())
            .setStyle(Notification.BigTextStyle().bigText(lines.take(8).joinToString("\n")))
            .setContentIntent(open)
            .setAutoCancel(true)
            .setCategory(if (urgent) Notification.CATEGORY_ALARM else Notification.CATEGORY_REMINDER)
            .build()
        nm.notify(id, n)
    }
}
