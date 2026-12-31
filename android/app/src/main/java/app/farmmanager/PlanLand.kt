package app.farmmanager

import android.graphics.Bitmap
import android.graphics.Canvas as Page2D
import android.graphics.DashPathEffect
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PointF
import android.graphics.RectF
import android.graphics.Typeface
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import java.io.File
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.sin
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

// The planner's land and drawings: land of any shape typed in by its sides, the blueprint from above, the farm in
// three dimensions, and the same outlines on a photo of the land. The engine does the sums; this file only draws.

internal val landShapes = listOf("rect" to "Rectangle", "l" to "L-shape", "triangle" to "Triangle", "quad" to "Four uneven sides", "walk" to "Walk round it", "area" to "Only the area")
private val shapeIcons = mapOf("rect" to "▭", "l" to "∟", "triangle" to "△", "quad" to "◇", "walk" to "🚶", "area" to "?")
private val corners = listOf("nw" to "North-west", "ne" to "North-east", "sw" to "South-west", "se" to "South-east")
private val directions = listOf("n" to "↑ North", "ne" to "↗ North-east", "e" to "→ East", "se" to "↘ South-east", "s" to "↓ South", "sw" to "↙ South-west", "w" to "← West", "nw" to "↖ North-west")
private val standing = listOf("house" to "House", "well" to "Well", "trees" to "Trees", "other" to "Something else")
private val standingIcons = mapOf("house" to "🏠", "well" to "🕳️", "trees" to "🌳", "other" to "📦")
private val sideNames = mapOf("triangle" to listOf("South side", "East side", "West side"), "quad" to listOf("North side", "East side", "South side", "West side"))

/** Something that already stands on the land, as typed. */
class ThingForm(kind: String = "house", ew: String = "", ns: String = "", west: String = "", north: String = "") {
    var kind by mutableStateOf(kind)
    var ew by mutableStateOf(ew)
    var ns by mutableStateOf(ns)
    var west by mutableStateOf(west)
    var north by mutableStateOf(north)
}

/** One side of a walk round the land. */
class StepForm(dir: String, m: String = "") {
    var dir by mutableStateOf(dir)
    var m by mutableStateOf(m)
}

/** One piece of land as typed; lengths are in the farmer's own unit. */
class PieceForm {
    var shape by mutableStateOf("rect")
    var ew by mutableStateOf("")
    var ns by mutableStateOf("")
    var cutEw by mutableStateOf("")
    var cutNs by mutableStateOf("")
    var corner by mutableStateOf("ne")
    val sides = mutableStateListOf("", "", "", "")
    var diagonal by mutableStateOf("")
    val steps = mutableStateListOf(StepForm("e"), StepForm("s"), StepForm("w"))
    var area by mutableStateOf("")
    val things = mutableStateListOf<ThingForm>()

    val ready get() = when (shape) {
        "rect" -> listOf(ew, ns).all { number(it) != null }
        "l" -> listOf(ew, ns, cutEw, cutNs).all { number(it) != null }
        "triangle" -> sides.take(3).all { number(it) != null }
        "quad" -> sides.all { number(it) != null }
        "walk" -> steps.count { number(it.m) != null } > 1
        else -> number(area) != null
    }

    fun json(metre: Double, unitM2: Double): JSONObject {
        fun m(v: String) = (number(v) ?: 0.0) * metre
        val j = JSONObject().put("shape", shape)
        when (shape) {
            "rect", "l" -> j.put("east_west_m", m(ew)).put("north_south_m", m(ns))
            "triangle", "quad" -> j.put("sides", JSONArray(sides.take(if (shape == "quad") 4 else 3).map { m(it) }))
            "walk" -> j.put("steps", JSONArray(steps.filter { number(it.m) != null }.map { JSONObject().put("dir", it.dir).put("m", m(it.m)) }))
            else -> j.put("area_m2", (number(area) ?: 0.0) * unitM2)
        }
        if (shape == "l") j.put("cut_ew_m", m(cutEw)).put("cut_ns_m", m(cutNs)).put("corner", corner)
        if (shape == "quad") j.put("diagonal_m", m(diagonal))
        if (shape != "area") j.put("things", JSONArray(things.map { JSONObject().put("kind", it.kind).put("east_west_m", m(it.ew)).put("north_south_m", m(it.ns)).put("from_west_m", m(it.west)).put("from_north_m", m(it.north)) }))
        return j
    }

    companion object {
        fun from(p: JSONObject, feet: Boolean, unit: String) = PieceForm().apply {
            fun l(v: Double) = if (v > 0) lengthText(v, feet) else ""
            shape = p.s("shape").ifEmpty { "rect" }
            ew = l(p.optDouble("east_west_m", 0.0)); ns = l(p.optDouble("north_south_m", 0.0))
            cutEw = l(p.optDouble("cut_ew_m", 0.0)); cutNs = l(p.optDouble("cut_ns_m", 0.0)); corner = p.s("corner").ifEmpty { "ne" }
            p.optJSONArray("sides").list { getDouble(it) }.take(4).forEachIndexed { i, v -> sides[i] = l(v) }
            diagonal = l(p.optDouble("diagonal_m", 0.0))
            p.optJSONArray("steps").list { getJSONObject(it) }.takeIf { it.isNotEmpty() }?.let { s -> steps.clear(); steps.addAll(s.map { StepForm(it.s("dir"), l(it.optDouble("m", 0.0))) }) }
            area = p.optDouble("area_m2", 0.0).let { if (it > 0) areaInput(it, unit) else "" }
            things.addAll(p.optJSONArray("things").list { getJSONObject(it) }.map { t -> ThingForm(t.s("kind"), l(t.optDouble("east_west_m", 0.0)), l(t.optDouble("north_south_m", 0.0)), lengthText(t.optDouble("from_west_m", 0.0), feet), lengthText(t.optDouble("from_north_m", 0.0), feet)) })
        }
    }
}

private fun unitWord(feet: Boolean) = t(if (feet) "ft" else "m")
private fun lengthWords(m: Double, feet: Boolean) = lengthText(m, feet) + " " + unitWord(feet)

@Composable
private fun LengthField(label: String, value: String, feet: Boolean, modifier: Modifier = Modifier, hint: String? = null, set: (String) -> Unit) =
    InputField(value, { set(decimal(it)) }, label = { Text("$label (${unitWord(feet)})") }, singleLine = true, supportingText = hint?.let { { Text(it) } },
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = modifier.fillMaxWidth(), picks = "length")

/** The land, piece by piece, each drawn as it is typed. */
@Composable
internal fun LandPieces(m: AppModel, f: PlanForm) {
    var drawn by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    val asked = JSONObject().put("pieces", f.landJson()).toString()
    LaunchedEffect(asked) { delay(300); m.drawLand(asked)?.let { drawn = it } }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        f.pieces.forEachIndexed { i, p ->
            if (f.pieces.size > 1) Row(verticalAlignment = Alignment.CenterVertically) {
                Text(t("Piece %d").format(i + 1), fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                IconButton({ f.pieces.remove(p) }) { Icon(Icons.Rounded.Close, t("Remove this piece")) }
            }
            PieceFields(p, f.feet, f.unit)
            drawn.getOrNull(i)?.takeIf { p.ready }?.let { d ->
                if (d.s("error").isNotEmpty()) Text("⚠️ " + t(d.s("error")), color = Bad, fontSize = 14.sp)
                else {
                    LandDrawing(PlanPiece(d), emptyList(), f.feet)
                    Text(areaText(d.optDouble("area_m2"), f.unit), fontWeight = FontWeight.Bold)
                    if (d.optDouble("closing_m", 0.0) > 0) Text(t("The last side comes to %s.").format(lengthWords(d.optDouble("closing_m"), f.feet)), fontSize = 13.sp, color = Muted)
                    if (p.shape == "quad" && d.optBoolean("assumed")) Text(t("Without the measurement across, this shape is a guess."), fontSize = 13.sp, color = Warn)
                }
            }
        }
        val good = drawn.filter { it.s("error").isEmpty() }
        if (f.pieces.size > 1 && good.size == f.pieces.size) Text(t("All the land together: %s").format(areaText(good.sumOf { it.optDouble("area_m2") }, f.unit)), fontWeight = FontWeight.SemiBold)
        if (f.pieces.size < 8) GhostButton({ f.pieces.add(PieceForm()) }, Modifier.fillMaxWidth()) { ButtonText("＋ " + t("Another piece of land")) }
    }
}

@Composable
private fun PieceFields(p: PieceForm, feet: Boolean, unit: String) {
    Text(t("What shape is it?"), fontWeight = FontWeight.Bold)
    ChipRow { landShapes.forEach { (k, n) -> PickChip(p.shape == k, { p.shape = k }, label = { ChipText("${shapeIcons[k]} ${t(n)}") }) } }
    when (p.shape) {
        "rect" -> { LengthField(t("East to west"), p.ew, feet) { p.ew = it }; LengthField(t("North to south"), p.ns, feet) { p.ns = it } }
        "l" -> {
            Text(t("Give the full length and width as if no corner was missing, then the size of the corner that isn't yours."), fontSize = 13.sp, color = Muted)
            LengthField(t("Full east to west"), p.ew, feet) { p.ew = it }
            LengthField(t("Full north to south"), p.ns, feet) { p.ns = it }
            Text(t("Which corner is missing?"), fontWeight = FontWeight.Bold)
            ChipRow { corners.forEach { (k, n) -> PickChip(p.corner == k, { p.corner = k }, label = { ChipText(t(n)) }) } }
            LengthField(t("Missing corner, east to west"), p.cutEw, feet) { p.cutEw = it }
            LengthField(t("Missing corner, north to south"), p.cutNs, feet) { p.cutNs = it }
        }
        "triangle", "quad" -> {
            sideNames.getValue(p.shape).forEachIndexed { i, n -> LengthField(t(n), p.sides[i], feet) { p.sides[i] = it } }
            if (p.shape == "quad") LengthField(t("Across, north-west to south-east corner"), p.diagonal, feet, hint = t("Optional. Four sides alone can lean either way. This one measurement fixes the shape.")) { p.diagonal = it }
        }
        "walk" -> {
            Text(t("Start at any corner and walk along the edge. Give each side's direction and length. The last side back to the start is worked out for you."), fontSize = 13.sp, color = Muted)
            p.steps.forEachIndexed { i, s ->
                Text(t("Side %d").format(i + 1), fontWeight = FontWeight.Bold)
                ChipRow { directions.forEach { (k, n) -> PickChip(s.dir == k, { s.dir = k }, label = { ChipText(n.substringBefore(' ') + " " + t(n.substringAfter(' '))) }) } }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    LengthField(t("Length"), s.m, feet, Modifier.weight(1f)) { s.m = it }
                    if (p.steps.size > 2) IconButton({ p.steps.remove(s) }) { Icon(Icons.Rounded.Close, t("Remove side %d").format(i + 1)) }
                }
            }
            if (p.steps.size < 40) GhostButton({ p.steps.add(StepForm(mapOf("e" to "s", "s" to "w", "w" to "n", "n" to "e")[p.steps.last().dir] ?: "e")) }, Modifier.fillMaxWidth()) { ButtonText("＋ " + t("Next side")) }
        }
        else -> {
            InputField(p.area, { p.area = decimal(it) }, label = { Text(t("Area") + " (${t(unitName(unit))})") }, placeholder = { Text("50") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "area")
            Text(t("The plan then guesses a rectangle. With the real sides it can place the sheds properly."), fontSize = 13.sp, color = Muted)
            return
        }
    }
    p.things.forEach { x ->
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(t("Already on the land"), fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
            IconButton({ p.things.remove(x) }) { Icon(Icons.Rounded.Close, t("Remove")) }
        }
        ChipRow { standing.forEach { (k, n) -> PickChip(x.kind == k, { x.kind = k }, label = { ChipText("${standingIcons[k]} ${t(n)}") }) } }
        LengthField(t("Its size, east to west"), x.ew, feet) { x.ew = it }
        LengthField(t("Its size, north to south"), x.ns, feet) { x.ns = it }
        LengthField(t("From the west edge"), x.west, feet) { x.west = it }
        LengthField(t("From the north edge"), x.north, feet) { x.north = it }
    }
    if (p.things.size < 10) GhostButton({ p.things.add(ThingForm()) }, Modifier.fillMaxWidth()) { ButtonText("＋ " + t("A house, well or trees on it"), "＋ " + t("House, well, trees")) }
}

// ---------------------------------------------------------------- what the engine sent, ready to draw

internal class PlanPiece(p: JSONObject) {
    val wide = p.optDouble("east_west_m", 1.0).coerceAtLeast(1.0)
    val high = p.optDouble("north_south_m", 1.0).coerceAtLeast(1.0)
    val area = p.optDouble("area_m2", 0.0)
    val points = p.optJSONArray("points").list { getJSONArray(it) }.map { doubleArrayOf(it.getDouble(0), it.getDouble(1), 0.0) }
    val things = p.optJSONArray("things").list { getJSONObject(it) }
}

private class Face(val block: Int, val part: String, val points: List<DoubleArray>)

private const val DEEP = 0xFF0A1128.toInt()
private const val WHITE = 0xFFFFFFFF.toInt()
private fun blockColour(kind: String) = when (kind) { "pond" -> 0xFF2FA8C9; "store" -> 0xFFF59E0B; "sick" -> 0xFFF43F5E; "manure" -> 0xFF8A5A3B; else -> 0xFF5B86C4 }.toInt()

/** A piece of land from above, north at the top, to scale: its sides' lengths, what stands on it and what is planned. */
@Composable
internal fun LandDrawing(piece: PlanPiece, blocks: List<JSONObject>, feet: Boolean, road: String = "", numbers: Boolean = false) {
    val ink = Palette.Text.toArgb(); val muted = Muted.toArgb(); val ground = Palette.CardHigh.toArgb(); val good = Good.toArgb()
    val roadWord = t("Road"); val north = t("N")
    val said = t("Blueprint, %1\$s east to west and %2\$s north to south.").format(lengthWords(piece.wide, feet), lengthWords(piece.high, feet)) + " " + blocks.joinToString(", ") { "${it.optInt("number")} ${blockName(it)}" }
    // The drawing keeps the land's shape, but never grows taller than it can be seen on one screen.
    Canvas(Modifier.fillMaxWidth().aspectRatio((piece.wide / piece.high).toFloat().coerceIn(0.8f, 2.4f)).semantics { contentDescription = said }) {
        val dash = DashPathEffect(floatArrayOf(6.dp.toPx(), 4.dp.toPx()), 0f)
        val words = Paint(Paint.ANTI_ALIAS_FLAG).apply { textSize = 11.sp.toPx(); textAlign = Paint.Align.CENTER; color = muted }
        val lineHigh = words.fontMetrics.let { it.descent - it.ascent }; val strip = 14.dp.toPx().coerceAtLeast(lineHigh)
        val pad = lineHigh + 6.dp.toPx() + if (road.isEmpty()) 0f else strip + 2.dp.toPx()
        val k = minOf((size.width - 2 * pad) / piece.wide, (size.height - 2 * pad) / piece.high).toFloat()
        val left = (size.width - piece.wide.toFloat() * k) / 2; val top = (size.height - piece.high.toFloat() * k) / 2
        fun x(m: Double) = left + m.toFloat() * k
        fun y(m: Double) = top + m.toFloat() * k
        fun box(j: JSONObject, w: String, d: String, fromX: String, fromY: String, down: Double = 0.0) = (j.optDouble(fromY) + down).let { t0 -> RectF(x(j.optDouble(fromX)), y(t0), x(j.optDouble(fromX) + j.optDouble(w)), y(t0 + j.optDouble(d))) }
        val fill = Paint(Paint.ANTI_ALIAS_FLAG); val line = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE; strokeWidth = 1.5.dp.toPx(); pathEffect = dash }
        drawIntoCanvas { on ->
            val g = on.nativeCanvas
            fun middle(text: String, cx: Float, cy: Float, p: Paint = words) = g.drawText(text, cx, cy - (p.ascent() + p.descent()) / 2, p)
            val land = Path().apply { piece.points.forEachIndexed { i, q -> if (i == 0) moveTo(x(q[0]), y(q[1])) else lineTo(x(q[0]), y(q[1])) }; close() }
            g.drawPath(land, fill.apply { color = ground }); g.drawPath(land, line.apply { color = ink })
            if (road.isNotEmpty()) {
                val out = pad - strip; val r = RectF(left, top, left + piece.wide.toFloat() * k, top + piece.high.toFloat() * k)
                val s = when (road) { "north" -> RectF(r.left, r.top - pad, r.right, r.top - out); "west" -> RectF(r.left - pad, r.top, r.left - out, r.bottom); "east" -> RectF(r.right + out, r.top, r.right + pad, r.bottom); else -> RectF(r.left, r.bottom + out, r.right, r.bottom + pad) }
                g.drawRect(s, fill.apply { color = muted; alpha = 110 }); fill.alpha = 255
                g.save(); if (road == "west" || road == "east") g.rotate(-90f, s.centerX(), s.centerY()); middle(roadWord, s.centerX(), s.centerY(), Paint(words).apply { color = ink }); g.restore()
            }
            piece.points.forEachIndexed { i, a -> // each side's length, just outside it
                val b = piece.points[(i + 1) % piece.points.size]; val dx = (b[0] - a[0]).toFloat() * k; val dy = (b[1] - a[1]).toFloat() * k; val l = hypot(dx, dy)
                val text = lengthWords(hypot(b[0] - a[0], b[1] - a[1]), feet)
                if (l < 1f || words.measureText(text) > l) return@forEachIndexed
                val off = lineHigh / 2 + 3.dp.toPx(); val cx = (x(a[0]) + x(b[0])) / 2 + dy / l * off; val cy = (y(a[1]) + y(b[1])) / 2 - dx / l * off
                var turn = Math.toDegrees(atan2(dy, dx).toDouble()).toFloat(); if (turn > 90 || turn <= -90) turn += 180
                g.save(); g.rotate(turn, cx, cy); middle(text, cx, cy); g.restore()
            }
            for (x in piece.things) box(x, "east_west_m", "north_south_m", "from_west_m", "from_north_m").let { g.drawRect(it, fill.apply { color = muted; alpha = 90 }); fill.alpha = 255; middle(standingIcons[x.s("kind")] ?: "📦", it.centerX(), it.centerY(), Paint(words).apply { textSize = 14.sp.toPx(); color = ink }) }
            val bold = Paint(words).apply { color = WHITE; textSize = 12.sp.toPx(); typeface = Typeface.DEFAULT_BOLD }
            fun disc(text: String, cx: Float, cy: Float, c: Int) { g.drawCircle(cx, cy, bold.textSize * 0.8f, fill.apply { color = c }); middle(text, cx, cy, bold) }
            for (b in blocks) {
                val r = box(b, "length_m", "width_m", "x", "y")
                if (b.optDouble("yard_m", 0.0) > 0) box(b, "length_m", "yard_m", "x", "y", b.optDouble("width_m")).let { g.drawRect(it, fill.apply { color = good; alpha = 56 }); fill.alpha = 255; g.drawRect(it, line.apply { color = good }) }
                g.drawRect(r, fill.apply { color = blockColour(b.s("kind")) })
                disc("${b.optInt("number")}", r.centerX(), r.centerY(), 0xCC0A1128.toInt())
            }
            if (numbers) piece.points.forEachIndexed { i, q -> disc("${i + 1}", x(q[0]), y(q[1]), 0xFFE11D48.toInt()) }
            // The arrow is drawn, not typed: some phones' fonts show a letter in its place.
            val compass = Paint(words).apply { color = ink; typeface = Typeface.DEFAULT_BOLD }; val em = compass.textSize
            val letter = size.width - compass.measureText(north) / 2; val ax = letter - compass.measureText(north) / 2 - em * 0.6f
            g.drawText(north, letter, -compass.ascent(), compass)
            val pen = Paint(compass).apply { style = Paint.Style.STROKE; strokeWidth = em * 0.14f; strokeCap = Paint.Cap.ROUND }
            g.drawLine(ax, em * 0.15f, ax, em, pen); g.drawLine(ax, em * 0.15f, ax - em * 0.28f, em * 0.45f, pen); g.drawLine(ax, em * 0.15f, ax + em * 0.28f, em * 0.45f, pen)
        }
    }
}

// ---------------------------------------------------------------- three dimensions

private typealias Camera = List<DoubleArray> // three rows of four: a point in metres in, a place on the picture out

/** A face as the camera sees it, without what lies behind the camera. */
private fun Camera.seen(points: List<DoubleArray>, near: Double): List<PointF> {
    val c = points.map { p -> DoubleArray(3) { r -> this[r][0] * p[0] + this[r][1] * p[1] + this[r][2] * p[2] + this[r][3] } }
    val out = mutableListOf<DoubleArray>()
    c.forEachIndexed { i, a ->
        val b = c[(i + 1) % c.size]
        if (a[2] > near) out += a
        if ((a[2] > near) != (b[2] > near)) { val s = (near - a[2]) / (b[2] - a[2]); out += DoubleArray(3) { a[it] + (b[it] - a[it]) * s } }
    }
    return out.map { PointF((it[0] / it[2]).toFloat(), (it[1] / it[2]).toFloat()) }
}

private fun Camera.depth(points: List<DoubleArray>) = points.sumOf { this[2][0] * it[0] + this[2][1] * it[1] + this[2][2] * it[2] + this[2][3] } / points.size

/** One piece of a plan with everything needed to draw it standing up. */
internal class PlanModel(plan: JSONObject, val index: Int, private val stickers: Typeface) {
    val piece = PlanPiece(plan.getJSONArray("pieces").getJSONObject(index))
    val road = plan.optJSONObject("input")?.s("road")?.ifEmpty { null } ?: "south"
    val blocks = plan.optJSONArray("blocks").list { getJSONObject(it) }.filter { it.optInt("piece") == index }
    private val kinds = blocks.associate { it.optInt("number") to it.s("kind") }
    private val faces = plan.optJSONArray("model").list { getJSONObject(it) }.filter { it.optInt("piece") == index }.map { f ->
        Face(f.optInt("block"), f.s("part"), f.getJSONArray("points").list { getJSONArray(it) }.map { doubleArrayOf(it.getDouble(0), it.getDouble(1), it.getDouble(2)) })
    }
    private val flat = faces.filter { it.part == "yard" || it.part == "water" }
    // What belongs together is drawn together: by its number, or for what has none, by where it stands.
    private val solids = (faces - flat.toSet()).let { l ->
        val groups = mutableListOf<MutableList<Face>>()
        for (f in l) (groups.lastOrNull()?.takeIf { it[0].block == f.block && it[0].part.let { p -> f.block > 0 || p == f.part } && (f.block > 0 || it.size < if (f.part == "person") 4 else 5) } ?: mutableListOf<Face>().also { groups += it }) += f
        groups
    }

    private fun colour(f: Face) = when (f.part) {
        "roof" -> when (kinds[f.block]) { "store" -> 0xFFD97706; "sick" -> 0xFFBE123C; else -> 0xFF3F67A3 }
        "wall" -> when (kinds[f.block]) { "store" -> 0xFFFBD38D; "sick" -> 0xFFFDA4AF; else -> 0xFF8FB0DC }
        "yard" -> 0xFF10B981; "water" -> 0xFF2FA8C9; "heap" -> 0xFF8A5A3B; "cage" -> 0xFFE8C26A; "post" -> 0xFF64748B; "cover" -> 0xFF3F67A3; "person" -> 0xFFF43F5E; else -> 0xFF94A3B8
    }.toInt()

    /** Draws far to near. On a photo the outlines are white and the ground shows through. */
    fun paint(g: Page2D, m: Camera, photo: Boolean, line: Float, text: Float) {
        val near = piece.points.maxOf { m.depth(listOf(it)) } * 0.02
        val fill = Paint(Paint.ANTI_ALIAS_FLAG); val edge = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE; strokeWidth = line; strokeJoin = Paint.Join.ROUND }
        fun shape(points: List<DoubleArray>, c: Int?, alpha: Float, stroke: Int, dashed: Boolean = false) {
            val q = m.seen(points, near); if (q.size < 2) return
            val path = Path().apply { q.forEachIndexed { i, p -> if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y) }; close() }
            if (c != null) g.drawPath(path, fill.apply { color = c; this.alpha = (alpha * 255).toInt() })
            g.drawPath(path, edge.apply { color = stroke; pathEffect = if (dashed) DashPathEffect(floatArrayOf(6 * line, 4 * line), 0f) else null })
        }
        val outline = if (photo) WHITE else DEEP
        shape(piece.points, if (photo) null else 0xFF7BA05B.toInt(), 0.45f, if (photo) WHITE else 0xFF94A3B8.toInt(), photo)
        flat.forEach { shape(it.points, colour(it), if (photo) 0.4f else 0.6f, outline) }
        for (s in solids.sortedByDescending { l -> m.depth(l.flatMap { it.points }) }) for (f in s.sortedByDescending { m.depth(it.points) }) shape(f.points, colour(f), if (f.part == "cover") 0.16f else if (photo) 0.5f else 0.95f, outline)
        val picture = Paint(Paint.ANTI_ALIAS_FLAG).apply { textSize = text * 1.7f; textAlign = Paint.Align.CENTER; typeface = stickers }
        for (b in blocks) { // a picture of what each place is for, on top of everything
            val up = if (b.s("kind") == "pond") 0.0 else b.optDouble("height_m", 0.0) * 1.2
            val q = m.seen(listOf(doubleArrayOf(b.optDouble("x") + b.optDouble("length_m") / 2, b.optDouble("y") + b.optDouble("width_m") / 2, up)), near).firstOrNull() ?: continue
            g.drawCircle(q.x, q.y, text * 1.3f, fill.apply { color = DEEP; alpha = 255 })
            g.drawCircle(q.x, q.y, text * 1.3f - maxOf(1.5f, text * 0.09f), fill.apply { color = WHITE })
            g.drawText(b.s("icon"), q.x, q.y + picture.textSize * 0.36f, picture)
        }
    }

    /** A camera going round the land, always showing all of it in a box [w] by [h]. */
    fun orbit(turn: Double, tilt: Double, w: Double, h: Double, pad: Double): Camera {
        val far = hypot(piece.wide, piece.high) * 1.5
        val ahead = doubleArrayOf(sin(turn) * cos(tilt), -cos(turn) * cos(tilt), -sin(tilt)); val right = doubleArrayOf(cos(turn), sin(turn), 0.0); val down = doubleArrayOf(-sin(turn) * sin(tilt), cos(turn) * sin(tilt), -cos(tilt))
        val eye = doubleArrayOf(piece.wide / 2 - ahead[0] * far, piece.high / 2 - ahead[1] * far, -ahead[2] * far)
        fun row(v: DoubleArray) = doubleArrayOf(v[0], v[1], v[2], -(v[0] * eye[0] + v[1] * eye[1] + v[2] * eye[2]))
        val m = listOf(row(right), row(down), row(ahead))
        val box = piece.points.flatMap { p -> listOf(0.0, 5.0).flatMap { m.seen(listOf(doubleArrayOf(p[0], p[1], it)), 0.0) } }
        val x0 = box.minOf { it.x }.toDouble(); val x1 = box.maxOf { it.x }.toDouble(); val y0 = box.minOf { it.y }.toDouble(); val y1 = box.maxOf { it.y }.toDouble()
        val k = minOf((w - 2 * pad) / (x1 - x0), (h - 2 * pad) / (y1 - y0)); val ox = (w - k * (x0 + x1)) / 2; val oy = (h - k * (y0 + y1)) / 2
        return listOf(DoubleArray(4) { m[0][it] * k + m[2][it] * ox }, DoubleArray(4) { m[1][it] * k + m[2][it] * oy }, m[2])
    }

    /** Which way to look to see the farm from its road. */
    val fromRoad get() = when (road) { "west" -> Math.PI / 2; "north" -> Math.PI; "east" -> -Math.PI / 2; else -> 0.0 }
}

@Composable
internal fun Farm3D(model: PlanModel) {
    var turn by remember(model) { mutableFloatStateOf(model.fromRoad.toFloat() + 0.5f) }
    var tilt by remember(model) { mutableFloatStateOf(0.55f) }
    val ink = Palette.Text.toArgb(); val north = t("N"); val roadWord = t("Road")
    val said = t("The farm in three dimensions. The buttons below turn it.")
    Canvas(Modifier.fillMaxWidth().aspectRatio(1.25f).clipToBounds().semantics { contentDescription = said }.pointerInput(model) { detectHorizontalDragGestures { change, by -> change.consume(); turn += by * 0.008f / density * 2 } }) {
        val m = model.orbit(turn.toDouble(), tilt.toDouble(), size.width.toDouble(), size.height.toDouble(), 24.dp.toPx().toDouble())
        val words = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = ink; textSize = 13.sp.toPx(); textAlign = Paint.Align.CENTER; typeface = Typeface.DEFAULT_BOLD }
        drawIntoCanvas { c ->
            model.paint(c.nativeCanvas, m, photo = false, line = 1.dp.toPx(), text = minOf(12.sp.toPx(), size.width / 24)) // pictures, so huge text must not make them pile up
            fun mark(text: String, x: Double, y: Double) { m.seen(listOf(doubleArrayOf(x, y, 0.0)), 0.0).firstOrNull()?.let { c.nativeCanvas.drawText(text, it.x.coerceIn(words.measureText(text) / 2, size.width - words.measureText(text) / 2), it.y.coerceIn(words.textSize, size.height - 4f), words) } }
            val w = model.piece.wide; val h = model.piece.high
            mark(north, w / 2, -h * 0.05)
            when (model.road) { "north" -> mark(roadWord, w * 0.25, -h * 0.06); "east" -> mark(roadWord, w * 1.06, h / 2); "west" -> mark(roadWord, -w * 0.06, h / 2); else -> mark(roadWord, w * 0.3, h * 1.06) }
        }
    }
    ButtonRow(Modifier.padding(top = 8.dp)) {
        GhostButton({ turn -= 0.4f }) { ButtonText("⟲ " + t("Turn left"), "⟲ " + t("Left")) }
        GhostButton({ turn += 0.4f }) { ButtonText(t("Turn right") + " ⟳", t("Right") + " ⟳") }
        GhostButton({ tilt = (tilt + 0.2f).coerceAtMost(1.45f) }) { ButtonText("⬆ " + t("Higher")) }
        GhostButton({ tilt = (tilt - 0.2f).coerceAtLeast(0.15f) }) { ButtonText("⬇ " + t("Lower")) }
    }
    Text(t("Drag sideways to look round. The small red figure is a person 1.7 m tall."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
    if (model.blocks.any { it.optInt("tiers") > 0 }) Text(t("Cage sheds are drawn without walls, so you can see the cages."), fontSize = 12.sp, color = Muted)
}

// ---------------------------------------------------------------- on a photo

/** The farmer's photo with the land's corners marked on it. It stays on the phone, and only while the plan is open. */
class LandPhoto(val picture: Bitmap, val piece: Int, marks: List<PointF>) {
    val marks = mutableStateListOf(*marks.toTypedArray())
    val on = mutableStateListOf(*Array(marks.size) { true })
    var view by mutableStateOf<JSONObject?>(null)
    var problem by mutableStateOf("")
    val margin get() = maxOf(picture.width, picture.height) * 0.12f

    fun ask(land: List<DoubleArray>): JSONObject {
        val use = marks.indices.filter { on[it] }
        return JSONObject().put("width", picture.width).put("height", picture.height).put("land", JSONArray(use.map { JSONArray(listOf(land[it][0], land[it][1])) }))
            .put("marks", JSONArray(use.map { JSONArray(listOf(marks[it].x.toDouble(), marks[it].y.toDouble())) }))
    }

    /** The photo with the sheds on it, from the photo's own top left corner. */
    internal fun paint(g: Page2D, model: PlanModel) {
        g.drawBitmap(picture, 0f, 0f, Paint(Paint.FILTER_BITMAP_FLAG))
        val m = view?.optJSONArray("matrix")?.list { getJSONArray(it) }?.map { r -> DoubleArray(4) { r.getDouble(it) } } ?: return
        g.save(); g.clipRect(0f, 0f, picture.width.toFloat(), picture.height.toFloat())
        model.paint(g, m, photo = true, line = maxOf(2f, picture.width / 500f), text = maxOf(14f, picture.width / 32f)); g.restore()
    }

    companion object {
        internal fun start(picture: Bitmap, model: PlanModel): LandPhoto {
            val w = picture.width.toDouble(); val h = picture.height.toDouble()
            val m = model.orbit(model.fromRoad, 0.35, w, h * 0.6, w * 0.1)
            return LandPhoto(picture, model.index, model.piece.points.map { p -> m.seen(listOf(p), 0.0).first().let { PointF(it.x, it.y + (h * 0.35).toFloat()) } })
        }
    }
}

@Composable
internal fun FarmOnPhoto(m: AppModel, model: PlanModel, feet: Boolean) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    if (model.piece.points.size < 4) { Text(t("A photo needs at least four corners to work from, and this piece has three. The 3D view above shows it instead."), fontSize = 14.sp, color = Muted); return }
    var problem by remember { mutableStateOf<String?>(null) }
    val shot = remember { File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("land.jpg") }
    val shotUri = remember { FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", shot) }
    fun use(uri: Uri) { scope.launch {
        problem = null
        try { m.landPhoto = LandPhoto.start(withContext(Dispatchers.IO) { preparePhoto(ctx, uri, 1600).first }, model) }
        catch (e: Exception) { problem = t("That photo couldn't be read.") } finally { if (uri == shotUri) shot.delete() }
    } }
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok -> if (ok) use(shotUri) }
    val gallery = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { it?.let(::use) }
    Text(t("Stand back, or climb somewhere high, so that at least four corners of the land are in one picture. Don't crop it or use the wide-angle lens. The photo stays on this phone."), fontSize = 13.sp, color = Muted)
    ButtonRow(Modifier.padding(vertical = 8.dp)) {
        GhostButton({ runCatching { camera.launch(shotUri) }.onFailure { problem = t("The camera could not be opened.") } }) { ButtonText("📷 " + t("Take a photo")) }
        GhostButton({ runCatching { gallery.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }.onFailure { problem = t("The gallery could not be opened.") } }) { ButtonText("🖼️ " + t("Choose from gallery"), "🖼️ " + t("Choose")) }
    }
    problem?.let { Text(it, color = Bad) }
    val photo = m.landPhoto?.takeIf { it.piece == model.index && it.marks.size == model.piece.points.size } ?: return
    Text(t("Drag each red number onto its corner of the land in your photo."), fontWeight = FontWeight.Bold)
    Text(t("The drawing shows which corner is which. If a corner is just outside the picture, drag its number into the dark border."), fontSize = 13.sp, color = Muted)
    LandDrawing(model.piece, emptyList(), feet, model.road, numbers = true)
    if (photo.marks.size > 4) {
        Text(t("Turn off a corner you can't see. Four are enough."), fontSize = 13.sp, color = Muted)
        ChipRow { photo.marks.indices.forEach { i -> PickChip(photo.on[i], { if (!photo.on[i] || photo.on.count { it } > 4) photo.on[i] = !photo.on[i] }, label = { ChipText(t("Corner %d").format(i + 1)) }) } }
    }
    var settled by remember(photo) { mutableIntStateOf(0) }
    LaunchedEffect(photo, settled, photo.on.toList()) { m.matchPhoto(photo, model.piece.points) }
    PhotoMarks(photo, model) { settled++ }
    val view = photo.view
    if (photo.problem.isNotEmpty()) Text("⚠️ " + t(photo.problem), color = Bad, modifier = Modifier.padding(top = 6.dp))
    else if (view != null) {
        if (view.optBoolean("rough")) Text("⚠️ " + t("The marks don't agree well yet. Move them exactly onto the corners."), color = Warn, modifier = Modifier.padding(top = 6.dp))
        else Text(t("By these marks the photo was taken from about %s above the ground. If that is far from true, a mark is off.").format(lengthWords(view.optDouble("eye_m"), feet)), fontSize = 13.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
        GhostButton({ scope.launch {
            val uri = withContext(Dispatchers.IO) {
                val out = Bitmap.createBitmap(photo.picture.width, photo.picture.height, Bitmap.Config.ARGB_8888); photo.paint(Page2D(out), model)
                val f = File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("farm-plan.jpg")
                f.outputStream().use { out.compress(Bitmap.CompressFormat.JPEG, 90, it) }
                FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", f)
            }
            ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("image/jpeg").putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), t("Save or share this picture")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        } }, Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText("📤 " + t("Save or share this picture"), "📤 " + t("Save or share")) }
    }
}

/** The photo with its numbered marks. A touch near a mark moves it, with a magnifier; anywhere else scrolls the page. */
@Composable
private fun PhotoMarks(photo: LandPhoto, model: PlanModel, settle: () -> Unit) {
    var held by remember(photo) { mutableIntStateOf(-1) }
    val pic = photo.picture; val margin = photo.margin
    val said = t("Your photo with the corners of the land and the outlines of the sheds")
    Canvas(Modifier.fillMaxWidth().padding(top = 8.dp).aspectRatio((pic.width + 2 * margin) / (pic.height + 2 * margin)).clipToBounds().semantics { contentDescription = said }.pointerInput(photo) {
        awaitEachGesture {
            val down = awaitFirstDown()
            val k = size.width / (pic.width + 2 * margin)
            val near = photo.marks.indices.filter { photo.on[it] }.minByOrNull { hypot((photo.marks[it].x + margin) * k - down.position.x, (photo.marks[it].y + margin) * k - down.position.y) } ?: return@awaitEachGesture
            val at = photo.marks[near]; val off = PointF((at.x + margin) * k - down.position.x, (at.y + margin) * k - down.position.y)
            if (hypot(off.x, off.y) > 36.dp.toPx()) return@awaitEachGesture
            down.consume(); held = near
            drag(down.id) { c ->
                c.consume()
                photo.marks[near] = PointF(((c.position.x + off.x) / k - margin).coerceIn(-margin, pic.width + margin), ((c.position.y + off.y) / k - margin).coerceIn(-margin, pic.height + margin))
            }
            held = -1; settle()
        }
    }) {
        val k = size.width / (pic.width + 2 * margin)
        val red = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = 0xCCE11D48.toInt() }; val ring = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = WHITE; style = Paint.Style.STROKE; strokeWidth = 2.dp.toPx() }
        val words = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = WHITE; textSize = 12.dp.toPx(); textAlign = Paint.Align.CENTER; typeface = Typeface.DEFAULT_BOLD }
        drawIntoCanvas { c ->
            val g = c.nativeCanvas
            fun scene() { g.drawColor(0xFF1E293B.toInt()); g.save(); g.scale(k, k); g.translate(margin, margin); photo.paint(g, model); g.restore() }
            scene()
            photo.marks.forEachIndexed { i, q -> if (photo.on[i]) {
                val x = (q.x + margin) * k; val y = (q.y + margin) * k
                g.drawCircle(x, y, 11.dp.toPx(), if (i == held) Paint(red).apply { alpha = 60 } else red); g.drawCircle(x, y, 11.dp.toPx(), ring)
                if (i != held) g.drawText("${i + 1}", x, y - (words.ascent() + words.descent()) / 2, words)
            } }
            photo.marks.getOrNull(held)?.let { q -> // what the finger hides, three times bigger, in the corner away from it
                val x = (q.x + margin) * k; val y = (q.y + margin) * k; val r = minOf(size.width, size.height) * 0.2f; val cx = if (x < size.width / 2) size.width - r - 6.dp.toPx() else r + 6.dp.toPx(); val cy = r + 6.dp.toPx()
                g.save(); g.clipPath(Path().apply { addCircle(cx, cy, r, Path.Direction.CW) }); g.translate(cx, cy); g.scale(3f, 3f); g.translate(-x, -y); scene(); g.restore()
                g.drawCircle(cx, cy, r, ring); g.drawLine(cx - r / 4, cy, cx + r / 4, cy, ring); g.drawLine(cx, cy - r / 4, cx, cy + r / 4, ring)
            }
        }
    }
}
