package app.farmshop

import android.app.Application
import android.content.Context
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import org.json.JSONObject

/** A page of the app. The tabs are the pages with nothing above them. */
sealed interface Page {
    data object Home : Page
    data object Ask : Page
    data object Cart : Page
    data object Orders : Page
    data object Account : Page
    data object Checkout : Page
    data object About : Page
    data class Product(val slug: String) : Page
    data class Order(val id: String) : Page
    data class Trace(val code: String) : Page
}

/** One thing said to the assistant, or its answer. */
class Said(val mine: Boolean, val text: String, val reply: JSONObject? = null, val asked: String = "")

/** Where the shop is, and the cart and sign-in, kept privately on this phone and never backed up. */
class Store(context: Context) : Jar {
    private val p = context.getSharedPreferences("shop", Context.MODE_PRIVATE)
    var address: String
        get() = p.getString("address", null) ?: BuildConfig.SHOP_URL
        set(v) { if (v != address) p.edit().clear().putString("address", v).apply() } // another shop's sign-in is no use here
    override fun all() = NAMES.mapNotNull { n -> p.getString(n, null)?.let { n to it } }.toMap()
    override fun put(name: String, value: String?) = p.edit().run { if (value == null) remove(name) else putString(name, value) }.apply()
    private companion object { val NAMES = listOf("shop_cart", "shop_session") }
}

class ShopModel(app: Application) : AndroidViewModel(app) {
    private val store = Store(app)
    var api by mutableStateOf<Api?>(null); private set
    var shop by mutableStateOf<Shop?>(null); private set
    var trouble by mutableStateOf<Problem?>(null); private set // why the shop didn't open
    var me by mutableStateOf<JSONObject?>(null); private set
    var products by mutableStateOf<List<JSONObject>?>(null); private set
    var cart by mutableStateOf(JSONObject("""{"items":[],"total":0,"due_now":0}""")); private set
    private var skew = 0L
    val pages = mutableStateListOf<Page>(Page.Home)
    val page get() = pages.last()
    val chat = mutableStateListOf<Said>()
    var asking by mutableStateOf(false); private set
    var busy by mutableStateOf(false); private set
    var paying by mutableStateOf<JSONObject?>(null) // the order and its payment page, while paying
    var late by mutableStateOf(false) // the pop-up for items that ran out of time
    var signIn by mutableStateOf<(() -> Unit)?>(null) // what to do once signed in
    val notes = Channel<String>(Channel.CONFLATED)
    val address get() = store.address

    /** The shop's own clock, so a phone that is wrong doesn't lose the cart early. */
    fun now() = System.currentTimeMillis() + skew
    val items by derivedStateOf { cart.objects("items") }
    val held by derivedStateOf { items.filter { !it.optBoolean("expired") && !it.optBoolean("gone") } }
    val count by derivedStateOf { held.sumOf { it.optInt("qty") } }

    init { if (address.isNotEmpty()) open() }

    fun open() = viewModelScope.launch {
        trouble = null
        try {
            val a = Api(cleanAddress(store.address), store); api = a
            val s = Shop(a.get("/shop"))
            me = a.get("/me").optJSONObject("customer")
            keep(a.get("/cart"))
            products = a.list("/products")
            shop = s
        } catch (e: Problem) { trouble = e }
    }

    /** Opens the shop at an address; says what is wrong instead when it can't. */
    suspend fun moveTo(typed: String) {
        val clean = cleanAddress(typed)
        val o = try { Api(clean, NoJar).get("/shop") } catch (e: Problem) { if (e.code == "closed") throw Problem("That shop is closed at the moment. Try again later.") else throw e } catch (e: org.json.JSONException) { throw Problem("There is no farm shop at that address") }
        if (o.str("name").isEmpty()) throw Problem("There is no farm shop at that address")
        store.address = clean
        shop = null; me = null; products = null; chat.clear(); home()
        open().join()
    }
    private object NoJar : Jar { override fun all() = emptyMap<String, String>(); override fun put(name: String, value: String?) {} }

    // ---------- Moving about ----------

    fun go(p: Page) { if (page != p) pages += p }
    fun tab(p: Page) { pages.clear(); pages += Page.Home; if (p != Page.Home) pages += p }
    fun home() = tab(Page.Home)
    fun back(): Boolean { if (pages.size < 2) return false; pages.removeAt(pages.lastIndex); return true }

    fun say(text: String) { notes.trySend(text) }

    /** Runs something the customer pressed: once at a time, with any refusal shown. */
    fun act(what: suspend () -> Unit) {
        if (busy) return
        busy = true
        viewModelScope.launch { try { what() } catch (e: Problem) { say(e.message!!) } finally { busy = false } }
    }

    // ---------- The cart ----------

    private fun keep(c: JSONObject) { skew = c.optLong("now_ms", System.currentTimeMillis()) - System.currentTimeMillis(); cart = c }
    suspend fun loadCart() = keep(api!!.get("/cart"))
    suspend fun loadProducts() { products = api!!.list("/products") }

    fun add(p: JSONObject, qty: Int, after: () -> Unit = {}) = act {
        try {
            keep(api!!.send("POST", "/cart", JSONObject().put("listing_id", p.getString("id")).put("qty", qty)))
            say("${p.str("title")} is in your cart, held for ${shop!!.holdMinutes} minutes")
        } finally { refresh(); after() }
    }

    /** Changes one line of the cart. A refusal still brings the cart up to date. */
    suspend fun change(item: JSONObject, method: String, path: String = "", qty: Int? = null) {
        try { keep(api!!.send(method, "/cart/${item.getString("id")}$path", qty?.let { JSONObject().put("qty", it) })) }
        catch (e: Problem) { runCatching { loadCart() }; throw e }
    }

    /** Brings what is on screen up to date, quietly. */
    suspend fun refresh() { try { loadCart(); loadProducts() } catch (_: Problem) { } }

    fun checkout(): Unit = act {
        try { api!!.send("POST", "/checkout/check") } catch (e: Problem) {
            if (e.code != "expired") throw e
            loadCart(); late = true; return@act
        }
        if (me == null) signIn = { checkout() } else go(Page.Checkout)
    }

    /** After paying: where the order stands, or null while it still has to be paid. */
    suspend fun paid(order: JSONObject, body: JSONObject): Boolean {
        val o = api!!.send("POST", "/orders/${order.getString("id")}/pay", body, 60_000)
        loadCart()
        say(when {
            o.optBoolean("pending") -> "Your bank is still confirming the payment. We'll email you."
            o.str("status") == "awaiting_payment" -> return false
            o.str("status") == "cancelled" -> "Something sold out before the payment arrived. Your money is being refunded."
            else -> "Thank you! Your order is confirmed."
        })
        paying = null
        home(); go(Page.Orders); go(Page.Order(order.getString("id")))
        return true
    }

    // ---------- The account ----------

    suspend fun enter(path: String, body: JSONObject) {
        me = api!!.send("POST", path, body).getJSONObject("customer")
        loadCart()
    }
    suspend fun loadMe() { me = api!!.get("/me").optJSONObject("customer") }
    suspend fun saveDetails(d: JSONObject) { me = api!!.send("PUT", "/me/details", d).optJSONObject("customer"); say("Saved") }
    suspend fun forgetDetails() { me = api!!.send("DELETE", "/me/details").optJSONObject("customer"); say("Removed") }
    suspend fun deleteAccount(password: String) {
        api!!.send("POST", "/me/delete", JSONObject().put("password", password))
        me = null; chat.clear(); home(); loadCart(); say("Your account is deleted")
    }
    fun signOut() = act { api!!.send("POST", "/logout"); me = null; chat.clear(); home(); loadCart(); say("Signed out") }

    // ---------- The assistant ----------

    fun ask(question: String, failed: (String) -> Unit) {
        val q = question.trim()
        if (q.isEmpty() || asking) return
        asking = true
        chat += Said(true, q)
        viewModelScope.launch {
            try {
                val turns = org.json.JSONArray(chat.takeLast(9).map { JSONObject().put("role", if (it.mine) "user" else "assistant").put("text", it.text) })
                val r = api!!.send("POST", "/chat", JSONObject().put("turns", turns), 150_000)
                chat += Said(false, r.str("text"), r, q)
            } catch (e: CancellationException) { throw e } catch (e: Problem) { chat.removeAt(chat.lastIndex); say(e.message!!); failed(q) } finally { asking = false }
        }
    }
}
