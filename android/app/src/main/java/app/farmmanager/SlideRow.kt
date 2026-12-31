package app.farmmanager

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

/**
 * One row that slides sideways. The open tab is kept in view, and a side with more to see fades out.
 * [content] gets the modifier the open tab must carry.
 */
@Composable
internal fun SlideRow(open: String, gap: Int, modifier: Modifier = Modifier, content: @Composable RowScope.(Modifier) -> Unit) {
    val scroll = rememberScrollState()
    val edge = with(LocalDensity.current) { 28.dp.toPx() }
    val before = with(LocalDensity.current) { 44.dp.roundToPx() } // a little of the tab before it stays in view
    var at by remember { mutableIntStateOf(-1) }
    LaunchedEffect(open, at) { if (at >= 0) scroll.animateScrollTo((at - before).coerceAtLeast(0)) }
    Row(modifier.fillMaxWidth().testTag("slide").graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }.drawWithContent {
        drawContent()
        if (scroll.canScrollBackward) drawRect(Brush.horizontalGradient(listOf(Color.Transparent, Color.Black), 0f, edge), Offset.Zero, Size(edge, size.height), blendMode = BlendMode.DstIn)
        if (scroll.canScrollForward) drawRect(Brush.horizontalGradient(listOf(Color.Black, Color.Transparent), size.width - edge, size.width), Offset(size.width - edge, 0f), Size(edge, size.height), blendMode = BlendMode.DstIn)
    }.horizontalScroll(scroll).padding(horizontal = 16.dp), Arrangement.spacedBy(gap.dp)) { content(Modifier.onPlaced { at = it.positionInParent().x.toInt() }) }
}

/** The sections of a detail page, as one slim row of tabs under its heading. */
@Composable
internal fun Sections(names: List<String>, selected: String, pick: (String) -> Unit) {
    val haptic = rememberHaptic()
    SlideRow(selected.substringBefore(" ("), 4, swipesAlong(names.map { it.substringBefore(" (") }, selected.substringBefore(" ("), parts = true, pick)) { mark ->
        names.forEach { n ->
            val on = n == selected
            Column((if (on) mark else Modifier).width(IntrinsicSize.Max).heightIn(min = 48.dp)
                .selectable(on, role = Role.Tab) { if (!on) { haptic(HapticFeedbackType.SegmentTick); pick(n) } }.padding(horizontal = 8.dp), Arrangement.SpaceBetween) {
                Spacer(Modifier.height(4.dp))
                Text(t(n.substringBefore(" (")) + n.removePrefix(n.substringBefore(" (")), maxLines = 1, softWrap = false, style = MaterialTheme.typography.titleSmall,
                    fontWeight = if (on) FontWeight.Bold else FontWeight.Medium, color = if (on) Palette.Text else Muted)
                Box(Modifier.fillMaxWidth().height(3.dp).background(if (on) Palette.EdgeBright else Color.Transparent, RoundedCornerShape(topStart = 3.dp, topEnd = 3.dp)))
            }
        }
    }
}
