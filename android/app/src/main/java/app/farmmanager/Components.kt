package app.farmmanager

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.Button
import androidx.compose.material3.IconButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/*
 * Shared Material 3 building blocks. Screens use these, not the raw components, so the whole app keeps one
 * look: bottom sheets for forms, text fields with a clear button, shimmer while loading, friendly empty states,
 * swipe rows with Undo, and long-press selection.
 */

// ---------------------------------------------------------------- forms in bottom sheets

/**
 * A form or question in a modal bottom sheet with a drag handle, in the thumb's reach. Takes the same arguments
 * as AlertDialog, so any dialog becomes a sheet by its name alone.
 */
@Composable
fun FormSheet(
    onDismissRequest: () -> Unit,
    confirmButton: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    dismissButton: (@Composable () -> Unit)? = null,
    title: (@Composable () -> Unit)? = null,
    text: (@Composable () -> Unit)? = null,
) {
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(
        onDismissRequest = onDismissRequest, sheetState = state, modifier = modifier,
        containerColor = MaterialTheme.colorScheme.surfaceContainerLow, shape = MaterialTheme.shapes.extraLarge.let { RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp) },
    ) {
        Column(Modifier.fillMaxWidth().imePadding().navigationBarsPadding().padding(start = 24.dp, end = 24.dp, bottom = 16.dp)) {
            title?.let {
                androidx.compose.material3.ProvideTextStyle(MaterialTheme.typography.headlineSmall) { it() }
                Spacer(Modifier.height(16.dp))
            }
            text?.let {
                androidx.compose.material3.ProvideTextStyle(MaterialTheme.typography.bodyMedium) { Box(Modifier.weight(1f, fill = false)) { it() } }
            }
            Spacer(Modifier.height(20.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End), verticalAlignment = Alignment.CenterVertically) {
                dismissButton?.invoke()
                confirmButton()
            }
        }
    }
}

// ---------------------------------------------------------------- text fields

/**
 * An outlined text field with a floating label, soft 16dp corners and a clear (✕) button while it has text.
 * Takes OutlinedTextField's arguments.
 */
@Composable
fun InputField(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    readOnly: Boolean = false,
    label: (@Composable () -> Unit)? = null,
    placeholder: (@Composable () -> Unit)? = null,
    leadingIcon: (@Composable () -> Unit)? = null,
    trailingIcon: (@Composable () -> Unit)? = null,
    supportingText: (@Composable () -> Unit)? = null,
    isError: Boolean = false,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    singleLine: Boolean = false,
    maxLines: Int = if (singleLine) 1 else Int.MAX_VALUE,
    minLines: Int = 1,
    shape: Shape = MaterialTheme.shapes.medium,
    clearable: Boolean = true,
) {
    val clear: (@Composable () -> Unit)? = trailingIcon ?: if (clearable && enabled && !readOnly && value.isNotEmpty() && visualTransformation == VisualTransformation.None) {
        { IconButton({ onValueChange("") }) { Text("✕", color = Muted, fontSize = 16.sp) } }
    } else null
    OutlinedTextField(
        value, onValueChange, modifier, enabled = enabled, readOnly = readOnly, label = label, placeholder = placeholder,
        leadingIcon = leadingIcon, trailingIcon = clear, supportingText = supportingText, isError = isError,
        visualTransformation = visualTransformation, keyboardOptions = keyboardOptions, keyboardActions = keyboardActions,
        singleLine = singleLine, maxLines = maxLines, minLines = minLines, shape = shape,
    )
}

/**
 * A text field with type-ahead: as the farmer types, matching earlier entries drop down in a card attached under
 * the box, and a tap fills it in.
 */
@Composable
fun AutoField(
    value: String,
    onValueChange: (String) -> Unit,
    options: List<String>,
    modifier: Modifier = Modifier,
    label: (@Composable () -> Unit)? = null,
    placeholder: (@Composable () -> Unit)? = null,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
) {
    val typed = value.trim()
    val matches = remember(typed, options) {
        if (typed.isEmpty()) emptyList()
        else options.asSequence().filter { it.isNotBlank() && !it.equals(typed, ignoreCase = true) && it.contains(typed, ignoreCase = true) }
            .sortedBy { if (it.startsWith(typed, ignoreCase = true)) 0 else 1 }.distinctBy { it.lowercase() }.take(5).toList()
    }
    val open = matches.isNotEmpty()
    Column(modifier) {
        InputField(value, onValueChange, Modifier.fillMaxWidth(), label = label, placeholder = placeholder, singleLine = true, keyboardOptions = keyboardOptions,
            shape = if (open) RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp) else MaterialTheme.shapes.medium)
        AnimatedVisibility(open) {
            Surface(shape = RoundedCornerShape(bottomStart = 16.dp, bottomEnd = 16.dp), tonalElevation = 3.dp, shadowElevation = 4.dp, modifier = Modifier.fillMaxWidth()) {
                Column {
                    matches.forEach { opt ->
                        val haptic = LocalHapticFeedback.current
                        Row(Modifier.fillMaxWidth().combinedClickable(onClick = { haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove); onValueChange(opt) })
                            .padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text("↗", color = Muted, fontSize = 14.sp)
                            Spacer(Modifier.width(12.dp))
                            Text(highlighted(opt, typed), fontSize = 15.sp)
                        }
                    }
                }
            }
        }
    }
}

private fun highlighted(name: String, typed: String) = androidx.compose.ui.text.buildAnnotatedString {
    val at = name.indexOf(typed, ignoreCase = true)
    if (at < 0) { append(name); return@buildAnnotatedString }
    append(name.substring(0, at))
    pushStyle(androidx.compose.ui.text.SpanStyle(fontWeight = FontWeight.Bold)); append(name.substring(at, at + typed.length)); pop()
    append(name.substring(at + typed.length))
}

// ---------------------------------------------------------------- loading and empty

/** A soft shimmer sweeping across placeholder shapes, used while content loads. */
@Composable
fun shimmerBrush(): Brush {
    val base = MaterialTheme.colorScheme.surfaceContainerHighest
    val shine = MaterialTheme.colorScheme.surfaceContainerLow
    val x by rememberInfiniteTransition(label = "shimmer").animateFloat(-400f, 1400f, infiniteRepeatable(tween(1300, easing = LinearEasing), RepeatMode.Restart), label = "x")
    return Brush.linearGradient(listOf(base, shine, base), start = Offset(x, 0f), end = Offset(x + 400f, 200f))
}

/** Placeholder cards in the shape of a list, shown while it loads. */
@Composable
fun Loading(rows: Int = 5) {
    val brush = shimmerBrush()
    Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        repeat(rows) {
            Row(Modifier.fillMaxWidth().clip(MaterialTheme.shapes.large).background(MaterialTheme.colorScheme.surfaceContainerLow).padding(16.dp),
                verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(44.dp).clip(CircleShape).background(brush))
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    Box(Modifier.fillMaxWidth(0.6f).height(14.dp).clip(RoundedCornerShape(7.dp)).background(brush))
                    Spacer(Modifier.height(8.dp))
                    Box(Modifier.fillMaxWidth(0.9f).height(10.dp).clip(RoundedCornerShape(5.dp)).background(brush))
                }
            }
        }
    }
}

/** A friendly empty state: a large icon in a tinted circle, a short message and one clear next step. */
@Composable
fun EmptyState(icon: String, text: String, action: String? = null, onAction: (() -> Unit)? = null) {
    Column(Modifier.fillMaxWidth().padding(horizontal = 32.dp, vertical = 28.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(88.dp).clip(CircleShape).background(MaterialTheme.colorScheme.secondaryContainer), contentAlignment = Alignment.Center) {
            Text(icon, fontSize = 40.sp)
        }
        Spacer(Modifier.height(16.dp))
        Text(text, style = MaterialTheme.typography.bodyLarge, color = Muted, textAlign = TextAlign.Center)
        if (action != null && onAction != null) {
            Spacer(Modifier.height(16.dp))
            Button(onAction, shape = CircleShape) { Text(action) }
        }
    }
}

// ---------------------------------------------------------------- gestures

/** A light tap of the phone's vibration motor, for key actions. */
@Composable
fun rememberHaptic(): (HapticFeedbackType) -> Unit {
    val h = LocalHapticFeedback.current
    return remember(h) { { type -> h.performHapticFeedback(type) } }
}

/**
 * A list row that can be swiped: right for [startAction] (e.g. Done), left for [endAction] (e.g. Delete). The row
 * slides off over a coloured background with the action's icon; the caller shows Undo.
 */
@Composable
fun SwipeRow(
    key: Any,
    startAction: SwipeAction?,
    endAction: SwipeAction?,
    content: @Composable () -> Unit,
) {
    val haptic = LocalHapticFeedback.current
    val state = rememberSwipeToDismissBoxState(positionalThreshold = { it * 0.35f })
    LaunchedEffect(state.currentValue, key) {
        when (state.currentValue) {
            SwipeToDismissBoxValue.StartToEnd -> { haptic.performHapticFeedback(HapticFeedbackType.LongPress); startAction?.run?.invoke(); state.snapTo(SwipeToDismissBoxValue.Settled) }
            SwipeToDismissBoxValue.EndToStart -> { haptic.performHapticFeedback(HapticFeedbackType.LongPress); endAction?.run?.invoke(); state.snapTo(SwipeToDismissBoxValue.Settled) }
            else -> {}
        }
    }
    SwipeToDismissBox(
        state,
        enableDismissFromStartToEnd = startAction != null,
        enableDismissFromEndToStart = endAction != null,
        backgroundContent = {
            val dir = state.dismissDirection
            val action = if (dir == SwipeToDismissBoxValue.StartToEnd) startAction else if (dir == SwipeToDismissBoxValue.EndToStart) endAction else null
            val bg by animateColorAsState(action?.color ?: Color.Transparent, label = "swipe")
            val grow by animateFloatAsState(if (state.targetValue != SwipeToDismissBoxValue.Settled) 1.25f else 0.9f, spring(Spring.DampingRatioMediumBouncy), label = "icon")
            Row(Modifier.fillMaxSize().padding(horizontal = 16.dp, vertical = 6.dp).clip(MaterialTheme.shapes.large).background(bg).padding(horizontal = 24.dp),
                horizontalArrangement = if (dir == SwipeToDismissBoxValue.StartToEnd) Arrangement.Start else Arrangement.End, verticalAlignment = Alignment.CenterVertically) {
                if (action != null) Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(action.icon, fontSize = 22.sp, modifier = Modifier.scale(grow))
                    Text(action.label, color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                }
            }
        },
    ) { content() }
}

class SwipeAction(val icon: String, val label: String, val color: Color, val run: () -> Unit)

/**
 * Tap opens, long-press starts selecting (with a buzz). While selecting, a tap toggles. [selected] draws the
 * check and tint.
 */
@OptIn(ExperimentalFoundationApi::class)
fun Modifier.selectableRow(selecting: Boolean, onOpen: () -> Unit, onToggle: () -> Unit, haptic: (HapticFeedbackType) -> Unit): Modifier =
    this.combinedClickable(
        onClick = { if (selecting) { haptic(HapticFeedbackType.TextHandleMove); onToggle() } else onOpen() },
        onLongClick = { haptic(HapticFeedbackType.LongPress); onToggle() },
    )

/** The round check shown on a selected row, springing in. */
@Composable
fun SelectCheck(selected: Boolean, selecting: Boolean) {
    AnimatedVisibility(selecting, enter = scaleIn(spring(Spring.DampingRatioMediumBouncy)) + fadeIn(), exit = scaleOut() + fadeOut()) {
        val bg by animateColorAsState(if (selected) MaterialTheme.colorScheme.primary else Color.Transparent, label = "check")
        Box(Modifier.padding(end = 10.dp).size(26.dp).clip(CircleShape).background(bg)
            .then(if (!selected) Modifier.background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)) else Modifier),
            contentAlignment = Alignment.Center) {
            if (selected) Text("✓", color = MaterialTheme.colorScheme.onPrimary, fontWeight = FontWeight.Bold, fontSize = 15.sp)
        }
    }
}

// ---------------------------------------------------------------- list cards

/**
 * A list row as a soft card. Tap opens it; long-press (with a buzz) starts selecting, and then taps add or remove
 * rows. [scope] names the list, [all] is every id in it, [actions] are what the selection bar offers.
 */
@Composable
fun ListCard(
    scope: String,
    id: String,
    all: List<String>,
    actions: List<BulkAction>,
    onOpen: () -> Unit,
    content: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit,
) {
    val haptic = rememberHaptic()
    val selecting = Ui.selecting && Ui.selectScope == scope
    val picked = Ui.isSelected(scope, id)
    val bg by animateColorAsState(if (picked) MaterialTheme.colorScheme.secondaryContainer else CardBg, label = "card")
    val shrink by animateFloatAsState(if (picked) 0.97f else 1f, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessMedium), label = "pick")
    Surface(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).scale(shrink), shape = MaterialTheme.shapes.large, color = bg,
        contentColor = if (picked) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onSurface) {
        Row(Modifier.fillMaxWidth().selectableRow(selecting, onOpen, { Ui.toggle(scope, id, actions, all) }, haptic).padding(16.dp),
            verticalAlignment = Alignment.CenterVertically) {
            SelectCheck(picked, selecting)
            content()
        }
    }
}

/** Opens the phone's share sheet with plain text (WhatsApp, SMS, email…). */
fun shareText(ctx: android.content.Context, title: String, lines: List<String>) {
    val send = android.content.Intent(android.content.Intent.ACTION_SEND).setType("text/plain")
        .putExtra(android.content.Intent.EXTRA_SUBJECT, title)
        .putExtra(android.content.Intent.EXTRA_TEXT, (listOf(title, "") + lines).joinToString("\n"))
    runCatching { ctx.startActivity(android.content.Intent.createChooser(send, title).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)) }
}
