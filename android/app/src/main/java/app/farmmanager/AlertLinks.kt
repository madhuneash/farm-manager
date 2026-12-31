package app.farmmanager

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri

/**
 * What tapping a notice opens. It travels as an address, farmmanager://open/plot/ID?farm=F, that only this app is sent;
 * the page then loads what it shows through the app's own sign-in, so a link to something gone or not allowed shows nothing.
 */
data class AlertLink(val kind: String, val id: String = "", val farm: String = "") {
    fun uri(): Uri = Uri.Builder().scheme("farmmanager").authority("open").appendPath(kind).appendPath(id.ifEmpty { "-" }).appendQueryParameter("farm", farm).build()

    /** The page, or null when the kind isn't known; an order or a kind of work without a page of its own opens its list. */
    fun page(): Page? = when (kind) {
        "disease" -> Page.Alerts(AlertPart.Disease, id)
        "camp", "vaccines" -> Page.Alerts(AlertPart.Vaccination, id)
        "scheme" -> Page.Alerts(AlertPart.Schemes, id)
        "care" -> Page.Alerts(AlertPart.Care)
        "vaccine" -> Page.Vaccines(subject = id.ifEmpty { null })
        "feed" -> if (id.isEmpty()) Page.Feed else Page.FeedItem(id)
        "plot" -> if (id.isEmpty()) null else Page.Plot(id)
        "reminder" -> Page.Reminders(id)
        "order" -> if (id.isEmpty()) null else Page.ShopOrder(id)
        else -> null
    }

    companion object {
        fun of(u: Uri?): AlertLink? {
            if (u?.scheme != "farmmanager" || u.host != "open" || u.pathSegments.size != 2) return null
            return AlertLink(u.pathSegments[0], u.pathSegments[1].takeIf { it != "-" }.orEmpty(), u.getQueryParameter("farm").orEmpty())
        }
    }
}

/** One thing to tell. [key] keeps its notice apart from the others. */
data class News(val key: String, val title: String, val text: String, val link: AlertLink, val urgent: Boolean = false)

object Popups {
    private const val MOST = 6

    /** Opens the app on what [link] is about, whether or not it is running. */
    fun open(context: Context, link: AlertLink): PendingIntent = PendingIntent.getActivity(context, 0,
        Intent(context, MainActivity::class.java).setAction(Intent.ACTION_VIEW).setData(link.uri()).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

    /**
     * Shows each thing as a notice of its own, so a tap opens just that one. Several come as one bundle that sounds once;
     * its head, titled [title], opens [all], and names any beyond the first few.
     */
    fun show(context: Context, channel: String, headId: Int, title: String, all: AlertLink, news: List<News>, private: Boolean = false) {
        if (news.isEmpty()) return
        val nm = context.getSystemService(NotificationManager::class.java)
        val many = news.size > 1
        fun build(head: String, text: String, link: AlertLink, urgent: Boolean) = Notification.Builder(context, channel)
            .setSmallIcon(R.drawable.ic_notice).setContentTitle(head).setContentText(text.lineSequence().first())
            .setStyle(Notification.BigTextStyle().bigText(text)).setContentIntent(open(context, link)).setAutoCancel(true)
            .setCategory(if (urgent) Notification.CATEGORY_ALARM else Notification.CATEGORY_REMINDER)
            .apply {
                if (private) setVisibility(Notification.VISIBILITY_PRIVATE)
                if (many) setGroup(channel).setGroupAlertBehavior(Notification.GROUP_ALERT_SUMMARY)
            }
        for (n in news.take(MOST)) nm.notify(channel + "|" + n.key, headId, build(n.title, n.text, n.link, n.urgent).build())
        if (many) nm.notify(headId, build(title, news.take(MOST + 4).joinToString("\n") { it.title + ": " + it.text.lineSequence().first() }, all, news.any { it.urgent }).setGroupSummary(true).build())
    }
}
