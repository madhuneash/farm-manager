package app.farmmanager

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitHorizontalTouchSlopOrCancellation
import androidx.compose.foundation.gestures.horizontalDrag
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import kotlin.math.abs
import kotlinx.coroutines.launch

// A swipe left or right goes to the next or the previous tab: first among the tabs inside the page, then among the pages of its
// section, and only then to the next main tab below.

/** One row of tabs a swipe can move along. */
class TabRowAt(val ids: List<String>, val at: Int, val pick: (String) -> Unit)

/** The rows of tabs of one screen: the parts of a record, and the tabs over a list inside it. */
class SideSwipe {
    private var parts: TabRowAt? = null
    private var list: TabRowAt? = null
    /** Moves on by 1 or back by -1; null when there is nothing further that way. */
    var further: (Int) -> (() -> Unit)? = { null }

    fun showParts(row: TabRowAt) {
        if (parts?.let { it.ids.getOrNull(it.at) } != row.ids.getOrNull(row.at)) list = null // another part has its own tabs, or none
        parts = row
    }
    fun showList(row: TabRowAt) { list = row }

    fun step(by: Int): (() -> Unit)? {
        list?.let { r -> r.ids.getOrNull(r.at + by)?.let { id -> return { list = TabRowAt(r.ids, r.at + by, r.pick); r.pick(id) } } }
        parts?.let { r -> r.ids.getOrNull(r.at + by)?.let { id -> return { list = null; parts = TabRowAt(r.ids, r.at + by, r.pick); r.pick(id) } } }
        return further(by)
    }
}

val LocalSideSwipe = compositionLocalOf<SideSwipe?> { null }

/** Tells the screen's swipe about a row of tabs: the [parts] of a record, or the tabs over a list. */
@Composable
internal fun SwipesAlong(ids: List<String>, open: String, parts: Boolean, pick: (String) -> Unit) {
    val side = LocalSideSwipe.current ?: return
    SideEffect { TabRowAt(ids, ids.indexOf(open), pick).let { if (parts) side.showParts(it) else side.showList(it) } }
}

/** The page of the section a swipe leads to, or null at the ends and where leaving would lose what was typed. */
internal fun sectionStep(m: AppModel, by: Int): (() -> Unit)? {
    if (Ui.typed && m.page != null) return null
    val tabs = sectionTabs(m)
    val at = tabs.indexOfFirst { it.on }
    return if (at < 0) null else tabs.getOrNull(at + by)?.let { x -> { Ui.clearSelection(); x.go() } }
}

/** A screen whose tabs can be swiped. A row's own swipe, a chart and a sliding row of tabs come first; what they leave is for this. */
@Composable
internal fun SwipeTabs(m: AppModel, content: @Composable () -> Unit) =
    SwipeTabs(listOf(m.page, m.tab, m.species, m.past, m.cropsView, m.feedView, m.shop.view), { sectionStep(m, it) }, content)

/** [screen] changes with the page shown, and [further] is where a swipe goes past the last tab of the page. */
@Composable
internal fun SwipeTabs(screen: Any, further: (Int) -> (() -> Unit)?, content: @Composable () -> Unit) {
    val side = remember(screen) { SideSwipe() }
    side.further = further
    val now by rememberUpdatedState(side)
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val shift = remember { Animatable(0f) }
    val density = LocalDensity.current
    val enough = with(density) { 64.dp.toPx() }
    CompositionLocalProvider(LocalSideSwipe provides side) {
        Box(Modifier.fillMaxSize().pointerInput(Unit) {
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false)
                if (Ui.selecting || Ui.openRow != null) return@awaitEachGesture
                var moved = 0f
                // A swipe with nowhere to go is left alone, so the main tabs below can take it.
                val drag = awaitHorizontalTouchSlopOrCancellation(down.id) { change, over ->
                    if (now.step(if (over < 0) 1 else -1) != null) { change.consume(); moved = over }
                } ?: return@awaitEachGesture
                val by = if (moved < 0) 1 else -1
                val lifted = horizontalDrag(drag.id) { change ->
                    moved += change.positionChange().x; change.consume()
                    val way = if (by > 0) moved.coerceAtMost(0f) else moved.coerceAtLeast(0f)
                    scope.launch { shift.snapTo(way * 0.35f) }
                }
                val go = if (lifted && abs(moved) > enough && (moved < 0) == (by > 0)) now.step(by) else null
                scope.launch {
                    if (go != null) { haptic(HapticFeedbackType.SegmentTick); go(); shift.snapTo(by * enough) }
                    shift.animateTo(0f, spring(Spring.DampingRatioNoBouncy, Spring.StiffnessMedium))
                }
            }
        }.graphicsLayer { translationX = shift.value }) { content() }
    }
}
