package app.farmmanager

import android.content.Context
import android.os.Build
import java.io.File
import java.net.HttpURLConnection
import java.net.ServerSocket
import java.net.URL
import java.security.SecureRandom
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * The phone runs Farm Manager itself: the same engine as the laptop, built for Android and shipped inside
 * the app as libfarmengine.so. It keeps the farm in its own database on the phone and listens only on
 * 127.0.0.1. The app talks to it with a token kept in the app's private files, so other apps can't.
 */
object Engine {
    @Volatile private var process: Process? = null
    @Volatile var port: Int = 0
        private set
    private val lock = Mutex()

    val url: String get() = "http://127.0.0.1:$port"

    /** The token the engine accepts from the app; made once and kept in files that are never backed up. */
    fun token(context: Context): String {
        val f = File(context.noBackupFilesDir, "engine-token")
        if (f.exists()) f.readText().trim().takeIf { it.length >= 32 }?.let { return it }
        val bytes = ByteArray(32).also { SecureRandom().nextBytes(it) }
        val t = bytes.joinToString("") { "%02x".format(it) }
        f.writeText(t)
        return t
    }

    /** Starts the engine if it isn't running and waits until it answers. Returns its address. */
    suspend fun start(context: Context): String = lock.withLock {
        withContext(Dispatchers.IO) {
            if (process?.isAlive == true && healthy()) return@withContext url
            process?.destroy()
            val app = context.applicationContext
            val exe = File(app.applicationInfo.nativeLibraryDir, "libfarmengine.so")
            if (!exe.exists()) throw ApiError("The farm engine is missing from this install. Reinstall the app.")
            port = ServerSocket(0).use { it.localPort }
            val log = File(app.filesDir, "engine.log")
            val pb = ProcessBuilder(
                exe.absolutePath,
                "-phone",
                "-addr", "127.0.0.1:$port",
                "-db", File(app.filesDir, "farm.db").absolutePath,
                "-local-token-file", File(app.noBackupFilesDir, "engine-token").also { token(app) }.absolutePath,
                "-device-name", "${Build.MANUFACTURER} ${Build.MODEL}".trim(),
            ).directory(app.filesDir).redirectErrorStream(true).redirectOutput(log)
            // Android keeps its trusted certificates here, not where a Linux program looks; without them every
            // HTTPS request (weather, place search, Pl@ntNet, the AI provider) fails.
            pb.environment()["SSL_CERT_DIR"] = "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts"
            dnsServers(app).takeIf { it.isNotEmpty() }?.let { pb.environment()["FARM_DNS"] = it }
            AiKey.read(app)?.let { key ->
                // The farmer's own key: only this app's engine can read its environment.
                pb.environment()["FARM_AI_PROVIDER"] = AiKey.service(app).id
                pb.environment()["FARM_AI_KEY"] = key
                AiKey.model(app).takeIf { it.isNotEmpty() }?.let { pb.environment()["FARM_AI_MODEL"] = it }
                pb.environment()["FARM_AI_MONTHLY_LIMIT"] = AiKey.limit(app).toString()
                if (AiKey.nightly(app)) pb.environment()["FARM_NIGHTLY_CHECK"] = "02:00"
            }
            process = pb.start()
            repeat(100) {
                if (healthy()) return@withContext url
                if (process?.isAlive != true) throw ApiError(startFailure(log.readText()))
                delay(100)
            }
            throw ApiError("The farm engine did not start in time.")
        }
    }

    /** The phone's DNS servers, for the engine: Android has no /etc/resolv.conf for it to read. */
    private fun dnsServers(app: Context): String = try {
        val cm = app.getSystemService(android.net.ConnectivityManager::class.java)
        cm?.getLinkProperties(cm.activeNetwork)?.dnsServers.orEmpty().mapNotNull { it.hostAddress }.joinToString(",")
    } catch (e: Exception) { "" }

    /** A short reason from the engine's log: its first line usually says it (the rest is in engine.log). */
    fun startFailure(log: String): String {
        val first = log.lineSequence().map { it.trim() }.firstOrNull { it.isNotEmpty() }?.take(160)
        return "The farm engine stopped at start" + (first?.let { ": $it" } ?: ".")
    }

    fun stop() {
        process?.destroy()
        process = null
    }

    /** Restarts the engine, e.g. after the AI key changes. */
    suspend fun restart(context: Context): String {
        lock.withLock { stop() }
        return start(context)
    }

    private fun healthy(): Boolean = runCatching {
        val c = URL("$url/api/health").openConnection() as HttpURLConnection
        c.connectTimeout = 500
        c.readTimeout = 1000
        val ok = c.responseCode == 200
        c.disconnect()
        ok
    }.getOrDefault(false)
}
