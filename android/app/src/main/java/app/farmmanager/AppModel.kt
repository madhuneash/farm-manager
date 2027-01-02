package app.farmmanager

import android.app.Application
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/** A farm the account can open. */
data class Farm(val id: String, val name: String, val currency: String, val role: String, val zone: String = "", val country: String = "")

enum class Tab(val label: String, val icon: String) { Today("Today", "🏡"), Animals("Animals", "🐄"), Feed("Feed", "🌽"), Crops("Crops", "🌾"), Planning("Planning", "🗓️"), Shop("Shop", "🛒") }

/** A page opened on top of the tabs: a record to look into, settings, or plant identification. */
sealed class Page {
    data class Animal(val id: String) : Page()
    data class Batch(val id: String) : Page()
    data class Plant(val id: String) : Page()
    data class Plot(val id: String) : Page()
    data class Hive(val id: String) : Page()
    data class Store(val id: String) : Page()
    data class Place(val id: String) : Page()
    /** Every shed, pen and pond, or those for one kind of animal. */
    data class Places(val species: String? = null) : Page()
    /** The planner for a new farm, or a plan kept earlier. */
    data class Planner(val id: String = "") : Page()
    /** Working back from what to sell each month to the parents, eggs, room and feed. */
    data object Breeding : Page()
    data object Settings : Page()
    /** An order from the website. */
    data class ShopOrder(val id: String) : Page()
    /** What the records say about doing better, or the farm's business. [arg] keeps it to a kind of animal, a plot, a week or a month. */
    data class Improve(val what: app.farmmanager.Improve, val arg: String = "", val label: String = "") : Page()
    data object Identify : Page()
    /** Every reminder; opened from a notice, the one it was about comes first. */
    data class Reminders(val first: String = "") : Page()
    /** One part of the alerts; opened from a notice, the one it was about comes first, with its details. */
    data class Alerts(val part: AlertPart, val first: String = "") : Page()
    data object Feed : Page()
    /** Every cost and income of the last twelve months, or only one [kind]. */
    data object Money : Page()
    /** Every page of the app, group by group. */
    data object All : Page()
    data class FeedItem(val id: String) : Page()
    /** The farm's vaccines; opened from a kind of animal, only that kind's, and from one animal or flock ("batch|id"), its own schedule. */
    data class Vaccines(val species: String? = null, val subject: String? = null, val label: String = "") : Page()
    /** Trees that died or were taken out: of one plot, or with an empty id of the whole farm. */
    data class PastTrees(val plot: String = "", val label: String = "") : Page()

    /** Questions about an animal, a flock, a kind of animal, a plot, the crops, a hive or a plant; with an empty [type], all of them. */
    data class Help(val type: String, val id: String, val label: String) : Page()
    /** Questions about the farm's own records. */
    data object Ask : Page()
}

/** What the quick-add forms choose from. */
data class QuickData(val animals: List<JSONObject>, val batches: List<JSONObject>, val stock: List<JSONObject>, val species: List<JSONObject>,
                     val locations: List<JSONObject> = emptyList())

/** Where the app is: starting its engine, first-run setup, or the farm itself. */
enum class Phase { Starting, Setup, Main, Failed }

/** The pairing with the laptop, as the phone sees it. */
data class LinkState(val url: String, val lastSyncAt: String?, val lastError: String)

/** Pairing steps: find the laptop, compare the fingerprint and type the code. */
data class Probe(val url: String, val fingerprint: String)

/** Everything the screens show, kept across screen rotations. */
class AppModel(app: Application) : AndroidViewModel(app) {
    private val session = Session(app)
    internal var api: Api? = null // tests put a stand-in here
    internal val shop = ShopDesk()

    var phase by mutableStateOf(Phase.Starting)
    var startError by mutableStateOf<String?>(null)
    var farms by mutableStateOf<List<Farm>>(emptyList())
    var farm by mutableStateOf<Farm?>(null)
    val inIndia get() = farm?.country == "IN"
    var tab by mutableStateOf(Tab.Today)
    var busy by mutableStateOf(false)
    var error by mutableStateOf<String?>(null)
    var message by mutableStateOf<String?>(null)

    var link by mutableStateOf<LinkState?>(null)
    var syncing by mutableStateOf(false)
    var probe by mutableStateOf<Probe?>(null)
    var showFullApp by mutableStateOf(false)

    var dashboard by mutableStateOf<JSONObject?>(null)
    var animals by mutableStateOf<JSONArray?>(null)
    var batches by mutableStateOf<JSONArray?>(null)
    var plants by mutableStateOf<JSONObject?>(null)
    var plots by mutableStateOf<JSONArray?>(null)
    var query by mutableStateOf("")
    var species by mutableStateOf<String?>(null) // the Animals tab's chosen species, null for all
    var stores by mutableStateOf<JSONObject?>(null) // compost beds, fodder stores and the fodder budget (the Crops tab)
    var cropsView by mutableStateOf("plots") // the Crops tab shows plots, house plants or compost
    var feedView by mutableStateOf("feed") // the Feed tab shows bought feeds, fodder, or feed to grow ("grow")
    var planning by mutableStateOf<JSONObject?>(null) // the farm plans kept, and what the next months hold
    var apiary by mutableStateOf<JSONObject?>(null) // the beehives and the apiary's figures (the Animals tab's Bees)
    var past by mutableStateOf(false) // the Animals tab lists animals no longer on the farm: sold, died, removed

    /** Pages opened on top of the tabs, newest last; Back closes the newest. */
    var stack by mutableStateOf<List<Page>>(emptyList())
    var detail by mutableStateOf<JSONObject?>(null) // the newest page's record
    var detailMoney by mutableStateOf<JSONArray?>(null) // its money entries (managers and owners only)
    val page: Page? get() = stack.lastOrNull()

    var latestPhotos by mutableStateOf<Map<String, String>>(emptyMap()) // "animal|id" to its newest photo: the profile picture in lists
    var detailPhotos by mutableStateOf<List<JSONObject>>(emptyList()) // the newest page's photos, newest first
    var detailNotes by mutableStateOf<List<JSONObject>>(emptyList()) // the newest page's reminders (all of them on the Reminders page)
    var written by mutableStateOf<List<JSONObject>>(emptyList()) // the notes on the newest page's record
    var openNotes by mutableStateOf(0) // open reminders on the farm, for Today's button
    private val photoCache = object : LinkedHashMap<String, ImageBitmap>(32, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, ImageBitmap>?) = size > 40
    }
    var quick by mutableStateOf<QuickData?>(null)

    var idRun by mutableStateOf<JSONObject?>(null) // the plant identification being shown
    private var idPoll: Job? = null
    var idList by mutableStateOf<List<JSONObject>>(emptyList()) // recent identifications, newest first

    /** The engine's address and the session, for the full app's web view. */
    val engineUrl: String get() = Engine.url
    val sessionToken: String? get() = api?.session

    init {
        L.lang = session.lang.ifEmpty { L.default() }
        Look.style = session.look
        start()
    }

    /** "system", "light" or "dark": kept on the phone. */
    fun setTheme(mode: String) {
        session.theme = mode
        Look.mode = mode
    }

    /** One of [Look.styles]. */
    fun setLook(style: String) {
        session.look = style
        Look.style = style
        if (Look.pro) api?.let { a -> viewModelScope.launch { loadSlides(a) } }
    }

    /** The eye: hides or shows every amount in the app at once. */

    // ---------------------------------------------------------------- AI (the farmer's own key)

    /** Who answers checks and advice: "Claude", "OpenAI", "Gemini", "local model", "agent" or "" for none; and paid requests this month. */
    var aiName by mutableStateOf("")
    var aiUsage by mutableStateOf<Pair<Int, Int>?>(null)
    var aiTest by mutableStateOf<String?>(null)

    var aiChat by mutableStateOf(false) // this phone's own engine has an AI to talk to

    fun loadAi() = work { a -> readAi(a.getJson("/api/meta")) }

    private fun readAi(meta: JSONObject) {
        aiName = meta.optString("agent_name")
        aiChat = meta.optBoolean("agent_chat")
        aiUsage = meta.optJSONObject("agent_usage")?.let { it.optInt("requests") to it.optInt("limit") }
    }

    /** Which service the phone uses, and the models its key can use (asked for when a key is saved, or by hand). */
    var aiService by mutableStateOf(AiKey.service(app))
    var aiHasKey by mutableStateOf(AiKey.has(app))
    var aiModel by mutableStateOf(AiKey.model(app))
    var aiModels by mutableStateOf<List<String>>(emptyList())

    private fun showAi() {
        val ctx = getApplication<Application>()
        aiService = AiKey.service(ctx)
        aiHasKey = AiKey.has(ctx)
        aiModel = AiKey.model(ctx)
        aiTest = null
    }

    fun pickAiService(s: AiService) = work { _ ->
        val ctx = getApplication<Application>()
        if (s == AiKey.service(ctx)) return@work
        val had = AiKey.has(ctx)
        AiKey.setService(ctx, s)
        aiModels = emptyList()
        showAi()
        if (had || aiHasKey) restartEngine()
    }

    private suspend fun modelsOf(a: Api, s: AiService, key: String) =
        a.post("/api/agent/models", JSONObject().put("provider", s.id).put("key", key.trim())).optJSONArray("models").list { getString(it) }

    /** Checks a key with its service, which costs nothing, then saves it encrypted and restarts the engine so it is used. */
    fun setAiKey(key: String, done: () -> Unit) = work { a ->
        val ctx = getApplication<Application>()
        val s = aiService
        aiModels = modelsOf(a, s, key)
        AiKey.save(ctx, s, key)
        showAi()
        restartEngine()
        message = saved("🤖 " + t("Key saved"))
        done()
    }

    fun removeAiKey() = work { _ ->
        AiKey.clear(getApplication(), aiService)
        aiModels = emptyList()
        showAi()
        restartEngine()
        message = t("Key removed")
    }

    fun findAiModels() = work { a -> aiModels = modelsOf(a, aiService, AiKey.read(getApplication(), aiService).orEmpty()) }

    fun pickAiModel(model: String) = work { _ ->
        if (model == aiModel) return@work
        AiKey.setModel(getApplication(), aiService, model)
        showAi()
        restartEngine()
    }

    fun setAiOptions(nightly: Boolean, limit: Int) = work { _ ->
        val ctx = getApplication<Application>()
        AiKey.setNightly(ctx, nightly)
        AiKey.setLimit(ctx, limit)
        if (AiKey.has(ctx)) restartEngine()
    }

    /** Sends a one-word question to check the key works. This is one paid request. */
    fun testAi() = work { a ->
        aiTest = null
        val r = a.post("/api/farms/${farm!!.id}/agent/test", JSONObject())
        aiTest = "✅ " + t("Connected") + ": " + r.optString("model")
        r.optJSONObject("usage")?.let { aiUsage = it.optInt("requests") to it.optInt("limit") }
    }

    private suspend fun restartEngine() {
        val ctx = getApplication<Application>()
        val base = Engine.restart(ctx)
        val a = Api(base, Engine.token(ctx))
        a.newSession()
        api = a
        readAi(a.getJson("/api/meta"))
    }

    fun setLanguage(lang: String) {
        session.lang = lang
        L.lang = lang
    }

    private fun today() = farmToday().toString()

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
                    followAlert()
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

    var setupMeta by mutableStateOf<JSONObject?>(null) // countries and species, for the first-run setup
    var joinAsk by mutableStateOf<Pair<Farm, Farm>?>(null) // the phone's own farm and the computer's, just paired

    fun loadSetup() = work { a -> if (setupMeta == null) setupMeta = a.getJson("/api/meta") }

    /** Makes the farm on this phone. The account behind it has no email or password until the phone is paired. */
    fun startFarm(name: String, country: String, species: List<String>) = work { a ->
        if (!a.status().optBoolean("has_account")) a.localAccount(name)
        a.newSession()
        val f = a.post("/api/farms", JSONObject().put("name", name).put("country", country).put("timezone", java.util.TimeZone.getDefault().id).put("language", L.lang)
            .put("species", org.json.JSONArray(species)))
        session.farmId = f.s("id")
        loadFarmsNow()
        phase = Phase.Main
    }

    fun joinFarms(from: Farm, into: Farm) = work { a ->
        a.post("/api/farms/${into.id}/join", JSONObject().put("from", from.id))
        joinAsk = null
        session.farmId = into.id
        loadFarmsNow()
        message = "✅ " + t("The two are now one farm.")
        syncNow(quiet = true)
    }

    private fun readLink(st: JSONObject) {
        val l = st.optJSONObject("link")
        link = l?.let { LinkState(it.optString("url"), it.optString("last_sync_at").ifEmpty { null }, it.optString("last_error")) }
    }

    /** Runs a request, showing the spinner and any error. */
    private fun work(after: () -> Unit = {}, block: suspend (Api) -> Unit) {
        val a = api ?: return after()
        viewModelScope.launch {
            busy = true
            error = null
            try {
                block(a)
            } catch (e: ApiError) {
                if (e.status == 401) runCatching { a.newSession() } // sessions last 30 days; get a fresh one
                error = e.message
            } catch (e: java.io.IOException) {
                error = t("The farm engine on this phone did not answer. Close and reopen the app.")
            } catch (e: org.json.JSONException) {
                error = "A reply was not understood."
            } finally {
                busy = false
                after()
            }
        }
    }

    /** The change being saved now. A form waits for it, and stays open with what was typed when it is refused; see [Closing]. */
    var saving: kotlinx.coroutines.CompletableDeferred<Boolean>? = null
        private set
    fun saved() { saving = null }

    /** [work] that saves what a form asks for: the form waits, and closes as soon as [saved] says so. */
    private fun keep(block: suspend (Api) -> Unit) {
        if (Closing.waiting) return // the form's button was pressed twice
        val end = kotlinx.coroutines.CompletableDeferred<Boolean>()
        saving = end
        work({ end.complete(false); if (!Closing.waiting && saving === end) saving = null }) { a -> block(a); end.complete(true) }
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
            val own = farms.map { it.id }.toSet()
            val r = a.pair(p.url, p.fingerprint, code.trim())
            probe = null
            readLink(a.status())
            a.newSession()
            loadFarmsNow()
            val here = farms.firstOrNull { it.id in own && it.role == "owner" }
            val there = farms.firstOrNull { it.id !in own && it.role == "owner" }
            if (here != null && there != null && here.currency == there.currency) joinAsk = here to there
            phase = Phase.Main
            val s = r.optJSONObject("summary")
            message = r.optString("sync_error").ifEmpty { null }?.let { t("Paired, but the first sync failed: %s").format(it) }
                ?: "✅ " + t("Paired. %d records came from the computer.").format(s?.optInt("received") ?: 0)
        }
    }

    fun cancelPairing() {
        probe = null
        error = null
    }

    /** Moves the pairing to another address of the same laptop, such as its Tailscale one, then syncs. */
    fun moveLaptop(address: String, done: () -> Unit) = work { a ->
        readLink(a.moveTo(address.trim()))
        done()
        message = "✅ " + t("The phone now syncs with %s.").format(link?.url?.removePrefix("https://") ?: address)
        syncNow(quiet = true)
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
                if (tab != Tab.Shop) loadShop() // the number of orders waiting, on its tab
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

    var fullAppPath by mutableStateOf("") // the page of the full app to open, e.g. "#/farm/settings"
    var landInfo by mutableStateOf<JSONObject?>(null) // the farm's district and location, for Settings

    fun openFullApp(path: String = "") {
        fullAppPath = path
        showFullApp = true
    }

    fun loadLand() = work { a -> landInfo = a.getObject("/api/farms/${farm!!.id}/land") }
    var placeSuggestions by mutableStateOf<JSONArray?>(null) // offers while typing the farm's place
    private var suggestAsked = 0
    var placeSearching by mutableStateOf(false)
    var placeError by mutableStateOf<String?>(null)
    /** Forgets an unfinished search, so a late answer does not reopen the list. */
    fun clearPlaceSearch() { suggestAsked++; placeSuggestions = null; placeHits = null; placeError = null; placeSearching = false }
    /** Quietly asks for places matching what has been typed (or the villages under a PIN code); no spinner. */
    fun suggestPlaces(q: String, session: String, near: String) {
        val a = api ?: return
        val n = ++suggestAsked
        val country = farm?.country.orEmpty()
        val enc = { s: String -> java.net.URLEncoder.encode(s, "UTF-8") }
        placeSearching = true
        viewModelScope.launch {
            val r = runCatching { a.getArray("/api/geocode/suggest?q=" + enc(q.trim()) + "&country=" + country + "&session=" + enc(session) + (if (near.isNotEmpty()) "&near=" + enc(near) else "")) }.getOrNull()
            if (n == suggestAsked) { placeHits = null; placeSuggestions = r; placeError = null; placeSearching = false }
        }
    }
    /** The position of a picked suggestion. */
    fun pickPlace(sg: JSONObject, session: String, done: (JSONObject) -> Unit) = work { a ->
        val enc = { s: String -> java.net.URLEncoder.encode(s, "UTF-8") }
        val qs = if (sg.optString("kind") == "google") "id=" + enc(sg.optString("id")) + "&session=" + enc(session)
            else listOf("name" to sg.optString("main"), "taluk" to sg.optString("taluk"), "district" to sg.optString("district"), "state" to sg.optString("state"), "pin" to sg.optString("pin")).joinToString("&") { (k, v) -> k + "=" + enc(v) }
        val spot = a.getObject("/api/geocode/place?" + qs)
        placeSuggestions = null
        done(spot)
    }
    var placeHits by mutableStateOf<JSONArray?>(null) // answers to a place search, for the farm's location
    /** Looks up a typed place, pasted Maps link or point; quiet, like the suggestions. */
    fun findPlace(q: String) {
        val a = api ?: return
        val n = ++suggestAsked
        val country = farm?.country.orEmpty()
        placeSearching = true
        viewModelScope.launch {
            val r = runCatching { a.getArray("/api/geocode?q=" + java.net.URLEncoder.encode(q.trim(), "UTF-8") + "&country=" + country) }
            if (n == suggestAsked) { placeSuggestions = null; placeHits = r.getOrNull(); placeError = r.exceptionOrNull()?.message; placeSearching = false }
        }
    }

    // ---------------------------------------------------------------- farm

    private suspend fun loadFarmsNow() {
        val a = api ?: return
        val list = a.farms()
        farms = (0 until list.length()).map {
            val f = list.getJSONObject(it)
            Farm(f.getString("id"), f.getString("name"), f.optString("currency", "INR"), f.optString("role", "worker"), f.optString("timezone"), f.optString("country"))
        }
        farm = farms.firstOrNull { it.id == session.farmId } ?: farms.firstOrNull()
        useFarmZone(farm?.zone.orEmpty())
        refreshNow(a)
    }

    fun pickFarm(f: Farm) {
        farmTalk = emptyList()
        farmTalkError = null
        farm = f
        useFarmZone(f.zone)
        session.farmId = f.id
        dashboard = null; landInfo = null; planning = null; animals = null; batches = null; plants = null; plots = null; stack = emptyList(); detail = null; species = null; past = false; shop.forget()
        refresh()
    }

    /** What a tapped notice is about, kept until the farm is loaded. */
    var alert: AlertLink? = null

    /** Opens the page a tapped notice is about. */
    fun followAlert() {
        val l = alert ?: return
        if (phase != Phase.Main) return
        alert = null
        farms.firstOrNull { it.id == l.farm && it.id != farm?.id }?.let { pickFarm(it) }
        showFullApp = false
        when (l.kind) {
            "shop" -> { shop.view = l.id.ifEmpty { "orders" }; openTab(Tab.Shop) }
            "plots" -> openCrops("plots")
            else -> {
                val p = l.page() ?: return
                stack = emptyList() // back goes to the main page, not to whatever was open before
                open(p)
            }
        }
    }

    fun openTab(t: Tab) {
        Ui.parts.clear()
        tab = t
        past = false
        stack = emptyList()
        detail = null
        refresh()
    }

    /** Opens the Crops tab on its plots, plants or compost view. */
    fun openCrops(view: String) {
        cropsView = view
        openTab(Tab.Crops)
    }

    /** Opens the Feed tab on the feeds or the fodder. */
    fun openFeed(view: String) {
        feedView = view
        openTab(Tab.Feed)
    }

    /** Goes up when the search is emptied from outside the Animals tab, so its box empties too. */
    var searchEpoch by mutableIntStateOf(0)

    /** The Animals tab showing one species. */
    fun openSpecies(id: String?) {
        species = id
        query = ""
        searchEpoch++
        openTab(Tab.Animals)
    }

    fun open(p: Page) {
        if (p is Page.Improve && p.what.manager && !canSetUp(this)) return // money pages are the owner's and managers'
        stack = stack + p
        detail = null
        detailMoney = null
        detailPhotos = emptyList()
        detailNotes = emptyList()
        written = emptyList()
        if (p is Page.Identify) idRun = null
        if (p is Page.Help) { helpList = null; if (p != helpFor) helpPhotos = emptyList(); helpFor = p; helpError = null }
        work { a -> loadDetail(a) }
    }

    /** Moves to another page of the same section: it takes the open page's place, so Back leaves the section. */
    fun swap(p: Page) {
        if (p == page) return
        if (page is Page.Identify) idPoll?.cancel()
        if (page != null) stack = stack.dropLast(1)
        open(p)
    }

    /** The Animals tab on one [kind] (null for all): those on the farm, or the ones that have left. */
    fun showAnimals(kind: String?, gone: Boolean) {
        val bees = page == null && species == "bees" && !gone
        if (!bees) species = kind
        openTab(Tab.Animals)
        if (past != gone) { animals = null; batches = null } // never the ones on the farm under "Past animals", not even for a moment
        past = gone
        refresh()
    }

    fun back() {
        if (page is Page.Identify) idPoll?.cancel()
        if (page is Page.Settings) cancelPairing()
        stack = stack.dropLast(1)
        detail = null
        detailMoney = null
        detailPhotos = emptyList()
        written = emptyList()
        work { a -> loadDetail(a); refreshNow(a) }
    }

    private suspend fun loadDetail(a: Api) {
        val f = farm ?: return
        when (val p = page) {
            is Page.Animal -> { detail = a.animal(f.id, p.id); loadVaccines(a); detailMoney = moneyFor(a, "animal", p.id); detailPhotos = photosFor(a, "animal", p.id); loadGrowth(a) }
            is Page.Batch -> { detail = a.batch(f.id, p.id); loadVaccines(a); detailMoney = moneyFor(a, "batch", p.id); detailPhotos = photosFor(a, "batch", p.id); loadGrowth(a) }
            is Page.Plant -> { detail = a.housePlant(f.id, p.id); detailPhotos = photosFor(a, "houseplant", p.id) }
            is Page.Plot -> { detail = a.plot(f.id, p.id); landInfo = runCatching { a.getObject("/api/farms/${f.id}/land") }.getOrDefault(landInfo) }
            is Page.Hive -> detail = a.getObject("/api/farms/${f.id}/hives/${p.id}")
            is Page.Store -> detail = a.getObject("/api/farms/${f.id}/stores/${p.id}")
            is Page.Place -> { detail = a.getObject("/api/farms/${f.id}/locations/${p.id}"); landUnit(a) }
            is Page.Places -> { loadHousingNow(a); landUnit(a) }
            is Page.Planner -> {
                loadHousingNow(a); landUnit(a)
                if (p.id.isNotEmpty() && plan?.s("id") != p.id) showPlan(a.getObject("/api/farms/${f.id}/farm-plans/${p.id}"), fill = true)
            }
            is Page.Breeding -> { landUnit(a); if (breedGuide == null) { breedGuide = a.getObject("/api/farms/${f.id}/breeding/guide"); lastBreeding() } }
            is Page.Improve -> loadImprove(a, p)
            is Page.ShopOrder -> detail = JSONObject(a.shop("GET", f.id, "/orders/${p.id}"))
            is Page.Reminders -> detailNotes = notesFor(a, "", "", "all")
            is Page.Alerts -> detail = JSONObject().put("alerts", a.healthAlerts(f.id).getJSONArray("alerts")).put("benefits", a.healthBenefits(f.id).getJSONArray("benefits"))
            is Page.Money -> { val from = moneyFrom(dashboard); detail = JSONObject().put("from", from).put("entries", a.getArray("/api/farms/${f.id}/money?from=$from")) }
            is Page.Feed -> detail = a.getObject("/api/farms/${f.id}/feed")
            is Page.FeedItem -> loadFeedTracks(a)
            is Page.PastTrees -> detail = a.getObject("/api/farms/${f.id}/lost-trees")
            is Page.Help -> { loadHelp(a, p); watchHelp(p) }
            is Page.Vaccines -> { loadVaccines(a); if (quick == null) loadQuickNow(a) }
            else -> {}
        }
        noteSubject(page)?.let { (type, id) -> detailNotes = notesFor(a, type, id, "open") }
        loadWritten(a)
    }

    /** How many days back "What earns most" and "Deaths" look. */
    var improveDays by mutableStateOf(90)

    private suspend fun loadImprove(a: Api, p: Page.Improve) {
        val path = "/api/farms/${farm!!.id}/${p.what.path}"
        detail = when (p.what) {
            Improve.NextCrop -> JSONObject().put("plots", a.getArray("$path?plot=${p.arg}"))
            Improve.Weekly -> a.getObject("$path?week=${p.arg}")
            Improve.Workers -> a.getObject("$path?month=${p.arg}")
            Improve.Deaths -> a.getObject("$path?days=$improveDays&species=${p.arg}")
            Improve.Earners -> a.getObject("$path?days=$improveDays")
            Improve.Weather -> a.getObject(path + p.arg) // the farm's own place, or one looked up
            else -> a.getObject(path)
        }
    }

    /** The page again, with fresh answers. */
    fun reload() = work { a -> loadDetail(a) }

    /** The same page for another week or month: back still leads to where it was opened. */
    fun turnTo(p: Page) {
        stack = stack.dropLast(1) + p
        detail = null
        work { a -> loadDetail(a) }
    }

    /** Saves something, says so, and shows the page with it. */
    fun change(done: String, block: suspend (Api, String) -> Any?) {
        if (Closing.waiting) return // the form's button was pressed twice
        val end = kotlinx.coroutines.CompletableDeferred<Boolean>()
        saving = end
        work({ end.complete(false); if (!Closing.waiting && saving === end) saving = null }) { a ->
            block(a, "/api/farms/${farm!!.id}")
            end.complete(true)
            message = saved(done)
            if (page != null) loadDetail(a)
            refreshNow(a)
        }
    }

    private suspend fun loadWritten(a: Api) {
        val (type, id) = noteSubject(page) ?: (page as? Page.FeedItem)?.let { "stock" to it.id } ?: return
        written = runCatching { a.getArray("/api/farms/${farm!!.id}/written-notes?subject_type=$type&subject_id=$id").list { getJSONObject(it) } }.getOrDefault(emptyList())
    }

    /** The subject type and id the reminders on this page are about. */
    private fun noteSubject(p: Page?): Pair<String, String>? = when (p) {
        is Page.Animal -> "animal" to p.id
        is Page.Batch -> "batch" to p.id
        is Page.Plant -> "houseplant" to p.id
        is Page.Plot -> "plot" to p.id
        is Page.Hive -> "hive" to p.id
        is Page.Store -> "store" to p.id
        is Page.Place -> "location" to p.id
        else -> null
    }

    private suspend fun notesFor(a: Api, type: String, id: String, status: String): List<JSONObject> =
        runCatching { a.getArray("/api/farms/${farm!!.id}/notes?subject_type=$type&subject_id=$id&status=$status").list { getJSONObject(it) } }.getOrDefault(emptyList())

    /** Counts the open reminders and sets this phone's alarms for them. */
    private suspend fun planNotes(a: Api) {
        val f = farm ?: return
        val open = notesFor(a, "", "", "open")
        openNotes = open.size
        runCatching { ReminderAlarm.plan(getApplication(), f.id, open) }
    }

    // ---------------------------------------------------------------- feed prices

    /** Starts a price check: on a phone without its own agent the laptop runs it, and the findings arrive by sync. */
    /** Feed shops near the farm from Google Maps; the laptop holds the key and answers. Not kept: Google's terms. */
    var feedShops by mutableStateOf<JSONObject?>(null)

    fun findShops() = work { a ->
        val f = farm ?: return@work
        feedShops = a.getObject("/api/farms/${f.id}/feed/shops")
    }

    fun checkFeed() = work { a ->
        val f = farm ?: return@work
        a.post("/api/farms/${f.id}/feed/check", JSONObject())
        message = t("Checking feed prices… this can take a while. The results arrive with the next sync.")
        detail = a.getObject("/api/farms/${f.id}/feed")
        feedPoll?.cancel()
        feedPoll = viewModelScope.launch {
            // Look again every 30 seconds while this page is open, syncing first so the laptop's findings come over.
            repeat(40) {
                delay(30_000)
                if (page !is Page.Feed) return@launch
                val a2 = api ?: return@launch
                runCatching { if (link != null) a2.sync() }
                val d = runCatching { a2.getObject("/api/farms/${f.id}/feed") }.getOrNull() ?: return@repeat
                if (page is Page.Feed) detail = d
                if (d.optJSONObject("last_check")?.optString("status") != "running") return@launch
            }
        }
    }
    private var feedPoll: kotlinx.coroutines.Job? = null

    /** Chooses or unchooses an offer, hides it, or adds it to the stock list. */
    fun feedAction(action: String, key: String, chosen: Boolean?) = work { a ->
        val f = farm ?: return@work
        val body = JSONObject().put("key", key)
        if (chosen != null) body.put("chosen", chosen)
        val r = a.post("/api/farms/${f.id}/feed/$action", body)
        if (action == "to-stock") message = t("%s added to your stock.").format(r.optString("name"))
        detail = a.getObject("/api/farms/${f.id}/feed")
    }

    // ---------------------------------------------------------------- reminders

    /** Hides one disease report ("alerts") or scheme ("benefits") for good. */
    fun hideFinding(list: String, key: String) = work { a ->
        a.post("/api/farms/${farm!!.id}/health/$list/dismiss", JSONObject().put("key", key))
        refreshNow(a)
    }

    /** Saves a new reminder ([id] null) or changes one. */
    fun saveNote(id: String?, body: JSONObject) = keep { a ->
        val f = farm!!.id
        if (id == null) a.post("/api/farms/$f/notes", body) else a.put("/api/farms/$f/notes/$id", body)
        message = saved("🔔 " + if (id == null) t("Reminder saved") else t("Reminder changed"))
        afterNoteChange(a)
    }

    /** Saves a new note on [s] ([id] null) or changes one. */
    fun saveWritten(id: String?, s: NoteSubject, text: String) = keep { a ->
        val at = "/api/farms/${farm!!.id}/written-notes"
        if (id != null) a.put("$at/$id", JSONObject().put("text", text))
        else a.post(at, JSONObject().put("id", java.util.UUID.randomUUID().toString()).put("subject_type", s.type).put("subject_id", s.id).put("text", text))
        message = saved("📝 " + if (id == null) t("Note saved") else t("Note changed"))
        loadWritten(a)
        if (link != null) syncNow(quiet = true)
    }

    fun removeWritten(id: String) = work { a ->
        a.delete("/api/farms/${farm!!.id}/written-notes/$id")
        loadWritten(a)
        if (link != null) syncNow(quiet = true)
    }

    fun noteDone(n: JSONObject) = work { a ->
        val r = a.post("/api/farms/${farm!!.id}/notes/${n.s("id")}/done", JSONObject())
        val next = r.optJSONObject("next")
        message = saved("✅ " + if (next != null) t("Done. Next one: %s").format(shortDay(next.s("due_on"))) else t("Done: %s").format(n.s("title")))
        afterNoteChange(a)
    }

    fun snoozeNote(n: JSONObject, day: String, time: String) = keep { a ->
        a.post("/api/farms/${farm!!.id}/notes/${n.s("id")}/snooze", JSONObject().put("due_on", day).put("due_time", time))
        message = saved("⏰ " + t("Moved to %s").format(shortDay(day)))
        afterNoteChange(a)
    }

    fun cancelNote(n: JSONObject) = work { a ->
        a.delete("/api/farms/${farm!!.id}/notes/${n.s("id")}")
        message = saved(t("Reminder cancelled"))
        afterNoteChange(a)
    }

    private suspend fun afterNoteChange(a: Api) {
        loadDetail(a)
        dashboard = a.dashboard(farm!!.id)
        planNotes(a)
        if (link != null) syncNow(quiet = true)
    }

    private suspend fun photosFor(a: Api, type: String, id: String): List<JSONObject> =
        runCatching { a.getArray("/api/farms/${farm!!.id}/photos?subject_type=$type&subject_id=$id").list { getJSONObject(it) } }.getOrDefault(emptyList())

    private suspend fun moneyFor(a: Api, type: String, id: String): JSONArray? =
        if (farm?.role == "worker") null else runCatching { a.money(farm!!.id, type, id) }.getOrNull()

    fun refresh() = work { a -> refreshNow(a) }

    private suspend fun refreshNow(a: Api) {
        val f = farm ?: return
        session.farmId = f.id
        dashboard = a.dashboard(f.id) // the top bar's ticker shows its urgent tasks on every tab
        if (allSpecies.isEmpty()) runCatching { a.getArray("/api/farms/${f.id}/species").list { getJSONObject(it) } }.onSuccess { allSpecies = it; catalogIcons = it.associate { x -> x.s("id") to x.s("icon") } }
        runCatching { a.getObject("/api/farms/${f.id}/picks") }.onSuccess { Picks.load(it) }
        loadSlides(a)
        planNotes(a)
        when (tab) {
            Tab.Today -> {
                // Today's tiles: animals, hives, crop plots, compost and fodder, house plants.
                apiary = runCatching { a.getObject("/api/farms/${f.id}/apiary") }.getOrDefault(apiary)
                plots = runCatching { a.plots(f.id) }.getOrDefault(plots)
                stores = runCatching { a.getObject("/api/farms/${f.id}/stores") }.getOrDefault(stores)
                plants = runCatching { a.housePlants(f.id) }.getOrDefault(plants)
            }
            Tab.Animals -> {
                val st = if (past) "past" else ""
                animals = a.animals(f.id, query.trim(), st)
                batches = a.batches(f.id, st)
                apiary = runCatching { a.getObject("/api/farms/${f.id}/apiary") }.getOrDefault(apiary)
            }
            Tab.Feed -> {
                loadFeedTracks(a); loadGrowth(a, diy = true)
                stores = runCatching { a.getObject("/api/farms/${f.id}/stores") }.getOrDefault(stores)
            }
            Tab.Crops -> {
                plots = a.plots(f.id)
                landInfo = runCatching { a.getObject("/api/farms/${f.id}/land") }.getOrDefault(landInfo)
                stores = runCatching { a.getObject("/api/farms/${f.id}/stores") }.getOrDefault(stores)
                plants = runCatching { a.housePlants(f.id) }.getOrDefault(plants)
                loadIdList(a)
            }
            Tab.Planning -> planning = a.getObject("/api/farms/${f.id}/planning")
            Tab.Shop -> loadShop()
        }
        if (page != null) loadDetail(a)
    }

    fun search(q: String) {
        query = q
        refresh()
    }

    fun openAnimal(id: String) = open(Page.Animal(id))

    fun water(plantId: String, name: String) = work { a ->
        a.water(farm!!.id, plantId, today())
        message = "💧 $name watered"
        plants = a.housePlants(farm!!.id)
        if (page is Page.Plant) loadDetail(a)
    }

    fun plotWatered(plotId: String, name: String) = work { a ->
        a.plotWatered(farm!!.id, plotId, today())
        message = "💧 $name watered"
        plots = a.plots(farm!!.id)
        if (page is Page.Plot) loadDetail(a)
    }

    fun logProduction(subjectType: String, subjectId: String, product: String, qty: Double, label: String, date: String = today()) = keep { a ->
        a.production(farm!!.id, subjectType, subjectId, product, qty, date)
        message = saved(if (product == "milk") "🥛 " + t("%s L recorded for %s").format(fmtQty(qty), label) else "🥚 " + t("%s eggs recorded for %s").format(fmtQty(qty), label))
        if (page != null) loadDetail(a)
    }

    /** A message for something just saved: while the laptop can't be reached, say it waits on the phone. */
    private fun saved(text: String): String {
        saving?.complete(true)
        return if (link?.lastError?.isNotEmpty() == true) "$text · " + t("saved on this phone; it goes to the laptop at the next sync") else text
    }

    // ---------------------------------------------------------------- quick add

    fun loadQuick() = work { a -> loadQuickNow(a) }

    private suspend fun loadQuickNow(a: Api) {
        val f = farm!!.id
        quick = QuickData(
            a.animals(f, "").list { getJSONObject(it) },
            a.batches(f).list { getJSONObject(it) }.filter { it.s("status") != "closed" },
            runCatching { a.getArray("/api/farms/$f/stock").list { getJSONObject(it) } }.getOrDefault(emptyList()),
            runCatching { a.getArray("/api/farms/$f/species").list { getJSONObject(it) } }.getOrDefault(emptyList()),
            runCatching { a.getArray("/api/farms/$f/locations").list { getJSONObject(it) } }.getOrDefault(emptyList()),
        )
    }

    fun recordDeath(type: String, id: String, count: Int?, cause: String, label: String, date: String = today()) = keep { a ->
        val data = JSONObject()
        if (count != null) data.put("count", count)
        if (cause.isNotBlank()) data.put("cause", cause.trim())
        a.post("/api/farms/${farm!!.id}/events", JSONObject().put("subject_type", type).put("subject_id", id).put("type", "death").put("date", date).put("data", data))
        message = saved("🕊️ " + t("Death recorded for %s").format(label))
        refreshNow(a)
    }

    /** From Settings: the animals that have left the farm. */
    fun openPast() {
        species = null
        query = ""
        openTab(Tab.Animals)
        past = true
        refresh()
    }

    /** The Animals tab: animals on the farm, or the ones that have left (their history stays). */
    fun showPast(on: Boolean) {
        past = on
        refresh()
    }

    /** Any entry on an animal or batch: a birth, mating, sale, removal… */
    fun recordEvent(type: String, subjectType: String, id: String, data: JSONObject, done: String, date: String = today()) = keep { a ->
        val r = a.post("/api/farms/${farm!!.id}/events", JSONObject().put("subject_type", subjectType).put("subject_id", id).put("type", type).put("date", date).put("data", data))
        val made = r.optJSONArray("created").list { getString(it) }
        val warn = r.optJSONArray("warnings").list { getString(it) }
        message = saved(listOfNotNull(done, made.takeIf { it.isNotEmpty() }?.let { t("New: %s").format(it.joinToString(", ")) }, warn.firstOrNull()).joinToString(" · "))
        refreshNow(a)
    }

    /** Medicine given. A new one with waiting days joins the farm's medicine list first, so its milk, meat and eggs are held back. */
    fun recordTreatment(type: String, subjectType: String, id: String, data: JSONObject, newProduct: JSONObject?, tag: String, date: String) = keep { a ->
        if (newProduct != null) data.put("product_id", a.post("/api/farms/${farm!!.id}/health-products", newProduct).getString("id"))
        a.post("/api/farms/${farm!!.id}/events", JSONObject().put("subject_type", subjectType).put("subject_id", id).put("type", type).put("date", date).put("data", data))
        message = saved("💊 " + t("Saved for %s").format(tag))
        refreshNow(a)
    }

    fun addPlant(body: JSONObject) = keep { a ->
        val p = a.post("/api/farms/${farm!!.id}/houseplants", body)
        message = saved("🪴 " + t("Added %s").format(p.s("code")))
        plants = a.housePlants(farm!!.id)
        open(Page.Plant(p.getString("id")))
    }

    fun saveHive(id: String, body: JSONObject) = keep { a ->
        a.put("/api/farms/${farm!!.id}/hives/$id", body)
        message = saved("✅ " + t("Saved"))
        apiary = runCatching { a.getObject("/api/farms/${farm!!.id}/apiary") }.getOrDefault(apiary)
        loadDetail(a)
    }

    fun splitHive(id: String, body: JSONObject) = keep { a ->
        val n = a.post("/api/farms/${farm!!.id}/hives/$id/split", body)
        message = saved("✅ " + t("Added %s").format(n.s("code")))
        apiary = runCatching { a.getObject("/api/farms/${farm!!.id}/apiary") }.getOrDefault(apiary)
        open(Page.Hive(n.getString("id")))
    }

    fun saveStore(id: String, body: JSONObject) = keep { a ->
        a.put("/api/farms/${farm!!.id}/stores/$id", body)
        message = saved("✅ " + t("Saved"))
        stores = runCatching { a.getObject("/api/farms/${farm!!.id}/stores") }.getOrDefault(stores)
        loadDetail(a)
    }

    /** A new animal or flock; its page opens so a photo or more details can be added. */
    fun addAnimal(body: JSONObject) = keep { a ->
        val n = a.post("/api/farms/${farm!!.id}/animals", body)
        message = saved("✅ " + t("Added %s").format(n.s("tag")))
        refreshNow(a)
        open(Page.Animal(n.getString("id")))
    }

    fun addHive(body: JSONObject) = keep { a ->
        val n = a.post("/api/farms/${farm!!.id}/hives", body)
        message = saved("✅ " + t("Added %s").format(n.s("code")))
        refreshNow(a)
        open(Page.Hive(n.getString("id")))
    }

    fun logHive(hiveId: String, type: String, data: JSONObject, notes: String, date: String = today()) = keep { a ->
        a.post("/api/farms/${farm!!.id}/hives/$hiveId/logs", JSONObject().put("id", java.util.UUID.randomUUID().toString()).put("type", type).put("date", date).put("data", data).put("notes", notes))
        message = saved("✅ " + t("Saved"))
        apiary = runCatching { a.getObject("/api/farms/${farm!!.id}/apiary") }.getOrDefault(apiary)
        if (page is Page.Hive) loadDetail(a)
    }

    fun addStore(body: JSONObject) = keep { a ->
        val n = a.post("/api/farms/${farm!!.id}/stores", body)
        message = saved("✅ " + t("Added %s").format(n.s("code")))
        stores = runCatching { a.getObject("/api/farms/${farm!!.id}/stores") }.getOrDefault(stores)
        open(Page.Store(n.getString("id")))
    }

    fun logStore(storeId: String, type: String, qty: Double, data: JSONObject, notes: String, date: String = today()) = keep { a ->
        a.post("/api/farms/${farm!!.id}/stores/$storeId/logs", JSONObject().put("id", java.util.UUID.randomUUID().toString()).put("type", type).put("date", date).put("qty_kg", qty).put("data", data).put("notes", notes))
        message = saved("✅ " + t("Saved"))
        stores = runCatching { a.getObject("/api/farms/${farm!!.id}/stores") }.getOrDefault(stores)
        if (page is Page.Store) loadDetail(a)
    }

    fun addBatch(body: JSONObject) = keep { a ->
        val n = a.post("/api/farms/${farm!!.id}/batches", body)
        message = saved("✅ " + t("Added %s").format(n.s("tag")))
        refreshNow(a)
        open(Page.Batch(n.getString("id")))
    }

    /** Takes an animal or batch off the farm's lists; it moves to Past animals with all its history. */
    fun remove(subjectType: String, id: String, reason: String, label: String) = keep { a ->
        a.post("/api/farms/${farm!!.id}/events", JSONObject().put("subject_type", subjectType).put("subject_id", id).put("type", "removed").put("date", today())
            .put("data", JSONObject().put("reason", reason.trim())))
        message = saved("🗂️ " + t("%s moved to Past animals").format(label))
        refreshNow(a)
    }

    /** Puts a removed animal or batch back: voids the removal, so it is as it was. */
    fun restore(eventId: String, label: String) = work { a ->
        a.post("/api/farms/${farm!!.id}/events/$eventId/void", JSONObject().put("reason", "put back"))
        message = saved("↩️ " + t("%s is back on the farm").format(label))
        refreshNow(a)
    }

    // ---------------------------------------------------------------- farm setup on the phone

    private var coolMeta: JSONObject? = null // the countries too cool for tropical crops, and what grows there

    /** The guide's crops for the quick buttons, without those that won't grow outdoors where the farm is. */
    fun usualCrops(all: List<JSONObject>): List<JSONObject> {
        val cool = coolMeta ?: return all
        if (farm?.country !in cool.optJSONArray("countries").list { getString(it) }) return all
        val here = cool.optJSONArray("crops").list { getString(it) }.toSet()
        return all.filter { it.optString("id") in here }
    }

    var cropCatalog by mutableStateOf<List<JSONObject>?>(null) // the crops a plot can grow, from /api/meta

    fun loadCrops() = work { a ->
        if (cropCatalog == null) {
            val meta = a.getJson("/api/meta")
            coolMeta = meta.optJSONObject("cool")
            cropCatalog = meta.optJSONArray("crops").list { getJSONObject(it) }.sortedBy { it.optString("name") }
        }
    }

    fun saveLand(body: JSONObject) = keep { a ->
        landInfo = a.put("/api/farms/${farm!!.id}/land", body)
        message = saved("🗺️ " + t("Land saved"))
        refreshNow(a)
    }

    fun addPlot(body: JSONObject) = keep { a ->
        val p = a.post("/api/farms/${farm!!.id}/plots", body)
        landInfo = runCatching { a.getObject("/api/farms/${farm!!.id}/land") }.getOrDefault(landInfo)
        message = saved("🌱 " + t("%s added").format(p.optString("code")) + if (landFull(landInfo)) " · " + t("Your land is now fully used") else "")
        plots = runCatching { a.plots(farm!!.id) }.getOrDefault(plots)
        refreshNow(a)
    }

    /** A new stock item, and what is in hand now as its first delivery. */
    fun addStock(item: JSONObject, onHand: Double) = keep { a ->
        val it = a.post("/api/farms/${farm!!.id}/stock", item)
        if (onHand > 0) a.post("/api/farms/${farm!!.id}/stock/${it.getString("id")}/moves", JSONObject().put("direction", "in").put("qty", onHand).put("date", today()))
        message = saved("🌾 " + t("%s added").format(it.optString("name")))
        loadQuickNow(a)
        refreshNow(a)
    }

    fun addPlace(body: JSONObject) = keep { a ->
        val l = a.post("/api/farms/${farm!!.id}/locations", body)
        message = saved("📍 " + t("%s added").format(l.optString("code")))
        loadQuickNow(a)
        if (page is Page.Places) loadHousingNow(a)
    }

    // ---------------------------------------------------------------- sheds and farm plans

    /** Every shed and pond with its room and cost, the space guide, and the plans kept. */
    var housing by mutableStateOf<JSONObject?>(null)

    fun loadHousing() = work { a -> loadHousingNow(a) }

    private suspend fun loadHousingNow(a: Api) { housing = a.getObject("/api/farms/${farm!!.id}/housing") }

    /** Sizes show in feet or metres, whichever goes with the unit the farm's land is in. */
    private suspend fun landUnit(a: Api) { if (landInfo == null) landInfo = runCatching { a.getObject("/api/farms/${farm!!.id}/land") }.getOrNull() }

    /** Changes a place. [gone]: it is no longer used, so its page closes. */
    fun savePlace(id: String, body: JSONObject, gone: Boolean = false) = keep { a ->
        a.put("/api/farms/${farm!!.id}/locations/$id", body)
        message = saved("🏠 " + if (gone) t("No longer in use") else t("Changes saved"))
        loadQuickNow(a)
        if (gone && page is Page.Place) back() else refreshNow(a)
    }

    val planForm = PlanForm()
    var plan by mutableStateOf<JSONObject?>(null)
    /** The planner shows its questions, not its answer. */
    var planAsking by mutableStateOf(true)

    /** Opens the planner on what was last typed; after a saved plan, on empty questions. */
    fun newPlan() {
        if (plan?.s("id").orEmpty().isNotEmpty()) { plan = null; planForm.clear(landInfo?.optString("area_unit")) }
        planAsking = plan == null
    }

    /** A photo of the land being tried with the plan. Never saved or sent. */
    var landPhoto by mutableStateOf<LandPhoto?>(null)

    /** The corners and size of the land being typed; null when the engine can't be asked. */
    suspend fun drawLand(asked: String): List<JSONObject>? = runCatching { api!!.post("/api/farms/${farm!!.id}/farm-plans/land", JSONObject(asked)).optJSONArray("pieces").list { getJSONObject(it) } }
        .onFailure { if (it is kotlinx.coroutines.CancellationException) throw it }.getOrNull()

    /** Finds the camera from the marks. Only the marks go to the engine, not the photo. */
    suspend fun matchPhoto(photo: LandPhoto, land: List<DoubleArray>) {
        try {
            photo.view = api!!.post("/api/farms/${farm!!.id}/farm-plans/photo", photo.ask(land)); photo.problem = ""
        } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) { photo.view = null; photo.problem = e.message ?: "" }
    }

    private fun showPlan(p: JSONObject, fill: Boolean = false) {
        if (p.optJSONArray("pieces")?.toString() != plan?.optJSONArray("pieces")?.toString()) landPhoto = null // other land, other corners
        plan = p
        planAsking = false
        if (fill) planForm.fill(p.getJSONObject("input"), landInfo?.optString("area_unit"), minorIn(farm!!.currency))
    }

    fun workOutPlan() = work { a ->
        val p = a.post("/api/farms/${farm!!.id}/farm-plans/preview", planForm.json(farm!!.currency))
        plan?.s("id")?.ifEmpty { null }?.let { id -> // a kept plan that was changed is kept again
            showPlan(a.post("/api/farms/${farm!!.id}/farm-plans", JSONObject().put("id", id).put("input", p.getJSONObject("input"))))
            message = saved("💾 " + t("Plan saved"))
        } ?: showPlan(p)
    }

    private suspend fun keepPlan(a: Api): JSONObject = plan!!.let { p ->
        if (p.s("id").isNotEmpty()) p else a.post("/api/farms/${farm!!.id}/farm-plans", JSONObject().put("input", p.getJSONObject("input"))).also { showPlan(it) }
    }

    fun savePlan() = work { a -> keepPlan(a); message = saved("💾 " + t("Plan saved")) }

    /** Puts the plan's sheds and ponds on the farm and opens them. */
    fun buildPlan() = work { a ->
        val id = keepPlan(a).s("id")
        val n = a.post("/api/farms/${farm!!.id}/farm-plans/$id/build", JSONObject()).optJSONArray("places")?.length() ?: 0
        message = saved("🏠 " + t("%d places added").format(n))
        plan = null; planAsking = true; planForm.clear(landInfo?.optString("area_unit"))
        loadQuickNow(a)
        stack = stack.filter { it !is Page.Planner && it !is Page.Places } + Page.Places()
        loadDetail(a)
    }

    fun removePlan(id: String) = work { a ->
        a.delete("/api/farms/${farm!!.id}/farm-plans/$id")
        plan = null; planAsking = true
        message = saved("🗑️ " + t("Plan removed"))
        back()
    }

    val breedForm = BreedForm()
    var breedGuide by mutableStateOf<JSONObject?>(null)
    var breedPlan by mutableStateOf<JSONObject?>(null)
    var breedAsking by mutableStateOf(true)

    /** The questions as they were last answered on this phone. */
    private fun lastBreeding() {
        if (breedForm.sell.isEmpty()) runCatching { JSONObject(session.breeding) }.getOrNull()?.takeIf { it.s("farm") == farm!!.id }?.let { breedForm.fill(it, minorIn(farm!!.currency)) }
    }

    fun workOutBreeding() = work { a ->
        val asked = breedForm.json(farm!!.currency)
        breedPlan = a.post("/api/farms/${farm!!.id}/breeding/plan", asked)
        breedAsking = false
        session.breeding = asked.put("farm", farm!!.id).toString()
    }

    /** Each feed's stock over the last 30 days, the forecast and its cost: the Feed tab. */
    var feedTracks by mutableStateOf<List<JSONObject>>(emptyList())
    var growth by mutableStateOf<List<JSONObject>>(emptyList())
    var diyFeeds by mutableStateOf<JSONObject?>(null)

    private suspend fun loadGrowth(a: Api, diy: Boolean = false) {
        val f = farm ?: return
        growth = runCatching { a.getObject("/api/farms/${f.id}/growth").optJSONArray("growth").list { getJSONObject(it) } }.getOrDefault(growth)
        if (diy) diyFeeds = runCatching { a.getObject("/api/farms/${f.id}/feed/diy") }.getOrDefault(diyFeeds)
    }

    private suspend fun loadFeedTracks(a: Api) {
        val f = farm ?: return
        feedTracks = runCatching { a.getObject("/api/farms/${f.id}/feed/track").optJSONArray("feeds").list { getJSONObject(it) } }.getOrDefault(feedTracks)
    }

    /** Feed used or bought: [move] is what the engine saves (kg or qty, the day or days, who ate it, what was paid). */
    fun feedMove(itemId: String, move: JSONObject, label: String) = keep { a ->
        a.post("/api/farms/${farm!!.id}/stock/$itemId/moves", move)
        message = saved("🌾 " + (if (move.s("direction") == "in") t("Bought: %s") else t("Used: %s")).format(label))
        loadQuickNow(a)
        loadFeedTracks(a)
        refreshNow(a)
    }

    /** A cost ("running" or "setup") or income, for the whole farm or one animal, flock, plot, hive or plant. */
    fun addMoney(kind: String, category: String, amountMinor: Long, note: String, date: String, linkType: String?, linkId: String?, stockKey: String = "", stockQty: Double = 0.0) = keep { a ->
        a.post("/api/farms/${farm!!.id}/money", JSONObject().put("stock_key", stockKey).put("stock_qty", stockQty).put("kind", kind).put("category", category).put("amount_minor", amountMinor)
            .put("date", date).put("description", note.trim()).put("link_type", linkType ?: "farm").put("link_id", linkId.takeIf { linkType != null } ?: ""))
        message = saved((if (kind == "income") "💵 " + t("Income saved: %s") else "💸 " + t("Expense saved: %s")).format(money(amountMinor, farm!!.currency)))
        refreshNow(a)
    }

    // ---------------------------------------------------------------- corrections

    /** Changes a saved entry: [kind] is event, plot, hive, store or houseplant. */
    fun editEntry(kind: String, id: String, body: JSONObject) = keep { a ->
        a.put("/api/farms/${farm!!.id}/${entryPath(kind)}/$id", body)
        message = saved("✅ " + t("Entry changed"))
        refreshNow(a)
    }

    fun deleteEntry(kind: String, id: String) = keep { a ->
        a.post("/api/farms/${farm!!.id}/${entryPath(kind)}/$id/void", JSONObject().put("reason", "deleted on the phone"))
        message = saved("🗑️ " + t("Entry deleted"))
        refreshNow(a)
    }

    private fun entryPath(kind: String) = if (kind == "event") "events" else "$kind-logs"

    /** A feed's or other stock item's name, animals, bag weight and warning. */
    fun editStock(id: String, item: JSONObject) = keep { a ->
        a.put("/api/farms/${farm!!.id}/stock/$id", item)
        message = saved("✅ " + t("Saved"))
        loadQuickNow(a); loadFeedTracks(a)
    }

    /** One delivery or use of stock, changed; or taken out when [body] is null. */
    fun editMove(id: String, body: JSONObject?) = keep { a ->
        if (body == null) a.delete("/api/farms/${farm!!.id}/stock-moves/$id") else a.put("/api/farms/${farm!!.id}/stock-moves/$id", body)
        message = saved(if (body == null) "🗑️ " + t("Entry deleted") else "✅ " + t("Entry changed"))
        loadQuickNow(a); loadFeedTracks(a)
    }

    // ---------------------------------------------------------------- vaccines

    var vaccines by mutableStateOf<JSONObject?>(null) // every vaccine and each animal's and flock's chart

    private suspend fun loadVaccines(a: Api) { vaccines = runCatching { a.healthPlan(farm!!.id).getJSONObject("plan") }.getOrDefault(vaccines) }

    fun giveVaccine(vaccineId: String, date: String, notes: String, subjects: List<String>) = keep { a ->
        val r = a.post("/api/farms/${farm!!.id}/health/vaccinate", JSONObject().put("vaccine_id", vaccineId).put("date", date).put("notes", notes.trim()).put("subjects", JSONArray(subjects)))
        message = saved("💉 " + t("Vaccination recorded for %d").format(r.optInt("recorded", subjects.size)))
        refreshNow(a)
        loadVaccines(a)
    }

    /** Where vaccines are changed: the farm's list, or the own schedule of one animal or batch ("animal|id", "batch|id"). */
    private fun vaccinesAt(own: String?) = "/api/farms/${farm!!.id}/" + when {
        own == null -> "health/vaccines"
        own.startsWith("batch|") -> "batches/${own.substringAfter('|')}/vaccines"
        else -> "animals/${own.substringAfter('|')}/vaccines"
    }

    /** Adds a vaccine, or changes the one with [id]; for one animal or batch ([own]) only, or in the farm's list. */
    fun saveVaccine(id: String?, body: JSONObject, own: String? = null) = keep { a ->
        if (id == null) a.post(vaccinesAt(own), body) else a.put("${vaccinesAt(own)}/$id/details", body)
        message = saved("✅ " + t("Saved"))
        loadVaccines(a)
    }

    fun switchVaccine(id: String, on: Boolean, own: String? = null) = work { a ->
        a.put("${vaccinesAt(own)}/$id", JSONObject().put("enabled", on))
        loadVaccines(a)
    }

    /** Removes the farm's own vaccine, or puts a changed one back to the official schedule; an animal's or batch's [own] goes back to the farm's list. */
    fun resetVaccine(id: String, own: String? = null) = work { a ->
        a.delete("${vaccinesAt(own)}/$id")
        message = saved("✅ " + t("Saved"))
        loadVaccines(a)
    }

    // ---------------------------------------------------------------- families

    /** How two animals or flocks are related, in the engine's words; empty when they aren't. */
    suspend fun relation(damId: String, sireId: String): String =
        runCatching { api!!.getJson("/api/farms/${farm!!.id}/breeding/check?dam=$damId&sire=$sireId").optString("relation") }.getOrDefault("")

    // ---------------------------------------------------------------- several crops in a plot, and crops by name

    private suspend fun plotsChanged(a: Api, done: String) {
        message = saved(done)
        plots = runCatching { a.plots(farm!!.id) }.getOrDefault(plots)
        if (page is Page.Plot) loadDetail(a)
    }

    /** Adds another crop to a plot, or changes the one with [id]. */
    fun savePlotCrop(plotId: String, id: String?, body: JSONObject) = keep { a ->
        if (id == null) a.post("/api/farms/${farm!!.id}/plots/$plotId/crops", body) else a.put("/api/farms/${farm!!.id}/plot-crops/$id", body)
        plotsChanged(a, if (id == null) "🌱 " + t("%s added").format(t(body.optString("crop_name"))) else "✅ " + t("Saved"))
    }

    fun setTreeAge(plotId: String, crop: String, planted: String, stage: String) = keep { a ->
        a.put("/api/farms/${farm!!.id}/plots/$plotId/tree-age", JSONObject().put("plot_crop_id", crop).put("planted_on", planted).put("tree_stage", stage))
        plotsChanged(a, "✅ " + t("Saved"))
    }

    fun removePlotCrop(id: String) = work { a ->
        a.delete("/api/farms/${farm!!.id}/plot-crops/$id")
        plotsChanged(a, "🗑️ " + t("Crop removed"))
    }

    fun logPlot(plotId: String, type: String, data: JSONObject, notes: String, date: String) = keep { a ->
        a.post("/api/farms/${farm!!.id}/plots/$plotId/logs", JSONObject().put("type", type).put("date", date).put("data", data).put("notes", notes.trim()))
        plotsChanged(a, "✅ " + t("Saved"))
    }

    /** Asks the engine something for a form; its refusal or failure comes back as an "error" to show there. */
    suspend fun ask(block: suspend (Api, String) -> JSONObject): JSONObject = try {
        block(api!!, "/api/farms/${farm!!.id}")
    } catch (e: ApiError) {
        JSONObject().put("error", e.message)
    } catch (e: java.io.IOException) {
        JSONObject().put("error", t("No answer. Check the connection and try again."))
    }

    // ---------------------------------------------------------------- questions about the farm's own records

    /** The conversation of "Ask your farm": kept while the app is open, and nowhere else. */
    var farmTalk by mutableStateOf<List<JSONObject>>(emptyList())
    var farmTalkBusy by mutableStateOf(false)
    var farmTalkError by mutableStateOf<String?>(null)

    fun askFarm(question: String, failed: (String) -> Unit) {
        val a = api ?: return
        val f = farm?.id ?: return
        val q = question.trim()
        if (q.isEmpty() || farmTalkBusy) return
        farmTalk = farmTalk + JSONObject().put("role", "user").put("text", q)
        farmTalkBusy = true
        farmTalkError = null
        viewModelScope.launch {
            var answer: JSONObject? = null
            try {
                val turns = JSONArray(farmTalk.takeLast(11).map { JSONObject().put("role", it.s("role")).put("text", it.s("text")) })
                answer = a.postAndWait("/api/farms/$f/ask", JSONObject().put("turns", turns))
            } catch (e: ApiError) {
                farmTalkError = e.message
            } catch (e: java.io.IOException) {
                farmTalkError = t("No answer. Check the connection and try again.")
            } catch (e: org.json.JSONException) {
                farmTalkError = t("No answer came. Ask again.")
            } finally {
                farmTalkBusy = false
            }
            if (farm?.id != f) return@launch
            if (answer != null) farmTalk = farmTalk + answer.put("role", "assistant") else { farmTalk = farmTalk.dropLast(1); failed(q) }
            if (answer?.optBoolean("added") == true) runCatching { planNotes(a) }
        }
    }

    // ---------------------------------------------------------------- help with a disease or pest

    /** The questions of the open Help page, newest first; null until loaded. */
    var helpList by mutableStateOf<List<JSONObject>?>(null)
    private var helpFor: Page.Help? = null // whose question the photos belong to, so they wait while another page is open
    var helpPhotos by mutableStateOf<List<HelpPhoto>>(emptyList())
    var helpBusy by mutableStateOf(false)
    var helpError by mutableStateOf<String?>(null)
    private var helpPoll: kotlinx.coroutines.Job? = null

    private suspend fun loadHelp(a: Api, p: Page.Help) {
        val list = a.getArray("/api/farms/${farm!!.id}/help?subject_type=${p.type}&subject_id=${p.id}").list { getJSONObject(it) }
        if (page == p) helpList = list
    }

    /**
     * Sends a question with its photos. The answer can take minutes, so this doesn't hold up the rest of the app: the
     * farmer may leave the page, and is told when the answer is there.
     */
    fun askHelp(about: Page.Help, question: String, sent: () -> Unit) {
        val a = api ?: return
        val f = farm?.id ?: return
        if (helpBusy) return
        val body = JSONObject().put("subject_type", about.type).put("subject_id", about.id).put("question", question.trim()).put("language", L.lang)
            .put("images", JSONArray(helpPhotos.map { it.base64 }))
        val from = page
        helpBusy = true
        helpError = null
        viewModelScope.launch {
            try {
                val h = a.postAndWait("/api/farms/$f/help", body)
                if (page == from) { helpPhotos = emptyList(); sent() }
                if (h.optString("status") != "pending") helpArrived(h)
                (page as? Page.Help)?.let { p -> runCatching { loadHelp(a, p) }; watchHelp(p) }
            } catch (e: ApiError) {
                helpError = e.message
            } catch (e: java.io.IOException) {
                helpError = t("No answer. Check the connection and try again.")
            } catch (e: org.json.JSONException) {
                helpError = t("No answer came. Ask again.")
            } finally {
                helpBusy = false
            }
            if (page !is Page.Help) helpError?.let { error = it }
        }
    }

    private fun helpArrived(h: JSONObject) {
        if (page !is Page.Help) message = "🩺 " + (if (h.optString("status") == "done") t("The answer is ready: %s") else t("No answer came: %s")).format(t(h.optString("label")))
    }

    /** Looks again every few seconds while an answer is on its way, fetching it from the laptop with a sync. */
    private fun watchHelp(p: Page.Help) {
        val a = api ?: return
        val waiting = helpList?.filter { it.optString("status") == "pending" }?.map { it.optString("id") }.orEmpty()
        if (waiting.isEmpty()) return
        val f = farm?.id ?: return
        helpPoll?.cancel()
        helpPoll = viewModelScope.launch {
            var left = waiting
            var tries = 0
            while (left.isNotEmpty() && tries < 300) {
                delay(8_000)
                tries++
                if (link != null && tries % 3 == 0) runCatching { a.sync() }
                left = left.filter { id ->
                    val h = runCatching { a.getJson("/api/farms/$f/help/$id") }.getOrNull() ?: return@filter true
                    if (h.optString("status") != "pending") helpArrived(h)
                    h.optString("status") == "pending"
                }
                if (page == p) runCatching { loadHelp(a, p) }
            }
        }
    }

    fun deleteHelp(id: String) = work { a ->
        a.delete("/api/farms/${farm!!.id}/help/$id")
        (page as? Page.Help)?.let { loadHelp(a, it) }
        message = t("Deleted")
    }

    // ---------------------------------------------------------------- photos, QR labels and scanning

    fun cachedPhoto(id: String): ImageBitmap? = synchronized(photoCache) { photoCache[id] }

    /** A photo's picture, fetched once and kept for a while. */
    suspend fun photo(id: String): ImageBitmap? {
        cachedPhoto(id)?.let { return it }
        val a = api ?: return null
        val f = farm?.id ?: return null
        val bytes = runCatching { a.bytes("/api/farms/$f/photos/$id") }.getOrNull() ?: return null
        val bmp = BitmapFactory.decodeByteArray(bytes, 0, bytes.size)?.asImageBitmap() ?: return null
        synchronized(photoCache) { photoCache[id] = bmp }
        return bmp
    }

    /** The photo just added, so its page can offer to frame the head straight away. */

    fun addPhoto(type: String, id: String, jpegBase64: String) = work { a ->
        val p = a.post("/api/farms/${farm!!.id}/photos", JSONObject().put("subject_type", type).put("subject_id", id).put("image", jpegBase64))
        detailPhotos = photosFor(a, type, id)
        message = saved("📸 " + t("Photo added"))
        loadSlides(a)
    }

    private suspend fun loadSlides(a: Api) {
        val f = farm?.id ?: return
        Slides.loader = ::photo
        runCatching { a.getObject("/api/farms/$f/photos/latest") }.getOrNull()?.let { o -> latestPhotos = o.keys().asSequence().associateWith { o.getString(it) } }
        if (!Look.pro) return
        Slides.list = runCatching { a.getArray("/api/farms/$f/slides").list { getJSONObject(it) } }.getOrDefault(Slides.list)
    }

    fun deletePhoto(photoId: String) = work { a ->
        a.delete("/api/farms/${farm!!.id}/photos/$photoId")
        detailPhotos = detailPhotos.filter { it.s("id") != photoId }
        message = t("Photo removed")
        loadSlides(a)
    }

    /** The QR code for a tag, holding just the tag, so the label works whichever device reads it. */
    suspend fun qrCode(tag: String): Bitmap? {
        val a = api ?: return null
        val f = farm?.id ?: return null
        val bytes = runCatching { a.bytes("/api/farms/$f/qr?tag=${java.net.URLEncoder.encode(tag, "UTF-8")}&content=tag") }.getOrNull() ?: return null
        return BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
    }

    /** Opens what a scanned label names: an animal, batch, house plant or plot. */
    fun openByTag(tag: String) = work { a ->
        val hits = a.lookup(farm!!.id, tag).list { getJSONObject(it) }
        val hit = hits.firstOrNull { it.s("tag").equals(tag, ignoreCase = true) } ?: hits.singleOrNull()
        val id = hit?.s("id").orEmpty()
        val page = when (hit?.s("type")) {
            "animal" -> Page.Animal(id)
            "batch" -> Page.Batch(id)
            "houseplant" -> Page.Plant(id)
            "plot" -> Page.Plot(id)
            else -> null
        }
        if (page == null) error = t("Nothing on this farm has the tag %s.").format(tag) else open(page)
    }

    // ---------------------------------------------------------------- edits

    fun saveAnimal(id: String, patch: JSONObject) = keep { a ->
        a.patch("/api/farms/${farm!!.id}/animals/$id", patch)
        message = saved("✅ " + t("Saved"))
        loadDetail(a)
        animals = a.animals(farm!!.id, query.trim())
    }

    fun saveBatch(id: String, patch: JSONObject) = keep { a ->
        a.patch("/api/farms/${farm!!.id}/batches/$id", patch)
        message = saved("✅ " + t("Saved"))
        loadDetail(a)
        batches = a.batches(farm!!.id)
    }

    /** House plants and plots are saved whole: the record as loaded, with the edited fields changed. */
    fun savePlant(id: String, plant: JSONObject) = keep { a ->
        a.put("/api/farms/${farm!!.id}/houseplants/$id", plant)
        message = saved("✅ " + t("Saved"))
        loadDetail(a)
        plants = a.housePlants(farm!!.id)
    }

    fun savePlot(id: String, plot: JSONObject) = keep { a ->
        a.put("/api/farms/${farm!!.id}/plots/$id", plot)
        message = saved("✅ " + t("Saved"))
        loadDetail(a)
        plots = a.plots(farm!!.id)
    }

    fun plantLog(id: String, type: String, label: String) = work { a ->
        a.post("/api/farms/${farm!!.id}/houseplants/$id/logs", JSONObject().put("type", type).put("date", today()))
        message = label
        loadDetail(a)
        plants = a.housePlants(farm!!.id)
    }

    /** Work on a house plant on any past day, with what it cost or earned. */
    fun plantWork(id: String, type: String, data: JSONObject, notes: String, date: String) = keep { a ->
        a.post("/api/farms/${farm!!.id}/houseplants/$id/logs", JSONObject().put("type", type).put("date", date).put("notes", notes).put("data", data))
        message = saved(t("Saved"))
        loadDetail(a)
        plants = a.housePlants(farm!!.id)
    }

    // ---------------------------------------------------------------- plant identification

    /** The phone keeps each photo it sends until the plant is added, so a failed one can be tried again. */
    private val idPhotos: File get() = File(getApplication<Application>().cacheDir, "plant-ids").apply { mkdirs() }

    fun idPhoto(id: String): String? = runCatching { File(idPhotos, "$id.b64").readText() }.getOrNull()

    private var idWatch: Job? = null

    /** Clears one finished identification, or every finished one when [id] is null; ones still working stay. */
    fun clearIds(id: String?) = work { a ->
        val f = farm!!.id
        a.delete("/api/farms/$f/plant-id" + (id?.let { "/$it" } ?: ""))
        idList = idList.filter { it.optString("status") == "pending" || (id != null && it.optString("id") != id) }
        message = t("Cleared")
    }

    private suspend fun loadIdList(a: Api) {
        val f = farm?.id ?: return
        val got = runCatching { a.getArray("/api/farms/$f/plant-id").list { getJSONObject(it) } }.getOrNull()
        if (got != null) {
            // Keep a request this phone just sent until its copy arrives from the laptop.
            val waiting = idList.filter { w -> w.optString("status") == "pending" && got.none { it.optString("id") == w.optString("id") } }
            idList = waiting + got
        }
        // While a request is still being worked on, keep fetching from the laptop so the list updates by itself.
        if (idList.any { it.optString("status") == "pending" } && link != null && idWatch?.isActive != true) {
            idWatch = viewModelScope.launch {
                repeat(90) {
                    delay(20_000)
                    runCatching { a.sync() }
                    val got = runCatching { a.getArray("/api/farms/$f/plant-id").list { getJSONObject(it) } }.getOrNull()
                    if (got != null) idList = idList.filter { w -> w.optString("status") == "pending" && got.none { it.optString("id") == w.optString("id") } } + got
                    if (idList.none { it.optString("status") == "pending" }) return@launch
                }
            }
        }
    }

    /**
     * Sends a photo (a JPEG, base64) or a plant's name to the laptop, which identifies it and sends the answer
     * back in its reply. The request stays in the recent list, so leaving the page loses nothing.
     */
    fun identify(jpegBase64: String, note: String, name: String = "") = work { a ->
        val f = farm!!.id
        val body = JSONObject().put("note", note.trim())
        if (jpegBase64.isNotEmpty()) body.put("image_base64", jpegBase64) else body.put("name", name.trim())
        // The laptop identifies it and answers in the same reply; only a very slow look-up comes back pending.
        val run = a.postAndWait("/api/farms/$f/plant-id", body)
        if (jpegBase64.isNotEmpty()) {
            runCatching { File(idPhotos, run.getString("id") + ".b64").writeText(jpegBase64) }
            idPhotos.listFiles()?.sortedByDescending { it.lastModified() }?.drop(8)?.forEach { it.delete() } // keep the last few
        }
        // The request was made on the laptop: show it in the list straight away, then fetch the copy.
        idList = listOf(run) + idList.filter { it.optString("id") != run.optString("id") }
        showIdentify(run)
        if (link != null && run.optString("status") == "pending") runCatching { a.sync() }
        loadIdList(a)
    }

    /** Shows one identification, and keeps checking until it is finished. */
    fun showIdentify(start: JSONObject) {
        idRun = start
        idPoll?.cancel()
        val a = api ?: return
        val f = farm?.id ?: return
        idPoll = viewModelScope.launch {
            val id = start.getString("id")
            var run = start
            var tries = 0
            while (run.optString("status") == "pending" && tries < 400) {
                delay(8_000)
                tries++
                // The answer is made on the laptop and arrives with a sync: fetch it every few checks.
                if (link != null && tries % 3 == 0) runCatching { a.sync() }
                run = runCatching { a.getJson("/api/farms/$f/plant-id/$id") }.getOrNull() ?: continue
                idRun = run
            }
            loadIdList(a)
            if (tab == Tab.Crops) plants = runCatching { a.housePlants(f) }.getOrDefault(plants)
        }
    }

    /** Sends the same photo again. */
    fun retryIdentify(id: String) {
        val b64 = idPhoto(id) ?: return
        File(idPhotos, "$id.b64").delete()
        identify(b64, "")
    }

    fun clearIdentify() {
        idPoll?.cancel()
        idRun = null
    }

    /** Adds the identified plant to the plant list, with its care guide. */
    fun addIdentified(nickname: String, room: String) {
        val res = idRun?.optJSONObject("result") ?: return
        val body = JSONObject().put("nickname", nickname.trim()).put("room", room.trim()).put("light", "medium").put("status", "active")
        val catalogId = res.optString("catalog_id")
        if (catalogId.isNotEmpty()) body.put("plant_id", catalogId)
        else {
            body.put("care", res.optJSONObject("care"))
            body.put("custom_name", res.optJSONObject("care")?.optString("name").orEmpty()
                .ifEmpty { res.optJSONArray("matches")?.optJSONObject(0)?.optString("common_name").orEmpty() })
        }
        work { a ->
            val p = a.post("/api/farms/${farm!!.id}/houseplants", body)
            plants = a.housePlants(farm!!.id)
            idRun?.optString("id")?.let { File(idPhotos, "$it.b64").delete() }
            clearIdentify()
            stack = stack.dropLast(1) + Page.Plant(p.getString("id"))
            loadDetail(a)
            message = "🪴 Added to your plants"
        }
    }
}

fun fmtQty(q: Double): String = when {
    q.isNaN() -> "–"
    kotlin.math.abs(q) >= 100 -> "%,.0f".format(q) // 10,117 kg, not 10117.2 kg
    q == Math.floor(q) -> q.toLong().toString()
    else -> "%.1f".format(q)
}

fun syncMessage(sent: Int, received: Int): String = when {
    sent == 0 && received == 0 -> "⇅ " + t("Up to date with the laptop")
    else -> "⇅ " + t("Synced: %d sent, %d received").format(sent, received)
}

fun plural(n: Int, word: String) = if (n == 1) "1 $word" else "$n ${word}s"

/** "1 animal", "3 animals" in the chosen language. */
fun countOf(n: Int, word: String): String =
    if (n == 1) t("1 $word") else t(if (word.endsWith("y")) "%d ${word.dropLast(1)}ies" else "%d ${word}s").format(n)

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
