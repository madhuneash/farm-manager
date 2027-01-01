package app.farmshop

import androidx.compose.foundation.selection.toggleable
import android.graphics.BitmapFactory
import android.util.LruCache
import androidx.compose.animation.core.*
import androidx.compose.foundation.*
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.*
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.withContext
import org.json.JSONObject

// The shop's look, the same as its website: warm paper, deep leaf green and the farm's own stickers.

private val Light = lightColorScheme(primary = Color(0xFF1F5134), onPrimary = Color.White, primaryContainer = Color(0xFFE6F0E3), onPrimaryContainer = Color(0xFF14371F),
    secondary = Color(0xFF2F7A4C), onSecondary = Color.White, secondaryContainer = Color(0xFFD9EAD5), onSecondaryContainer = Color(0xFF14371F),
    tertiary = Color(0xFF7A5200), onTertiary = Color.White, tertiaryContainer = Color(0xFFFFE9B8), onTertiaryContainer = Color(0xFF4A3100),
    error = Color(0xFFB3301F), onError = Color.White, errorContainer = Color(0xFFFDEAE6), onErrorContainer = Color(0xFF7A1C10),
    background = Color(0xFFFAF7F0), onBackground = Color(0xFF1C2B20), surface = Color(0xFFFAF7F0), onSurface = Color(0xFF1C2B20), surfaceVariant = Color(0xFFEEF0E6), onSurfaceVariant = Color(0xFF56645A),
    outline = Color(0xFF87958B), outlineVariant = Color(0xFFDFE3D6), surfaceContainerLowest = Color.White, surfaceContainerLow = Color.White, surfaceContainer = Color(0xFFF1F2E8), surfaceContainerHigh = Color(0xFFEAEDE1), surfaceContainerHighest = Color(0xFFE2E7D9),
    inverseSurface = Color(0xFF26352A), inverseOnSurface = Color(0xFFF1F5EE), inversePrimary = Color(0xFF9FD6AE))
private val Dark = darkColorScheme(primary = Color(0xFF9FD6AE), onPrimary = Color(0xFF0B2E18), primaryContainer = Color(0xFF25482F), onPrimaryContainer = Color(0xFFD3EFD8),
    secondary = Color(0xFF8CC99D), onSecondary = Color(0xFF0B2E18), secondaryContainer = Color(0xFF2B4A34), onSecondaryContainer = Color(0xFFD3EFD8),
    tertiary = Color(0xFFF2C766), onTertiary = Color(0xFF3A2700), tertiaryContainer = Color(0xFF4F3A0C), onTertiaryContainer = Color(0xFFFFE3A3),
    error = Color(0xFFFFB4A6), onError = Color(0xFF5C1107), errorContainer = Color(0xFF5A221A), onErrorContainer = Color(0xFFFFDAD3),
    background = Color(0xFF0F1711), onBackground = Color(0xFFE8EEE6), surface = Color(0xFF0F1711), onSurface = Color(0xFFE8EEE6), surfaceVariant = Color(0xFF26332A), onSurfaceVariant = Color(0xFFA9B8AD),
    outline = Color(0xFF74847A), outlineVariant = Color(0xFF314036), surfaceContainerLowest = Color(0xFF0B120D), surfaceContainerLow = Color(0xFF18221B), surfaceContainer = Color(0xFF1C2820), surfaceContainerHigh = Color(0xFF233128), surfaceContainerHighest = Color(0xFF2C3B31),
    inverseSurface = Color(0xFFE2EADF), inverseOnSurface = Color(0xFF1C2B20), inversePrimary = Color(0xFF1F5134))

val Muted: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onSurfaceVariant
val Bad: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.error
val Good: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.secondary

/** The stickers' font has only pictures in it, so letters still come from the phone. It is named once, as an ordinary weight: Android then makes the bold ones from it, and takes bold letters to go with them. */
private val Stickers = FontFamily(Font(R.font.stickers))
private fun type(size: Int, line: Int, weight: FontWeight = FontWeight.Normal) = TextStyle(fontFamily = Stickers, fontSize = size.sp, lineHeight = line.sp, fontWeight = weight, fontFeatureSettings = "tnum")
private val Letters = Typography(displaySmall = type(32, 38, FontWeight.Bold), headlineMedium = type(26, 32, FontWeight.Bold), headlineSmall = type(22, 28, FontWeight.Bold), titleLarge = type(20, 26, FontWeight.Bold),
    titleMedium = type(16, 22, FontWeight.SemiBold), titleSmall = type(14, 20, FontWeight.SemiBold), bodyLarge = type(16, 24), bodyMedium = type(14, 20), bodySmall = type(13, 18), labelLarge = type(14, 20, FontWeight.SemiBold), labelMedium = type(12, 16, FontWeight.SemiBold), labelSmall = type(11, 16, FontWeight.SemiBold))

@Composable
fun ShopTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) =
    MaterialTheme(if (dark) Dark else Light, shapes = Shapes(RoundedCornerShape(8.dp), RoundedCornerShape(12.dp), RoundedCornerShape(16.dp), RoundedCornerShape(20.dp), RoundedCornerShape(28.dp)), typography = Letters) {
        CompositionLocalProvider(LocalContentColor provides MaterialTheme.colorScheme.onSurface, content = content)
    }

/** One line of words, drawn smaller when the room is tight, never cut. */
@Composable
fun OneLine(text: String, modifier: Modifier = Modifier, style: TextStyle = LocalTextStyle.current, color: Color = Color.Unspecified) =
    Text(text, modifier, color, style = style, maxLines = 1, softWrap = false, textAlign = TextAlign.Center,
        autoSize = TextAutoSize.StepBased(minFontSize = 6.sp, maxFontSize = style.fontSize, stepSize = 0.5.sp))

/** The main button: a face that presses into the block behind it. */
@Composable
fun PopButton(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    val touch = remember { MutableInteractionSource() }
    val pressed by touch.collectIsPressedAsState()
    val haptic = LocalHapticFeedback.current
    val sink by animateDpAsState(if (pressed) 4.dp else 0.dp, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessHigh), label = "sink")
    val squeeze by animateFloatAsState(if (pressed) 0.97f else 1f, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessHigh), label = "squeeze")
    LaunchedEffect(pressed) { if (pressed) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove) }
    val scheme = MaterialTheme.colorScheme; val shape = RoundedCornerShape(14.dp)
    Box(modifier.scale(squeeze).padding(end = 4.dp, bottom = 4.dp), propagateMinConstraints = true) {
        if (enabled) Box(Modifier.matchParentSize().offset(4.dp, 4.dp).clip(shape).background(scheme.primary.copy(alpha = 0.35f)))
        Box(Modifier.offset { IntOffset(sink.roundToPx(), sink.roundToPx()) }.clip(shape).background(if (enabled) scheme.primary else scheme.surfaceContainerHighest)
            .clickable(touch, null, enabled, role = Role.Button, onClick = onClick).heightIn(min = 48.dp).padding(horizontal = 14.dp, vertical = 12.dp), Alignment.Center) {
            OneLine(text, style = MaterialTheme.typography.labelLarge, color = if (enabled) scheme.onPrimary else Muted)
        }
    }
}

@Composable
fun QuietButton(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    val shape = RoundedCornerShape(14.dp)
    Box(modifier.clip(shape).border(1.dp, MaterialTheme.colorScheme.outline, shape).clickable(enabled, role = Role.Button, onClick = onClick).heightIn(min = 48.dp).padding(horizontal = 14.dp, vertical = 12.dp), Alignment.Center) {
        OneLine(text, style = MaterialTheme.typography.labelLarge, color = if (enabled) MaterialTheme.colorScheme.primary else Muted)
    }
}

/** Buttons side by side where their words fit, else one under the other. */
@Composable
fun Buttons(modifier: Modifier = Modifier, content: @Composable () -> Unit) = androidx.compose.ui.layout.Layout(content, modifier.fillMaxWidth()) { all, c ->
    val gap = 8.dp.roundToPx(); val each = (c.maxWidth - gap * (all.size - 1)) / maxOf(1, all.size)
    val abreast = all.all { it.maxIntrinsicWidth(androidx.compose.ui.unit.Constraints.Infinity) <= each }
    val put = all.map { it.measure(androidx.compose.ui.unit.Constraints.fixedWidth(if (abreast) each else c.maxWidth)) }
    layout(c.maxWidth, if (abreast) put.maxOfOrNull { it.height } ?: 0 else put.sumOf { it.height } + gap * (put.size - 1).coerceAtLeast(0)) {
        var at = 0
        put.forEach { if (abreast) { it.place(at, 0); at += each + gap } else { it.place(0, at); at += it.height + gap } }
    }
}

@Composable
fun Card(modifier: Modifier = Modifier, onClick: (() -> Unit)? = null, color: Color = MaterialTheme.colorScheme.surfaceContainerLow, content: @Composable ColumnScope.() -> Unit) =
    Surface(modifier.fillMaxWidth(), MaterialTheme.shapes.large, color, MaterialTheme.colorScheme.onSurface, border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant)) {
        Column((if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier).padding(16.dp), Arrangement.spacedBy(10.dp), content = content)
    }

@Composable
fun Heading(text: String, modifier: Modifier = Modifier, style: TextStyle = MaterialTheme.typography.titleLarge) = Text(text, modifier.semantics { heading() }, style = style)
@Composable
fun Small(text: String, modifier: Modifier = Modifier, color: Color = Muted) = Text(text, modifier, color, style = MaterialTheme.typography.bodySmall)

@Composable
fun Tag(text: String, sun: Boolean = false, bad: Boolean = false) {
    val s = MaterialTheme.colorScheme
    Text(text, Modifier.clip(CircleShape).background(if (bad) s.errorContainer else if (sun) s.tertiaryContainer else s.primaryContainer).padding(horizontal = 10.dp, vertical = 3.dp),
        if (bad) s.onErrorContainer else if (sun) s.onTertiaryContainer else s.onPrimaryContainer, style = MaterialTheme.typography.labelMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
}

@Composable
fun Chip(text: String, on: Boolean, onClick: () -> Unit) {
    val s = MaterialTheme.colorScheme; val haptic = LocalHapticFeedback.current
    Box(Modifier.minimumInteractiveComponentSize().clip(CircleShape).background(if (on) s.primary else s.surfaceContainerLow).border(1.dp, if (on) s.primary else s.outlineVariant, CircleShape)
        .selectable(on, role = Role.Tab) { haptic.performHapticFeedback(HapticFeedbackType.SegmentTick); onClick() }.padding(horizontal = 14.dp, vertical = 8.dp), Alignment.Center) {
        OneLine(text, style = MaterialTheme.typography.labelLarge, color = if (on) s.onPrimary else s.onSurface)
    }
}

/** A label at one edge and its amount at the other, the amount whole. */
@Composable
fun Line(label: String, value: String, strong: Boolean = false) = Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
    val style = if (strong) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyMedium
    Text(label, Modifier.weight(1f), style = style)
    Text(value, style = style, maxLines = 1, softWrap = false)
}

/** What the farm or the shop says about something, name above and value below. */
@Composable
fun Facts(list: List<JSONObject>) = Column {
    list.forEachIndexed { i, f ->
        if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Column(Modifier.fillMaxWidth().padding(vertical = 8.dp)) { Small(f.str("label")); Text(f.str("value"), style = MaterialTheme.typography.bodyMedium) }
    }
}

@Composable
fun Field(label: String, value: String, onChange: (String) -> Unit, modifier: Modifier = Modifier, type: KeyboardType = KeyboardType.Text, secret: Boolean = false, last: Boolean = false, lines: Int = 1,
          fill: androidx.compose.ui.autofill.ContentType? = null, onDone: () -> Unit = {}) {
    val focus = androidx.compose.ui.platform.LocalFocusManager.current
    OutlinedTextField(value, onChange, modifier.fillMaxWidth().then(if (fill != null) Modifier.semantics { this[androidx.compose.ui.semantics.SemanticsProperties.ContentType] = fill } else Modifier), label = { Text(label) }, singleLine = lines == 1, maxLines = lines, shape = MaterialTheme.shapes.medium,
        visualTransformation = if (secret) PasswordVisualTransformation() else VisualTransformation.None,
        trailingIcon = if (value.isEmpty() || secret) null else ({ IconButton({ onChange("") }) { Icon(Icons.Default.Close, "Clear $label") } }),
        keyboardOptions = KeyboardOptions(keyboardType = if (secret) KeyboardType.Password else type, imeAction = if (last) ImeAction.Done else ImeAction.Next,
            capitalization = if (secret || type != KeyboardType.Text) KeyboardCapitalization.None else KeyboardCapitalization.Sentences),
        keyboardActions = KeyboardActions(onNext = { focus.moveFocus(androidx.compose.ui.focus.FocusDirection.Next) }, onDone = { focus.clearFocus(); onDone() }))
}

/** How tall one line is on the screen. Large text grows its lines with the letters, not as the line height alone would grow. */
internal fun androidx.compose.ui.unit.Density.lineOf(style: androidx.compose.ui.text.TextStyle) =
    if (style.lineHeight.isSp && style.fontSize.isSp) style.fontSize.toDp() * (style.lineHeight.value / style.fontSize.value) else 24.sp.toDp()

/** A tick box or radio button with its words: the mark on the left margin and level with the first line. */
@Composable
fun MarkRow(modifier: Modifier, mark: @Composable () -> Unit, content: @Composable () -> Unit) {
    val style = LocalTextStyle.current
    val line = with(androidx.compose.ui.platform.LocalDensity.current) { lineOf(style) }
    Box(modifier.fillMaxWidth().heightIn(min = 48.dp).padding(vertical = 6.dp), Alignment.CenterStart) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
            Box(Modifier.height(line).offset((-2).dp), Alignment.Center) { mark() }
            Spacer(Modifier.width(10.dp)); Box(Modifier.weight(1f)) { content() }
        }
    }
}

@Composable
fun Tick(on: Boolean, onChange: (Boolean) -> Unit, content: @Composable () -> Unit) =
    MarkRow(Modifier.toggleable(on, role = Role.Checkbox, onValueChange = onChange), { Checkbox(on, null) }, content)

/** A sheet from the bottom that stays above the keyboard. A firm one is left only by its own buttons. */
@Composable
fun Sheet(title: String, firm: Boolean = false, onClose: () -> Unit, content: @Composable ColumnScope.() -> Unit) {
    val state = rememberModalBottomSheetState(skipPartiallyExpanded = true, confirmValueChange = { !firm || it != SheetValue.Hidden })
    ModalBottomSheet({ if (!firm) onClose() }, sheetState = state, sheetMaxWidth = 640.dp, containerColor = MaterialTheme.colorScheme.surface, dragHandle = if (firm) null else ({ BottomSheetDefaults.DragHandle() }),
        properties = ModalBottomSheetProperties(shouldDismissOnBackPress = !firm)) {
        Column(Modifier.fillMaxWidth().imePadding().verticalScroll(rememberScrollState()).padding(start = 16.dp, end = 16.dp, top = if (firm) 20.dp else 0.dp, bottom = 20.dp), Arrangement.spacedBy(12.dp)) {
            Heading(title, style = MaterialTheme.typography.headlineSmall); content()
        }
    }
}

@Composable
fun Empty(icon: String, text: String, button: String? = null, onClick: () -> Unit = {}) =
    Column(Modifier.fillMaxWidth().padding(vertical = 40.dp, horizontal = 16.dp), Arrangement.spacedBy(16.dp), Alignment.CenterHorizontally) {
        Box(Modifier.size(88.dp).clip(CircleShape).background(MaterialTheme.colorScheme.secondaryContainer).clearAndSetSemantics {}, Alignment.Center) { Sticker(icon, 44.dp) }
        Text(text, style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center)
        if (button != null) PopButton(button, onClick = onClick)
    }

/** A picture from the stickers' font at a set size, whatever the reader's text size. */
@Composable
fun Sticker(icon: String, size: Dp, modifier: Modifier = Modifier) = with(LocalDensity.current) { Text(icon, modifier.clearAndSetSemantics {}, fontSize = size.toSp() * 0.8f, lineHeight = size.toSp(), fontFamily = Stickers, maxLines = 1, softWrap = false) }

@Composable
fun shimmer(): Brush {
    val at by rememberInfiniteTransition(label = "shimmer").animateFloat(-400f, 1200f, infiniteRepeatable(tween(1200, easing = LinearEasing)), label = "at")
    val s = MaterialTheme.colorScheme
    return Brush.linearGradient(listOf(s.surfaceContainer, s.surfaceContainerHighest, s.surfaceContainer), androidx.compose.ui.geometry.Offset(at, 0f), androidx.compose.ui.geometry.Offset(at + 400f, 200f))
}
@Composable
fun Waiting(rows: Int = 3) = Column(Modifier.padding(16.dp).semantics { contentDescription = "Loading" }, Arrangement.spacedBy(12.dp)) { val b = shimmer(); repeat(rows) { Box(Modifier.fillMaxWidth().height(96.dp).clip(MaterialTheme.shapes.large).background(b)) } }

private val pictures = object : LruCache<String, ImageBitmap>(24 * 1024 * 1024) { override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * 4 }

/** A product's photo, or its sticker when it has none. */
@Composable
fun Photo(m: ShopModel, p: JSONObject, modifier: Modifier, id: String? = p.strings("photos").firstOrNull(), sticker: Dp = 56.dp, words: String? = null) {
    val key = "${m.api?.base}/$id"
    val image by produceState(if (id == null) null else pictures[key], key) {
        if (id == null || value != null) return@produceState
        value = try {
            val raw = m.api!!.bytes("/photos/" + enc(id))
            withContext(Dispatchers.Default) {
                val size = BitmapFactory.Options().apply { inJustDecodeBounds = true }; BitmapFactory.decodeByteArray(raw, 0, raw.size, size)
                val by = generateSequence(1) { it * 2 }.first { size.outWidth / it <= 1400 && size.outHeight / it <= 1400 }
                BitmapFactory.decodeByteArray(raw, 0, raw.size, BitmapFactory.Options().apply { inSampleSize = by })?.asImageBitmap()
            }?.also { pictures.put(key, it) }
        } catch (_: Problem) { null }
    }
    Box(modifier.background(Brush.linearGradient(listOf(MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.6f)))), Alignment.Center) {
        image?.let { Image(it, words, Modifier.fillMaxSize(), contentScale = ContentScale.Crop) } ?: Sticker(icon(p), sticker)
    }
}

@Composable
fun Counter(n: Int, most: Int, what: String, onChange: (Int) -> Unit) = Row(Modifier.clip(CircleShape).border(1.dp, MaterialTheme.colorScheme.outline, CircleShape), verticalAlignment = Alignment.CenterVertically) {
    @Composable fun key(sign: String, say: String, on: Boolean, to: Int) = Box(Modifier.size(48.dp).clip(CircleShape).clickable(on, role = Role.Button, onClickLabel = say) { onChange(to) }.semantics { contentDescription = say }, Alignment.Center) { Text(sign, Modifier.clearAndSetSemantics {}, if (on) MaterialTheme.colorScheme.primary else Muted.copy(alpha = 0.5f), style = MaterialTheme.typography.titleLarge) }
    key("−", "One fewer $what", n > 1, n - 1)
    Text("$n", Modifier.widthIn(min = 28.dp), style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.Center, maxLines = 1)
    key("+", "One more $what", n < most, n + 1)
}

@Composable @ReadOnlyComposable
fun isShort(): Boolean = LocalConfiguration.current.let { it.screenWidthDp > it.screenHeightDp && it.screenHeightDp < 520 }

/** A scrolling page, a readable width on tablets. */
@Composable
fun Scroll(content: @Composable ColumnScope.() -> Unit) = Box(Modifier.fillMaxSize(), Alignment.TopCenter) {
    Column(Modifier.widthIn(max = 680.dp).fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp), Arrangement.spacedBy(14.dp), content = content)
}

/** Something fetched for a page: what it is, or why not. */
@Composable
fun <T : Any> Fetched(key: Any?, load: suspend () -> T, again: Boolean = false, content: @Composable (T) -> Unit) {
    var got by remember(key) { mutableStateOf<T?>(null) }
    var bad by remember(key) { mutableStateOf<String?>(null) }
    var turn by remember(key) { mutableIntStateOf(0) }
    LaunchedEffect(key, turn) { try { bad = null; got = load() } catch (e: Problem) { bad = e.message } }
    if (again) Every(10_000, key) { try { got = load() } catch (_: Problem) { } }
    val g = got
    if (g != null) content(g) else if (bad != null) Empty("🌾", bad!!, "Try again") { turn++ } else Waiting()
}

/** Repeats while the app is in front. */
@Composable
fun Every(ms: Long, key: Any? = Unit, what: suspend () -> Unit) {
    val owner = androidx.lifecycle.compose.LocalLifecycleOwner.current; val now by rememberUpdatedState(what)
    LaunchedEffect(key, owner) { owner.lifecycle.repeatOnLifecycle(androidx.lifecycle.Lifecycle.State.RESUMED) { while (true) { kotlinx.coroutines.delay(ms); now() } } }
}
