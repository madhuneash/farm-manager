package app.farmmanager

import androidx.compose.ui.platform.testTag
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.selection.toggleable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ModalBottomSheetProperties
import androidx.compose.material3.SheetValue
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.ui.draw.clipToBounds
import kotlinx.coroutines.launch
import kotlin.math.roundToInt
import kotlin.math.abs
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.runtime.setValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.DisposableEffect
import androidx.compose.material3.ProvideTextStyle
import androidx.compose.material3.Icon
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material.icons.rounded.NorthWest
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.Icons
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.clickable
import androidx.compose.animation.core.Animatable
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
import androidx.compose.material3.ExposedDropdownMenu
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.IconButton
import androidx.compose.material3.rememberModalBottomSheetState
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
import androidx.compose.ui.platform.LocalWindowInfo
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
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun FormSheet(
    onDismissRequest: () -> Unit,
    confirmButton: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    dismissButton: (@Composable () -> Unit)? = null,
    title: (@Composable () -> Unit)? = null,
    text: (@Composable () -> Unit)? = null,
) {
    val form = remember { FormState() }
    // The form can't be dragged away. Back and a tap outside close it at once only while nothing was filled in.
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true, confirmValueChange = { it != SheetValue.Hidden || !form.touched || run { form.asking = true; false } })
    ModalBottomSheet(
        onDismissRequest = onDismissRequest, sheetState = state, modifier = modifier, containerColor = Palette.Deep, contentColor = Palette.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp), dragHandle = null, sheetGesturesEnabled = false,
        properties = ModalBottomSheetProperties(shouldDismissOnBackPress = false),
    ) {
        BackHandler { if (form.touched) form.asking = true else onDismissRequest() }
        if (form.asking) LeaveForm({ form.asking = false }) { form.asking = false; form.touched = false; onDismissRequest() }
        CompositionLocalProvider(LocalForm provides form) {
        // On a phone on its side the keyboard leaves room for one box only: the title and buttons come back when it closes.
        val room = (Ui.searching || isShort()) && WindowInsets.isImeVisible
        Column(Modifier.fillMaxWidth().imePadding().navigationBarsPadding().padding(start = 20.dp, end = 20.dp, top = if (room) 8.dp else 20.dp, bottom = if (room) 4.dp else 16.dp)) {
            if (!room) title?.let {
                ProvideTextStyle(MaterialTheme.typography.headlineSmall) { it() }
                Spacer(Modifier.height(16.dp))
            }
            text?.let {
                ProvideTextStyle(MaterialTheme.typography.bodyLarge) { Box(Modifier.weight(1f, fill = false)) { it() } }
            }
            if (!room) Spacer(Modifier.height(16.dp))
            // Side by side where they fit, one under the other where they don't.
            if (!room) FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End), itemVerticalAlignment = Alignment.Top) {
                dismissButton?.invoke()
                confirmButton()
            }
        }
        }
    }
}

/** Whether anything was filled in on a form, and whether it is asking before it closes. */
class FormState {
    var touched by mutableStateOf(false)
    var asking by mutableStateOf(false)
}

/** The form a field or chip is on, if it is on one. */
val LocalForm = compositionLocalOf<FormState?> { null }

/** Notes that something was entered: in the form, or on the page itself where there is none. */
internal fun FormState?.touch() { if (this != null) touched = true else Ui.typed = true }

/** Asked when a half-filled form is about to close. */
@Composable
private fun LeaveForm(stay: () -> Unit, leave: () -> Unit) = AlertDialog(
    onDismissRequest = stay, containerColor = Palette.CardHigh, titleContentColor = Palette.Text, textContentColor = Palette.Text,
    title = { Text(t("Close without saving?")) },
    text = { Text(t("What you filled in here will be lost.")) },
    confirmButton = { PopButton(stay) { ButtonText(t("Keep editing")) } },
    dismissButton = { TextButton(leave) { ButtonText(t("Close"), color = Bad) } },
)

/** Words typed on a page rather than a form: they are still there after going to another page and back. */
object Drafts {
    private val kept = mutableStateMapOf<String, String>()
    operator fun get(key: String) = kept[key].orEmpty()
    operator fun set(key: String, words: String) { if (words.isEmpty()) kept.remove(key) else kept[key] = words }
}

// ---------------------------------------------------------------- text fields

/**
 * An outlined text field with a floating label, soft 16dp corners and a clear (✕) button while it has text.
 * Takes OutlinedTextField's arguments. With [picks], the kind of answer, it is a drop-down of the usual answers with
 * the box also takes anything typed; [first] holds answers of this very form, which come before them.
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
    picks: String = "",
    first: List<String> = emptyList(),
) {
    val form = LocalForm.current
    // In every amount box a second decimal point replaces the first.
    val change: (String) -> Unit = if (keyboardOptions.keyboardType == KeyboardType.Decimal) { new -> form.touch(); onValueChange(oneDecimal(value, new)) } else { new -> if (new != value) form.touch(); onValueChange(new) }
    val list = if (picks.isEmpty()) emptyList() else offered(first, Picks.of(picks), keyboardOptions.keyboardType)
    if (list.isNotEmpty()) return PickOrType(list, keepsEnglish(picks), value, change, modifier, enabled, label, supportingText, isError, keyboardOptions, keyboardActions)
    val clear: (@Composable () -> Unit)? = trailingIcon ?: if (clearable && enabled && !readOnly && value.isNotEmpty() && visualTransformation == VisualTransformation.None) {
        { IconButton({ onValueChange("") }) { Icon(Icons.Rounded.Close, t("Clear"), tint = Muted) } }
    } else null
    OutlinedTextField(
        value, change, modifier, enabled = enabled, readOnly = readOnly, label = label, placeholder = placeholder,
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
    picks: String = "",
) {
    if (picks.isNotEmpty() && Picks.of(picks).isNotEmpty()) return InputField(value, onValueChange, modifier, label = label, singleLine = true, keyboardOptions = keyboardOptions, picks = picks, first = options.filter { it.isNotBlank() }.distinct())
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
            Surface(shape = RoundedCornerShape(bottomStart = 16.dp, bottomEnd = 16.dp), color = Palette.CardHigh, contentColor = Palette.Text, modifier = Modifier.fillMaxWidth()) {
                Column {
                    matches.forEach { opt ->
                        val haptic = LocalHapticFeedback.current
                        Row(Modifier.fillMaxWidth().combinedClickable(onClick = { haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove); onValueChange(opt) })
                            .padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                            Icon(Icons.Rounded.NorthWest, null, Modifier.size(16.dp), tint = Muted)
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
    val shine = Look.card
    val x by rememberInfiniteTransition(label = "shimmer").animateFloat(-400f, 1400f, infiniteRepeatable(tween(1300, easing = LinearEasing), RepeatMode.Restart), label = "x")
    return Brush.linearGradient(listOf(base, shine, base), start = Offset(x, 0f), end = Offset(x + 400f, 200f))
}

/** Placeholder cards in the shape of a list, shown while it loads. */
@Composable
fun Loading(rows: Int = 5) {
    val brush = shimmerBrush()
    Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        repeat(rows) {
            Row(Modifier.fillMaxWidth().card().padding(16.dp),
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
        Box(Modifier.size(88.dp).clip(CircleShape).background(Palette.CardHigh), contentAlignment = Alignment.Center) {
            Text(icon, fontSize = 40.sp)
        }
        Spacer(Modifier.height(16.dp))
        Text(text, style = MaterialTheme.typography.bodyLarge, color = Muted, textAlign = TextAlign.Center)
        if (action != null && onAction != null) {
            Spacer(Modifier.height(16.dp))
            PopButton(onAction) { ButtonText(action) }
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
 * What a swipe offers. With [ask] set, tapping the button asks that question first and only [yes] does it; without
 * it, [run] opens a form that asks for itself.
 */
class SwipeAction(val icon: String, val label: String, val color: Color, val ask: String? = null, val yes: String = label, val run: () -> Unit)

/**
 * A list row that can be swiped: right for [startAction], left for [endAction]. A swipe does nothing by itself: the
 * row stops beside a button, and only a tap on that button goes on. A tap on the row, or opening another, closes it.
 */
@Composable
fun SwipeRow(key: Any, startAction: SwipeAction?, endAction: SwipeAction?, content: @Composable () -> Unit) {
    val haptic = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    val offset = remember(key) { Animatable(0f) }
    val full = with(LocalDensity.current) { 104.dp.toPx() }
    val mine = remember(key) { Any() }
    val side = LocalSideSwipe.current
    val glide = LocalGlide.current
    val wide = LocalWindowInfo.current.containerSize.width
    var travel by remember(key) { mutableFloatStateOf(0f) }
    var asking by remember(key) { mutableStateOf<SwipeAction?>(null) }
    suspend fun settle(to: Float) { offset.animateTo(to, spring(Spring.DampingRatioNoBouncy, Spring.StiffnessMediumLow)) }
    LaunchedEffect(Ui.openRow, Ui.selecting) { if (offset.value != 0f && (Ui.openRow !== mine || Ui.selecting)) settle(0f) }
    DisposableEffect(key) { onDispose { if (Ui.openRow === mine) Ui.openRow = null } }
    fun act(a: SwipeAction) { Ui.openRow = null; scope.launch { settle(0f) }; if (a.ask != null) asking = a else a.run() }
    // Screen readers get the same actions in their menu, without a swipe.
    val spokenActions = listOfNotNull(startAction, endAction).map { a -> CustomAccessibilityAction(a.label) { act(a); true } }
    Box(Modifier.fillMaxWidth().clipToBounds().semantics { if (spokenActions.isNotEmpty()) customActions = spokenActions }.draggable(
        rememberDraggableState { by ->
            travel += by
            val low = if (endAction != null) -full else 0f
            val high = if (startAction != null) full else 0f
            scope.launch { offset.snapTo((offset.value + by).coerceIn(low, high)) }
        },
        Orientation.Horizontal, enabled = !Ui.selecting && (startAction != null || endAction != null),
        onDragStarted = { travel = 0f },
        onDragStopped = {
            // A short swipe shows the button. A long one, past the middle of the screen, or one towards a side without a button changes the tab.
            val by = if (travel < 0) 1 else -1
            val long = abs(travel) > wide * 0.5f || abs(travel) > full * 0.6f && (if (by > 0) endAction else startAction) == null
            val go = if (long && offset.value.let { it == 0f || (it < 0) == (by > 0) }) side?.step(by) else null
            if (go != null && glide != null) {
                if (Ui.openRow === mine) Ui.openRow = null
                glide.start(go) { side!! }; glide.release(0f, true) // the page takes the row along as it stands
                offset.snapTo(0f)
                return@draggable
            }
            val open = abs(offset.value) > full * 0.35f
            if (open) { haptic.performHapticFeedback(HapticFeedbackType.SegmentTick); Ui.openRow = mine }
            else if (Ui.openRow === mine) Ui.openRow = null
            settle(if (!open) 0f else if (offset.value > 0) full else -full)
        },
    )) {
        val right = offset.value > 0
        val action = if (right) startAction else if (offset.value < 0) endAction else null
        if (action != null) Box(Modifier.matchParentSize().padding(horizontal = 16.dp, vertical = 6.dp)) {
            val shown = with(LocalDensity.current) { abs(offset.value).toDp() }
            // Dark words on a pale button, white on a deep one.
            val on = if (action.color.compositeOver(MaterialTheme.colorScheme.background).luminance() > 0.35f) Color(0xFF0A1128) else Color.White
            Column(Modifier.align(if (right) Alignment.CenterStart else Alignment.CenterEnd).width((shown - 8.dp).coerceAtLeast(0.dp)).fillMaxHeight()
                .clip(MaterialTheme.shapes.medium).background(action.color).clickable(role = Role.Button) { act(action) },
                horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
                Text(action.icon, fontSize = 20.sp, maxLines = 1, softWrap = false)
                // Words only once the button is open: until then there is no room for them.
                if (abs(offset.value) > full * 0.9f) FitText(action.label, color = on, style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(horizontal = 6.dp))
            }
        }
        Box(Modifier.offset { IntOffset(offset.value.roundToInt(), 0) }) {
            content()
            if (offset.value != 0f) Box(Modifier.matchParentSize().clickable(remember { MutableInteractionSource() }, indication = null) {
                Ui.openRow = null; scope.launch { settle(0f) }
            })
        }
    }
    asking?.let { a ->
        FormSheet({ asking = null }, title = { Text(a.ask!!) },
            confirmButton = { PopButton({ asking = null; a.run() }, danger = a.color == Palette.Red) { ButtonText(a.yes) } },
            dismissButton = { TextButton({ asking = null }) { ButtonText(t("No")) } })
    }
}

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
        val bg by animateColorAsState(if (selected) Palette.Platinum else Palette.CardHigh, label = "check")
        Box(Modifier.padding(end = 10.dp).size(26.dp).clip(CircleShape).background(bg), contentAlignment = Alignment.Center) {
            if (selected) Icon(Icons.Rounded.Check, t("Selected"), Modifier.size(18.dp), tint = Palette.OnPlatinum)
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
    val bg by animateColorAsState(if (picked) Palette.CardHigh else CardBg, label = "card")
    val shrink by animateFloatAsState(if (picked) 0.97f else 1f, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessMedium), label = "pick")
    // A picked row gets a bright silver edge.
    Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).scale(shrink)
        .silverCard(bg, if (picked) Palette.EdgeBright else Palette.Edge, MaterialTheme.shapes.large, if (picked) 2.dp else 1.dp)
        .selectableRow(selecting, onOpen, { Ui.toggle(scope, id, actions, all) }, haptic).padding(16.dp),
        verticalAlignment = Alignment.CenterVertically) {
        SelectCheck(picked, selecting)
        content()
    }
}

/** The arrow at the end of a row that opens a page. */
@Composable
fun Chevron() = Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = Muted)

/** Opens the phone's share sheet with plain text (WhatsApp, SMS, email…). */
fun shareText(ctx: android.content.Context, title: String, lines: List<String>) {
    val send = android.content.Intent(android.content.Intent.ACTION_SEND).setType("text/plain")
        .putExtra(android.content.Intent.EXTRA_SUBJECT, title)
        .putExtra(android.content.Intent.EXTRA_TEXT, (listOf(title, "") + lines).joinToString("\n"))
    runCatching { ctx.startActivity(android.content.Intent.createChooser(send, title).addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)) }
}

/** One entry of a [PickField]. Entries of the same [group] stand together under its name. */
class Choice(val id: String, val words: String, val group: String = "")

/** A field that opens a drop-down list to choose from. */
@OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
@Composable
fun PickField(label: String, chosen: String, choices: List<Choice>, modifier: Modifier = Modifier, onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val form = LocalForm.current
    androidx.compose.material3.ExposedDropdownMenuBox(open, { open = it }, modifier) {
        InputField(choices.firstOrNull { it.id == chosen }?.words.orEmpty(), {}, Modifier.fillMaxWidth().menuAnchor(androidx.compose.material3.ExposedDropdownMenuAnchorType.PrimaryNotEditable), readOnly = true,
            label = { Text(label) }, trailingIcon = { androidx.compose.material3.ExposedDropdownMenuDefaults.TrailingIcon(open) })
        ExposedDropdownMenu(open, { open = false }, shape = MaterialTheme.shapes.medium) {
            choices.forEachIndexed { i, c ->
                if (c.group.isNotEmpty() && choices.getOrNull(i - 1)?.group != c.group) MicroHeader(c.group, Modifier.padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 4.dp))
                androidx.compose.material3.DropdownMenuItem({ Text(c.words, fontWeight = if (c.id == chosen) FontWeight.Bold else null) }, { open = false; form.touch(); onPick(c.id) },
                    trailingIcon = if (c.id == chosen) { { Text("✓") } } else null)
            }
        }
    }
}

/** A tick box with its words: the box on the page's left margin, level with the first line, and the whole row can be tapped. */
@Composable
fun TickRow(on: Boolean, onChange: (Boolean) -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit) {
    val style = androidx.compose.material3.LocalTextStyle.current
    val line = with(androidx.compose.ui.platform.LocalDensity.current) { if (style.lineHeight.isSp && style.fontSize.isSp) style.fontSize.toDp() * (style.lineHeight.value / style.fontSize.value) else 24.sp.toDp() } // large text grows its lines with the letters, not as 24.sp would grow
    androidx.compose.foundation.layout.Box(modifier.fillMaxWidth().toggleable(on, enabled = enabled, role = androidx.compose.ui.semantics.Role.Checkbox, onValueChange = onChange)
        .heightIn(min = 48.dp).padding(vertical = 6.dp), Alignment.CenterStart) {
        Row(verticalAlignment = Alignment.Top) {
            androidx.compose.foundation.layout.Box(Modifier.height(line).testTag("tick"), Alignment.Center) { androidx.compose.material3.Checkbox(on, null, Modifier.offset(x = (-2).dp), enabled) }
            androidx.compose.foundation.layout.Spacer(Modifier.width(10.dp))
            androidx.compose.foundation.layout.Column(Modifier.weight(1f), content = content)
        }
    }
}
