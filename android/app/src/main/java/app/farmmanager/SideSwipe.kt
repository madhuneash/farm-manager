package app.farmmanager

import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animate
import androidx.compose.animation.core.spring
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitHorizontalTouchSlopOrCancellation
import androidx.compose.foundation.gestures.horizontalDrag
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.layer.GraphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.input.pointer.util.addPointerInputChange
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.dp
import kotlin.math.abs
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

// A swipe left or right goes to the next or the previous tab: first among the tabs inside the page, then among the pages of its
// section. It never leaves the main tab: those are changed with the bar below. The page stays under the finger, with the next one beside it, and glides on
// from there at the speed it was let go. What is above the tabs, and the tabs themselves, stay where they are.

/** One row of tabs a swipe can move along. */
class TabRowAt(val ids: List<String>, val at: Int, val pick: (String) -> Unit)

/** One step of a swipe. [back] undoes it when the finger returns; null when it opens another page, which waits until the finger is up. */
class SwipeStep(val by: Int, val parts: Boolean, val back: (() -> Unit)?, val go: () -> Unit)

/** The rows of tabs of one screen: the parts of a record, and the tabs over a list inside it. */
class SideSwipe {
    private var parts: TabRowAt? = null
    private var list: TabRowAt? = null
    /** Where each row ends on the screen: only what is below it moves. Zero while the row is scrolled away. */
    internal var partsEnd = 0f
    internal var listEnd = 0f
    /** Moves on by 1 or back by -1; null when there is nothing further that way. */
    var further: (Int) -> (() -> Unit)? = { null }

    fun showParts(row: TabRowAt) {
        if (parts?.let { it.ids.getOrNull(it.at) } != row.ids.getOrNull(row.at)) list = null // another part has its own tabs, or none
        parts = row
    }
    fun showList(row: TabRowAt) { list = row }

    fun step(by: Int): SwipeStep? {
        list?.let { r -> if (r.ids.getOrNull(r.at + by) != null) return SwipeStep(by, false, { list = r; r.pick(r.ids[r.at]) }) { list = TabRowAt(r.ids, r.at + by, r.pick); r.pick(r.ids[r.at + by]) } }
        parts?.let { r -> if (r.ids.getOrNull(r.at + by) != null) {
            val inner = list
            return SwipeStep(by, true, { parts = r; list = inner; r.pick(r.ids[r.at]) }) { list = null; parts = TabRowAt(r.ids, r.at + by, r.pick); r.pick(r.ids[r.at + by]) }
        } }
        return further(by)?.let { SwipeStep(by, false, null, it) }
    }

    internal fun end(s: SwipeStep) = if (s.back == null) 0f else if (s.parts) partsEnd else listEnd
}

val LocalSideSwipe = compositionLocalOf<SideSwipe?> { null }
internal val LocalGlide = compositionLocalOf<Glide?> { null }

/** Tells the screen's swipe about a row of tabs: the [parts] of a record, or the tabs over a list. The row must carry the modifier. */
@Composable
internal fun swipesAlong(ids: List<String>, open: String, parts: Boolean, pick: (String) -> Unit): Modifier {
    val side = LocalSideSwipe.current ?: return Modifier
    fun end(y: Float) { if (parts) side.partsEnd = y else side.listEnd = y }
    SideEffect { TabRowAt(ids, ids.indexOf(open), pick).let { if (parts) side.showParts(it) else side.showList(it) } }
    DisposableEffect(side, parts) { onDispose { end(0f) } }
    return Modifier.onGloballyPositioned { end(it.positionInRoot().y + it.size.height) }
}

/** Moves the shown page aside with the next one beside it. The page left behind is a picture, so only one is ever built. */
internal class Glide(private val scope: CoroutineScope, private val layer: GraphicsLayer, private val haptic: (HapticFeedbackType) -> Unit) {
    var width = 1f
    var top = 0f
    private var x by mutableFloatStateOf(0f)
    private var picture by mutableStateOf<ImageBitmap?>(null)
    private var oldEnd by mutableFloatStateOf(0f)
    private var step by mutableStateOf<SwipeStep?>(null)
    private var arrived by mutableStateOf(false) // the next page is built and stands beside the old one
    private var side: () -> SideSwipe? = { null }
    private var getting: Job? = null
    private var settling: Job? = null
    /** True from the first touch until the page stands still: a page that glides in needs no entrance of its own. */
    val busy get() = step != null

    fun start(s: SwipeStep, of: () -> SideSwipe) {
        finish()
        step = s; side = of; oldEnd = end()
        getting = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            picture = runCatching { layer.toImageBitmap() }.getOrNull()
            if (s.back != null) arrive(s)
        }
    }

    private fun arrive(s: SwipeStep) { s.go(); arrived = true }
    private fun end() = step?.let { s -> side()?.end(s)?.let { if (it <= 0f) 0f else (it - top).coerceAtLeast(0f) } } ?: 0f

    fun drag(to: Float) { val by = step?.by ?: return; x = if (by > 0) to.coerceIn(-width, 0f) else to.coerceIn(0f, width) }

    /** Lets go at [speed] pixels a second: on to the next page, or back to where it was. */
    fun release(speed: Float, on: Boolean) {
        val s = step ?: return
        settling = scope.launch {
            getting?.join()
            if (on) {
                haptic(HapticFeedbackType.SegmentTick)
                if (!arrived) { arrive(s); withFrameNanos { }; withFrameNanos { } } // building the page must not eat the first of the movement
                move(-s.by * width, speed)
            } else {
                move(0f, speed)
                if (arrived) { s.back?.invoke(); withFrameNanos { }; withFrameNanos { } } // the picture stays up until the page is back
            }
            clear()
        }
    }

    private suspend fun move(to: Float, speed: Float) = animate(x, to, speed, spring(Spring.DampingRatioNoBouncy, 380f, 1f)) { v, _ -> x = v.coerceIn(-width, width) }

    /** Ends a glide at once, for the next swipe. A step that was let go of but not yet taken is still taken. */
    private fun finish() {
        val s = step ?: return
        val on = settling != null
        getting?.cancel(); settling?.cancel()
        if (on && !arrived && s.back == null) s.go()
        clear()
    }

    private fun clear() { step = null; picture = null; arrived = false; x = 0f; getting = null; settling = null }

    fun draw(scope: androidx.compose.ui.graphics.drawscope.ContentDrawScope) = with(scope) {
        layer.record { this@with.drawContent() }
        val s = step
        if (s == null) { drawLayer(layer); return@with }
        val end = end()
        clipRect(top = if (arrived) end else oldEnd) { translate(left = if (arrived) x + s.by * width else x) { drawLayer(layer) } }
        if (arrived) picture?.let { p -> clipRect(top = oldEnd) { translate(left = x) { drawImage(p) } } }
        if (end > 0f) clipRect(bottom = end) { drawLayer(layer) }
    }
}

/** The place where pages glide. It stays while the pages in it change. */
@Composable
internal fun GlideHost(content: @Composable () -> Unit) {
    val scope = rememberCoroutineScope()
    val layer = rememberGraphicsLayer()
    val haptic = rememberHaptic()
    val glide = remember(layer) { Glide(scope, layer, haptic) }
    CompositionLocalProvider(LocalGlide provides glide) {
        Box(Modifier.fillMaxSize().onGloballyPositioned { glide.width = it.size.width.toFloat().coerceAtLeast(1f); glide.top = it.positionInRoot().y }
            .clipToBounds().drawWithContent { glide.draw(this) }) { content() }
    }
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
    val glide = LocalGlide.current ?: return GlideHost { SwipeTabs(screen, further, content) }
    val side = remember(screen) { SideSwipe() }
    side.further = further
    val now by rememberUpdatedState(side)
    CompositionLocalProvider(LocalSideSwipe provides side) {
        Box(Modifier.fillMaxSize().pointerInput(glide) {
            val enough = 24.dp.toPx()
            val flick = 320.dp.toPx() // a second
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false)
                if (Ui.selecting || Ui.openRow != null) return@awaitEachGesture
                val pace = VelocityTracker()
                pace.addPointerInputChange(down)
                var moved = 0f
                // A swipe with nowhere to go does nothing: the main tabs are only changed by tapping.
                val drag = awaitHorizontalTouchSlopOrCancellation(down.id) { change, over ->
                    if (now.step(if (over < 0) 1 else -1) != null) { change.consume(); moved = over }
                } ?: return@awaitEachGesture
                val step = now.step(if (moved < 0) 1 else -1) ?: return@awaitEachGesture
                pace.addPointerInputChange(drag)
                glide.start(step) { now }
                glide.drag(moved)
                val lifted = horizontalDrag(drag.id) { change ->
                    pace.addPointerInputChange(change)
                    moved += change.positionChange().x; change.consume()
                    glide.drag(moved)
                }
                // A flick decides by its direction; a slow drag by how far the page has come.
                val speed = pace.calculateVelocity().x
                val far = -moved * step.by
                val on = lifted && if (abs(speed) > flick) -speed * step.by > 0 && far > enough else far > size.width * 0.4f
                glide.release(if (lifted) speed else 0f, on)
            }
        }) { content() }
    }
}
