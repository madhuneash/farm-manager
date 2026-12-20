package app.farmmanager

import androidx.compose.foundation.BorderStroke
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.basicMarquee
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.text.NumberFormat
import java.util.Currency
import org.json.JSONArray
import org.json.JSONObject

internal val Leaf: Color get() = Look.primary
internal val CardBg: Color get() = Look.card

// ---------------------------------------------------------------- scene

/** Sky, a bobbing sun, drifting clouds and rolling hills, like the web app's background. */
@Composable
fun FarmScene() {
    if (Look.pro) { // the professional look: the farm's own animal photos, or a plain page when there are none
        if (Slides.list.isNotEmpty()) SlideShow() else Box(Modifier.fillMaxSize().background(Look.page))
        return
    }
    val t = rememberInfiniteTransition(label = "scene")
    val drift by t.animateFloat(0f, 1f, infiniteRepeatable(tween(60_000, easing = LinearEasing)), label = "clouds")
    val bob by t.animateFloat(0f, 1f, infiniteRepeatable(tween(4_000), RepeatMode.Reverse), label = "sun")
    val sway by t.animateFloat(-1f, 1f, infiniteRepeatable(tween(3_000), RepeatMode.Reverse), label = "grass")
    Canvas(Modifier.fillMaxSize()) {
        val w = size.width
        val h = size.height
        drawRect(Brush.verticalGradient(listOf(Color(0xFF9FD3F5), Color(0xFFDDF0FB), Color(0xFFEAF4DF))))
        drawCircle(Color(0xFFFFD54F), radius = w * 0.09f, center = Offset(w * 0.8f, h * 0.12f + bob * 12f))
        drawCircle(Color(0x33FFD54F), radius = w * 0.15f, center = Offset(w * 0.8f, h * 0.12f + bob * 12f))
        for (i in 0..2) {
            val x = ((drift + i / 3f) % 1f) * (w + 300f) - 150f
            val y = h * (0.08f + i * 0.07f)
            for ((dx, r) in listOf(0f to 34f, 40f to 44f, 85f to 30f)) drawCircle(Color(0xE6FFFFFF), r, Offset(x + dx, y))
        }
        val far = Path().apply {
            moveTo(0f, h * 0.72f)
            cubicTo(w * 0.3f, h * 0.62f, w * 0.6f, h * 0.7f, w, h * 0.64f)
            lineTo(w, h); lineTo(0f, h); close()
        }
        drawPath(far, Color(0xFF9CCB6E))
        val near = Path().apply {
            moveTo(0f, h * 0.82f)
            cubicTo(w * 0.35f, h * 0.74f + sway * 4f, w * 0.7f, h * 0.86f, w, h * 0.78f)
            lineTo(w, h); lineTo(0f, h); close()
        }
        drawPath(near, Color(0xFF6DB24A))
    }
}

// ---------------------------------------------------------------- main frame

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MainScreen(m: AppModel) {
    val snack = remember { SnackbarHostState() }
    var quickAdd by remember { mutableStateOf(false) }
    // Back closes the newest page, then returns to Today, before it leaves the app.
    BackHandler(enabled = m.page != null) { m.back() }
    BackHandler(enabled = m.page == null && m.tab != Tab.Today) { m.openTab(Tab.Today) }
    LaunchedEffect(m.message) { m.message?.let { snack.showSnackbar(it); m.message = null } }
    // The pairing form shows its own errors.
    LaunchedEffect(m.error, m.page) { if (m.page !is Page.Settings) m.error?.let { snack.showSnackbar(it); m.error = null } }
    Box(Modifier.fillMaxSize()) {
        FarmScene()
        Scaffold(
            containerColor = Color.Transparent,
            snackbarHost = { SnackbarHost(snack) },
            topBar = { TopBar(m) },
            floatingActionButton = {
                if (quickContext(m) != null) FloatingActionButton({ quickAdd = true }, containerColor = Leaf, contentColor = Color.White) { Text("+", fontSize = 34.sp, fontWeight = FontWeight.Bold, color = Color.White) }
            },
            bottomBar = {
                NavigationBar(containerColor = CardBg) {
                    Tab.entries.forEach { t ->
                        NavigationBarItem(selected = m.page == null && m.tab == t, onClick = { m.openTab(t) },
                            icon = { Text(t.icon, fontSize = 20.sp) }, label = { Text(t(t.label), maxLines = 1) })
                    }
                }
            },
        ) { pad ->
            PullToRefreshBox(isRefreshing = m.busy, onRefresh = { m.refresh(); m.syncNow(quiet = true) }, modifier = Modifier.padding(pad).fillMaxSize()) {
                when (m.page) {
                    is Page.Settings -> SettingsScreen(m)
                    is Page.Identify -> IdentifyScreen(m)
                    is Page.Reminders -> RemindersScreen(m)
                    is Page.Feed -> FeedScreen(m)
                    is Page.Animal -> AnimalDetail(m)
                    is Page.Batch -> BatchDetail(m)
                    is Page.Plant -> PlantDetail(m)
                    is Page.Plot -> PlotDetail(m)
                    is Page.Hive -> HiveDetail(m)
                    is Page.Store -> StoreDetail(m)
                    is Page.FeedItem -> FeedItemDetail(m, (m.page as Page.FeedItem).id)
                    null -> when (m.tab) {
                        Tab.Today -> TodayScreen(m)
                        Tab.Animals -> AnimalsScreen(m)
                        Tab.Feed -> FeedTabScreen(m)
                        Tab.Plants -> PlantsScreen(m)
                        Tab.Crops -> CropsScreen(m)
                    }
                }
            }
        }
    }
    if (quickAdd) quickContext(m)?.let { c -> QuickAdd(m, c) { quickAdd = false } } ?: run { quickAdd = false }
}

/** What the + offers here: entries for this tab, this species, or this animal or batch. Null where it has nothing to add. */
fun quickContext(m: AppModel): QuickContext? = when (val p = m.page) {
    null -> when (m.tab) {
        Tab.Plants -> QuickContext(plants = true)
        Tab.Crops -> if (m.cropsView == "plots") QuickContext(crops = true) else QuickContext(storeGroup = m.cropsView)
        Tab.Animals -> if (m.species == "bees") QuickContext(bees = true) else if (m.past) null else QuickContext(species = m.species)
        Tab.Today -> QuickContext()
        Tab.Feed -> QuickContext(feed = true)
    }
    is Page.Animal -> m.detail?.optJSONObject("animal")?.takeIf { it.s("id") == p.id && it.s("status") !in gone }?.let {
        QuickContext(it.s("species_id"), "animal", p.id, listOf(it.s("tag"), it.s("nickname")).filter { s -> s.isNotEmpty() }.joinToString(" · "), female = it.s("sex") == "female")
    }
    is Page.Batch -> m.detail?.optJSONObject("batch")?.takeIf { it.s("id") == p.id && it.s("status") == "active" }?.let {
        QuickContext(it.s("species_id"), "batch", p.id, it.s("tag"))
    }
    is Page.Store -> m.detail?.optJSONObject("store")?.takeIf { it.s("id") == p.id && it.s("stage") != "closed" }?.let {
        QuickContext(subjectType = "store", subjectId = p.id, label = it.s("code"), storeGroup = it.s("group"))
    }
    is Page.Hive -> m.detail?.optJSONObject("hive")?.takeIf { it.s("id") == p.id && it.optBoolean("kept") }?.let {
        QuickContext(subjectType = "hive", subjectId = p.id, label = it.s("code"), bees = true)
    }
    is Page.Plot -> m.detail?.optJSONObject("plot")?.takeIf { it.s("id") == p.id }?.let {
        QuickContext(subjectType = "plot", subjectId = p.id, label = "${it.s("code")} · ${it.s("name").ifEmpty { it.s("crop_name") }}", crops = true)
    }
    is Page.Plant -> m.detail?.optJSONObject("plant")?.takeIf { it.s("id") == p.id }?.let {
        QuickContext(subjectType = "houseplant", subjectId = p.id, label = it.s("nickname").ifEmpty { it.s("name").ifEmpty { it.s("custom_name") } }, plants = true)
    }
    else -> null
}

/** The urgent tasks for the top bar's ticker: alerts first, then warnings. */
fun urgentTasks(d: JSONObject?): List<JSONObject> =
    d?.optJSONArray("reminders").list { getJSONObject(it) }.filter { it.s("level") == "alert" || it.s("level") == "warn" }
        .sortedBy { if (it.s("level") == "alert") 0 else 1 }

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun TopBar(m: AppModel) {
    var menu by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 16.dp, vertical = 4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) {
                Row(Modifier.clickable(enabled = m.farms.size > 1) { menu = true }, verticalAlignment = Alignment.CenterVertically) {
                    Text(m.farm?.name ?: "Farm Manager", fontSize = 21.sp, fontWeight = FontWeight.Bold, color = Look.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (m.farms.size > 1) Text("  ▾", color = Look.ink)
                }
                DropdownMenu(menu, { menu = false }) {
                    m.farms.forEach { f -> DropdownMenuItem(text = { Text(f.name) }, onClick = { menu = false; m.pickFarm(f) }) }
                }
            }
            if (m.syncing) Text("⇅", fontSize = 18.sp, color = Color(0xFF3A5A2A))
            TextButton({ if (m.page is Page.Settings) m.back() else m.open(Page.Settings) }) { Text("⚙️", fontSize = 24.sp) }
        }
        OfflineBadge(m)
        val urgent = urgentTasks(m.dashboard)
        if (urgent.isNotEmpty()) {
            val text = urgent.joinToString("        ") { (if (it.s("level") == "alert") "🔴 " else "🟠 ") + it.s("title") }
            Text(text, maxLines = 1, fontSize = 13.sp, color = Color(0xFF5A2A00),
                modifier = Modifier.fillMaxWidth().background(Color(0xE6FFF3D6), RoundedCornerShape(8.dp))
                    .clickable { m.openTab(Tab.Today) }.padding(horizontal = 10.dp, vertical = 5.dp)
                    .basicMarquee(iterations = Int.MAX_VALUE, velocity = 45.dp))
        }
    }
}

// ---------------------------------------------------------------- helpers

private val speciesIcons = mapOf(
    "cow" to "🐄", "buffalo" to "🐃", "goat" to "🐐", "sheep" to "🐑", "pig" to "🐖", "horse" to "🐎", "rabbit" to "🐇", "dog" to "🐕",
    "chicken" to "🐔", "duck" to "🦆", "quail" to "🐦",
)

/** Icons from the species catalog (each fish has its own, e.g. 🐠 for ornamental), loaded once per start. */
internal var catalogIcons by mutableStateOf<Map<String, String>>(emptyMap())

fun speciesIcon(id: String): String = catalogIcons[id]?.takeIf { it.isNotBlank() } ?: speciesIcons[id] ?: "🐟"

fun speciesName(id: String): String = id.replace('_', ' ').replaceFirstChar { it.uppercase() }

/** An amount in minor units (paise, pence) shown in the farm's currency. */
fun money(minor: Long, code: String): String {
    val c = runCatching { Currency.getInstance(code) }.getOrNull()
    val digits = c?.defaultFractionDigits?.coerceAtLeast(0) ?: 2
    val f = NumberFormat.getCurrencyInstance().apply {
        c?.let { currency = it }
        maximumFractionDigits = digits
        minimumFractionDigits = if (minor % Math.pow(10.0, digits.toDouble()).toLong() == 0L) 0 else digits
    }
    return f.format(minor / Math.pow(10.0, digits.toDouble()))
}

fun <T> JSONArray?.list(pick: JSONArray.(Int) -> T): List<T> = if (this == null) emptyList() else (0 until length()).map { pick(it) }

internal fun JSONObject.s(k: String) = if (isNull(k)) "" else optString(k)

@Composable
internal fun Panel(title: String? = null, content: @Composable () -> Unit) {
    val card: @Composable () -> Unit = {
        Card(
            Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp),
            shape = if (Look.pro) RoundedCornerShape(8.dp) else CardDefaults.shape,
            border = if (Look.pro) BorderStroke(1.dp, Look.line) else null,
            colors = CardDefaults.cardColors(containerColor = CardBg),
        ) {
            Column(Modifier.padding(14.dp)) {
                title?.let { Text(it, fontWeight = FontWeight.Bold, fontSize = 17.sp, color = Look.ink); Spacer(Modifier.height(6.dp)) }
                content()
            }
        }
    }
    if (Look.pro) card() else AnimatedVisibility(true, enter = fadeIn() + slideInVertically { it / 4 }) { card() }
}

@Composable
internal fun Empty(text: String) = Panel { Text(text, color = Color.Gray) }

// ---------------------------------------------------------------- Today

/** Where a task leads when tapped, if it is about one record. */
fun taskPage(r: JSONObject): Page? {
    if (r.s("kind") == "feed_running_out") return Page.Feed
    if (r.s("subject_type") == "stock" && r.s("subject_id").isNotEmpty()) return Page.FeedItem(r.s("subject_id"))
    val id = r.s("subject_id")
    if (id.isEmpty()) return null
    return when (r.s("subject_type")) {
        "animal" -> Page.Animal(id)
        "batch" -> Page.Batch(id)
        "plot" -> Page.Plot(id)
        "houseplant" -> Page.Plant(id)
        "hive" -> Page.Hive(id)
        "store" -> Page.Store(id)
        else -> null
    }
}

@Composable
fun TodayScreen(m: AppModel) {
    val d = m.dashboard ?: return Empty("Loading…")
    val currency = m.farm?.currency ?: "INR"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            val counts = d.optJSONObject("counts")
            Panel(t("Animals")) {
                val keys = counts?.keys()?.asSequence()?.toList()?.sorted().orEmpty()
                val hivesKept = m.apiary?.optJSONObject("apiary")?.optInt("kept") ?: 0
                if (keys.isEmpty() && hivesKept == 0) Text(t("No animals yet."), color = Color.Gray)
                else Text(t("Tap an animal to see its list."), fontSize = 12.sp, color = Color.Gray)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    keys.forEach { k ->
                        val c = counts!!.getJSONObject(k)
                        Column(horizontalAlignment = Alignment.CenterHorizontally,
                            modifier = Modifier.width(80.dp).background(Look.primary.copy(alpha = 0.08f), RoundedCornerShape(12.dp)).clickable { m.openSpecies(k) }.padding(vertical = 6.dp)) {
                            Text(speciesIcon(k), fontSize = 28.sp)
                            Text(c.optInt("total").toString(), fontWeight = FontWeight.Bold, fontSize = 18.sp)
                            Text(t(speciesName(k)), fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                    if (hivesKept > 0) {
                        // Bees are counted in hives, not heads: the tile opens the Bees list.
                        Column(horizontalAlignment = Alignment.CenterHorizontally,
                            modifier = Modifier.width(80.dp).background(Look.primary.copy(alpha = 0.08f), RoundedCornerShape(12.dp)).clickable { m.openSpecies("bees") }.padding(vertical = 6.dp)) {
                            Text("🐝", fontSize = 28.sp)
                            Text(hivesKept.toString(), fontWeight = FontWeight.Bold, fontSize = 18.sp)
                            Text(t("Hives"), fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                }
            }
        }
        item { CropTiles(m) }
        item { PlantTiles(m) }
        item {
            Panel(t("Quick actions")) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    FilledTonalButton({ m.openSpecies(null) }) { Text("🔎 " + t("Find an animal")) }
                    ScanButton(m, "🏷️ " + t("Scan a tag"))
                    FilledTonalButton({ m.open(Page.Identify) }) { Text("📷 " + t("Identify a plant")) }
                    FilledTonalButton({ m.openTab(Tab.Crops) }) { Text("💧 " + t("Watering")) }
                    if ((d.optJSONObject("counts")?.length() ?: 0) > 0) FilledTonalButton({ m.open(Page.Feed) }) { Text("🏷️ " + t("Feed prices")) }
                }
            }
        }
        d.optJSONObject("money")?.optJSONObject("totals")?.let { tot ->
            item {
                Panel(t("Money, last 12 months")) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Stat(t("Income"), money(tot.optLong("income"), currency))
                        Stat(t("Running costs"), money(tot.optLong("running"), currency))
                        Stat(t("Profit"), money(tot.optLong("profit"), currency))
                    }
                }
            }
        }
        val tasks = d.optJSONArray("reminders").list { getJSONObject(it) }
        item {
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.open(Page.Reminders) }, verticalAlignment = Alignment.CenterVertically) {
                    Text("🔔", fontSize = 22.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(t("Reminders"), fontWeight = FontWeight.Bold)
                        Text(if (m.openNotes > 0) t("%d open").format(m.openNotes) else t("Add notes for yourself and the team, with a day and time."), fontSize = 12.sp, color = Color.Gray)
                    }
                    Text("›", fontSize = 22.sp, color = Color.Gray)
                }
            }
        }
        item { Panel(t("Today's tasks") + " (${tasks.size})") { if (tasks.isEmpty()) Text(t("Nothing due.") + " 🌤️", color = Color.Gray) else Text(t("Tap a task to open it."), fontSize = 12.sp, color = Color.Gray) } }
        items(tasks) { r -> TaskRow(m, r) }
    }
}

/** A square tile on Today: an icon, a bold line and a small one. */
@Composable
private fun Tile(icon: String, big: String, small: String, onClick: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier.width(80.dp).background(Look.primary.copy(alpha = 0.08f), RoundedCornerShape(12.dp)).clickable(onClick = onClick).padding(vertical = 6.dp, horizontal = 4.dp)) {
        Text(icon, fontSize = 28.sp)
        Text(big, fontWeight = FontWeight.Bold, fontSize = 15.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(small, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

private const val MOST_TILES = 11 // then a "See all" tile

/** Today's crop plots, and compost beds and fodder stores, each one tap from its page. */
@Composable
private fun CropTiles(m: AppModel) {
    val plots = m.plots.list { getJSONObject(it) }.filter { it.s("status") != "closed" }
    val stores = m.stores?.optJSONObject("stores")?.optJSONArray("stores").list { getJSONObject(it) }.filter { it.s("stage") != "closed" }
    val compost = stores.count { it.s("group") == "compost" }
    val fodder = stores.count { it.s("group") == "fodder" }
    Panel(t("Crops and land")) {
        if (plots.isEmpty() && compost == 0 && fodder == 0) {
            Text(t("No plots yet. Set how much land you have, then add a plot for each crop."), fontSize = 13.sp, color = Color.Gray)
            CropSetupButtons(m)
            return@Panel
        }
        Text(t("Tap a plot for its watering, fertilizer and work log."), fontSize = 12.sp, color = Color.Gray)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            plots.take(MOST_TILES).forEach { p ->
                val water = if (p.s("water_status") == "water_today") "💧 " else ""
                Tile(p.s("icon").ifEmpty { "🌱" }, water + p.s("code"), p.s("crop_name").ifEmpty { p.s("name") }) { m.open(Page.Plot(p.getString("id"))) }
            }
            if (plots.size > MOST_TILES) Tile("🗺️", "${plots.size}", t("See all")) { m.openCrops("plots") }
            if (compost > 0) Tile("🪱", "$compost", t("Compost")) { m.openCrops("compost") }
            if (fodder > 0) Tile("🌾", "$fodder", t("Fodder")) { m.openCrops("fodder") }
        }
    }
}

/** Today's house plants, each one tap from its care page, and a tile to identify a new one. */
@Composable
private fun PlantTiles(m: AppModel) {
    val plants = m.plants?.optJSONArray("plants").list { getJSONObject(it) }.filter { it.s("status") == "active" }
    Panel(t("House plants")) {
        Text(if (plants.isEmpty()) t("No house plants yet.") else t("Tap a plant for its care."), fontSize = 12.sp, color = Color.Gray)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            plants.take(MOST_TILES).forEach { p ->
                val due = if (p.optJSONObject("schedule")?.s("water_status") == "due") "💧 " else ""
                val name = p.s("nickname").ifEmpty { p.s("name").ifEmpty { p.s("custom_name") } }
                Tile(p.s("icon").ifEmpty { "🪴" }, due + name, p.s("room").ifEmpty { p.s("code") }) { m.open(Page.Plant(p.getString("id"))) }
            }
            if (plants.size > MOST_TILES) Tile("🪴", "${plants.size}", t("See all")) { m.openTab(Tab.Plants) }
            Tile("📷", t("Identify"), t("a new plant")) { m.open(Page.Identify) }
        }
    }
}

@Composable
private fun TaskRow(m: AppModel, r: JSONObject) {
    var open by remember { mutableStateOf(false) }
    val target = taskPage(r)
    val icon = if (r.s("kind") == "note" && r.s("level") != "alert") "🔔" else when (r.s("level")) { "alert" -> "🔴"; "warn" -> "🟠"; else -> "🟢" }
    Panel {
        Row(Modifier.fillMaxWidth().clickable { if (target != null) m.open(target) else open = !open }, verticalAlignment = Alignment.CenterVertically) {
            Text(icon)
            Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f)) {
                Text(r.s("title"), maxLines = if (open || target != null) 6 else 2, overflow = TextOverflow.Ellipsis)
                if (r.s("detail").isNotEmpty()) Text("👉 " + r.s("detail"), fontSize = 13.sp, maxLines = 4, overflow = TextOverflow.Ellipsis)
                Text(whenDue(r.optInt("days_left")), fontSize = 12.sp, color = Color.Gray)
            }
            Text(if (target != null) "›" else if (open) "▴" else "▾", fontSize = 20.sp, color = Color.Gray)
        }
        if (r.s("kind") == "note" && r.s("note_id").isNotEmpty()) Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.padding(start = 26.dp)) {
            val n = JSONObject().put("id", r.s("note_id")).put("title", r.s("title")).put("due_time", r.s("time"))
            FilledTonalButton({ m.noteDone(n) }) { Text("✔ " + t("Done"), maxLines = 1) }
            TextButton({ m.snoozeNote(n, java.time.LocalDate.now().plusDays(1).toString(), r.s("time")) }) { Text("⏰ " + t("Tomorrow"), maxLines = 1) }
        }
    }
}

@Composable
internal fun Stat(label: String, value: String) = Column {
    Text(value, fontWeight = FontWeight.Bold)
    Text(label, fontSize = 12.sp, color = Color.Gray)
}

// ---------------------------------------------------------------- Animals

@Composable
fun AnimalsScreen(m: AppModel) {
    var q by rememberSaveable { mutableStateOf(m.query) }
    var eggsFor by remember { mutableStateOf<JSONObject?>(null) }
    val counts = m.dashboard?.optJSONObject("counts")
    val kinds = counts?.keys()?.asSequence()?.toList()?.sortedByDescending { counts.getJSONObject(it).optInt("total") }.orEmpty()
    val sel = m.species
    Row(Modifier.fillMaxSize()) {
        // The species rail: tap one to list it.
        LazyColumn(Modifier.width(78.dp).fillMaxHeight().background(Look.rail), contentPadding = PaddingValues(vertical = 6.dp)) {
            item { RailItem("🐾", t("All"), null, sel == null) { m.species = null } }
            items(kinds) { k -> RailItem(speciesIcon(k), t(speciesName(k)), counts!!.getJSONObject(k).optInt("total"), sel == k) { m.species = k } }
            item { RailItem("🐝", t("Bees"), m.apiary?.optJSONObject("apiary")?.optInt("kept"), sel == "bees") { m.species = "bees" } }
        }
        val needle = m.query.trim().lowercase()
        val animals = m.animals.list { getJSONObject(it) }.filter { sel == null || it.s("species_id") == sel }
        val batches = m.batches.list { getJSONObject(it) }.filter { m.past || it.s("status") == "active" }
            .filter { sel == null || it.s("species_id") == sel }
            .filter { needle.isEmpty() || it.s("tag").lowercase().contains(needle) || it.s("name").lowercase().contains(needle) }
        LazyColumn(Modifier.weight(1f).fillMaxHeight()) {
            if (sel == "bees") { beesList(m); return@LazyColumn }
            item {
                Row(Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    OutlinedTextField(q, { q = it }, label = { Text(t("Tag or name")) }, singleLine = true, modifier = Modifier.weight(1f),
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search), keyboardActions = KeyboardActions(onSearch = { m.search(q) }))
                    Spacer(Modifier.width(6.dp))
                    FilledTonalButton({ m.search(q) }, contentPadding = PaddingValues(horizontal = 14.dp)) { Text(t("Find")) }
                    Spacer(Modifier.width(4.dp))
                    ScanButton(m, compact = true)
                }
                Row(Modifier.padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    FilterChip(selected = !m.past, onClick = { m.showPast(false) }, label = { Text(t("On the farm")) })
                    FilterChip(selected = m.past, onClick = { m.showPast(true) }, label = { Text("🗂️ " + t("Past animals")) })
                }
                if (m.past) Text(t("Sold, died, given away or removed. Open one to see its full history: breeding, vaccinations, money and photos."),
                    fontSize = 12.sp, color = Color.Gray, modifier = Modifier.padding(horizontal = 12.dp))
                val title = if (sel == null) t(if (m.past) "All past animals" else "All animals") else "${speciesIcon(sel)} ${t(speciesName(sel))}"
                Text("$title · " + listOfNotNull(if (animals.isNotEmpty() || batches.isEmpty()) countOf(animals.size, "animal") else null, if (batches.isNotEmpty()) countOf(batches.size, "group") else null).joinToString(", "),
                    fontWeight = FontWeight.Bold, color = Look.ink, modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp))
            }
            if (m.animals != null && animals.isEmpty() && batches.isEmpty()) item {
                Empty(when {
                    m.query.isNotBlank() -> t("Nothing matches \"%s\".").format(m.query)
                    m.past -> t("No animals have left the farm yet.")
                    else -> t("Nothing here yet. Tap + to add an animal or a flock.")
                })
            }
            items(animals) { a ->
                Panel {
                    Row(Modifier.fillMaxWidth().clickable { m.openAnimal(a.getString("id")) }, verticalAlignment = Alignment.CenterVertically) {
                        ListPicture(m, "animal|" + a.s("id"), speciesIcon(a.s("species_id")))
                        Spacer(Modifier.width(10.dp))
                        Column(Modifier.weight(1f)) {
                            Text(listOf(a.s("tag"), a.s("nickname")).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold)
                            Text(listOf(a.s("breed"), t(a.s("sex")), t(a.s("status").replace('_', ' ')), a.s("location_code")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Color.Gray)
                        }
                        Text("›", fontSize = 22.sp, color = Color.Gray)
                    }
                }
            }
            if (batches.isNotEmpty()) item { Text(t("Flocks and batches"), fontWeight = FontWeight.Bold, color = Look.ink, modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp)) }
            items(batches) { b ->
                Panel {
                    Row(Modifier.fillMaxWidth().clickable { m.open(Page.Batch(b.getString("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                        ListPicture(m, "batch|" + b.s("id"), speciesIcon(b.s("species_id")))
                        Spacer(Modifier.width(10.dp))
                        Column(Modifier.weight(1f)) {
                            Text("${b.s("tag")} · ${b.s("name")}".trimEnd(' ', '·'), fontWeight = FontWeight.Bold)
                            Text(if (b.s("status") != "active") t(b.s("status").replace('_', ' ')) + " · " + t("started %s").format(shortDay(b.s("start_date")))
                                else t("%d alive").format(b.optInt("live_count")) + " · " + t(b.s("stage").replace('_', ' ')), fontSize = 13.sp, color = Color.Gray)
                        }
                        if (!m.past && b.s("species_id") in setOf("chicken", "duck", "quail")) FilledTonalButton({ eggsFor = b }) { Text("🥚") }
                        Text(" ›", fontSize = 22.sp, color = Color.Gray)
                    }
                }
            }
        }
    }
    eggsFor?.let { b ->
        QtyDialog(t("Eggs collected today"), t("Number of eggs"), { eggsFor = null }) { qty ->
            m.logProduction("batch", b.getString("id"), "eggs", qty, b.s("tag"))
        }
    }
}

@Composable
private fun RailItem(icon: String, name: String, count: Int?, selected: Boolean, onClick: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier.fillMaxWidth().padding(horizontal = 6.dp, vertical = 3.dp)
            .background(if (selected) Look.soft else Color.Transparent, RoundedCornerShape(12.dp))
            .clickable(onClick = onClick).padding(vertical = 6.dp)) {
        Text(icon, fontSize = 26.sp)
        Text(name, fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal)
        if (count != null) Text(count.toString(), fontSize = 11.sp, color = Color.Gray)
    }
}

// ---------------------------------------------------------------- Plants

@Composable
fun PlantsScreen(m: AppModel) {
    val d = m.plants ?: return Empty("Loading…")
    val plants = d.optJSONArray("plants").list { getJSONObject(it) }.filter { it.s("status") == "active" }
    val props = d.optJSONArray("propagations").list { getJSONObject(it) }.filter { it.s("stage") != "closed" }
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Panel(t("House plants") + " (${plants.size})") {
                Text(t("Take a photo of any plant to find out what it is and how to care for it, then add it to your list."), fontSize = 13.sp, color = Color.Gray)
                Spacer(Modifier.height(6.dp))
                Button({ m.open(Page.Identify) }, modifier = Modifier.fillMaxWidth()) { Text("📷 " + t("Identify a plant from a photo")) }
                if (plants.isEmpty()) Text(t("No house plants yet."), color = Color.Gray)
            }
        }
        if (m.idList.isNotEmpty()) item {
            // Open the Identify page on that request, so results are always one tap away.
            RecentIdsLink(m)
        }
        items(plants) { p ->
            val s = p.optJSONObject("schedule")
            val status = s?.s("water_status").orEmpty()
            val name = p.s("nickname").ifEmpty { p.s("name") }
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.open(Page.Plant(p.getString("id"))) }, verticalAlignment = Alignment.CenterVertically) {
                    Text(p.s("icon").ifEmpty { "🪴" }, fontSize = 30.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(name, fontWeight = FontWeight.Bold)
                        Text(listOf(p.s("code"), p.s("room")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Color.Gray)
                        Text(waterStatus(s), fontSize = 13.sp)
                        if (s?.s("feed_status") == "due") Text("🧪 " + t("Feed due"), fontSize = 13.sp)
                        if (s?.s("light_match") == "too_dark") Text("🌥️ " + t("Wants more light"), fontSize = 13.sp)
                    }
                    val thirsty = status == "due" || status == "unknown"
                    if (thirsty) Button({ m.water(p.getString("id"), name) }) { Text("💧") }
                    else FilledTonalButton({ m.water(p.getString("id"), name) }) { Text("💧") }
                    Text(" ›", fontSize = 22.sp, color = Color.Gray)
                }
            }
        }
        if (props.isNotEmpty()) item {
            Panel(t("Propagation batches")) {
                props.forEach { pr ->
                    Text("${pr.s("code")} · ${pr.s("name")}: " + t("%d of %d rooted, %d ready to sell").format(pr.optInt("rooted"), pr.optInt("started"), pr.optInt("sellable")))
                }
            }
        }
    }
}

/** A house plant's watering line. */
fun waterStatus(s: JSONObject?): String = when (s?.s("water_status").orEmpty()) {
    "due" -> "💧 " + t("Check the water today")
    "unknown" -> t("Log a watering to start its schedule")
    "" -> t("No care guide")
    else -> t("Water around %s").format(shortDay(s!!.s("next_water")))
}

/** "27 Dec" from 2026-12-27. */
fun shortDay(iso: String): String = runCatching {
    java.time.LocalDate.parse(iso).format(java.time.format.DateTimeFormatter.ofPattern("d MMM"))
}.getOrDefault(iso)

@Composable
internal fun Field(label: String, value: String) {
    if (value.isBlank()) return
    Row(Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Text(label, color = Color.Gray, modifier = Modifier.width(150.dp))
        Text(value)
    }
}

@Composable
internal fun QtyDialog(title: String, label: String, dismiss: () -> Unit, save: (Double) -> Unit) {
    var text by remember { mutableStateOf("") }
    val qty = text.replace(',', '.').toDoubleOrNull()
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text(title) },
        text = {
            OutlinedTextField(text, { text = it }, label = { Text(label) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
        },
        confirmButton = { Button({ save(qty!!); dismiss() }, enabled = qty != null && qty > 0 && qty < 100_000) { Text(t("Save")) } },
        dismissButton = { TextButton(dismiss) { Text(t("Cancel")) } },
    )
}

// ---------------------------------------------------------------- Crops

/** The plot's watering line, and whether it needs doing today. */
fun waterLine(p: JSONObject): Pair<String, Boolean>? {
    val litres = "%,.0f".format(p.optDouble("water_l"))
    return when (p.s("water_status")) {
        "water_today" -> "💧 " + t("Water today, %s: about %s L").format(p.s("water_window"), litres) to true
        "rain_skip" -> "🌧️ " + t("Skip watering today: rain is expected") to false
        "watered" -> "✅ " + t("Watered today") to false
        "" -> null
        else -> if (p.s("next_water").isNotEmpty()) "💧 " + t("Next watering %s, about %s L").format(shortDay(p.s("next_water")), litres) to false
            else p.s("water_headline").ifEmpty { null }?.let { it to false }
    }
}

@Composable
fun CropsScreen(m: AppModel) {
    val plots = m.plots.list { getJSONObject(it) }
    if (m.plots == null) return Empty("Loading…")
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Row(Modifier.padding(horizontal = 12.dp, vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                listOf("plots" to "🌱 Plots", "compost" to "🪱 Compost", "fodder" to "🌾 Fodder").forEach { (k, l) ->
                    FilterChip(selected = m.cropsView == k, onClick = { m.cropsView = k }, label = { Text(t(l)) })
                }
            }
        }
        if (m.cropsView != "plots") { storesList(m, m.cropsView); return@LazyColumn }
        item { Panel(t("Crop plots") + " (${plots.size})") { if (plots.isEmpty()) { Text(t("No plots yet. Set how much land you have, then add a plot for each crop."), color = Color.Gray); CropSetupButtons(m) } else Text(t("Tap a plot for its watering, fertilizer and work log."), fontSize = 12.sp, color = Color.Gray) } }
        items(plots) { p ->
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.open(Page.Plot(p.getString("id"))) }) {
                    Text(p.s("icon").ifEmpty { "🌱" }, fontSize = 30.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text("${p.s("code")} · ${p.s("name").ifEmpty { p.s("crop_name") }}", fontWeight = FontWeight.Bold)
                        Text("${p.s("crop_name")} · ${"%,.0f".format(p.optDouble("area_m2"))} m² · ${p.s("status")}", fontSize = 13.sp, color = Color.Gray)
                        val stage = p.optJSONObject("stage")?.s("name").orEmpty()
                        if (p.optInt("day_of_crop") > 0) Text(t("Day %d").format(p.optInt("day_of_crop")) + if (stage.isNotEmpty()) " · $stage" else "", fontSize = 13.sp)
                        p.optJSONObject("harvest")?.let { hv -> harvestLine(hv)?.let { Text("🧺 $it", fontSize = 13.sp) } }
                        waterLine(p)?.let { (text, strong) -> Text(text, fontSize = 13.sp, fontWeight = if (strong) FontWeight.Bold else FontWeight.Normal, color = if (strong) Color(0xFF1F5F9E) else Color.Unspecified) }
                        if (p.optInt("due_doses") > 0) Text("🧪 " + t("Fertilizer doses due: %d").format(p.optInt("due_doses")), fontSize = 13.sp)
                        if (p.s("water_status") == "water_today") {
                            Spacer(Modifier.height(6.dp))
                            Button({ m.plotWatered(p.getString("id"), p.s("code")) }) { Text("💧 " + t("Watered")) }
                        }
                    }
                    Text("›", fontSize = 22.sp, color = Color.Gray)
                }
            }
        }
    }
}


/** The profile picture beside a row in a list, or the species icon when there is no photo yet. */
@Composable
fun ListPicture(m: AppModel, key: String, icon: String) {
    val id = m.latestPhotos[key]
    if (id != null) PhotoImage(m, id, Modifier.size(44.dp).clip(CircleShape))
    else Box(Modifier.size(44.dp), contentAlignment = Alignment.Center) { Text(icon, fontSize = 28.sp) }
}


/** Recent identifications on the Plants tab; a tap opens the result. */
@Composable
fun RecentIdsLink(m: AppModel) {
    Panel("🕘 " + t("Recent identifications")) {
        if (m.idList.any { it.optString("status") != "pending" })
            TextButton({ m.clearIds(null) }) { Text("🧹 " + t("Clear finished")) }
        m.idList.take(3).forEach { r ->
            val res = r.optJSONObject("result")
            val label = when (r.optString("status")) {
                "pending" -> "⏳ " + t("Identifying…")
                "failed" -> "⚠️ " + t("Couldn't identify")
                else -> "✅ " + (res?.optJSONArray("matches")?.optJSONObject(0)?.optString("common_name").orEmpty().ifEmpty { t("Done") })
            }
            Row(Modifier.fillMaxWidth().clickable { m.open(Page.Identify); m.showIdentify(r) }.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(label + " · " + shortDay(r.optString("created_at").take(10)), modifier = Modifier.weight(1f))
                Text("›", fontSize = 22.sp, color = Color.Gray)
            }
        }
    }
}
