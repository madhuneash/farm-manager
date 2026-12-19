package app.farmmanager

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.time.LocalDate
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/** A farm the account can open. */
data class Farm(val id: String, val name: String, val currency: String, val role: String)

enum class Tab(val label: String, val icon: String) { Today("Today", "🏡"), Animals("Animals", "🐄"), Plants("Plants", "🪴"), Crops("Crops", "🌾") }

/** Everything the screens show, kept across screen rotations. */
class AppModel(app: Application) : AndroidViewModel(app) {
    private val session = Session(app)
    private var api = Api(session.server, session.token)

    var signedIn by mutableStateOf(session.token != null)
    var server by mutableStateOf(session.server)
    var farms by mutableStateOf<List<Farm>>(emptyList())
    var farm by mutableStateOf<Farm?>(null)
    var tab by mutableStateOf(Tab.Today)
    var busy by mutableStateOf(false)
    var error by mutableStateOf<String?>(null)
    var message by mutableStateOf<String?>(null)

    var dashboard by mutableStateOf<JSONObject?>(null)
    var animals by mutableStateOf<JSONArray?>(null)
    var batches by mutableStateOf<JSONArray?>(null)
    var plants by mutableStateOf<JSONObject?>(null)
    var plots by mutableStateOf<JSONArray?>(null)
    var animal by mutableStateOf<JSONObject?>(null) // the open animal record, or null
    var query by mutableStateOf("")

    init {
        if (signedIn) loadFarms()
    }

    private fun today() = LocalDate.now().toString()

    /** Runs a request, showing the spinner and any error; a refused session goes back to sign-in. */
    private fun work(block: suspend () -> Unit) {
        viewModelScope.launch {
            busy = true
            error = null
            try {
                block()
            } catch (e: ApiError) {
                if (e.status == 401) signOutLocally()
                error = e.message
            } catch (e: java.io.IOException) {
                error = "Can't reach the server. Check the address and that your phone is on the same network."
            } catch (e: org.json.JSONException) {
                error = "The server's reply was not understood. Is this a Farm Manager address?"
            } finally {
                busy = false
            }
        }
    }

    fun signIn(address: String, email: String, password: String) {
        val clean = address.trim().trimEnd('/')
        Api.addressProblem(clean)?.let { error = it; return }
        work {
            val a = Api(clean)
            val token = a.login(email.trim(), password)
            session.server = clean
            session.token = token
            server = clean
            api = a
            signedIn = true
            loadFarmsNow()
        }
    }

    fun signOut() = work {
        api.logout()
        signOutLocally()
    }

    private fun signOutLocally() {
        session.token = null
        api.token = null
        signedIn = false
        farms = emptyList()
        farm = null
        dashboard = null; animals = null; batches = null; plants = null; plots = null; animal = null
    }

    fun loadFarms() = work { loadFarmsNow() }

    private suspend fun loadFarmsNow() {
        val list = api.farms()
        farms = (0 until list.length()).map {
            val f = list.getJSONObject(it)
            Farm(f.getString("id"), f.getString("name"), f.optString("currency", "INR"), f.optString("role", "worker"))
        }
        farm = farms.firstOrNull { it.id == session.farmId } ?: farms.firstOrNull()
        if (farm == null) error = "This account has no farm yet. Create one in the web app first."
        refreshNow()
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

    fun refresh() = work { refreshNow() }

    private suspend fun refreshNow() {
        val f = farm ?: return
        session.farmId = f.id
        when (tab) {
            Tab.Today -> dashboard = api.dashboard(f.id)
            Tab.Animals -> {
                animals = api.animals(f.id, query.trim())
                batches = api.batches(f.id)
            }
            Tab.Plants -> plants = api.housePlants(f.id)
            Tab.Crops -> plots = api.plots(f.id)
        }
    }

    fun search(q: String) {
        query = q
        refresh()
    }

    fun openAnimal(id: String) = work { animal = api.animal(farm!!.id, id) }

    fun closeAnimal() {
        animal = null
    }

    fun water(plantId: String, name: String) = work {
        api.water(farm!!.id, plantId, today())
        message = "💧 $name watered"
        plants = api.housePlants(farm!!.id)
    }

    fun logProduction(subjectType: String, subjectId: String, product: String, qty: Double, label: String) = work {
        api.production(farm!!.id, subjectType, subjectId, product, qty, today())
        message = if (product == "milk") "🥛 ${fmtQty(qty)} L recorded for $label" else "🥚 ${fmtQty(qty)} eggs recorded for $label"
        if (animal != null) animal = api.animal(farm!!.id, subjectId)
    }
}

fun fmtQty(q: Double): String = if (q == Math.floor(q)) q.toLong().toString() else "%.1f".format(q)
