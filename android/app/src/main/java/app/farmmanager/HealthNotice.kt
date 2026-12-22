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
 * sync):
 *  - every morning from 6 am, one "Farm update": feeds that run out within 3 days (with the feed to buy and
 *    where), outbreaks found near the farm overnight, free camps and
 *    government schemes found overnight, and the vaccines due this week or overdue;
 *  - during the day (6 am to 10 pm), new alerts, schemes or feeds running out as soon as they appear, for example after someone
 *    presses "Check now". Nothing is shown at night.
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

        val seenAlerts = prefs.getStringSet("alerts", emptySet())!!
        val seenHelp = prefs.getStringSet("benefits", emptySet())!!
        val alerts = mutableListOf<String>()
        val help = mutableListOf<String>()
        val nowAlerts = mutableSetOf<String>()
        val nowHelp = mutableSetOf<String>()
        var urgent = false
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            val list = api.healthAlerts(farm).getJSONArray("alerts")
            for (j in 0 until list.length()) {
                val a = list.getJSONObject(j)
                val key = farm + "|" + a.optString("key")
                nowAlerts += key
                if (key in seenAlerts) continue
                alerts += "🚨 " + alertLine(a)
                if (a.optString("level") == "alert") urgent = true
            }
            val items = api.healthBenefits(farm).getJSONArray("benefits")
            for (j in 0 until items.length()) {
                val b = items.getJSONObject(j)
                val key = farm + "|" + b.optString("key")
                nowHelp += key
                if (key in seenHelp) continue
                help += "🎁 " + benefitLine(b)
            }
        }
        // Feeds that run out within 3 days, each with the feed to buy and where, from the latest price check.
        val seenFeed = prefs.getStringSet("feed", emptySet())!!
        val nowFeed = mutableSetOf<String>()
        val feed = mutableListOf<String>()
        val newFeed = mutableListOf<String>()
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            val low = runCatching { api.getObject("/api/farms/$farm/feed").optJSONArray("running_out") }.getOrNull() ?: continue
            for (j in 0 until low.length()) {
                val r = low.getJSONObject(j)
                // Told again when a suggestion arrives for it.
                val key = farm + "|" + r.optString("item_id") + "|" + r.optString("suggestion_key")
                nowFeed += key
                val line = "🛒 " + r.optString("headline") + r.optString("suggestion").let { if (it.isBlank()) "" else ". " + it }
                feed += line
                if (key !in seenFeed) newFeed += line
            }
        }
        prefs.edit().putStringSet("alerts", nowAlerts).putStringSet("benefits", nowHelp).putStringSet("feed", nowFeed).apply()

        val today = LocalDate.now().toString()
        if (prefs.getString("day", "") != today) {
            // The morning update: what the night found, then the vaccines.
            val vaccines = vaccineLines(api, farms)
            prefs.edit().putString("day", today).apply()
            val lines = feed + alerts + help + vaccines.second
            if (lines.isEmpty()) return
            val parts = listOfNotNull(
                if (feed.isNotEmpty()) plural(feed.size, "feed running out", "feeds running out") else null,
                if (alerts.isNotEmpty()) plural(alerts.size, "disease alert") else null,
                if (help.isNotEmpty()) plural(help.size, "scheme or camp", "schemes or camps") else null,
                if (vaccines.first > 0) "${vaccines.first} vaccine${if (vaccines.first == 1) "" else "s"} overdue"
                else if (vaccines.second.isNotEmpty()) "vaccines due" else null)
            show(context, 2, "🌅 Farm update: " + parts.joinToString(", "), lines, urgent || feed.isNotEmpty())
            return
        }
        if (newFeed.isNotEmpty()) show(context, 4, if (newFeed.size == 1) "🛒 Feed running out" else "🛒 " + newFeed.size + " feeds running out", newFeed, true)
        if (alerts.isNotEmpty() || help.isNotEmpty()) {
            val title = when {
                help.isEmpty() -> if (alerts.size == 1) "🚨 Disease alert" else "🚨 ${alerts.size} disease alerts"
                alerts.isEmpty() -> if (help.size == 1) "🎁 Help on offer for the farm" else "🎁 ${help.size} schemes or camps for the farm"
                else -> "🚨 ${plural(alerts.size, "disease alert")} and 🎁 ${plural(help.size, "scheme or camp", "schemes or camps")}"
            }
            show(context, 3, title, alerts + help, urgent)
        }
    }

    /** The vaccines due within a week or overdue, and how many are overdue. */
    private suspend fun vaccineLines(api: Api, farms: org.json.JSONArray): Pair<Int, List<String>> {
        val lines = mutableListOf<String>()
        var overdue = 0
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            val due = api.healthPlan(farm).getJSONArray("due")
            for (j in 0 until due.length()) {
                val g = due.getJSONObject(j)
                val late = g.optBoolean("overdue")
                val days = java.time.temporal.ChronoUnit.DAYS.between(LocalDate.now(), LocalDate.parse(g.getString("due")))
                if (!late && days > 7) continue
                if (late) overdue++
                val tags = g.getJSONArray("tags")
                val who = if (tags.length() == 1) tags.getString(0) else "${tags.length()} ${if (g.getJSONArray("subjects").getString(0).startsWith("batch")) "groups" else "animals"}"
                val whenText = when { late -> "overdue"; days == 0L -> "today"; days == 1L -> "tomorrow"; else -> "in $days days" }
                lines += "💉 ${g.optString("name")} for $who ($whenText): against ${g.optString("disease")}"
            }
        }
        return overdue to lines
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
            description = "The morning farm update: feed running out, disease outbreaks near the farm, free camps and schemes, and vaccines due"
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
