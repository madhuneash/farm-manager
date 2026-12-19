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
 * Animal health notices from this phone's own engine:
 *  - as soon as a new disease alert appears (an outbreak near the farm, synced from the laptop's check of
 *    official sources, or signs of disease spreading on the farm itself);
 *  - once a day from 6 am, the vaccines due this week or overdue, with the disease each one prevents.
 */
object HealthNotice {
    private const val CHANNEL = "health"
    private const val PREFS = "health-notice"

    suspend fun check(context: Context, api: Api) {
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return
        if (api.session == null) api.newSession()
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val farms = api.farms()

        // New alerts, at any hour.
        val seen = prefs.getStringSet("alerts", emptySet())!!.toMutableSet()
        val fresh = mutableListOf<String>()
        val current = mutableSetOf<String>()
        var urgent = false
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            val alerts = api.healthAlerts(farm).getJSONArray("alerts")
            for (j in 0 until alerts.length()) {
                val a = alerts.getJSONObject(j)
                val key = farm + "|" + a.optString("key")
                current += key
                if (key in seen) continue
                fresh += alertLine(a)
                if (a.optString("level") == "alert") urgent = true
            }
        }
        prefs.edit().putStringSet("alerts", current).apply()
        if (fresh.isNotEmpty()) {
            val title = if (fresh.size == 1) "🚨 Disease alert" else "🚨 ${fresh.size} disease alerts"
            show(context, 3, title, fresh, urgent)
        }

        // Vaccines, once a day.
        val today = LocalDate.now().toString()
        if (LocalTime.now().hour < 6 || prefs.getString("day", "") == today) return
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
                lines += "${g.optString("name")} for $who ($whenText): against ${g.optString("disease")}"
            }
        }
        prefs.edit().putString("day", today).apply()
        if (lines.isEmpty()) return
        val title = if (overdue > 0) "💉 $overdue vaccine${if (overdue == 1) "" else "s"} overdue" else "💉 Vaccines due this week"
        show(context, 2, title, lines, false)
    }

    private fun alertLine(a: JSONObject): String {
        if (a.optString("origin") == "farm") return a.optString("summary")
        val place = a.optString("place").ifBlank { "your area" }
        val missing = a.optJSONArray("unprotected")?.length() ?: 0
        return "${a.optString("disease")} reported in $place" + if (missing > 0) ": $missing not vaccinated against it" else ""
    }

    private fun show(context: Context, id: Int, title: String, lines: List<String>, urgent: Boolean) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, "Animal health", NotificationManager.IMPORTANCE_HIGH).apply {
            description = "Disease outbreaks near the farm, signs of spread on it, and vaccines due"
        })
        val open = PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP), PendingIntent.FLAG_IMMUTABLE)
        val n = Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.mipmap.ic_launcher)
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
