package app.farmmanager

import androidx.compose.ui.layout.IntrinsicMeasurable
import androidx.compose.ui.layout.IntrinsicMeasureScope
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.Measurable
import androidx.compose.ui.layout.MeasurePolicy
import androidx.compose.ui.layout.MeasureResult
import androidx.compose.ui.layout.MeasureScope
import androidx.compose.ui.layout.Placeable
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.isSpecified

/*
 * Words that fit any phone. Nothing here knows a model or a width: each row measures its own words, at the
 * reader's own text size, against the room it has. It keeps the full words where they fit, then the short
 * ones, then slightly smaller letters. Labels in one row always change together, so they never look mixed.
 */

/** Which wording to use (0 is the full words) and how much smaller to draw it. */
data class Fit(val form: Int, val scale: Float)

const val SMALLEST = 0.5f

/** The first wording and size that [fits]: full words, full words a touch smaller, short words, then smaller still. */
fun chooseFit(forms: Int, fits: (Int, Float) -> Boolean): Fit {
    for (form in 0 until forms) for (scale in listOf(1f, 0.92f)) if (fits(form, scale)) return Fit(form, scale)
    for (step in 1..7) (0.92f - step * 0.055f).let { if (fits(forms - 1, it)) return Fit(forms - 1, it) }
    return Fit(forms - 1, SMALLEST)
}

fun TextStyle.scaled(by: Float): TextStyle = if (by == 1f) this else copy(
    fontSize = if (fontSize.isSpecified) fontSize * by else fontSize,
    lineHeight = if (lineHeight.isSpecified) lineHeight * by else lineHeight,
    letterSpacing = if (letterSpacing.isSpecified) letterSpacing * by else letterSpacing)

/** Measures one line of words in a style, in pixels. */
@Composable
fun rememberWidths(): (String, TextStyle) -> Int {
    val measurer = rememberTextMeasurer(cacheSize = 32)
    return { words, style -> measurer.measure(words, style, softWrap = false, maxLines = 1).size.width }
}

/** One wording for labels that share [room] equally, [pad] kept clear in each; every label is drawn the same way. */
@Composable
fun rememberEqualFit(forms: List<List<String>>, style: TextStyle, room: Dp, pad: Dp = 0.dp): Fit {
    val widths = rememberWidths()
    val density = LocalDensity.current
    return remember(forms, style, room, pad, density) {
        val each = with(density) { (room / forms[0].size - pad).toPx() }
        chooseFit(forms.size) { f, s -> forms[f].all { widths(it, style.scaled(s)) <= each } }
    }
}

/** A short label still reads out in full to a screen reader. */
fun Modifier.spoken(shown: String, full: String) = if (shown == full) this else semantics { contentDescription = full }

/** One line of words, longest wording first: `FitText("Make it a normal payment", "Make normal")`. */
@Composable
fun FitText(vararg forms: String, modifier: Modifier = Modifier, style: TextStyle = LocalTextStyle.current, color: Color = Color.Unspecified,
            align: Alignment = Alignment.Center) {
    val widths = rememberWidths()
    val density = LocalDensity.current
    val words = forms.toList()
    val line = with(density) { (if (style.lineHeight.isSpecified) style.lineHeight else 20.sp).roundToPx() }
    WithNaturalWidth({ widths(words[0], style) + 1 }, line, modifier) {
        BoxWithConstraints(contentAlignment = align) {
            val fit = remember(words, style, constraints.maxWidth, density) {
                chooseFit(words.size) { f, s -> widths(words[f], style.scaled(s)) <= constraints.maxWidth }
            }
            Text(words[fit.form], Modifier.spoken(words[fit.form], words[0]), color = color, style = style.scaled(fit.scale), maxLines = 1,
                softWrap = false, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** A button's words on one line, longest wording first. */
@Composable
fun RowScope.ButtonText(vararg forms: String, color: Color = Color.Unspecified, fontSize: TextUnit = TextUnit.Unspecified) =
    FitText(*forms, modifier = Modifier.weight(1f, fill = false), color = color,
        style = LocalTextStyle.current.let { if (fontSize.isSpecified) it.copy(fontSize = fontSize) else it })

/** A chip's words: one line, whatever the name is. */
@Composable
fun ChipText(vararg forms: String) = FitText(*forms.map { f -> f.replaceFirstChar { it.uppercase() } }.toTypedArray(), style = LocalTextStyle.current)

/** A round chip that can be picked. Takes FilterChip's arguments; the label is a [ChipText]. */
@Composable
fun PickChip(selected: Boolean, onClick: () -> Unit, label: @Composable () -> Unit, modifier: Modifier = Modifier) {
    val haptic = rememberHaptic()
    val form = LocalForm.current
    val ink = if (selected) Palette.OnPlatinum else Palette.Text
    Box(modifier.minimumInteractiveComponentSize().widthIn(min = 48.dp).heightIn(min = 36.dp).clip(RoundedCornerShape(50))
        .background(if (selected) Palette.Platinum else Look.card)
        .border(1.dp, if (selected) Palette.EdgeBright else Palette.Edge, RoundedCornerShape(50))
        .selectable(selected, role = Role.Tab) { haptic(androidx.compose.ui.hapticfeedback.HapticFeedbackType.SegmentTick); form.touch(); onClick() }
        .padding(horizontal = 14.dp, vertical = 7.dp), Alignment.Center) {
        CompositionLocalProvider(LocalContentColor provides ink, LocalTextStyle provides MaterialTheme.typography.labelLarge.copy(color = ink)) { label() }
    }
}

/**
 * Round chips in a row, one of them chosen. [forms] gives each wording, longest first. The margins inside the
 * chips give way before the words do; if even the short words are too wide, the row wraps.
 */
@Composable
fun <T> ChoiceChips(options: List<T>, chosen: T, forms: List<(T) -> String>, onPick: (T) -> Unit, modifier: Modifier = Modifier,
                    style: TextStyle = MaterialTheme.typography.labelSmall) {
    val widths = rememberWidths()
    val density = LocalDensity.current
    val words = forms.map { form -> options.map(form) }
    BoxWithConstraints(modifier) {
        val (fit, pad) = remember(words, style, constraints.maxWidth, density) {
            fun wide(form: Int, scale: Float, pad: Dp) = with(density) {
                words[form].sumOf { maxOf(widths(it, style.scaled(scale)) + (pad * 2).roundToPx(), 48.dp.roundToPx()) } + (8.dp * (options.size - 1)).roundToPx()
            } <= constraints.maxWidth
            if (wide(0, 1f, 16.dp)) Fit(0, 1f) to 16.dp
            else chooseFit(words.size) { f, s -> wide(f, s, 11.dp) }.let { it to if (wide(it.form, it.scale, 16.dp)) 16.dp else 11.dp }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            options.forEachIndexed { i, o ->
                val on = o == chosen
                Box(Modifier.minimumInteractiveComponentSize().widthIn(min = 48.dp).heightIn(min = 32.dp).clip(RoundedCornerShape(50))
                    .background(if (on) Palette.Platinum else Color.Transparent)
                    .border(1.dp, if (on) Palette.EdgeBright else Palette.Edge, RoundedCornerShape(50))
                    .selectable(on, role = Role.Tab) { onPick(o) }.padding(horizontal = pad, vertical = 6.dp), Alignment.Center) {
                    Text(words[fit.form][i], Modifier.spoken(words[fit.form][i], words[0][i]), color = if (on) Palette.OnPlatinum else Palette.Muted,
                        style = style.scaled(fit.scale), maxLines = 1, softWrap = false)
                }
            }
        }
    }
}

/** Two to four choices that share one long pill equally. */
@Composable
fun <T> Segments(options: List<T>, chosen: T, forms: List<(T) -> String>, onPick: (T) -> Unit, modifier: Modifier = Modifier) {
    val style = MaterialTheme.typography.labelLarge
    val words = forms.map { form -> options.map(form) }
    BoxWithConstraints(modifier.fillMaxWidth().silverCard(Look.card, Palette.Edge, RoundedCornerShape(50)).padding(4.dp)) {
        val fit = rememberEqualFit(words, style, maxWidth, 12.dp)
        Row {
            options.forEachIndexed { i, o ->
                val on = o == chosen
                val bg by androidx.compose.animation.animateColorAsState(if (on) Palette.Platinum else Color.Transparent, label = "segment")
                Box(Modifier.weight(1f).clip(RoundedCornerShape(50)).background(bg).selectable(on, role = Role.Tab) { onPick(o) }
                    .padding(vertical = 10.dp), Alignment.Center) {
                    Text(words[fit.form][i], Modifier.spoken(words[fit.form][i], words[0][i]), color = if (on) Palette.OnPlatinum else Palette.Muted,
                        style = style.scaled(fit.scale), maxLines = 1, softWrap = false, textAlign = TextAlign.Center)
                }
            }
        }
    }
}

/** Lets words that choose their size by the room they get also say how wide they would like to be. */
@Composable
private fun WithNaturalWidth(wide: () -> Int, line: Int, modifier: Modifier, content: @Composable () -> Unit) {
    Layout(content, modifier, object : MeasurePolicy {
        override fun MeasureScope.measure(measurables: List<Measurable>, constraints: Constraints): MeasureResult {
            val p = measurables.single().measure(constraints)
            return layout(p.width, p.height) { p.place(0, 0) }
        }
        override fun IntrinsicMeasureScope.minIntrinsicWidth(measurables: List<IntrinsicMeasurable>, height: Int) = wide()
        override fun IntrinsicMeasureScope.maxIntrinsicWidth(measurables: List<IntrinsicMeasurable>, height: Int) = wide()
        override fun IntrinsicMeasureScope.minIntrinsicHeight(measurables: List<IntrinsicMeasurable>, width: Int) = line
        override fun IntrinsicMeasureScope.maxIntrinsicHeight(measurables: List<IntrinsicMeasurable>, width: Int) = line
    })
}

/** How many equal columns [n] things of width [widest] make in [room]: as many as fit, spread evenly over the rows (4 as 2 and 2, not 3 and 1). */
fun evenColumns(n: Int, widest: Int, room: Int, gap: Int): Int {
    val most = ((room + gap) / (widest + gap)).coerceIn(1, maxOf(n, 1))
    val rows = (n + most - 1) / most
    return if (rows <= 0) 1 else (n + rows - 1) / rows
}

/** Things in equal columns, so their edges line up down the page. */
@Composable
private fun Even(modifier: Modifier, gap: Dp, rowGap: Dp, cell: Dp? = null, stack: Boolean = false, content: @Composable () -> Unit) {
    Layout(content, modifier.fillMaxWidth()) { all, c ->
        val g = gap.roundToPx()
        val room = c.maxWidth
        val wish = all.map { if (cell != null) cell.roundToPx() else it.maxIntrinsicWidth(Constraints.Infinity).coerceAtMost(room) }
        val cols = if (cell != null) ((room + g) / (cell.roundToPx() + g)).coerceAtLeast(1) else evenColumns(all.size, wish.maxOrNull() ?: 0, room, g)
        val each = (room - g * (cols - 1)) / cols
        val rows = mutableListOf<List<Placeable>>()
        if (cell == null && (all.size == 1 || cols == 1 && !stack)) { // a single one, or names too long for columns: each at its own width
            var row = mutableListOf<Placeable>(); var x = 0
            all.forEachIndexed { i, m ->
                val p = m.measure(Constraints.fixedWidth(wish[i]))
                if (row.isNotEmpty() && x + p.width > room) { rows += row; row = mutableListOf(); x = 0 }
                row += p; x += p.width + g
            }
            if (row.isNotEmpty()) rows += row
        } else all.map { it.measure(Constraints.fixedWidth(each)) }.chunked(cols).forEach { rows += it }
        val tall = rows.map { r -> r.maxOf { it.height } }
        layout(room, tall.sum() + rowGap.roundToPx() * (rows.size - 1).coerceAtLeast(0)) {
            var y = 0
            rows.forEachIndexed { i, r ->
                var x = 0
                r.forEach { it.place(x, y); x += it.width + g }
                y += tall[i] + rowGap.roundToPx()
            }
        }
    }
}

/** Buttons side by side in equal columns; one under the other, all as wide, where they don't fit. */
@Composable
fun ButtonRow(modifier: Modifier = Modifier, content: @Composable () -> Unit) = Even(modifier, 8.dp, 8.dp, stack = true, content = content)

/** Chips and tabs in equal columns. */
@Composable
fun ChipRow(modifier: Modifier = Modifier, content: @Composable () -> Unit) = Even(modifier, 8.dp, 0.dp, content = content)

/** Tiles that fill the card from edge to edge, the same width in every card. */
@Composable
fun TileRow(modifier: Modifier = Modifier, content: @Composable () -> Unit) = Even(modifier, 8.dp, 8.dp, cell = textColumn(84.dp), content = content)

/** Small pictures with their names, as many to a row as fit. */
@Composable
fun ToolRow(modifier: Modifier = Modifier, cell: Dp, content: @Composable () -> Unit) = Even(modifier, 8.dp, 4.dp, cell = textColumn(cell), content = content)

/** Two links or a line and its link: at each edge when they fit side by side, one under the other when not. */
@Composable
fun EdgeRow(modifier: Modifier = Modifier, content: @Composable FlowRowScope.() -> Unit) =
    FlowRow(modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, itemVerticalAlignment = Alignment.CenterVertically, content = content)

/** A phone on its side: wide, with too little height for bars above and below. The keyboard opening does not count. */
@Composable
@ReadOnlyComposable
fun isShort(): Boolean = LocalConfiguration.current.let { it.screenWidthDp > it.screenHeightDp && it.screenHeightDp < 520 }

/** Too little height for everything at once: a small phone, or large text on a bigger one. */
@Composable
@ReadOnlyComposable
fun isCramped(): Boolean = LocalConfiguration.current.screenHeightDp / LocalDensity.current.fontScale < 620

/** A fixed column for dates and the like, which grows with the reader's text size. */
@Composable
@ReadOnlyComposable
fun textColumn(width: Dp): Dp = width * LocalDensity.current.fontScale.coerceIn(1f, 1.7f)

/** On tablets and unfolded phones the page stays a readable width, in the middle. */
@Composable
fun PageWidth(content: @Composable () -> Unit) {
    Box(Modifier.fillMaxSize(), Alignment.TopCenter) {
        Box(Modifier.widthIn(max = if (isShort()) 960.dp else 680.dp).fillMaxSize()) { content() }
    }
}
