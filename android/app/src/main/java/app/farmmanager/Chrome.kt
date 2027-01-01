package app.farmmanager

import androidx.compose.animation.Crossfade
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Forest
import androidx.compose.material.icons.rounded.Grass
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.EditCalendar
import androidx.compose.material.icons.rounded.Notifications
import androidx.compose.material.icons.rounded.Pets
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.Storefront
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.getTextLayoutResult
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.format.DateTimeFormatter

/*
 * What frames every page: the sync pill, privacy eye, bell and gear at the top, and the tabs at the bottom (or down
 * the side when the phone is held sideways).
 */

private val Tab.vector: ImageVector get() = when (this) {
    Tab.Today -> Icons.Rounded.Home
    Tab.Animals -> Icons.Rounded.Pets
    Tab.Feed -> Icons.Rounded.Grass
    Tab.Crops -> Icons.Rounded.Forest
    Tab.Planning -> Icons.Rounded.EditCalendar
    Tab.Shop -> Icons.Rounded.Storefront
}

/** [sharing] is true when the title has moved up beside these. The sync pill, the privacy eye, the bell and the settings gear, on the right of every page's top bar. */
@Composable
internal fun TopChrome(m: AppModel, onBell: () -> Unit, sharing: Boolean) {
    val haptic = rememberHaptic()
    SyncPill(m, sharing)
    IconButton(onBell) {
        BadgedBox(badge = { if (Notices.unread > 0) Badge(containerColor = Palette.Red, contentColor = Color.White) { Text("${minOf(Notices.unread, 9)}", fontSize = with(LocalDensity.current) { 11.dp.toSp() }, lineHeight = with(LocalDensity.current) { 13.dp.toSp() }) } }) {
            Icon(Icons.Rounded.Notifications, t("Notifications"))
        }
    }
    if (m.page !is Page.Settings) IconButton({ m.open(Page.Settings) }) { Icon(Icons.Rounded.Settings, t("Settings")) }
}

/** Live, syncing, offline or on this phone only: the laptop link at a glance. Tap it for the details. */
@Composable
private fun SyncPill(m: AppModel, sharing: Boolean) {
    val l = m.link
    val (text, dot) = when {
        l == null -> t("On phone") to Palette.Muted
        m.syncing -> t("Syncing") to Palette.Steel
        l.lastError.isNotEmpty() -> t("Offline") to Palette.Amber
        else -> t("Live") to Palette.Green
    }
    val open = { Ui.parts["settings"] = "sync"; if (m.page !is Page.Settings) m.open(Page.Settings) }
    // Only the dot where the word would crowd out the farm's name.
    if (LocalConfiguration.current.screenWidthDp / LocalDensity.current.fontScale < (if (sharing) 480 else 340))
        Box(Modifier.size(32.dp).clip(CircleShape).clickable(role = Role.Button, onClick = open).semantics { contentDescription = text }, Alignment.Center) {
            Box(Modifier.size(9.dp).clip(CircleShape).background(dot))
        }
    else StatusPill(text.uppercase(), dot, Modifier.clip(CircleShape).clickable(role = Role.Button, onClick = open))
}

private val WHEN get() = DateTimeFormatter.ofPattern("d MMM, HH:mm", L.locale)

/** The bell's list: what needs attention first, then the rest, newest first. Swipe one away, or mark them all read. */
@Composable
internal fun NoticeSheet(m: AppModel, close: () -> Unit) {
    // Never half open: Back would then only shrink it, and sideways half is too little to read.
    ModalBottomSheet(close, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), containerColor = Palette.Deep, contentColor = Palette.Text, dragHandle = { BottomSheetDefaults.DragHandle(color = Palette.Muted) }) {
        EdgeRow(Modifier.padding(horizontal = 16.dp)) {
            Text(t("Notifications"), style = MaterialTheme.typography.headlineSmall)
            if (Notices.unread > 0) TextButton({ Notices.markAllRead() }, contentPadding = PaddingValues(0.dp)) { ButtonText(t("Mark all read")) }
        }
        LazyColumn(Modifier.heightIn(max = 600.dp), contentPadding = PaddingValues(bottom = 24.dp)) {
            item(key = "alerts") { AlertsPanel(m, close) }
            if (Notices.all.isEmpty()) item(key = "quiet") { Text(t("All quiet. Urgent tasks and syncs show up here."), Modifier.padding(16.dp), color = Muted) }
            val (urgent, rest) = Notices.all.partition { it.key != null }
            for ((head, list) in listOf(t("Needs attention") to urgent, t("Recent") to rest)) if (list.isNotEmpty()) {
                item(key = head) { SectionHead(head) }
                items(list, key = { it.id }) { n ->
                    SwipeRow(n.id, null, SwipeAction("✖️", t("Dismiss"), Palette.Steel) { Notices.dismiss(n.id) }) {
                        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).card(picked = !n.read)
                            .clickable { Notices.markRead(n.id); n.page?.let { close(); m.open(it) } }.padding(14.dp)) {
                            Text(n.icon)
                            Spacer(Modifier.width(12.dp))
                            Column(Modifier.weight(1f)) {
                                Text(n.title, fontWeight = if (n.read) FontWeight.Normal else FontWeight.SemiBold)
                                if (n.detail.isNotBlank()) Text(n.detail, color = Muted, style = MaterialTheme.typography.bodySmall)
                                if (n.key == null) Text(n.at.format(WHEN), color = Muted, style = MaterialTheme.typography.bodySmall)
                            }
                            if (n.page != null) Chevron()
                        }
                    }
                }
            }
        }
    }
}

/** The tabs along the bottom. Their words share one size, so none is cut whatever the language or text size. */
@Composable
internal fun BottomTabs(m: AppModel) {
    val haptic = rememberHaptic()
    BoxWithConstraints {
        val full = Tab.entries.map { t(it.label).uppercase() }
        val forms = listOf(full, Tab.entries.map { t(if (it == Tab.Planning) "Plan" else it.label).uppercase() }) +
            if (LocalDensity.current.fontScale > 1.4f) listOf(Tab.entries.map { t(when (it) { Tab.Planning -> "Plan"; Tab.Animals -> "Herd"; else -> it.label }).uppercase() }) else emptyList()
        val style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold, letterSpacing = 0.6.sp)
        val fit = rememberEqualFit(forms, style, maxWidth - 32.dp, 6.dp)
        val words = forms[fit.form]
        NavigationBar(containerColor = Palette.Deep.copy(alpha = if (Look.scene) 0.96f else 1f), tonalElevation = 0.dp) {
            Tab.entries.forEachIndexed { i, tab ->
                val on = m.page == null && m.tab == tab
                NavigationBarItem(selected = on, onClick = { if (!on) haptic(HapticFeedbackType.SegmentTick); m.openTab(tab) },
                    // six tabs are narrower than the usual 64 dp highlight, so it is drawn here to fit
                    icon = { Box(Modifier.clip(CircleShape).background(if (on) Palette.CardHigh else Color.Transparent).padding(horizontal = 12.dp, vertical = 4.dp)) { TabIcon(m, tab, t(tab.label)) } },
                    label = {
                        val laid = remember { arrayOfNulls<TextLayoutResult>(1) }
                        // read out in full; the layout is kept so a test can measure the words
                        Text(words[i], style = style.scaled(fit.scale), maxLines = 1, softWrap = false, onTextLayout = { laid[0] = it },
                            modifier = Modifier.clearAndSetSemantics { contentDescription = t(tab.label); getTextLayoutResult { out -> laid[0]?.let(out::add) ?: false } })
                    },
                    colors = NavigationBarItemDefaults.colors(indicatorColor = Color.Transparent, selectedIconColor = Palette.Platinum,
                        unselectedIconColor = Muted, selectedTextColor = Palette.Text, unselectedTextColor = Muted))
            }
        }
    }
}

/** A tab's picture; the Shop's carries the number of orders to do. */
@Composable
private fun TabIcon(m: AppModel, tab: Tab, words: String?, tint: Color = androidx.compose.material3.LocalContentColor.current, size: Modifier = Modifier) {
    val n = if (tab == Tab.Shop) m.shop.openOrders else 0
    BadgedBox(badge = { if (n > 0) Badge(containerColor = Palette.Red, contentColor = Color.White) { Text("${minOf(n, 99)}", fontSize = with(LocalDensity.current) { 11.dp.toSp() }, lineHeight = with(LocalDensity.current) { 13.dp.toSp() }) } }) {
        Icon(tab.vector, words, size, tint = tint)
    }
}

/** The same tabs down the side, for a phone held sideways. */
@Composable
internal fun SideTabs(m: AppModel) {
    val haptic = rememberHaptic()
    // The phone's own buttons may be on either side: on this one they come beside the 84 dp, on the other they are not its concern.
    Column(Modifier.background(Palette.Deep).windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Start + WindowInsetsSides.Bottom)).fillMaxHeight().width(84.dp).verticalScroll(rememberScrollState()).padding(vertical = 1.dp),
        verticalArrangement = Arrangement.spacedBy(0.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Tab.entries.forEach { tab ->
            val on = m.page == null && m.tab == tab
            Column(Modifier.fillMaxWidth().padding(horizontal = 6.dp).clip(RoundedCornerShape(14.dp)).background(if (on) Palette.CardHigh else Color.Transparent)
                .selectable(on, role = Role.Tab) { if (!on) haptic(HapticFeedbackType.SegmentTick); m.openTab(tab) }.padding(vertical = 1.dp, horizontal = 4.dp),
                horizontalAlignment = Alignment.CenterHorizontally) {
                TabIcon(m, tab, null, if (on) Palette.Platinum else Muted, Modifier.size(20.dp)) // six fit beside a short, wide page
                FitText(t(tab.label).uppercase(), style = MaterialTheme.typography.labelSmall, color = if (on) Palette.Text else Muted)
            }
        }
    }
}
