package app.farmmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

// The pages of one section side by side, in one strip under the title: Animals, Past animals, Sheds, Vaccines. It stays while
// moving between them, so a page is one tap away and Back leaves the section instead of walking through every page seen.

/** The sections of the app that have more than one page. */
internal enum class Section { Animals, Feed, Crops, Planning, Shop, Money }

internal class SectionTab(val icon: String, val name: String, val on: Boolean, val count: Int = 0, val go: () -> Unit)

/** The section the open page belongs to. One record's own pages (an animal, a plot, its trees) belong to that record, so to none. */
internal fun sectionOf(page: Page?, tab: Tab): Section? = when (page) {
    null -> when (tab) { Tab.Today -> null; Tab.Animals -> Section.Animals; Tab.Feed -> Section.Feed; Tab.Crops -> Section.Crops; Tab.Planning -> Section.Planning; Tab.Shop -> Section.Shop }
    is Page.Places -> Section.Animals
    is Page.Vaccines -> Section.Animals.takeIf { page.subject == null }
    is Page.Feed -> Section.Feed
    is Page.PastTrees -> Section.Crops.takeIf { page.plot.isEmpty() }
    is Page.Identify -> Section.Crops
    is Page.Help -> when (page.type) { "species" -> Section.Animals; "crops" -> Section.Crops; else -> null }
    is Page.Reminders, is Page.Breeding -> Section.Planning
    is Page.Planner -> Section.Planning.takeIf { page.id.isEmpty() }
    is Page.Money -> Section.Money
    is Page.Improve -> when (page.what) {
        Improve.Warnings, Improve.Deaths, Improve.Weather -> Section.Animals
        Improve.Earners -> if (page.arg.isEmpty()) Section.Money else Section.Animals
        Improve.SellTime -> if (page.arg.isEmpty()) Section.Planning else Section.Animals
        Improve.NextCrop -> Section.Crops.takeIf { page.arg.isEmpty() }
        Improve.Weekly -> Section.Planning
        Improve.Prices, Improve.Orders, Improve.Workers -> Section.Money
    }
    else -> null
}

/** The kind of animal the Animals section is about: the one picked on its list, or the one the open page was opened for. */
private fun kindOf(m: AppModel): String? = when (val p = m.page) {
    null -> m.species
    is Page.Places -> p.species
    is Page.Vaccines -> p.species
    is Page.Help -> p.id
    is Page.Improve -> p.arg.takeIf { it.isNotEmpty() && p.what != Improve.Weather }
    else -> null
}?.takeIf { it != "bees" }

internal fun sectionTabs(m: AppModel): List<SectionTab> {
    val page = m.page
    fun to(icon: String, name: String, p: Page, on: Boolean) = SectionTab(icon, name, on) { m.swap(p) }
    fun improve(what: Improve, arg: String = "", label: String = "") = allowed(m, what).map { to(it.icon, it.label, Page.Improve(it, arg, label), (page as? Page.Improve)?.what == it) }
    fun crops(view: String, icon: String, name: String) = SectionTab(icon, name, page == null && m.cropsView == view) { if (page == null) m.cropsView = view else m.openCrops(view) }
    fun feed(view: String, icon: String, name: String) = SectionTab(icon, name, page == null && m.feedView == view) { if (page == null) m.feedView = view else m.openFeed(view) }
    fun shop(view: String, icon: String, name: String, count: Int = 0) = SectionTab(icon, name, m.shop.view == view, count) { m.shopView(view) }
    return when (sectionOf(page, m.tab)) {
        null -> emptyList()
        Section.Animals -> {
            val kind = kindOf(m)
            val fish = kind != null && isFish(kind)
            val label = kind?.let { t(speciesName(it)) }.orEmpty()
            listOfNotNull(SectionTab("🐾", "On the farm", page == null && !m.past) { m.showAnimals(kind, false) }, SectionTab("🗂️", "Past animals", page == null && m.past) { m.showAnimals(kind, true) },
                to("🏠", if (kind == null) "Sheds and ponds" else if (fish) "Ponds" else "Sheds", Page.Places(kind), page is Page.Places),
                to("💉", "Vaccines", Page.Vaccines(kind), page is Page.Vaccines).takeIf { !fish }) +
                improve(Improve.Warnings, kind.orEmpty(), label) + improve(Improve.Deaths, kind.orEmpty(), label) +
                (if (kind == null) improve(Improve.Weather) else improve(Improve.Earners, kind, label) + improve(Improve.SellTime, kind, label) + to("🩺", "Ask for help", Page.Help("species", kind, label), page is Page.Help))
        }
        Section.Feed -> listOf(feed("feed", "🌽", "Feed stock"), feed("fodder", "🌾", "Fodder"), feed("grow", "🌿", "Grow feed"), to("🏷️", "Feed prices", Page.Feed, page is Page.Feed))
        Section.Crops -> listOf(crops("plots", "🌱", "Plots"), crops("plants", "🪴", "House plants"), crops("compost", "🪱", "Compost")) + improve(Improve.NextCrop) +
            listOf(to("🌳", "Past trees", Page.PastTrees(), page is Page.PastTrees), to("📷", "Identify a plant", Page.Identify, page is Page.Identify), to("🩺", "Ask for help", Page.Help("crops", "", t("Crops")), page is Page.Help))
        Section.Planning -> listOf(SectionTab("🗓️", "Coming up", page == null) { m.openTab(Tab.Planning) }, to("🔔", "Reminders", Page.Reminders(), page is Page.Reminders),
            SectionTab("📐", "Plan a farm", page is Page.Planner) { m.newPlan(); m.swap(Page.Planner()) }, to("🐣", "Plan breeding", Page.Breeding, page is Page.Breeding)) + improve(Improve.SellTime) + improve(Improve.Weekly)
        Section.Shop -> if (m.shop.data == null) emptyList() else listOfNotNull(shop("products", "🧺", "Products"), shop("orders", "📦", "Orders", m.shop.openOrders), shop("elsewhere", "🌐", "Sell elsewhere").takeIf { canSetUp(m) }, shop("log", "🤖", "Order agent"), shop("setup", "⚙️", "Shop setup").takeIf { canSetUp(m) })
        Section.Money -> listOf(to("💰", "Money", Page.Money, page is Page.Money)).filter { canSetUp(m) } + improve(Improve.Orders) + improve(Improve.Workers) + improve(Improve.Prices) + improve(Improve.Earners)
    }
}

/** The strip itself. It scrolls sideways, keeps the open page in view, and marks it with a line and bold words. */
@Composable
internal fun SectionStrip(m: AppModel) {
    val tabs = sectionTabs(m)
    if (tabs.size < 2) return
    val at = tabs.indexOfFirst { it.on }
    val list = rememberLazyListState()
    val haptic = rememberHaptic()
    LaunchedEffect(sectionOf(m.page, m.tab), at) { if (at < 0) return@LaunchedEffect
        list.animateScrollToItem(maxOf(0, at - 1))
        // With long names there is no room for the one before it as well.
        val shown = list.layoutInfo.visibleItemsInfo.firstOrNull { it.index == at }
        if (shown == null || shown.offset + shown.size > list.layoutInfo.viewportEndOffset) list.animateScrollToItem(at)
    }
    LazyRow(Modifier.fillMaxWidth().background(Look.rail).testTag("section"), list, PaddingValues(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
        itemsIndexed(tabs) { _, x ->
            // The line under the open page is as wide as its words.
            Column(Modifier.width(androidx.compose.foundation.layout.IntrinsicSize.Max).heightIn(min = 48.dp)
                .selectable(x.on, role = Role.Tab) { if (!x.on) { haptic(HapticFeedbackType.SegmentTick); Ui.clearSelection(); x.go() } }.padding(horizontal = 10.dp), Arrangement.SpaceBetween) {
                Spacer(Modifier.height(4.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(x.icon, fontSize = 18.sp, maxLines = 1)
                    Spacer(Modifier.width(6.dp))
                    Text(t(x.name) + if (x.count > 0) " (${x.count})" else "", maxLines = 1, softWrap = false, style = MaterialTheme.typography.labelLarge,
                        fontWeight = if (x.on) FontWeight.Bold else FontWeight.Medium, color = if (x.on) Palette.Text else Muted)
                }
                Box(Modifier.fillMaxWidth().height(3.dp).background(if (x.on) Palette.EdgeBright else Color.Transparent, RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp)))
            }
        }
    }
}
