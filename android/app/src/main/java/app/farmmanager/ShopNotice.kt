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
        val fresh = mutableListOf<News>()
        val farms = api.farms()
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            // Out of reach: keep what was told, so it isn't told again when the laptop is back.
            val d = runCatching { JSONObject(api.shop("GET", farm, "")) }.getOrNull()
            if (d == null) { now += before.filter { it.startsWith("$farm|") }; continue }
            for (n in news(d, farm)) { now += "$farm|${n.key}"; if ("$farm|${n.key}" !in before) fresh += n }
        }
        if (fresh.isNotEmpty()) show(context, fresh)
        prefs.edit().putStringSet("told", now).apply()
    }

    /** What there is to tell: a key for each, its line, and what it opens. */
    internal fun news(d: JSONObject, farm: String = ""): List<News> =
        d.optJSONArray("new_orders").list { getJSONObject(it) }.map { o ->
            News("order-" + o.s("id"), "📦 " + t("New website order %s").format(o.s("number")), money(o.optLong("total_minor"), o.s("currency")), AlertLink("order", o.s("id"), farm))
        } + d.optJSONArray("alerts").list { getJSONObject(it) }.map { a ->
            News(a.s("key"), (if (a.s("level") == "alert") "🚨 " else "⚠️ ") + said(a.s("title")), said(a.s("detail")).ifEmpty { t("Tap to see it.") },
                if (a.s("order_id").isNotEmpty()) AlertLink("order", a.s("order_id"), farm) else AlertLink("shop", "products", farm), a.s("level") == "alert")
        }

    private fun show(context: Context, news: List<News>) {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, t("Website shop"), NotificationManager.IMPORTANCE_HIGH))
        Popups.show(context, CHANNEL, 40, t("Website shop"), AlertLink("shop", "orders", news.first().link.farm), news, private = true)
    }
}
