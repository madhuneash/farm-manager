package app.farmmanager

import androidx.compose.foundation.horizontalScroll
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.runtime.snapshotFlow
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.border
import androidx.compose.material3.Icon
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.ExpandLess
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ArrowDropDown
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.Icons
import kotlinx.coroutines.delay
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.key
import androidx.compose.runtime.SideEffect
import androidx.compose.material3.Snackbar
import androidx.compose.material3.IconButton
import androidx.compose.material3.TopAppBarScrollBehavior
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.MediumTopAppBar
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.togetherWith
import androidx.compose.animation.AnimatedContent
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.ReadOnlyComposable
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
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

internal val Leaf: Color @Composable @ReadOnlyComposable get() = Look.primary
internal val CardBg: Color @Composable @ReadOnlyComposable get() = Look.card

// ---------------------------------------------------------------- scene

/** Sky, a bobbing sun, drifting clouds and rolling hills, like the web app's background. */
@Composable
fun FarmScene() {
    if (!Look.scene) { // navy and silver is a plain page; the photo look shows the farm's own animals, when there are any
        if (Look.pro && Slides.list.isNotEmpty()) SlideShow() else Box(Modifier.fillMaxSize().background(Look.page))
        return
    }
    val t = rememberInfiniteTransition(label = "scene")
    val drift by t.animateFloat(0f, 1f, infiniteRepeatable(tween(60_000, easing = LinearEasing)), label = "clouds")
    val bob by t.animateFloat(0f, 1f, infiniteRepeatable(tween(4_000), RepeatMode.Reverse), label = "sun")
    val sway by t.animateFloat(-1f, 1f, infiniteRepeatable(tween(3_000), RepeatMode.Reverse), label = "grass")
    val night = SchemeIsDark
    Canvas(Modifier.fillMaxSize()) {
        val w = size.width
        val h = size.height
        if (night) {
            drawRect(Brush.verticalGradient(listOf(Color(0xFF0B1426), Color(0xFF14233A), Color(0xFF1B2A22))))
            for (i in 0 until 28) { // fixed stars that twinkle with the sun's beat
                val sx = ((i * 37) % 100) / 100f * w
                val sy = ((i * 53) % 45) / 100f * h
                drawCircle(Color.White.copy(alpha = 0.35f + 0.4f * (if (i % 2 == 0) bob else 1f - bob)), 1.6f + (i % 3), Offset(sx, sy))
            }
            drawCircle(Color(0xFFE8EEF7), radius = w * 0.07f, center = Offset(w * 0.8f, h * 0.12f + bob * 8f))
            drawCircle(Color(0x22E8EEF7), radius = w * 0.13f, center = Offset(w * 0.8f, h * 0.12f + bob * 8f))
        } else {
            drawRect(Brush.verticalGradient(listOf(Color(0xFF9FD3F5), Color(0xFFDDF0FB), Color(0xFFEAF4DF))))
            drawCircle(Color(0xFFFFD54F), radius = w * 0.09f, center = Offset(w * 0.8f, h * 0.12f + bob * 12f))
            drawCircle(Color(0x33FFD54F), radius = w * 0.15f, center = Offset(w * 0.8f, h * 0.12f + bob * 12f))
        }
        for (i in 0..2) {
            val x = ((drift + i / 3f) % 1f) * (w + 300f) - 150f
            val y = h * (0.08f + i * 0.07f)
            for ((dx, r) in listOf(0f to 34f, 40f to 44f, 85f to 30f)) drawCircle(if (night) Color(0x2EFFFFFF) else Color(0xE6FFFFFF), r, Offset(x + dx, y))
        }
        val far = Path().apply {
            moveTo(0f, h * 0.72f)
            cubicTo(w * 0.3f, h * 0.62f, w * 0.6f, h * 0.7f, w, h * 0.64f)
            lineTo(w, h); lineTo(0f, h); close()
        }
        drawPath(far, if (night) Color(0xFF203A26) else Color(0xFF9CCB6E))
        val near = Path().apply {
            moveTo(0f, h * 0.82f)
            cubicTo(w * 0.35f, h * 0.74f + sway * 4f, w * 0.7f, h * 0.86f, w, h * 0.78f)
            lineTo(w, h); lineTo(0f, h); close()
        }
        drawPath(near, if (night) Color(0xFF17301C) else Color(0xFF6DB24A))
    }
}

// ---------------------------------------------------------------- main frame

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MainScreen(m: AppModel) {
    val snack = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val bar = TopAppBarDefaults.exitUntilCollapsedScrollBehavior()
    SideEffect { Ui.snack = snack; Ui.scope = scope }
    // Back first ends a selection, then closes the newest page, then returns to Today, before it leaves the app.
    BackHandler(enabled = Ui.selecting) { Ui.clearSelection() }
    BackHandler(enabled = !Ui.selecting && m.page != null) { m.back() }
    BackHandler(enabled = !Ui.selecting && m.page == null && m.tab != Tab.Today) { m.openTab(Tab.Today) }
    LaunchedEffect(m.page, m.tab, m.species, m.cropsView, m.feedView) { Ui.clearSelection() }
    // A new screen starts with the large title showing, wherever the last one was scrolled to.
    LaunchedEffect(pageKey(m)) { bar.state.heightOffset = 0f; bar.state.contentOffset = 0f }
    // What was said stays in the bell, already read; problems stay there unread.
    LaunchedEffect(m.message) { m.message?.let { Notices.post("✅", it, read = true); snack.showSnackbar(it); m.message = null } }
    // The pairing form shows its own errors.
    LaunchedEffect(m.error, m.page) { if (m.page !is Page.Settings) m.error?.let { Notices.post("⚠️", it); snack.showSnackbar(it); m.error = null } }
    LaunchedEffect(m.farm?.id) { Notices.clear() }
    LaunchedEffect(m.dashboard) { m.dashboard?.let { Notices.syncUrgent(urgentTasks(it)) } }
    var bell by remember { mutableStateOf(false) }
    val short = isShort()
    Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface)) {
        FarmScene()
        Scaffold(
            // Sideways there is no collapsing title, and its scroll connection would swallow every swipe.
            modifier = if (short) Modifier else Modifier.nestedScroll(bar.nestedScrollConnection),
            containerColor = Color.Transparent,
            contentColor = MaterialTheme.colorScheme.onSurface,
            snackbarHost = {
                SnackbarHost(snack) { data ->
                    Snackbar(data, shape = MaterialTheme.shapes.medium, containerColor = Palette.Platinum, contentColor = Palette.OnPlatinum, actionColor = Palette.OnPlatinum)
                }
            },
            topBar = { TopBar(m, bar, short) { bell = true } },
            floatingActionButton = {
                val show = quickContext(m) != null && !Ui.selecting && Ui.openRow == null && // out of the way of a swiped row's button,
                    !(m.tab == Tab.Shop && m.page == null && m.shop.data != null && m.shop.view == "products" && m.shop.listings.isEmpty()) // and of an empty shop's own one
                AnimatedVisibility(show, enter = scaleIn(spring(Spring.DampingRatioMediumBouncy)) + fadeIn(), exit = scaleOut() + fadeOut()) {
                    PopButton({ haptic(HapticFeedbackType.ContextClick); Ui.quickAdd = true }, shape = MaterialTheme.shapes.large) {
                        Icon(Icons.Rounded.Add, t("Add"))
                        AnimatedVisibility(!short && !isCramped() && bar.state.collapsedFraction < 0.5f) {
                            Row { Spacer(Modifier.width(8.dp)); Text(t("Add").uppercase(), letterSpacing = 1.5.sp, maxLines = 1, softWrap = false) }
                        }
                    }
                }
            },
            bottomBar = { if (!short) BottomTabs(m) },
        ) { pad ->
            Row(Modifier.padding(pad).fillMaxSize()) {
                if (short) SideTabs(m)
                PullToRefreshBox(isRefreshing = m.busy, onRefresh = { m.refresh(); m.syncNow(quiet = true) }, modifier = Modifier.weight(1f).fillMaxHeight()) {
                    PageWidth {
                        // Each new page glides in; the old one is gone at once, so no screen draws with another page's data.
                        val page = m.page
                        if (page == null) TabPages(m) else key(page.toString()) {
                            Box(Modifier.fillMaxSize().enterMotion().testTag("page")) {
                                when (page) {
                                    is Page.Settings -> SettingsScreen(m)
                                    is Page.ShopOrder -> ShopOrderScreen(m)
                                    is Page.Identify -> IdentifyScreen(m)
                                    is Page.Reminders -> RemindersScreen(m, page.first)
                                    is Page.Feed -> FeedScreen(m)
                                    is Page.Animal -> AnimalDetail(m)
                                    is Page.Batch -> BatchDetail(m)
                                    is Page.Plant -> PlantDetail(m)
                                    is Page.Plot -> PlotDetail(m)
                                    is Page.Hive -> HiveDetail(m)
                                    is Page.Store -> StoreDetail(m)
                                    is Page.Place -> PlaceDetail(m)
                                    is Page.Places -> PlacesScreen(m, page)
                                    is Page.Planner -> PlannerScreen(m)
                                    is Page.Breeding -> BreedingScreen(m)
                                    is Page.Improve -> ImproveScreen(m, page)
                                    is Page.FeedItem -> FeedItemDetail(m, page.id)
                                    is Page.Vaccines -> VaccinesScreen(m, page)
                                    is Page.PastTrees -> PastTreesScreen(m, page)
                                    is Page.Help -> HelpScreen(m, page)
                                    is Page.Ask -> AskScreen(m)
                                    is Page.Alerts -> key(page) { AlertsScreen(m, page.part, page.first) }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    if (bell) NoticeSheet(m) { bell = false }
    LaunchedEffect(m.page) { Ui.sheet = null } // a form belongs to its page
    Ui.sheet?.let { form -> form { Ui.sheet = null } }
    if (Ui.quickAdd) quickContext(m)?.let { c -> QuickAdd(m, c) { Ui.quickAdd = false } } ?: run { Ui.quickAdd = false }
}

/** The tabs side by side: swipe between them, or tap one below. The model's tab and the pager follow each other. */
@Composable
private fun TabPages(m: AppModel) {
    val pager = rememberPagerState(m.tab.ordinal) { Tab.entries.size }
    LaunchedEffect(m.tab) { if (pager.currentPage != m.tab.ordinal) pager.animateScrollToPage(m.tab.ordinal) }
    LaunchedEffect(pager) {
        snapshotFlow { pager.isScrollInProgress to pager.settledPage }.collect { (moving, at) ->
            if (!moving && at != m.tab.ordinal && at == pager.currentPage) m.openTab(Tab.entries[at])
        }
    }
    HorizontalPager(pager, Modifier.fillMaxSize(), key = { Tab.entries[it].name }) { i ->
        when (Tab.entries[i]) {
            Tab.Today -> TodayScreen(m)
            Tab.Animals -> AnimalsScreen(m)
            Tab.Feed -> FeedTabScreen(m)
            Tab.Crops -> CropsScreen(m)
            Tab.Planning -> PlanningScreen(m)
            Tab.Shop -> ShopScreen(m)
        }
    }
}

/** Which screen is showing, as a key: a new key replays the enter motion. */
private fun pageKey(m: AppModel): String = m.page?.toString() ?: ("tab:" + m.tab.name)

/** A short rise-and-fade the first time a screen is drawn. */
@Composable
internal fun Modifier.enterMotion(): Modifier {
    val p = remember { Animatable(if (Look.scene) 0f else 0.6f) }
    LaunchedEffect(Unit) { p.animateTo(1f, spring(dampingRatio = Spring.DampingRatioNoBouncy, stiffness = Spring.StiffnessMediumLow)) }
    return graphicsLayer { alpha = p.value; translationY = (1f - p.value) * 24.dp.toPx() }
}

/** What the + offers here: entries for this tab, this species, or this animal or batch. Null where it has nothing to add. */
fun quickContext(m: AppModel): QuickContext? = when (val p = m.page) {
    null -> when (m.tab) {
        Tab.Crops -> when (m.cropsView) { "plots" -> QuickContext(crops = true); "plants" -> QuickContext(plants = true); else -> QuickContext(storeGroup = m.cropsView) }
        Tab.Planning -> QuickContext(planning = true)
        Tab.Shop -> if (canSetUp(m) && m.shop.data != null && m.shop.view == "products") QuickContext(shop = true) else null
        Tab.Animals -> if (m.species == "bees") QuickContext(bees = true) else if (m.past) null else QuickContext(species = m.species)
        Tab.Today -> QuickContext()
        Tab.Feed -> if (m.feedView == "fodder") QuickContext(storeGroup = "fodder") else QuickContext(feed = true)
    }
    is Page.Reminders -> QuickContext(planning = true) // + opens the reminder form
    is Page.Animal -> m.detail?.optJSONObject("animal")?.takeIf { it.s("id") == p.id && it.s("status") !in gone }?.let {
        QuickContext(it.s("species_id"), "animal", p.id, listOf(it.s("nickname"), it.s("tag")).filter { s -> s.isNotEmpty() }.joinToString(" · "), female = it.s("sex") == "female", status = it.s("status"))
    }
    is Page.Batch -> m.detail?.optJSONObject("batch")?.takeIf { it.s("id") == p.id && it.s("status") == "active" }?.let {
        QuickContext(it.s("species_id"), "batch", p.id, batchLabel(it), status = it.s("stage"))
    }
    is Page.Place -> m.detail?.optJSONObject("place")?.takeIf { it.s("id") == p.id && canSetUp(m) }?.let {
        QuickContext(it.s("species_id").ifEmpty { null }, "location", p.id, placeLabel(it))
    }
    is Page.Store -> m.detail?.optJSONObject("store")?.takeIf { it.s("id") == p.id && it.s("stage") != "closed" }?.let {
        QuickContext(subjectType = "store", subjectId = p.id, label = it.s("code"), storeGroup = it.s("group"))
    }
    is Page.Hive -> m.detail?.optJSONObject("hive")?.takeIf { it.s("id") == p.id && it.optBoolean("kept") }?.let {
        QuickContext(subjectType = "hive", subjectId = p.id, label = it.s("code"), bees = true)
    }
    is Page.Plot -> m.detail?.optJSONObject("plot")?.takeIf { it.s("id") == p.id }?.let {
        QuickContext(subjectType = "plot", subjectId = p.id, label = plotLabel(it), crops = true, trees = treeCrops(it).isNotEmpty())
    }
    is Page.Plant -> m.detail?.optJSONObject("plant")?.takeIf { it.s("id") == p.id }?.let {
        QuickContext(subjectType = "houseplant", subjectId = p.id, label = it.s("nickname").ifEmpty { it.s("name").ifEmpty { it.s("custom_name") } }, plants = true)
    }
    else -> null
}

/**
 * What the ticker and the bell call for: the farmer's own tasks due today or overdue, then what can't wait on the
 * farm itself. Disease news, vaccines and schemes stay on the Alerts page: they would say the same every day.
 */
fun urgentTasks(d: JSONObject?): List<JSONObject> =
    ownTasks(d).filter { it.optInt("days_left") <= 0 } + inPart(d, AlertPart.Care).filter { it.s("level") == "alert" }

@OptIn(ExperimentalFoundationApi::class, ExperimentalMaterial3Api::class)
@Composable
private fun TopBar(m: AppModel, bar: TopAppBarScrollBehavior, short: Boolean, onBell: () -> Unit) {
    val haptic = rememberHaptic()
    val clear = MaterialTheme.colorScheme.surface.copy(alpha = if (Look.scene) 0.8f else 1f) // the scene's moon must not hide the bell
    val colors = TopAppBarDefaults.topAppBarColors(containerColor = clear, titleContentColor = Palette.Text, actionIconContentColor = Palette.Text,
        navigationIconContentColor = Palette.Text, scrolledContainerColor = MaterialTheme.colorScheme.surfaceContainer.copy(alpha = if (Look.scene) 0.96f else 1f))
    val back: @Composable () -> Unit = { if (m.page != null) IconButton({ m.back() }) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, t("Back")) } }
    Column {
        AnimatedContent(Ui.selecting, transitionSpec = { fadeIn(tween(180)) togetherWith fadeOut(tween(120)) }, label = "bar") { selecting ->
            if (selecting) {
                // The contextual action bar: how many are picked, and what can be done with all of them at once.
                val wordy = LocalConfiguration.current.screenWidthDp >= 400 * LocalDensity.current.fontScale
                TopAppBar(
                    navigationIcon = { IconButton({ Ui.clearSelection() }) { Icon(Icons.Rounded.Close, t("Stop selecting")) } },
                    title = { FitText(t("%d selected").format(Ui.selected.size), "${Ui.selected.size}", align = Alignment.CenterStart) },
                    actions = {
                        if (Ui.allIds.size > Ui.selected.size) TextButton({ haptic(HapticFeedbackType.SegmentTick); Ui.selectAll() }) { ButtonText(t("All")) }
                        Ui.bulk.forEach { a ->
                            TextButton({ haptic(HapticFeedbackType.Confirm); val ids = Ui.selected.toList(); Ui.clearSelection(); a.run(ids) },
                                contentPadding = PaddingValues(horizontal = if (wordy) 10.dp else 4.dp)) {
                                // The icon alone where the words would crowd out how many are picked.
                                if (wordy) ButtonText(a.icon + " " + a.label) else Text(a.icon, fontSize = 20.sp, maxLines = 1, modifier = Modifier.semantics { contentDescription = a.label })
                            }
                        }
                    },
                    colors = TopAppBarDefaults.topAppBarColors(containerColor = Palette.CardHigh, titleContentColor = Palette.Text, navigationIconContentColor = Palette.Text),
                )
            } else if (short) TopAppBar(title = { PageTitle(m) }, navigationIcon = back, actions = { TopChrome(m, onBell, false) }, colors = colors)
            else MediumTopAppBar(title = { PageTitle(m) }, navigationIcon = back, actions = { TopChrome(m, onBell, bar.state.collapsedFraction > 0.5f) }, colors = colors, scrollBehavior = bar)
        }
        Column(Modifier.padding(horizontal = 16.dp)) {
            OfflineBadge(m)
            val urgent = urgentTasks(m.dashboard).filter { concerns(m.page, it) }
            if (urgent.isNotEmpty() && !short) { // sideways there is no height to spare, and the bell has them too
                val text = urgent.joinToString("        ") { (if (it.s("level") == "alert") "🔴 " else "🟠 ") + said(it.s("title")) }
                Text(text, maxLines = 1, fontSize = 13.sp, color = MaterialTheme.colorScheme.onTertiaryContainer,
                    modifier = Modifier.fillMaxWidth().padding(bottom = 4.dp).clip(RoundedCornerShape(50))
                        .background(MaterialTheme.colorScheme.tertiaryContainer)
                        .clickable { m.openTab(Tab.Today) }.padding(horizontal = 14.dp, vertical = 6.dp)
                        .basicMarquee(iterations = Int.MAX_VALUE, velocity = 45.dp))
            }
        }
    }
}

/** The farm's name (tap it to switch farms), or the page's own name. */
@Composable
private fun PageTitle(m: AppModel) {
    val name = when (val p = m.page) {
        is Page.Settings -> t("Settings")
        is Page.Reminders -> t("Reminders")
        is Page.Feed -> t("Feed prices")
        is Page.Vaccines -> t("Vaccines") + (p.label.takeIf { p.subject != null && it.isNotEmpty() } ?: p.species?.let { t(speciesName(it)) })?.let { " · $it" }.orEmpty()
        is Page.PastTrees -> t("Past trees") + (if (p.label.isEmpty()) "" else " · " + p.label)
        is Page.Help -> t("Ask for help")
        is Page.Ask -> t("Ask your farm")
        is Page.Alerts -> t("Alerts")
        is Page.Place -> t("Sheds and ponds")
        is Page.Places -> p.species?.let { t("Housing") + " · " + t(speciesName(it)) } ?: t("Sheds and ponds")
        is Page.Planner -> t("Plan a farm")
        is Page.Breeding -> t("Plan breeding")
        is Page.ShopOrder -> "📦 " + (m.detail?.s("number")?.ifEmpty { null } ?: t("Website order"))
        is Page.Improve -> t(p.what.label) + (if (p.label.isEmpty()) "" else " · " + p.label)
        is Page.Identify -> t("Identify a plant")
        else -> null
    }
    if (name != null) return Text(name, maxLines = 1, overflow = TextOverflow.Ellipsis)
    var menu by remember { mutableStateOf(false) }
    Box {
        Row(Modifier.clip(RoundedCornerShape(12.dp)).clickable(enabled = m.farms.size > 1) { menu = true }, verticalAlignment = Alignment.CenterVertically) {
            Text(m.farm?.name ?: "Farm Manager", fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
            if (m.farms.size > 1) Icon(Icons.Rounded.ArrowDropDown, t("Switch farm"))
        }
        DropdownMenu(menu, { menu = false }, shape = RoundedCornerShape(16.dp)) {
            m.farms.forEach { f -> DropdownMenuItem(text = { Text(f.name) }, onClick = { menu = false; m.pickFarm(f) }) }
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

/** An amount in minor units (paise, pence) shown in the farm's currency, or dots while the privacy eye is shut. */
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
    // One card: the navy fill, a thin silver edge, and its name in small capitals.
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).card().padding(16.dp)) {
        title?.let { MicroHeader(it); Spacer(Modifier.height(8.dp)) }
        content()
    }
}

/** The name of a list below it, and what to say when that list is empty. */
@Composable
internal fun ListHead(title: String, empty: String? = null) = Column {
    SectionHead(title)
    if (empty != null) Panel { Text(empty, color = Muted) }
}

/** An empty list: a big icon, what it means, and (when given) the one thing to do next. */
@Composable
internal fun Empty(text: String, icon: String = "🌱", action: String? = null, onAction: (() -> Unit)? = null) =
    EmptyState(icon, text, action, onAction)

// ---------------------------------------------------------------- Today

/** Where a task leads when tapped, if it is about one record. */
fun taskPage(r: JSONObject): Page? {
    if (r.s("kind") == "feed_running_out") return Page.Feed
    if (r.s("kind") in setOf("order_due", "dues")) return Page.Improve(Improve.Orders)
    if (r.s("kind") == "weather") return Page.Improve(Improve.Weather)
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
        "location" -> Page.Place(id)
        else -> null
    }
}

@Composable
fun TodayScreen(m: AppModel) {
    val d = m.dashboard ?: return Loading()
    val currency = m.farm?.currency ?: "INR"
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            val counts = d.optJSONObject("counts")
            Panel(t("Animals")) {
                val keys = counts?.keys()?.asSequence()?.toList()?.sorted().orEmpty()
                val hivesKept = m.apiary?.optJSONObject("apiary")?.optInt("kept") ?: 0
                if (keys.isEmpty() && hivesKept == 0) {
                    Text(t("No animals yet. Starting a new farm? Say how much land you have, and the app plans the sheds, the animals and their feed."), color = Muted, modifier = Modifier.padding(bottom = 8.dp))
                    PopButton({ m.newPlan(); m.open(Page.Planner()) }) { ButtonText("📐 " + t("Plan a new farm")) }
                }
                else Text(t("Tap an animal to see its list."), fontSize = 12.sp, color = Muted)
                TileRow {
                    keys.forEach { k ->
                        val c = counts!!.getJSONObject(k)
                        Tile(speciesIcon(k), c.optInt("total").toString(), t(speciesName(k))) { m.openSpecies(k) }
                    }
                    if (hivesKept > 0) {
                        // Bees are counted in hives, not heads: the tile opens the Bees list.
                        Tile("🐝", hivesKept.toString(), t("Hives")) { m.openSpecies("bees") }
                    }
                }
            }
        }
        item { CropTiles(m) }
        item { PlantTiles(m) }
        item { SayPanel(m) }
        item { TasksPanel(m) }
        item { AlertsPanel(m) }
        item { Panel(t("How your farm is doing")) { allowed(m, Improve.Weekly, Improve.Warnings, Improve.Weather).forEach { ImproveRow(m, it) } } }
        item {
            Panel(t("Quick actions")) {
                ButtonRow {
                    GhostButton({ m.open(Page.Ask) }) { ButtonText("💬 " + t("Ask your farm")) }
                    GhostButton({ m.openSpecies(null) }) { ButtonText("🔎 " + t("Find an animal")) }
                    ScanButton(m, "🏷️ " + t("Scan a tag"))
                    GhostButton({ m.open(Page.Identify) }) { ButtonText("📷 " + t("Identify a plant")) }
                    GhostButton({ m.open(Page.Help("", "", "")) }) { ButtonText("🩺 " + t("Ask for help")) }
                }
            }
        }
        item { AllPagesPanel(m) }
        d.optJSONObject("money")?.optJSONObject("totals")?.let { tot ->
            item {
                Panel(t("Money, last 12 months")) {
                    val profit = tot.optLong("profit")
                    LedgerLine(t("Income"), "+" + money(tot.optLong("income"), currency), Good)
                    LedgerLine(t("Running costs"), "−" + money(tot.optLong("running"), currency), Bad)
                    LedgerLine(t("Profit"), money(profit, currency), if (profit < 0) Bad else Palette.Text)
                }
            }
        }
        if (canSetUp(m)) item { Panel(t("Money and people")) { allowed(m, Improve.Earners, Improve.Prices, Improve.Orders, Improve.Workers).forEach { ImproveRow(m, it) } } }
    }
}

/** A square tile on Today: an icon, a bold line and a small one. */
@Composable
private fun Tile(icon: String, big: String, small: String, onClick: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier.width(textColumn(84.dp)).clip(RoundedCornerShape(16.dp)).background(Palette.CardHigh).border(1.dp, Palette.Edge, RoundedCornerShape(16.dp))
            .clickable(onClick = onClick).padding(vertical = 10.dp, horizontal = 4.dp)) {
        Text(icon, fontSize = 28.sp)
        Text(big, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(small, style = MaterialTheme.typography.bodySmall, color = Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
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
            Text(t("No plots yet. Set how much land you have, then add a plot for each crop."), fontSize = 13.sp, color = Muted)
            AddHere(m, Quick.NewPlot, "Add a plot")
            return@Panel
        }
        Text(t("Tap a plot for its watering, fertilizer and work log."), fontSize = 12.sp, color = Muted)
        TileRow {
            plots.take(MOST_TILES).forEach { p ->
                val water = if (p.s("water_status") == "water_today") "💧 " else ""
                Tile(p.s("icon").ifEmpty { "🌱" }, water + plotCall(p), if (plotOwn(p).isEmpty()) p.s("code") else t(p.s("crop_name")).ifEmpty { p.s("code") }) { m.open(Page.Plot(p.getString("id"))) }
            }
            if (plots.size > MOST_TILES) Tile("🗺️", "${plots.size}", t("See all")) { m.openCrops("plots") }
            if (compost > 0) Tile("🪱", "$compost", t("Compost")) { m.openCrops("compost") }
            if (fodder > 0) Tile("🌾", "$fodder", t("Fodder")) { m.openFeed("fodder") }
        }
    }
}

/** Today's house plants, each one tap from its care page. Identifying one is under Quick actions. */
@Composable
private fun PlantTiles(m: AppModel) {
    val plants = m.plants?.optJSONArray("plants").list { getJSONObject(it) }.filter { it.s("status") == "active" }
    Panel(t("House plants")) {
        Text(if (plants.isEmpty()) t("No house plants yet.") else t("Tap a plant for its care."), fontSize = 12.sp, color = Muted)
        TileRow {
            plants.take(MOST_TILES).forEach { p ->
                val due = if (p.optJSONObject("schedule")?.s("water_status") == "due") "💧 " else ""
                val name = p.s("nickname").ifEmpty { p.s("name").ifEmpty { p.s("custom_name") } }
                Tile(p.s("icon").ifEmpty { "🪴" }, due + name, p.s("room").ifEmpty { p.s("code") }) { m.open(Page.Plant(p.getString("id"))) }
            }
            if (plants.size > MOST_TILES) Tile("🪴", "${plants.size}", t("See all")) { m.openCrops("plants") }
        }
    }
}

@Composable
internal fun Stat(label: String, value: String) = Column {
    Text(value, style = MaterialTheme.typography.titleMedium, maxLines = 1)
    Text(label, style = MaterialTheme.typography.bodySmall, color = Muted)
}

// ---------------------------------------------------------------- Animals

@Composable
fun AnimalsScreen(m: AppModel) {
    var q by rememberSaveable(m.searchEpoch) { mutableStateOf(m.query) }
    var eggsFor by remember { mutableStateOf<JSONObject?>(null) }
    var removing by remember { mutableStateOf<List<Gone>>(emptyList()) }
    val ctx = LocalContext.current
    val counts = m.dashboard?.optJSONObject("counts")
    val kinds = counts?.keys()?.asSequence()?.toList()?.sortedByDescending { counts.getJSONObject(it).optInt("total") }.orEmpty()
    val sel = m.species
    // The species down the side, or along the top where names would have no room beside them.
    val rail = LocalConfiguration.current.screenWidthDp / LocalDensity.current.fontScale >= 340
    val bees = m.apiary?.optJSONObject("apiary")?.optInt("kept")
    Row(Modifier.fillMaxSize()) {
        if (rail) LazyColumn(Modifier.width(textColumn(78.dp)).fillMaxHeight().background(Look.rail), contentPadding = PaddingValues(vertical = 6.dp)) {
            item { RailItem("🐾", t("All"), null, sel == null) { m.species = null } }
            items(kinds) { k -> RailItem(speciesIcon(k), t(speciesName(k)), counts!!.getJSONObject(k).optInt("total"), sel == k) { m.species = k } }
            item { RailItem("🐝", t("Bees"), bees, sel == "bees") { m.species = "bees" } }
        }
        val needle = m.query.trim().lowercase()
        val animals = m.animals.list { getJSONObject(it) }.filter { sel == null || it.s("species_id") == sel }.filter { it.s("id") !in Ui.hidden }
        val batches = m.batches.list { getJSONObject(it) }.filter { m.past || it.s("status") == "active" }
            .filter { sel == null || it.s("species_id") == sel }
            .filter { needle.isEmpty() || it.s("tag").lowercase().contains(needle) || it.s("name").lowercase().contains(needle) }
            .filter { it.s("id") !in Ui.hidden }
        val canRemove = !m.past && m.farm?.role != "worker"
        val allIds = animals.map { "animal|" + it.s("id") } + batches.map { "batch|" + it.s("id") }
        fun labelOf(key: String): String {
            val (type, id) = key.split("|", limit = 2)
            val o = (if (type == "animal") animals else batches).firstOrNull { it.s("id") == id } ?: return id
            return listOf(o.s("nickname"), o.s("name"), o.s("tag")).filter { it.isNotEmpty() }.joinToString(" · ")
        }
        val bulk = listOfNotNull(
            BulkAction("↗", t("Share")) { keys -> shareText(ctx, m.farm?.name ?: "Farm", keys.map { labelOf(it) }) },
            if (canRemove) BulkAction("🗂️", t("Remove")) { keys -> removing = keys.map { k -> k.split("|", limit = 2).let { Gone(it[0], it[1], labelOf(k)) } } } else null,
        )
        LazyColumn(Modifier.weight(1f).fillMaxHeight()) {
            if (!rail) item {
                Row(Modifier.fillMaxWidth().testTag("species").horizontalScroll(rememberScrollState()).padding(horizontal = 10.dp)) {
                    val one = Modifier.width(textColumn(78.dp))
                    RailItem("🐾", t("All"), null, sel == null, one) { m.species = null }
                    kinds.forEach { k -> RailItem(speciesIcon(k), t(speciesName(k)), counts!!.getJSONObject(k).optInt("total"), sel == k, one) { m.species = k } }
                    RailItem("🐝", t("Bees"), bees, sel == "bees", one) { m.species = "bees" }
                }
            }
            if (sel == "bees") { beesList(m); return@LazyColumn }
            item {
                Row(Modifier.padding(horizontal = 16.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    // A pill search bar that searches as you type (after a short pause).
                    LaunchedEffect(q) { if (q.trim() != m.query.trim()) { delay(350); m.search(q) } }
                    InputField(q, { q = it }, placeholder = { Text(t("Tag or name"), maxLines = 1, overflow = TextOverflow.Ellipsis) }, singleLine = true, modifier = Modifier.weight(1f),
                        leadingIcon = { Icon(Icons.Rounded.Search, null, tint = Muted) }, shape = CircleShape,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search), keyboardActions = KeyboardActions(onSearch = { m.search(q) }))
                    Spacer(Modifier.width(6.dp))
                    ScanButton(m, compact = true)
                }
                ChipRow(Modifier.padding(horizontal = 16.dp)) {
                    PickChip(selected = !m.past, onClick = { m.showPast(false) }, label = { ChipText(t("On the farm")) })
                    PickChip(selected = m.past, onClick = { m.showPast(true) }, label = { ChipText("🗂️ " + t("Past animals")) })
                }
                if (!m.past) ButtonRow(Modifier.padding(horizontal = 16.dp).padding(bottom = 4.dp)) {
                    GhostButton({ m.open(if (sel == null) Page.Help("", "", "") else Page.Help("species", sel, t(speciesName(sel)))) }, Modifier.fillMaxWidth()) { ButtonText("🩺 " + t("Ask for help")) }
                    GhostButton({ m.open(Page.Places(sel)) }, Modifier.fillMaxWidth()) { ButtonText("🏠 " + t(if (sel == null) "Sheds and ponds" else if (isFish(sel)) "Ponds" else "Sheds")) }
                }
                if (!m.past && kinds.isNotEmpty()) DoBetter(m, sel)
                if (m.past) Text(t("Sold, died, given away or removed. Open one to see its full history: breeding, vaccinations, money and photos."),
                    fontSize = 12.sp, color = Muted, modifier = Modifier.padding(horizontal = 16.dp))
                val title = if (sel == null) t(if (m.past) "All past animals" else "All animals") else "${speciesIcon(sel)} ${t(speciesName(sel))}"
                SectionHead("$title · " + listOfNotNull(if (animals.isNotEmpty() || batches.isEmpty()) countOf(animals.size, "animal") else null, if (batches.isNotEmpty()) countOf(batches.size, "group") else null).joinToString(", "))
            }
            if (m.animals != null && animals.isEmpty() && batches.isEmpty()) item {
                when {
                    m.query.isNotBlank() -> Empty(t("Nothing matches \"%s\".").format(m.query), "🔍")
                    m.past -> Empty(t("No animals have left the farm yet."), "🗂️")
                    else -> Empty(t("No animals here yet."), sel?.let { speciesIcon(it) } ?: "🐄")
                }
            }
            items(animals, key = { "a" + it.s("id") }) { a ->
                val key = "animal|" + a.s("id")
                val label = listOf(a.s("nickname"), a.s("tag")).filter { it.isNotEmpty() }.joinToString(" · ")
                SwipeRow(key, null, if (canRemove && !Ui.selecting) SwipeAction("🗂️", t("Remove"), Warn) { removing = listOf(Gone("animal", a.s("id"), label)) } else null) {
                    ListCard("animals", key, allIds, bulk, { m.openAnimal(a.getString("id")) }) {
                        ListPicture(m, "animal|" + a.s("id"), speciesIcon(a.s("species_id")))
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            RowName(a.s("tag"), a.s("nickname"))
                            Text(listOf(a.s("breed"), sexWord(a.s("species_id"), a.s("sex")), t(a.s("status").replace('_', ' ')), a.s("location_code")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
                            if (!m.past) SoldWaiting(m, "animal", a.s("id"), inList = true)
                        }
                        Chevron()
                    }
                }
            }
            if (batches.isNotEmpty()) item { SectionHead(t("Flocks and batches")) }
            items(batches, key = { "b" + it.s("id") }) { b ->
                val key = "batch|" + b.s("id")
                val label = batchLabel(b)
                SwipeRow(key, null, if (canRemove && !Ui.selecting) SwipeAction("🗂️", t("Remove"), Warn) { removing = listOf(Gone("batch", b.s("id"), label)) } else null) {
                    ListCard("animals", key, allIds, bulk, { m.open(Page.Batch(b.getString("id"))) }) {
                        ListPicture(m, "batch|" + b.s("id"), speciesIcon(b.s("species_id")))
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            RowName(b.s("tag"), b.s("name"))
                            Text(if (b.s("status") != "active") t(b.s("status").replace('_', ' ')) + " · " + t("started %s").format(shortDay(b.s("start_date")))
                                else t("%d alive").format(b.optInt("live_count")) + " · " + t(b.s("stage").replace('_', ' ')), fontSize = 13.sp, color = Muted)
                            if (b.s("status") == "active") SoldWaiting(m, "batch", b.s("id"), inList = true)
                        }
                        if (!m.past && b.s("species_id") in setOf("chicken", "duck", "quail")) FilledTonalIconButton({ eggsFor = b }) { Text("🥚", fontSize = 18.sp) }
                        Chevron()
                    }
                }
            }
        }
    }
    eggsFor?.let { b ->
        QtyDialog(t("Eggs collected today"), t("Number of eggs"), "eggs", { eggsFor = null }) { qty ->
            m.logProduction("batch", b.getString("id"), "eggs", qty, callName(b))
        }
    }
    if (removing.isNotEmpty()) RemoveSheet(m, removing) { removing = emptyList() }
}

@Composable
private fun RailItem(icon: String, name: String, count: Int?, selected: Boolean, modifier: Modifier = Modifier.fillMaxWidth(), onClick: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally,
        modifier = modifier.padding(horizontal = 6.dp, vertical = 3.dp)
            .clip(RoundedCornerShape(12.dp)).background(if (selected) Palette.CardHigh else Color.Transparent)
            .then(if (selected) Modifier.border(1.dp, Palette.EdgeBright, RoundedCornerShape(12.dp)) else Modifier)
            .selectable(selected, role = Role.Tab, onClick = onClick).padding(vertical = 6.dp)) {
        Text(icon, fontSize = 26.sp)
        FitText(name, style = MaterialTheme.typography.labelMedium.copy(fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium))
        if (count != null) Text(count.toString(), style = MaterialTheme.typography.bodySmall, color = Muted)
    }
}

/** What the farmer calls it, with its number under it. */
@Composable
private fun RowName(tag: String, name: String) {
    Text(name.ifEmpty { tag }, style = MaterialTheme.typography.titleMedium)
    if (name.isNotEmpty()) FitText(tag, style = MaterialTheme.typography.bodySmall, color = Muted, align = Alignment.CenterStart)
}

/** An animal or batch about to leave the lists. */
data class Gone(val type: String, val id: String, val label: String)

/**
 * Asks why the animals or batches are leaving, then hides them with Undo. They move to Past animals once Undo
 * has passed; nothing is deleted.
 */
@Composable
private fun RemoveSheet(m: AppModel, items: List<Gone>, close: () -> Unit) {
    val reasons = listOf("Entered by mistake", "Lost or missing", "Moved to another farm", "Other")
    var reason by remember { mutableStateOf(reasons.first()) }
    var note by remember { mutableStateOf("") }
    val one = items.singleOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🗂️ " + if (one != null) t("Remove %s from the list?").format(one.label) else t("Remove %d from the list?").format(items.size)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(t("They move to 🗂️ Past animals. Nothing is deleted: their history stays, and you can put them back."), fontSize = 14.sp)
                Text(t("If it was sold or died, record that with + instead, so the sale or death is in its history."), fontSize = 13.sp, color = Muted)
                ChipRow {
                    reasons.forEach { r -> PickChip(selected = reason == r, onClick = { reason = r }, label = { ChipText(t(r)) }) }
                }
                InputField(note, { note = it.take(200) }, label = { Text(t("Note (optional)")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val why = listOf(t(reason), note.trim()).filter { it.isNotEmpty() }.joinToString(": ")
                val list = items.toList()
                close()
                Ui.undoable(list.map { it.id }, "🗂️ " + if (list.size == 1) t("%s moved to Past animals").format(list[0].label) else t("%d moved to Past animals").format(list.size)) {
                    list.forEach { g -> m.remove(g.type, g.id, why, g.label) }
                }
            }) { ButtonText(t("Remove")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

// ---------------------------------------------------------------- House plants, on the Crops tab

private fun LazyListScope.plantsList(m: AppModel, ctx: android.content.Context) {
    val d = m.plants
    if (d == null) { item { Loading() }; return }
    val plants = d.optJSONArray("plants").list { getJSONObject(it) }.filter { it.s("status") == "active" }
    val props = d.optJSONArray("propagations").list { getJSONObject(it) }.filter { it.s("stage") != "closed" }
    val plantIds = plants.map { it.s("id") }
    fun plantName(id: String) = plants.firstOrNull { it.s("id") == id }?.let { it.s("nickname").ifEmpty { it.s("name") } } ?: id
    val plantBulk = listOf(
        BulkAction("💧", t("Watered")) { ids -> Ui.undoable(emptyList(), "💧 " + t("Watered %d plants").format(ids.size)) { ids.forEach { m.water(it, plantName(it)) } } },
        BulkAction("↗", t("Share")) { ids -> shareText(ctx, t("House plants"), ids.map { plantName(it) }) },
    )
    item {
        Panel(t("House plants") + " (${plants.size})") {
            Text(t("Take a photo of any plant to find out what it is and how to care for it, then add it to your list."), fontSize = 13.sp, color = Muted)
            Spacer(Modifier.height(6.dp))
            PopButton({ m.open(Page.Identify) }, modifier = Modifier.fillMaxWidth()) { ButtonText("📷 " + t("Identify a plant from a photo"), "📷 " + t("Identify a plant")) }
        }
    }
    if (plants.isEmpty()) item { Empty(t("No house plants yet. Identify one from a photo, or tap + to add it."), "🪴") }
    if (m.idList.isNotEmpty()) item {
        // Open the Identify page on that request, so results are always one tap away.
        RecentIdsLink(m)
    }
    items(plants, key = { it.s("id") }) { p ->
        val s = p.optJSONObject("schedule")
        val status = s?.s("water_status").orEmpty()
        val name = p.s("nickname").ifEmpty { p.s("name") }
        val water = { Ui.undoable(emptyList(), "💧 " + t("Watered %s").format(name)) { m.water(p.getString("id"), name) } }
        SwipeRow(p.s("id"), if (!Ui.selecting) SwipeAction("💧", t("Watered"), Palette.Teal, ask = t("Mark %s as watered today?").format(name), yes = t("Yes, watered")) { water() } else null, null) {
            ListCard("plants", p.s("id"), plantIds, plantBulk, { m.open(Page.Plant(p.getString("id"))) }) {
                Box(Modifier.size(48.dp).clip(CircleShape).background(Palette.CardHigh), contentAlignment = Alignment.Center) {
                    Text(p.s("icon").ifEmpty { "🪴" }, fontSize = 26.sp)
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(name, style = MaterialTheme.typography.titleMedium)
                    Text(listOf(p.s("code"), p.s("room")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Muted)
                    Text(waterStatus(s), fontSize = 13.sp)
                    SoldWaiting(m, "houseplant", p.s("id"), inList = true)
                    if (s?.s("feed_status") == "due") Text("🧪 " + t("Feed due"), fontSize = 13.sp)
                    if (s?.s("light_match") == "too_dark") Text("🌥️ " + t("Wants more light"), fontSize = 13.sp)
                }
                val thirsty = status == "due" || status == "unknown"
                if (thirsty) PopButton({ water() }, shape = CircleShape) { Text("💧", maxLines = 1, modifier = Modifier.semantics { contentDescription = t("Watered") }) }
                else GhostButton({ water() }) { Text("💧", maxLines = 1, modifier = Modifier.semantics { contentDescription = t("Watered") }) }
            }
        }
    }
    if (props.isNotEmpty()) item {
        Panel(t("Propagation batches")) {
            props.forEach { pr ->
                Text("${pr.s("code")} · ${pr.s("name")}: " + t("%d of %d rooted, %d ready to sell").format(pr.optInt("rooted"), pr.optInt("started"), pr.optInt("sellable")))
                SoldWaiting(m, "propagation", pr.s("id"), inList = true)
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
    Row(Modifier.fillMaxWidth().padding(vertical = 3.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(label, color = Muted, modifier = Modifier.weight(0.45f))
        Text(value, modifier = Modifier.weight(0.55f))
    }
}

/** An amount with its name: names on the left, amounts at one right edge, so they line up down a card. */
@Composable
internal fun MoneyField(label: String, amount: String) = LedgerLine(label, amount)

@Composable
internal fun QtyDialog(title: String, label: String, picks: String, dismiss: () -> Unit, save: (Double) -> Unit) {
    var text by remember { mutableStateOf("") }
    val qty = text.replace(',', '.').toDoubleOrNull()
    FormSheet(
        onDismissRequest = dismiss,
        title = { Text(title) },
        text = {
            InputField(text, { text = it }, label = { Text(label) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), picks = picks)
        },
        confirmButton = { PopButton({ save(qty!!); dismiss() }, enabled = qty != null && qty > 0 && qty < 100_000) { ButtonText(t("Save")) } },
        dismissButton = { TextButton(dismiss) { ButtonText(t("Cancel")) } },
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
    if (m.plots == null) return Loading()
    val ctx = LocalContext.current
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            ChipRow(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                listOf("plots" to "🌱 Plots", "plants" to "🪴 House plants", "compost" to "🪱 Compost").forEach { (k, l) ->
                    PickChip(selected = m.cropsView == k, onClick = { m.cropsView = k }, label = { ChipText(t(l)) })
                }
            }
        }
        if (m.cropsView == "plants") { plantsList(m, ctx); return@LazyColumn }
        if (m.cropsView != "plots") { storesList(m, m.cropsView); return@LazyColumn }
        item {
            LandCard(m)
            if (plots.isEmpty()) Panel(t("Crop plots")) { Text(t("No plots yet. Set how much land you have, then add a plot for each crop."), color = Muted) }
            else {
                ButtonRow(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                    GhostButton({ m.open(Page.Help("crops", "", t("Crops"))) }) { ButtonText("🩺 " + t("Ask for help")) }
                    GhostButton({ m.open(Page.PastTrees()) }) { ButtonText("🗂️ " + t("Past trees")) }
                    GhostButton({ m.open(Page.Improve(Improve.NextCrop)) }) { ButtonText("🔄 " + t("What to plant next"), "🔄 " + t("Next crop")) }
                    if (canSetUp(m)) GhostButton({ m.open(Page.Improve(Improve.Prices)) }) { ButtonText("🏷️ " + t("Selling prices")) }
                }
                SectionHead(t("Crop plots") + " (${plots.size})")
            }
        }
        items(plots) { p ->
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.open(Page.Plot(p.getString("id"))) }) {
                    Text(p.s("icon").ifEmpty { "🌱" }, fontSize = 30.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(plotLabel(p), fontWeight = FontWeight.Bold)
                        Text("${cropNames(p)} · ${m.area(p.optDouble("area_m2"))} · ${t(p.s("status"))}", fontSize = 13.sp, color = Muted)
                        treesIn(p)?.let { Text("🌳 " + t("Trees: %d").format(it), fontSize = 13.sp) }
                        val stage = p.optJSONObject("stage")?.s("name").orEmpty()
                        if (p.optInt("day_of_crop") > 0) Text(t("Day %d").format(p.optInt("day_of_crop")) + if (stage.isNotEmpty()) " · ${t(stage)}" else "", fontSize = 13.sp)
                        p.optJSONObject("harvest")?.let { hv -> harvestLine(hv)?.let { Text("🧺 $it", fontSize = 13.sp) } }
                        waterLine(p)?.let { (text, strong) -> Text(text, fontSize = 13.sp, fontWeight = if (strong) FontWeight.Bold else FontWeight.Normal, color = if (strong) MaterialTheme.colorScheme.primary else Color.Unspecified) }
                        if (p.optInt("due_doses") > 0) Text("🧪 " + t("Fertilizer doses due: %d").format(p.optInt("due_doses")), fontSize = 13.sp)
                        if (p.s("water_status") == "water_today") {
                            Spacer(Modifier.height(6.dp))
                            PopButton({ m.plotWatered(p.getString("id"), plotCall(p)) }) { ButtonText("💧 " + t("Watered")) }
                        }
                    }
                    Chevron()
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
            TextButton({ m.clearIds(null) }) { ButtonText("🧹 " + t("Clear finished")) }
        m.idList.take(3).forEach { r ->
            val res = r.optJSONObject("result")
            val label = when (r.optString("status")) {
                "pending" -> "⏳ " + t("Identifying…")
                "failed" -> "⚠️ " + t("Couldn't identify")
                else -> "✅ " + (res?.optJSONArray("matches")?.optJSONObject(0)?.optString("common_name").orEmpty().ifEmpty { t("Done") })
            }
            Row(Modifier.fillMaxWidth().clickable { m.open(Page.Identify); m.showIdentify(r) }.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(label + " · " + shortDay(r.optString("created_at").take(10)), modifier = Modifier.weight(1f))
                Chevron()
            }
        }
    }
}
