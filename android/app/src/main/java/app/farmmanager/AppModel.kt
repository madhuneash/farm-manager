package app.farmmanager

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/** A farm the account can open. */
data class Farm(val id: String, val name: String, val currency: String, val role: String)

enum class Tab(val label: String, val icon: String) { Today("Today", "🏡"), Animals("Animals", "🐄"), Plants("Plants", "🪴"), Crops("Crops", "🌾") }

/** Where the app is: starting its engine, first-run setup, or the farm itself. */
enum class Phase { Starting, Setup, Main, Failed }

/** The pairing with the laptop, as the phone sees it. */
data class LinkState(val url: String, val lastSyncAt: String?, val lastError: String)

/** Pairing steps: find the laptop, compare the fingerprint and type the code. */
data class Probe(val url: String, val fingerprint: String)

/** Everything the screens show, kept across screen rotations. */
class AppModel(app: Application) : AndroidViewModel(app) {
    private val session = Session(app)
    private var api: Api? = null

    var phase by mutableStateOf(Phase.Starting)
    var startError by mutableStateOf<String?>(null)
    var farms by mutableStateOf<List<Farm>>(emptyList())
    var farm by mutableStateOf<Farm?>(null)
    var tab by mutableStateOf(Tab.Today)
    var busy by mutableStateOf(false)
    var error by mutableStateOf<String?>(null)
    var message by mutableStateOf<String?>(null)

    var link by mutableStateOf<LinkState?>(null)
    var syncing by mutableStateOf(false)
    var probe by mutableStateOf<Probe?>(null)
    var showLaptop by mutableStateOf(false)
    var showFullApp by mutableStateOf(false)

    var dashboard by mutableStateOf<JSONObject?>(null)
    var animals by mutableStateOf<JSONArray?>(null)
    var batches by mutableStateOf<JSONArray?>(null)
    var plants by mutableStateOf<JSONObject?>(null)
    var plots by mutableStateOf<JSONArray?>(null)
    var animal by mutableStateOf<JSONObject?>(null) // the open animal record, or null
    var query by mutableStateOf("")

    /** The engine's address and the session, for the full app's web view. */
    val engineUrl: String get() = Engine.url
    val sessionToken: String? get() = api?.session

    init {
        start()
    }

    private fun today() = LocalDate.now().toString()

    /** Starts the engine, then opens the farm or the first-run setup. */
    fun start() {
        viewModelScope.launch {
            phase = Phase.Starting
            startError = null
            try {
                val ctx = getApplication<Application>()
                val base = Engine.start(ctx)
                val a = Api(base, Engine.token(ctx))
                api = a
                val st = a.status()
                readLink(st)
                if (st.optBoolean("has_account")) {
                    a.newSession()
                    loadFarmsNow()
                    phase = Phase.Main
                    if (link != null) syncNow(quiet = true)
                } else {
                    phase = Phase.Setup
                }
            } catch (e: Exception) {
                startError = e.message ?: "The app could not start."
                phase = Phase.Failed
            }
        }
    }

    private fun readLink(st: JSONObject) {
        val l = st.optJSONObject("link")
        link = l?.let { LinkState(it.optString("url"), it.optString("last_sync_at").ifEmpty { null }, it.optString("last_error")) }
    }

    /** Runs a request, showing the spinner and any error. */
    private fun work(block: suspend (Api) -> Unit) {
        val a = api ?: return
        viewModelScope.launch {
            busy = true
            error = null
            try {
                block(a)
            } catch (e: ApiError) {
                if (e.status == 401) runCatching { a.newSession() } // sessions last 30 days; get a fresh one
                error = e.message
            } catch (e: java.io.IOException) {
                error = "The farm engine on this phone did not answer. Close and reopen the app."
            } catch (e: org.json.JSONException) {
                error = "A reply was not understood."
            } finally {
                busy = false
            }
        }
    }

    // ---------------------------------------------------------------- pairing and sync

    /** Step 1: find the laptop at the address shown on its Phones page. */
    fun findLaptop(address: String) = work { a ->
        probe = null
        val p = a.probe(address.trim())
        probe = Probe(p.getString("url"), p.getString("fingerprint"))
    }

    /** Step 2: pair with the code, then bring the farm across. */
    fun pair(code: String) {
        val p = probe ?: return
        work { a ->
            val r = a.pair(p.url, p.fingerprint, code.trim())
            probe = null
            readLink(a.status())
            a.newSession()
            loadFarmsNow()
            phase = Phase.Main
            showLaptop = false
            val s = r.optJSONObject("summary")
            message = r.optString("sync_error").ifEmpty { null }?.let { "Paired, but the first sync failed: $it" }
                ?: "✅ Paired. ${s?.optInt("received") ?: 0} records came from the laptop."
        }
    }

    fun cancelPairing() {
        probe = null
        error = null
    }

    fun unpair() = work { a ->
        a.unpair()
        link = null
        message = "This phone is no longer paired. The farm stays on the phone."
    }

    /** Syncs now. Quiet syncs (on opening the app) only speak up when something arrived. */
    fun syncNow(quiet: Boolean = false) {
        val a = api ?: return
        if (link == null || syncing) return
        viewModelScope.launch {
            syncing = true
            try {
                val s = a.sync()
                val got = s.optInt("received")
                val sent = s.optInt("sent")
                if (!quiet || got > 0) message = syncMessage(sent, got)
                if (got > 0) refreshNow(a)
            } catch (e: Exception) {
                if (!quiet) error = e.message
            } finally {
                runCatching { readLink(a.status()) }
                syncing = false
            }
        }
    }

    /** The app came back to the screen: catch up with the laptop. */
    fun onForeground() {
        if (phase == Phase.Main) syncNow(quiet = true)
    }

    /** After the full app (web view) changed things, show them here too. */
    fun closeFullApp() {
        showFullApp = false
        if (phase == Phase.Setup) {
            // The person may have made an account and farm in the full app.
            work { a ->
                if (a.status().optBoolean("has_account")) {
                    a.newSession()
                    loadFarmsNow()
                    phase = Phase.Main
                }
            }
        } else {
            work { a -> loadFarmsNow() }
            syncNow(quiet = true)
        }
    }

    fun openFullApp() {
        showFullApp = true
    }

    // ---------------------------------------------------------------- farm

    private suspend fun loadFarmsNow() {
        val a = api ?: return
        val list = a.farms()
        farms = (0 until list.length()).map {
            val f = list.getJSONObject(it)
            Farm(f.getString("id"), f.getString("name"), f.optString("currency", "INR"), f.optString("role", "worker"))
        }
        farm = farms.firstOrNull { it.id == session.farmId } ?: farms.firstOrNull()
        refreshNow(a)
    }

    fun pickFarm(f: Farm) {
        farm = f
        session.farmId = f.id
        dashboard = null; animals = null; batches = null; plants = null; plots = null; animal = null
        refresh()
    }

    fun openTab(t: Tab) {
        tab = t
        animal = null
        refresh()
    }

    fun refresh() = work { a -> refreshNow(a) }

    private suspend fun refreshNow(a: Api) {
        val f = farm ?: return
        session.farmId = f.id
        when (tab) {
            Tab.Today -> dashboard = a.dashboard(f.id)
            Tab.Animals -> {
                animals = a.animals(f.id, query.trim())
                batches = a.batches(f.id)
            }
            Tab.Plants -> plants = a.housePlants(f.id)
            Tab.Crops -> plots = a.plots(f.id)
        }
        animal?.let { cur -> animal = a.animal(f.id, cur.getJSONObject("animal").getString("id")) }
    }

    fun search(q: String) {
        query = q
        refresh()
    }

    fun openAnimal(id: String) = work { a -> animal = a.animal(farm!!.id, id) }

    fun closeAnimal() {
        animal = null
    }

    fun water(plantId: String, name: String) = work { a ->
        a.water(farm!!.id, plantId, today())
        message = "💧 $name watered"
        plants = a.housePlants(farm!!.id)
    }

    fun plotWatered(plotId: String, name: String) = work { a ->
        a.plotWatered(farm!!.id, plotId, today())
        message = "💧 $name watered"
        plots = a.plots(farm!!.id)
    }

    fun logProduction(subjectType: String, subjectId: String, product: String, qty: Double, label: String) = work { a ->
        a.production(farm!!.id, subjectType, subjectId, product, qty, today())
        message = if (product == "milk") "🥛 ${fmtQty(qty)} L recorded for $label" else "🥚 ${fmtQty(qty)} eggs recorded for $label"
        if (animal != null) animal = a.animal(farm!!.id, subjectId)
    }
}

fun fmtQty(q: Double): String = if (q == Math.floor(q)) q.toLong().toString() else "%.1f".format(q)

fun syncMessage(sent: Int, received: Int): String = when {
    sent == 0 && received == 0 -> "⇅ Up to date with the laptop"
    else -> "⇅ Synced: ${plural(sent, "change")} sent, ${plural(received, "change")} received"
}

fun plural(n: Int, word: String) = if (n == 1) "1 $word" else "$n ${word}s"

/** "just now", "5 min ago", "3 h ago", "2 days ago" for a UTC time like 2026-12-19T10:15:00Z. */
fun ago(iso: String?, now: Instant = Instant.now()): String {
    if (iso.isNullOrEmpty()) return "never"
    val t = runCatching { Instant.parse(iso) }.getOrNull() ?: return iso
    val m = Duration.between(t, now).toMinutes()
    return when {
        m < 1 -> "just now"
        m < 60 -> "$m min ago"
        m < 60 * 24 -> "${m / 60} h ago"
        m < 60 * 48 -> "yesterday"
        else -> "${m / (60 * 24)} days ago"
    }
}
