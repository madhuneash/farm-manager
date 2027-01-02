package app.farmmanager

import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp

private val PopShape = RoundedCornerShape(14.dp)

/**
 * The main button: a platinum face on a hard navy block. Pressed, the face sinks into the block (the
 * offset closes and it shrinks a little, on a spring) with a sharp tick.
 */
@Composable
fun PopButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    danger: Boolean = false,
    shape: Shape = PopShape,
    contentPadding: PaddingValues = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
    content: @Composable RowScope.() -> Unit,
) {
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    val haptic = rememberHaptic()
    val depth = 4.dp
    val sink by animateDpAsState(if (pressed) 0.dp else depth, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessHigh), label = "sink")
    val squeeze by animateFloatAsState(if (pressed) 0.96f else 1f, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessHigh), label = "squeeze")
    LaunchedEffect(pressed) { if (pressed) haptic(if (danger) HapticFeedbackType.LongPress else HapticFeedbackType.TextHandleMove) }
    val face = if (danger) Palette.Red else Palette.Platinum
    val ink = if (danger) Color.White else Palette.OnPlatinum
    val block = if (SchemeIsDark) Palette.Deep else Color(0xFF94A3B8)
    Box(modifier.scale(squeeze).alpha(if (enabled) 1f else 0.4f).padding(end = depth, bottom = depth), propagateMinConstraints = true) {
        // The block the face presses into.
        Box(Modifier.matchParentSize().offset { IntOffset(depth.roundToPx(), depth.roundToPx()) }.clip(shape).background(block))
        Row(
            Modifier.offset { IntOffset((depth - sink).roundToPx(), (depth - sink).roundToPx()) }
                .clip(shape).background(face)
                .then(if (!danger) Modifier.border(1.dp, Color.White.copy(alpha = if (SchemeIsDark) 0.5f else 0.15f), shape) else Modifier)
                .clickable(source, indication = null, enabled = enabled, role = Role.Button, onClick = onClick)
                .defaultMinSize(minHeight = 48.dp).padding(contentPadding),
            horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically,
        ) {
            CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides ink,
                androidx.compose.material3.LocalTextStyle provides MaterialTheme.typography.labelLarge.copy(fontWeight = FontWeight.Bold, color = ink)) {
                content()
            }
        }
    }
}

/** The quieter button: an outline of silver, with the same press. */
@Composable
fun GhostButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true,
                contentPadding: PaddingValues = PaddingValues(horizontal = 14.dp, vertical = 12.dp), content: @Composable RowScope.() -> Unit) {
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    val haptic = rememberHaptic()
    val squeeze by animateFloatAsState(if (pressed) 0.96f else 1f, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessHigh), label = "squeeze")
    LaunchedEffect(pressed) { if (pressed) haptic(HapticFeedbackType.TextHandleMove) }
    Row(
        modifier.scale(squeeze).alpha(if (enabled) 1f else 0.4f).clip(PopShape)
            .background(if (pressed) Palette.CardHigh else Look.card)
            .border(1.dp, Palette.EdgeBright.copy(alpha = 0.6f), PopShape)
            .clickable(source, indication = null, enabled = enabled, role = Role.Button, onClick = onClick)
            .defaultMinSize(minHeight = 48.dp).padding(contentPadding),
        horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically,
    ) {
        CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides Palette.Text,
            androidx.compose.material3.LocalTextStyle provides MaterialTheme.typography.labelLarge.copy(color = Palette.Text)) { content() }
    }
}

/** A button of words only, as tall as the others, so its words stay level with the button beside it at every text size. */
@Composable
fun TextButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true,
               contentPadding: PaddingValues = PaddingValues(horizontal = 12.dp, vertical = 12.dp), content: @Composable RowScope.() -> Unit) =
    androidx.compose.material3.TextButton(onClick, modifier.defaultMinSize(minHeight = 48.dp), enabled, contentPadding = contentPadding, content = content)

/** A section label: small capitals, widely spaced, in silver-grey. */
@Composable
fun MicroHeader(text: String, modifier: Modifier = Modifier, color: Color = Palette.Muted) {
    Text(text.uppercase(java.util.Locale.ROOT), modifier.semantics { heading() }, color = color, style = MaterialTheme.typography.labelSmall)
}

/** The label above a group of cards or rows, on the page's one left margin. */
@Composable
fun SectionHead(text: String, color: Color = Palette.Muted) =
    MicroHeader(text, Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 18.dp, bottom = 4.dp), color)

/** A figure with its name: the name on the left, the amount at the right edge, so amounts line up down a list. */
@Composable
fun LedgerLine(label: String, amount: String, color: Color = Palette.Text, strong: Boolean = true) {
    Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
        if (strong) MicroHeader(label, Modifier.weight(1f))
        else Text(label, Modifier.weight(1f), color = Palette.Muted, style = MaterialTheme.typography.bodySmall)
        Text(amount, color = color, maxLines = 1, style = if (strong) MaterialTheme.typography.titleMedium else MaterialTheme.typography.labelMedium)
    }
}

/** A card: the navy card colour with a thin silver edge, its only line. */
fun Modifier.silverCard(fill: Color, edge: Color, shape: Shape = RoundedCornerShape(20.dp), width: Dp = 1.dp): Modifier =
    clip(shape).background(fill).border(width, edge, shape)

@Composable
fun Modifier.card(picked: Boolean = false, shape: Shape = MaterialTheme.shapes.large): Modifier =
    silverCard(Look.card, if (picked) Palette.EdgeBright else Palette.Edge, shape, if (picked) 2.dp else 1.dp)

/** A money card: navy fading to a lighter navy, with a hairline of brushed silver along its top. */
@Composable
fun Modifier.moneyCard(shape: Shape = MaterialTheme.shapes.large): Modifier {
    val top = Palette.Silver
    return clip(shape).background(Brush.verticalGradient(listOf(Palette.CardHigh, Look.card)))
        .border(1.dp, Palette.Edge, shape)
        .drawWithContent { drawContent(); drawRect(top, size = androidx.compose.ui.geometry.Size(size.width, 1.5.dp.toPx()), alpha = 0.8f) }
}


/** A tiny label pill, such as the sync state in the top bar. */
@Composable
fun StatusPill(text: String, dot: Color, modifier: Modifier = Modifier) {
    Row(modifier.clip(RoundedCornerShape(50)).background(Palette.CardHigh).border(1.dp, Palette.Edge, RoundedCornerShape(50)).padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(7.dp).clip(RoundedCornerShape(50)).background(dot))
        Spacer(Modifier.width(6.dp))
        Text(text, style = MaterialTheme.typography.labelSmall, color = Palette.Text, maxLines = 1, softWrap = false)
    }
}
