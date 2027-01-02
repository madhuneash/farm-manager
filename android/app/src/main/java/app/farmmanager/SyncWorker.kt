package app.farmmanager

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import java.util.concurrent.TimeUnit

/**
 * Syncs with the laptop in the background about every 15 minutes (Android's shortest interval) when there
 * is a network. If the laptop is off or away, the sync waits for the next turn: the phone works on its own.
 * Each morning it also sends the day's irrigation and vaccine notices, and any new disease alert at once.
 */
class SyncWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        if (inputData.getBoolean("soon", false)) return try {
            val api = Api(Engine.start(applicationContext), Engine.token(applicationContext))
            if (!api.status().isNull("link")) api.sync()
            Result.success()
        } catch (e: Exception) { if (runAttemptCount < 3) Result.retry() else Result.success() } // then the 15-minute turn
        return try {
            val base = Engine.start(applicationContext)
            val api = Api(base, Engine.token(applicationContext))
            if (!api.status().isNull("link")) {
                try { api.sync() } catch (e: Exception) { /* the laptop being away is normal */ }
            }
            waitForNightCheck(api)
            try { IrrigationNotice.check(applicationContext, api) } catch (e: Exception) { /* try again next turn */ }
            try { HealthNotice.check(applicationContext, api) } catch (e: Exception) { /* try again next turn */ }
            try { ShopNotice.check(applicationContext, api) } catch (e: Exception) { /* try again next turn */ }
            try { planReminders(api) } catch (e: Exception) { /* try again next turn */ }
            Result.success()
        } catch (e: Exception) {
            Result.success() // the laptop being away is normal; the next turn tries again
        }
    }

    /**
     * With the farmer's own AI key the engine starts the overnight check by itself after 2 am. Keep this job
     * (and so the engine) alive while it runs, for up to 9 minutes; a longer check finishes on a later turn.
     */
    private suspend fun waitForNightCheck(api: Api) {
        if (!AiKey.has(applicationContext) || !AiKey.nightly(applicationContext)) return
        val farm = Session(applicationContext).farmId.ifEmpty { return }
        runCatching { api.newSession() }
        repeat(54) {
            val last = runCatching { api.getJson("/api/farms/$farm/health/alerts").optJSONObject("last_check") }.getOrNull()
            if (last?.optString("status") != "pending") return
            kotlinx.coroutines.delay(10_000)
        }
    }

    /** Sets this phone's alarms for the reminders, including ones added on the laptop since the last turn. */
    private suspend fun planReminders(api: Api) {
        if (api.session == null) api.newSession()
        val farms = api.farms()
        for (i in 0 until farms.length()) {
            val farm = farms.getJSONObject(i).getString("id")
            val notes = api.getArray("/api/farms/$farm/notes?status=open").list { getJSONObject(it) }
            ReminderAlarm.plan(applicationContext, farm, notes)
        }
    }

    companion object {
        /** Sends what was just written, when the farmer leaves the app before it was sent. */
        fun soon(context: Context) {
            val req = OneTimeWorkRequestBuilder<SyncWorker>().setInputData(workDataOf("soon" to true))
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()).build()
            WorkManager.getInstance(context).enqueueUniqueWork("farm-sync-soon", ExistingWorkPolicy.REPLACE, req)
        }

        fun schedule(context: Context) {
            val req = PeriodicWorkRequestBuilder<SyncWorker>(15, TimeUnit.MINUTES)
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork("farm-sync", ExistingPeriodicWorkPolicy.KEEP, req)
        }
    }
}
