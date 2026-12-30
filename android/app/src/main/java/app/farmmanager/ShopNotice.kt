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

/**
 * Tells the farmer about a new website order, and about food that expires soon, came off the website or needs a look.
 * Checked with each background sync; each is told once. It names the order and the amount, never the customer.
 */
object ShopNotice {
    private const val CHANNEL = "shop"

    suspend fun check(context: Context, api: Api) {
        if (Build.VERSION.SDK_INT >= 33 && context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return
        if (api.session == null) api.newSession()
        L.lang = Session(context).lang.ifEmpty { L.default() }
        val prefs = context.getSharedPreferences("shop-notice", Context.MODE_PRIVATE)
        val before = prefs.getStringSet("told", emptySet())!!
        val now = mutableSetOf<String>()
        val lines = mutableListOf<String>()
        val farms = api.farms()
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            // Out of reach: keep what was told, so it isn't told again when the laptop is back.
            val d = runCatching { JSONObject(api.shop("GET", farm, "")) }.getOrNull()
            if (d == null) { now += before.filter { it.startsWith("$farm|") }; continue }
            for ((key, line) in news(d)) { now += "$farm|$key"; if ("$farm|$key" !in before) lines += line }
        }
        if (lines.isNotEmpty()) show(context, lines)
        prefs.edit().putStringSet("told", now).apply()
    }

    /** What there is to tell: a key for each, and its line. */
    internal fun news(d: JSONObject): List<Pair<String, String>> =
        d.optJSONArray("new_orders").list { getJSONObject(it) }.map { o -> "order-" + o.s("id") to "📦 " + t("New website order %s: %s").format(o.s("number"), money(o.optLong("total_minor"), o.s("currency"))) } +
            d.optJSONArray("alerts").list { getJSONObject(it) }.map { a -> a.s("key") to (if (a.s("level") == "alert") "🚨 " else "⚠️ ") + said(a.s("title")) }

    private fun show(context: Context, lines: List<String>) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, t("Website shop"), NotificationManager.IMPORTANCE_HIGH))
        val open = PendingIntent.getActivity(context, 40, Intent(context, MainActivity::class.java).putExtra("tab", Tab.Shop.name)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        nm.notify(40, Notification.Builder(context, CHANNEL).setSmallIcon(R.drawable.ic_notice).setContentTitle(t("Website shop")).setContentText(lines.first())
            .setStyle(Notification.BigTextStyle().bigText(lines.take(8).joinToString("\n"))).setContentIntent(open).setAutoCancel(true)
            .setVisibility(Notification.VISIBILITY_PRIVATE).build())
    }
}
