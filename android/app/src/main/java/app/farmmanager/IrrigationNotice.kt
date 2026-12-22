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
import java.time.LocalDate
import java.time.LocalTime

/**
 * Once a day, from 5 am, tells the farmer which plots to water today (with the time and the amount) and
 * which to leave because rain is coming. The plan comes from this phone's own engine, which checks the
 * forecast itself, so it works whether or not the laptop is around.
 */
object IrrigationNotice {
    private const val CHANNEL = "irrigation"
    private const val PREFS = "irrigation-notice"

    suspend fun check(context: Context, api: Api) {
        val today = LocalDate.now().toString()
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (LocalTime.now().hour < 5 || prefs.getString("day", "") == today) return
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return

        if (api.session == null) api.newSession()
        val water = mutableListOf<String>()
        val skip = mutableListOf<String>()
        val farms = api.farms()
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            val plots = api.plots(farm)
            for (j in 0 until plots.length()) {
                val p = plots.getJSONObject(j)
                if (p.optString("status") != "growing") continue
                // The plot page fetches fresh weather, so the decision follows today's forecast.
                val w = api.plot(farm, p.getString("id")).getJSONObject("plan").getJSONObject("water")
                val name = "${p.optString("code")} ${p.optString("crop_name")}"
                when (w.optString("status")) {
                    "water_today" -> water += "$name: ${w.optString("window")}, about ${"%,.0f".format(w.optDouble("per_watering_l"))} L"
                    "rain_skip" -> skip += name
                }
            }
        }
        prefs.edit().putString("day", today).apply()
        if (water.isEmpty() && skip.isEmpty()) return

        val title = when {
            water.isNotEmpty() -> if (water.size == 1) "💧 Water 1 plot today" else "💧 Water ${water.size} plots today"
            else -> "🌧️ Rain is coming: skip watering today"
        }
        val lines = water + skip.map { "🌧️ Skip $it: rain expected" }
        show(context, title, lines)
    }

    private fun show(context: Context, title: String, lines: List<String>) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, "Irrigation", NotificationManager.IMPORTANCE_DEFAULT).apply {
            description = "Which plots to water each morning, and when rain means you can skip it"
        })
        val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP), PendingIntent.FLAG_IMMUTABLE)
        val n = Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_notice)
            .setContentTitle(title)
            .setContentText(lines.first())
            .setStyle(Notification.BigTextStyle().bigText(lines.joinToString("\n")))
            .setContentIntent(open)
            .setAutoCancel(true)
            .build()
        nm.notify(1, n)
    }
}
