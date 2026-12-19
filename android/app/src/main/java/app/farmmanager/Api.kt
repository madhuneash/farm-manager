package app.farmmanager

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.net.URLEncoder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/** A refusal or failure to show the user, in plain words. */
class ApiError(message: String, val status: Int = 0) : IOException(message)

/**
 * Talks to a Farm Manager server's REST API, the same one the web app uses.
 * Signs in with email and password and keeps only the session token it gets back.
 */
class Api(val server: String, var token: String? = null) {

    suspend fun login(email: String, password: String): String = withContext(Dispatchers.IO) {
        val c = open("POST", "/api/auth/login")
        send(c, JSONObject().put("email", email).put("password", password))
        val status = c.responseCode
        if (status != 200) throw failure(c, status)
        val cookie = c.headerFields.entries.filter { it.key.equals("Set-Cookie", ignoreCase = true) }
            .flatMap { it.value }.firstNotNullOfOrNull { sessionFrom(it) }
            ?: throw ApiError("The server did not start a session.")
        c.inputStream.close()
        token = cookie
        cookie
    }

    suspend fun logout() = withContext(Dispatchers.IO) {
        runCatching { call("POST", "/api/auth/logout", JSONObject()) }
        token = null
    }

    suspend fun farms(): JSONArray = JSONArray(get("/api/farms"))
    suspend fun dashboard(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/dashboard"))
    suspend fun animals(farm: String, q: String): JSONArray = JSONArray(get("/api/farms/$farm/animals?q=${enc(q)}"))
    suspend fun animal(farm: String, id: String): JSONObject = JSONObject(get("/api/farms/$farm/animals/$id"))
    suspend fun batches(farm: String): JSONArray = JSONArray(get("/api/farms/$farm/batches"))
    suspend fun lookup(farm: String, q: String): JSONArray = JSONArray(get("/api/farms/$farm/lookup?q=${enc(q)}"))
    suspend fun housePlants(farm: String): JSONObject = JSONObject(get("/api/farms/$farm/houseplants"))
    suspend fun plots(farm: String): JSONArray = JSONArray(get("/api/farms/$farm/plots"))

    /** Logs a watering today for a house plant. */
    suspend fun water(farm: String, plantId: String, today: String) =
        call("POST", "/api/farms/$farm/houseplants/$plantId/logs", JSONObject().put("type", "water").put("date", today))

    /** Records milk (litres) or eggs (count) for an animal or a flock. */
    suspend fun production(farm: String, subjectType: String, subjectId: String, product: String, qty: Double, today: String) =
        call("POST", "/api/farms/$farm/events", JSONObject()
            .put("subject_type", subjectType).put("subject_id", subjectId).put("type", "production").put("date", today)
            .put("data", JSONObject().put("product", product).put("qty", qty)))

    private suspend fun get(path: String): String = withContext(Dispatchers.IO) { call("GET", path, null) }

    private suspend fun call(method: String, path: String, body: JSONObject?): String = withContext(Dispatchers.IO) {
        val c = open(method, path)
        if (body != null) send(c, body)
        val status = c.responseCode
        if (status !in 200..299) throw failure(c, status)
        c.inputStream.bufferedReader().use { it.readText() }
    }

    private fun open(method: String, path: String): HttpURLConnection {
        addressProblem(server)?.let { throw ApiError(it) }
        val c = URL(server.trimEnd('/') + path).openConnection() as HttpURLConnection
        c.requestMethod = method
        c.connectTimeout = 10_000
        c.readTimeout = 20_000
        c.instanceFollowRedirects = false
        c.setRequestProperty("Accept", "application/json")
        c.setRequestProperty("X-Requested-With", "farm-manager") // the server's check against cross-site requests
        token?.let { c.setRequestProperty("Cookie", "fm_session=$it") }
        return c
    }

    private fun send(c: HttpURLConnection, body: JSONObject) {
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        c.outputStream.use { it.write(body.toString().toByteArray()) }
    }

    private fun failure(c: HttpURLConnection, status: Int): ApiError {
        val text = runCatching { c.errorStream?.bufferedReader()?.use { it.readText() } }.getOrNull()
        val msg = runCatching { JSONObject(text ?: "").optString("error") }.getOrNull().orEmpty()
        return when {
            status == 401 -> ApiError(msg.ifEmpty { "Please sign in again." }, status)
            msg.isNotEmpty() -> ApiError(msg.replaceFirstChar { it.uppercase() }, status)
            else -> ApiError("The server replied with error $status.", status)
        }
    }

    companion object {
        private fun enc(s: String) = URLEncoder.encode(s, "UTF-8")

        /** The session token in a Set-Cookie header, or null. */
        fun sessionFrom(header: String): String? =
            header.split(';').first().trim().takeIf { it.startsWith("fm_session=") }?.substringAfter('=')?.takeIf { it.isNotEmpty() }

        /**
         * Why this server address is refused, or null when it is fine: https anywhere, or plain http only to
         * this phone, a home network, an emulator's host or Tailscale, so a password never crosses the internet
         * unencrypted.
         */
        fun addressProblem(server: String): String? {
            val uri = runCatching { URI(server.trim()) }.getOrNull() ?: return "That doesn't look like a web address."
            val host = uri.host?.lowercase() ?: return "Enter the address with http:// or https://, e.g. http://192.168.1.20:8080"
            return when (uri.scheme?.lowercase()) {
                "https" -> null
                "http" -> if (isPrivateHost(host)) null
                    else "Plain http is only allowed on your own network. Use https:// for an address on the internet."
                else -> "Enter the address with http:// or https://"
            }
        }

        fun isPrivateHost(host: String): Boolean {
            if (host == "localhost" || host.endsWith(".local") || host.endsWith(".lan") || host.endsWith(".home.arpa")) return true
            val parts = host.split('.')
            if (parts.size != 4) return false
            val n = parts.map { it.toIntOrNull() ?: return false }
            if (n.any { it !in 0..255 }) return false
            return n[0] == 10 || n[0] == 127 ||
                (n[0] == 172 && n[1] in 16..31) ||
                (n[0] == 192 && n[1] == 168) ||
                (n[0] == 100 && n[1] in 64..127) // Tailscale and other carrier-grade NAT addresses
        }
    }
}
