package app.farmmanager

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/** A refusal or failure to show the user, in plain words. */
class ApiError(message: String, val status: Int = 0, val code: String = "", val most: Long = 0, val sure: String = "") : IOException(message)

/**
 * Talks to the Farm Manager engine running on this phone, through the same REST API the web app uses.
 * [localToken] admits the app to the engine's own routes (sign-in without a password, pairing, sync).
 */
class Api(private val base: String, private val localToken: String, var session: String? = null) {

    // ---- the app's own routes

    suspend fun status(): JSONObject = JSONObject(call("GET", "/api/local/status", null, local = true))

    /** Signs the app in as the phone's account, with no password. */
    suspend fun newSession(): String {
        val t = JSONObject(call("POST", "/api/local/session", JSONObject(), local = true)).getString("token")
        session = t
        return t
    }

    /** Finds the laptop and returns its address and certificate fingerprint, to compare before pairing. */
    suspend fun localAccount(name: String) = call("POST", "/api/local/account", JSONObject().put("name", name), local = true)

    suspend fun probe(address: String): JSONObject =
        JSONObject(call("POST", "/api/local/probe", JSONObject().put("address", address), local = true, timeout = 30_000))

    suspend fun pair(url: String, fingerprint: String, code: String): JSONObject =
        JSONObject(call("POST", "/api/local/pair", JSONObject().put("url", url).put("fingerprint", fingerprint).put("code", code),
            local = true, timeout = 300_000))

    /** Points the pairing at another address of the same laptop (checked by its certificate). */
    suspend fun moveTo(address: String): JSONObject =
        JSONObject(call("PUT", "/api/local/address", JSONObject().put("address", address), local = true, timeout = 30_000))

    suspend fun unpair() { call("DELETE", "/api/local/pair", null, local = true) }

    suspend fun sync(): JSONObject = JSONObject(call("POST", "/api/local/sync", JSONObject(), local = true, timeout = 300_000))

    // ---- the farm

    suspend fun farms(): JSONArray = JSONArray(get("/api/farms"))
    suspend fun dashboard(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/dashboard"))
    suspend fun animals(farm: String, q: String, status: String = ""): JSONArray = JSONArray(get("/api/farms/$farm/animals?q=${enc(q)}&status=${enc(status)}"))
    suspend fun animal(farm: String, id: String): JSONObject = JSONObject(get("/api/farms/$farm/animals/$id"))
    suspend fun batches(farm: String, status: String = ""): JSONArray = JSONArray(get("/api/farms/$farm/batches?status=${enc(status)}"))
    suspend fun batch(farm: String, id: String): JSONObject = JSONObject(get("/api/farms/$farm/batches/$id"))
    suspend fun housePlant(farm: String, id: String): JSONObject = JSONObject(get("/api/farms/$farm/houseplants/$id"))
    suspend fun money(farm: String, type: String, id: String): JSONArray = JSONArray(get("/api/farms/$farm/money?link_type=$type&link_id=$id"))

    suspend fun getJson(path: String): JSONObject = JSONObject(get(path))
    suspend fun post(path: String, body: JSONObject): JSONObject = JSONObject(call("POST", path, body, timeout = 120_000))

    /** A request the laptop answers when its work is done, such as identifying a plant: up to 6 minutes. */
    suspend fun postAndWait(path: String, body: JSONObject): JSONObject = JSONObject(call("POST", path, body, timeout = 370_000))
    suspend fun put(path: String, body: JSONObject): JSONObject = JSONObject(call("PUT", path, body))
    suspend fun patch(path: String, body: JSONObject): JSONObject = JSONObject(call("PATCH", path, body))
    suspend fun housePlants(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/houseplants"))
    suspend fun plots(farm: String): JSONArray = JSONArray(get("/api/farms/$farm/plots"))
    suspend fun healthPlan(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/health/plan"))
    suspend fun healthAlerts(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/health/alerts"))
    suspend fun healthBenefits(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/health/benefits"))

    /** A plot with its full plan; fetches fresh weather first. */
    suspend fun plot(farm: String, id: String): JSONObject = JSONObject(get("/api/farms/$farm/plots/$id"))

    /** Logs a watering of a crop plot today. Without litres the soil is taken as fully watered. */
    suspend fun plotWatered(farm: String, plotId: String, today: String) =
        call("POST", "/api/farms/$farm/plots/$plotId/logs", JSONObject().put("type", "watering").put("date", today))

    /** Logs a watering today for a house plant. */
    suspend fun water(farm: String, plantId: String, today: String) =
        call("POST", "/api/farms/$farm/houseplants/$plantId/logs", JSONObject().put("type", "water").put("date", today))

    /** Records milk (litres) or eggs (count) for an animal or a flock. */
    suspend fun production(farm: String, subjectType: String, subjectId: String, product: String, qty: Double, today: String) =
        call("POST", "/api/farms/$farm/events", JSONObject()
            .put("subject_type", subjectType).put("subject_id", subjectId).put("type", "production").put("date", today)
            .put("data", JSONObject().put("product", product).put("qty", qty)))

    /** The website shop, which the laptop answers: slower than the phone's own engine. [path] is what follows /shop. */
    suspend fun shop(method: String, farm: String, path: String, body: JSONObject? = null): String = call(method, "/api/farms/$farm/shop$path", body, timeout = 150_000)

    suspend fun getArray(path: String): JSONArray = JSONArray(get(path))
    suspend fun getObject(path: String): JSONObject = JSONObject(get(path))
    suspend fun delete(path: String): String = call("DELETE", path, null)
    suspend fun lookup(farm: String, q: String): JSONArray = JSONArray(get("/api/farms/$farm/lookup?q=${enc(q)}"))

    /** A picture (a photo or a QR label) from the engine. */
    suspend fun bytes(path: String): ByteArray = withContext(Dispatchers.IO) {
        val c = URL(base.trimEnd('/') + path).openConnection() as HttpURLConnection
        c.connectTimeout = 5_000
        c.readTimeout = 60_000 // the shop's pictures and invoices come from the laptop
        c.setRequestProperty("X-Requested-With", "farm-manager")
        session?.let { c.setRequestProperty("Cookie", "fm_session=$it") }
        val status = c.responseCode
        if (status !in 200..299) throw failure(c, status)
        c.inputStream.use { it.readBytes() }
    }

    private suspend fun get(path: String): String = call("GET", path, null)

    private suspend fun call(method: String, path: String, body: JSONObject?, local: Boolean = false, timeout: Int = 20_000): String {
        val sure = mutableListOf<String>()
        while (true) {
            try {
                return callOnce(method, path, body, local, timeout, sure)
            } catch (e: ApiError) {
                // The engine asks before it saves something unlikely: nothing is saved yet.
                if (e.code != "ask" || e.sure.isEmpty() || e.sure in sure) throw e
                if (!Question.ask(e.message.orEmpty())) throw ApiError(t("Not saved."), e.status)
                sure += e.sure
            }
        }
    }

    private suspend fun callOnce(method: String, path: String, body: JSONObject?, local: Boolean, timeout: Int, sure: List<String>): String =
        withContext(Dispatchers.IO) {
            val c = URL(base.trimEnd('/') + path).openConnection() as HttpURLConnection
            c.requestMethod = method
            c.connectTimeout = 5_000
            c.readTimeout = timeout
            c.instanceFollowRedirects = false
            c.setRequestProperty("Accept", "application/json")
            c.setRequestProperty("X-Requested-With", "farm-manager") // the engine's check against cross-site requests
            if (sure.isNotEmpty()) c.setRequestProperty("X-Sure", sure.joinToString(","))
            if (local) c.setRequestProperty("X-Local-Token", localToken)
            session?.let { c.setRequestProperty("Cookie", "fm_session=$it") }
            if (body != null) {
                c.doOutput = true
                c.setRequestProperty("Content-Type", "application/json")
                c.outputStream.use { it.write(body.toString().toByteArray()) }
            }
            val status = c.responseCode
            if (status !in 200..299) throw failure(c, status)
            if (status == 204) "{}" else c.inputStream.bufferedReader().use { it.readText() }
        }

    private fun failure(c: HttpURLConnection, status: Int): ApiError {
        val text = runCatching { c.errorStream?.bufferedReader()?.use { it.readText() } }.getOrNull()
        val o = runCatching { JSONObject(text ?: "") }.getOrNull()
        return ApiError(said(errorMessage(text, status)), status, o?.optString("code").orEmpty(), o?.optLong("most") ?: 0, o?.optString("sure").orEmpty())
    }

    companion object {
        private fun enc(s: String) = URLEncoder.encode(s, "UTF-8")

        /** The engine's error text, first letter capitalised, or a plain fallback. */
        fun errorMessage(body: String?, status: Int): String {
            val msg = runCatching { JSONObject(body ?: "").optString("error") }.getOrNull().orEmpty()
            return if (msg.isNotEmpty()) msg.replaceFirstChar { it.uppercase() } else "Something went wrong (error $status)."
        }

        /** Groups a fingerprint for reading: the engine already sends 4-character groups; keep 8 per line. */
        fun fingerprintLines(fp: String): String =
            fp.trim().split(' ').filter { it.isNotEmpty() }.chunked(8).joinToString("\n") { it.joinToString(" ") }
    }
}
