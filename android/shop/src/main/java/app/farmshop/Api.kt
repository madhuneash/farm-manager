package app.farmshop

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.net.URLEncoder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/** A refusal or failure to show the customer, in plain words. */
class Problem(message: String, val status: Int = 0, val code: String = "") : IOException(message)

/** Where the cart and the sign-in are kept between visits. */
interface Jar { fun all(): Map<String, String>; fun put(name: String, value: String?) }

/** Talks to a farm's shop through the same API as its website. [base] is the shop's address, with no slash at the end. */
class Api(val base: String, private val jar: Jar) {
    suspend fun get(path: String) = JSONObject(text("GET", path))
    suspend fun list(path: String): List<JSONObject> = JSONArray(text("GET", path)).objects()
    suspend fun send(method: String, path: String, body: JSONObject? = null, timeout: Int = 30_000) = JSONObject(text(method, path, body, timeout))

    private suspend fun text(method: String, path: String, body: JSONObject? = null, timeout: Int = 20_000) = bytes(path, method, body, timeout).decodeToString()

    suspend fun bytes(path: String, method: String = "GET", body: JSONObject? = null, timeout: Int = 30_000): ByteArray = withContext(Dispatchers.IO) {
        try {
            val c = URL("$base/api$path").openConnection() as HttpURLConnection
            try {
                c.requestMethod = method
                c.connectTimeout = 10_000
                c.readTimeout = timeout
                c.instanceFollowRedirects = false // the sign-in goes to this address and no other
                c.setRequestProperty("X-Requested-With", "farm-shop") // the shop's check against other sites
                val cookies = jar.all().entries.joinToString("; ") { "${it.key}=${it.value}" }
                if (cookies.isNotEmpty()) c.setRequestProperty("Cookie", cookies)
                if (body != null) {
                    c.doOutput = true
                    c.setRequestProperty("Content-Type", "application/json")
                    c.outputStream.use { it.write(body.toString().toByteArray()) }
                }
                val status = c.responseCode
                c.headerFields.filterKeys { it.equals("Set-Cookie", true) }.values.flatten().forEach { line -> readCookie(line)?.let { jar.put(it.first, it.second) } }
                if (status !in 200..299) throw failure(c.errorStream?.use { it.readBytes().decodeToString() }, status)
                c.inputStream.use { it.readBytes() }
            } finally { c.disconnect() }
        } catch (e: Problem) { throw e } catch (e: IOException) { throw Problem("We can't reach the shop. Check your internet and try again.") }
    }
}

fun failure(body: String?, status: Int): Problem {
    val o = runCatching { JSONObject(body ?: "") }.getOrNull()
    return Problem(o?.optString("error").orEmpty().ifEmpty { if (status in 300..399) "The shop has moved. Check its address." else "Something went wrong. Please try again." }, status, o?.optString("code").orEmpty())
}

/** A Set-Cookie line as its name and value; no value when the shop is taking it away. Only the shop's own two are kept. */
fun readCookie(line: String): Pair<String, String?>? {
    val parts = line.split(';').map { it.trim() }
    val (name, value) = parts[0].split('=', limit = 2).takeIf { it.size == 2 } ?: return null
    if (name != "shop_cart" && name != "shop_session") return null
    val gone = value.isEmpty() || parts.any { it.startsWith("max-age=", true) && (it.substring(8).toLongOrNull() ?: 1) <= 0 }
    return name to value.takeIf { !gone }
}

/** The shop's address as typed, made complete. Throws what is wrong with it, in words to show. */
fun cleanAddress(typed: String): String {
    val t = typed.trim().trimEnd('/')
    if (t.isEmpty()) throw Problem("Enter the shop's address")
    val bare = !t.contains("://")
    val u = runCatching { URI(if (bare) "https://$t" else t) }.getOrNull()
    val host = u?.host
    if (host == null || u.userInfo != null || u.query != null || u.fragment != null || u.scheme.lowercase() !in listOf("http", "https")) throw Problem("That doesn't look like a web address")
    val near = isPrivate(host)
    val scheme = if (bare && near) "http" else u.scheme.lowercase()
    if (scheme == "http" && !near) throw Problem("The address must start with https, so nobody can read your password on the way")
    return "$scheme://$host" + (if (u.port > 0) ":${u.port}" else "") + u.path.orEmpty().trimEnd('/')
}

/** An address at home or on a private network, where plain http is all right. */
fun isPrivate(host: String): Boolean {
    if (host == "localhost" || host.endsWith(".local")) return true
    val n = host.split('.').map { it.toIntOrNull() ?: return false }
    if (n.size != 4 || n.any { it !in 0..255 }) return false
    return n[0] == 10 || n[0] == 127 || n[0] == 192 && n[1] == 168 || n[0] == 172 && n[1] in 16..31 || n[0] == 100 && n[1] in 64..127
}

fun enc(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")
fun JSONArray?.objects(): List<JSONObject> = if (this == null) emptyList() else (0 until length()).map { getJSONObject(it) }
fun JSONArray?.strings(): List<String> = if (this == null) emptyList() else (0 until length()).map { getString(it) }
fun JSONObject.objects(key: String) = optJSONArray(key).objects()
fun JSONObject.strings(key: String) = optJSONArray(key).strings()
/** A text, or "" when it is missing or null (optString would say "null"). */
fun JSONObject.str(key: String): String = if (isNull(key)) "" else optString(key)
