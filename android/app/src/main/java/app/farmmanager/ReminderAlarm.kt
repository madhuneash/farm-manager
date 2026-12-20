package app.farmmanager

import android.Manifest
import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId

/**
 * Phone notices for the reminders people write. Each open reminder due in the next 8 days gets an alarm at its
 * time, or at 8 am on its day when it has no time. Android may hold an alarm back by a few minutes to save the
 * battery (no exact-alarm permission is asked for). Alarms are planned again whenever the app shows reminders
 * and after every background sync, so ones added on the laptop arrive too, and a restart of the phone loses
 * nothing for long.
 */
object ReminderAlarm {
    private const val PREFS = "reminder-alarms"
    const val CHANNEL = "reminders"
    private const val DEFAULT_HOUR = 8

    /** When the notice for this reminder goes off, or null when it has no day. */
    fun fireAt(n: JSONObject): LocalDateTime? {
        val day = runCatching { LocalDate.parse(n.optString("due_on")) }.getOrNull() ?: return null
        val time = runCatching { LocalTime.parse(n.optString("due_time")) }.getOrNull() ?: LocalTime.of(DEFAULT_HOUR, 0)
        return day.atTime(time)
    }

    /** Sets an alarm for each open reminder due soon, and clears alarms for ones done, moved or cancelled. */
    fun plan(context: Context, farmId: String, notes: List<JSONObject>) {
        val am = context.getSystemService(AlarmManager::class.java) ?: return
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val now = LocalDateTime.now()
        val until = now.plusDays(8)
        val wanted = mutableMapOf<String, Long>()
        for (n in notes) {
            if (n.optString("status") != "open") continue
            val at = fireAt(n) ?: continue
            if (at.isBefore(now) || at.isAfter(until)) continue
            wanted[n.optString("id")] = at.atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()
            val pi = pending(context, farmId, n, PendingIntent.FLAG_UPDATE_CURRENT) ?: continue
            am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, wanted.getValue(n.optString("id")), pi)
        }
        // Clear the ones no longer wanted (done, cancelled, moved past the window).
        val before = prefs.getStringSet("ids-$farmId", emptySet())!!
        for (id in before - wanted.keys) {
            val stub = JSONObject().put("id", id)
            pending(context, farmId, stub, PendingIntent.FLAG_NO_CREATE)?.let { am.cancel(it); it.cancel() }
        }
        prefs.edit().putStringSet("ids-$farmId", wanted.keys).apply()
    }

    private fun pending(context: Context, farmId: String, n: JSONObject, flag: Int): PendingIntent? {
        val i = Intent(context, ReminderReceiver::class.java).setAction("app.farmmanager.REMINDER")
            .setData(android.net.Uri.parse("farmmanager://reminder/${n.optString("id")}")) // one alarm per reminder
            .putExtra("farm", farmId).putExtra("id", n.optString("id"))
            .putExtra("title", n.optString("title")).putExtra("subject", if (n.optString("subject_type") == "farm") "" else n.optString("subject_label"))
            .putExtra("note", n.optString("note"))
        return PendingIntent.getBroadcast(context, n.optString("id").hashCode(), i, flag or PendingIntent.FLAG_IMMUTABLE)
    }

    fun show(context: Context, farmId: String, id: String, title: String, subject: String, note: String) {
        if (Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, "Reminders", NotificationManager.IMPORTANCE_HIGH).apply {
            description = "Reminders you or your team wrote, at their day and time"
        })
        val open = PendingIntent.getActivity(context, id.hashCode(), Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP), PendingIntent.FLAG_IMMUTABLE)
        fun action(kind: String, label: String): Notification.Action {
            val i = Intent(context, ReminderReceiver::class.java).setAction("app.farmmanager.REMINDER_$kind")
                .setData(android.net.Uri.parse("farmmanager://reminder/$id/$kind")).putExtra("farm", farmId).putExtra("id", id)
            val pi = PendingIntent.getBroadcast(context, (id + kind).hashCode(), i, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
            return Notification.Action.Builder(null, label, pi).build()
        }
        val text = listOf(subject, note).filter { it.isNotEmpty() }.joinToString(" · ")
        val n = Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.mipmap.ic_launcher)
            .setContentTitle("🔔 $title")
            .setContentText(text.ifEmpty { t("Reminder") })
            .setStyle(Notification.BigTextStyle().bigText(text.ifEmpty { t("Reminder") }))
            .setContentIntent(open)
            .setAutoCancel(true)
            .setCategory(Notification.CATEGORY_REMINDER)
            .addAction(action("DONE", "✔ " + t("Done")))
            .addAction(action("LATER", "⏰ " + t("Tomorrow")))
            .build()
        nm.notify(id.hashCode(), n)
    }
}

/** Shows a reminder's notice at its time, and handles its Done and Tomorrow buttons. */
class ReminderReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val farm = intent.getStringExtra("farm") ?: return
        val id = intent.getStringExtra("id") ?: return
        when (intent.action) {
            "app.farmmanager.REMINDER" -> ReminderAlarm.show(context, farm, id, intent.getStringExtra("title").orEmpty(),
                intent.getStringExtra("subject").orEmpty(), intent.getStringExtra("note").orEmpty())
            "app.farmmanager.REMINDER_DONE", "app.farmmanager.REMINDER_LATER" -> {
                val done = intent.action!!.endsWith("DONE")
                val result = goAsync()
                CoroutineScope(Dispatchers.IO).launch {
                    try {
                        val api = Api(Engine.start(context), Engine.token(context))
                        api.newSession()
                        if (done) api.post("/api/farms/$farm/notes/$id/done", JSONObject())
                        else {
                            val n = api.getArray("/api/farms/$farm/notes?status=open").list { getJSONObject(it) }.firstOrNull { it.optString("id") == id }
                            api.post("/api/farms/$farm/notes/$id/snooze", JSONObject().put("due_on", LocalDate.now().plusDays(1).toString())
                                .put("due_time", n?.optString("due_time").orEmpty()))
                        }
                        context.getSystemService(NotificationManager::class.java).cancel(id.hashCode())
                        if (!api.status().isNull("link")) runCatching { api.sync() } // tell the laptop straight away
                        val notes = api.getArray("/api/farms/$farm/notes?status=open").list { getJSONObject(it) }
                        ReminderAlarm.plan(context, farm, notes)
                    } catch (e: Exception) {
                        // The engine did not answer: the notice stays, and the reminder can be finished in the app.
                    } finally {
                        result.finish()
                    }
                }
            }
        }
    }
}
