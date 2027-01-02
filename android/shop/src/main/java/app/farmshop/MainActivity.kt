package app.farmshop

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.receiveAsFlow

class MainActivity : ComponentActivity() {
    private val model: ShopModel by viewModels()
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { ShopTheme { ShopApp(model) } }
    }
}

private class Tab(val page: Page, val name: String, val icon: ImageVector)

@Composable
fun ShopApp(m: ShopModel) {
    val shop = m.shop ?: return Surface(Modifier.fillMaxSize()) { StartScreen(m) }
    val snack = remember { SnackbarHostState() }
    LaunchedEffect(Unit) { m.notes.receiveAsFlow().collectLatest { snack.showSnackbar(it) } } // a newer note takes the place of the last
    BackHandler(m.pages.size > 1) { m.back() }
    val tabs = remember(shop) { listOfNotNull(Tab(Page.Home, "Shop", Icons.Default.Storefront), if (shop.o.optBoolean("chat")) Tab(Page.Ask, "Ask", Icons.Default.Forum) else null,
        Tab(Page.Cart, "Cart", Icons.Default.ShoppingCart), Tab(Page.Orders, "Orders", Icons.Default.Inventory2), Tab(Page.Account, "You", Icons.Default.Person)) }
    val here = m.pages.lastOrNull { p -> tabs.any { it.page == p } } ?: Page.Home
    // The tabs' names stay one size together, and with very large text they stop growing where the longest still fits.
    val small = MaterialTheme.typography.labelMedium.let { it.copy(fontSize = it.fontSize * minOf(1f, 1.3f / LocalDensity.current.fontScale)) }
    @Composable fun icon(t: Tab) = BadgedBox({ if (t.page == Page.Cart && m.count > 0) Badge { Text("${m.count}", style = small) } }) { Icon(t.icon, null) }
    val say = { t: Tab -> Modifier.semantics { contentDescription = if (t.page == Page.Cart) (if (m.count == 1) "Cart, 1 item" else "Cart, ${m.count} items") else t.name } }
    val side = isShort()
    Scaffold(
        topBar = { if (!side) TopAppBar({ MaterialTheme.typography.titleLarge.let { Text(title(m, shop), maxLines = 1, overflow = TextOverflow.Ellipsis, style = it, autoSize = TextAutoSize.StepBased(it.fontSize * 0.6f, it.fontSize, 0.5.sp)) } },
            navigationIcon = { if (tabs.none { it.page == m.page }) IconButton({ m.back() }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } },
            colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.surface, scrolledContainerColor = MaterialTheme.colorScheme.surface)) },
        bottomBar = { if (!side) NavigationBar(containerColor = MaterialTheme.colorScheme.surfaceContainer) {
            tabs.forEach { t -> NavigationBarItem(here == t.page, { m.tab(t.page) }, { icon(t) }, say(t), label = { OneLine(t.name, style = small) }) }
        } },
        snackbarHost = { SnackbarHost(snack) { Snackbar(it, shape = MaterialTheme.shapes.medium) } },
    ) { pad ->
        Row(Modifier.padding(pad).consumeWindowInsets(pad)) {
            if (side) NavigationRail(containerColor = MaterialTheme.colorScheme.surfaceContainer) {
                Column(Modifier.fillMaxHeight(), Arrangement.SpaceEvenly, Alignment.CenterHorizontally) { tabs.forEach { t -> NavigationRailItem(here == t.page, { m.tab(t.page) }, { icon(t) }, say(t), label = { OneLine(t.name, style = small) }) } }
            }
            Column(Modifier.weight(1f)) {
                if (shop.o.optBoolean("test") && m.page == Page.Home) Surface(color = MaterialTheme.colorScheme.tertiaryContainer, contentColor = MaterialTheme.colorScheme.onTertiaryContainer) { Text("Test shop: no money is taken.", Modifier.fillMaxWidth().padding(6.dp), textAlign = TextAlign.Center, style = MaterialTheme.typography.bodySmall) }
                val holder = rememberSaveableStateHolder() // a page left for another keeps its place until it is closed
                val p = m.page
                holder.SaveableStateProvider("${m.pages.size}/$p") {
                    when (p) {
                        Page.Home -> HomeScreen(m, shop)
                        Page.Ask -> AskScreen(m, shop)
                        Page.Cart -> CartScreen(m, shop)
                        Page.Orders -> OrdersScreen(m, shop)
                        Page.Account -> AccountScreen(m, shop)
                        Page.Checkout -> CheckoutScreen(m, shop)
                        Page.About -> AboutScreen(m, shop)
                        is Page.Product -> ProductScreen(m, shop, p.slug)
                        is Page.Order -> OrderScreen(m, shop, p.id)
                        is Page.Trace -> TraceScreen(m, p.code)
                    }
                }
            }
        }
    }
    if (m.late) LateSheet(m, shop)
    m.signIn?.let { next -> SignInSheet(m, shop, next) }
    m.paying?.let { PaySheet(m, shop, it) }
}

private fun title(m: ShopModel, shop: Shop) = when (val p = m.page) {
    Page.Home -> shop.name; Page.Ask -> "Ask us"; Page.Cart -> "Your cart"; Page.Orders -> "My orders"; Page.Account -> "Your account"; Page.Checkout -> "Your details"
    Page.About -> "Delivery and refunds"; is Page.Product -> m.products?.firstOrNull { it.str("slug") == p.slug }?.let { shop.category(it.str("category")) } ?: shop.name; is Page.Order -> "Your order"; is Page.Trace -> "Where it came from"
}

/** Before a shop is open: finding it, or why it won't open. */
@Composable
private fun StartScreen(m: ShopModel) = Box(Modifier.fillMaxSize().safeDrawingPadding(), Alignment.Center) {
    val bad = m.trouble
    if (m.address.isEmpty()) Scroll {
        Sticker("🧺", 72.dp, Modifier.align(Alignment.CenterHorizontally))
        Heading("Open your farm's shop", style = MaterialTheme.typography.headlineMedium)
        Text("Type the web address the farm gave you.", color = Muted)
        AddressForm(m)
    } else if (bad != null) Scroll {
        Empty("🌾", if (bad.code == "closed") "The shop is closed. Please come back soon." else bad.message!!, "Try again") { m.open() }
        if (BuildConfig.SHOP_URL.isEmpty()) Card { Heading("Open another shop"); AddressForm(m) }
    } else CircularProgressIndicator(Modifier.semantics { contentDescription = "Opening the shop" })
}
