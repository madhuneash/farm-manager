package app.farmmanager

import android.provider.Settings as AndroidSettings
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.Animatable
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.delay
import org.json.JSONObject
import kotlin.math.max
import kotlin.math.min

/**
 * The professional look's background: the farm's own animal photos, each slowly zooming in on the animal's
 * head and fading into the next. A photo that hasn't been framed shows its middle.
 */
object Slides {
    var list by mutableStateOf<List<JSONObject>>(emptyList())
    var loader: (suspend (String) -> ImageBitmap?)? = null
}

/** A photo's framed part as fractions of its width and height, or null when it hasn't been framed. */
fun focusOf(p: JSONObject): Rect? = p.optJSONObject("focus")?.let {
    Rect(it.optDouble("x").toFloat(), it.optDouble("y").toFloat(), (it.optDouble("x") + it.optDouble("w")).toFloat(), (it.optDouble("y") + it.optDouble("h")).toFloat())
}.takeIf { it != null && it.width > 0f && it.height > 0f }

/**
 * The part of a [imgW]×[imgH] picture to show on a screen of aspect [aspect] (width/height): the framed head
 * with room around it, or the middle when there's no frame. [zoom] above 1 closes in on the head.
 */
fun slideCrop(imgW: Float, imgH: Float, aspect: Float, focus: Rect?, zoom: Float = 1f): Rect {
    val cx = (focus?.center?.x ?: 0.5f) * imgW
    val cy = (focus?.center?.y ?: 0.45f) * imgH
    var ch = if (focus != null) max(focus.height * imgH * 1.7f, focus.width * imgW * 1.7f / aspect) else imgH
    var cw = ch * aspect
    if (cw > imgW) { cw = imgW; ch = cw / aspect }
    if (ch > imgH) { ch = imgH; cw = ch * aspect }
    cw /= zoom; ch /= zoom
    val left = (cx - cw / 2).coerceIn(0f, imgW - cw)
    val top = (cy - ch / 2).coerceIn(0f, imgH - ch)
    return Rect(left, top, left + cw, top + ch)
}

@Composable
fun SlideShow() {
    val slides = Slides.list
    var index by remember { mutableIntStateOf(0) }
    LaunchedEffect(slides.size) {
        while (slides.size > 1) {
            delay(9_000)
            index = (index + 1) % slides.size
        }
    }
    Box(Modifier.fillMaxSize().background(Look.page)) {
        Crossfade(targetState = slides.getOrNull(index % max(1, slides.size)), animationSpec = tween(1_500), label = "slides") { p ->
            if (p != null) Slide(p)
        }
        // A light veil, so cards and text stay easy to read on top.
        Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Look.page.copy(alpha = 0.45f), Look.page.copy(alpha = 0.62f), Look.page.copy(alpha = 0.82f)))))
    }
}

@Composable
private fun Slide(p: JSONObject) {
    val ctx = LocalContext.current
    val still = remember { AndroidSettings.Global.getFloat(ctx.contentResolver, AndroidSettings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f }
    var bmp by remember(p.s("id")) { mutableStateOf<ImageBitmap?>(null) }
    LaunchedEffect(p.s("id")) { bmp = Slides.loader?.invoke(p.s("id")) }
    // A gentle zoom in and back out, always around the same point, so the picture never drifts or shakes.
    val zoom = remember(p.s("id")) { Animatable(1f) }
    LaunchedEffect(p.s("id")) {
        if (still) return@LaunchedEffect
        zoom.animateTo(1.08f, tween(4_500, easing = FastOutSlowInEasing))
        zoom.animateTo(1f, tween(4_500, easing = FastOutSlowInEasing))
    }
    val b = bmp ?: return
    val focus: Rect? = null // the whole picture, centred
    var area by remember { mutableStateOf(IntSize.Zero) }
    // The still frame: the whole picture filling the screen, fixed for the whole slide.
    val crop = remember(b, area) {
        if (area.height == 0) null else slideCrop(b.width.toFloat(), b.height.toFloat(), area.width.toFloat() / area.height, focus)
    }
    // Zoom around the middle of the picture.
    val pivot = crop?.let {
        val cx = (focus?.center?.x ?: 0.5f) * b.width
        val cy = (focus?.center?.y ?: 0.45f) * b.height
        TransformOrigin(((cx - it.left) / it.width).coerceIn(0f, 1f), ((cy - it.top) / it.height).coerceIn(0f, 1f))
    } ?: TransformOrigin.Center
    Canvas(Modifier.fillMaxSize().onSizeChanged { area = it }.graphicsLayer {
        scaleX = zoom.value
        scaleY = zoom.value
        transformOrigin = pivot
    }) {
        val c = crop ?: return@Canvas
        val scale = size.width / c.width
        // Scaled smoothly (not in whole pixels), so the zoom doesn't jitter.
        withTransform({
            translate(-c.left * scale, -c.top * scale)
            scale(scale, scale, Offset.Zero)
        }) { drawImage(b) }
    }
}

@Composable
fun chipOnPhoto() = androidx.compose.material3.FilterChipDefaults.filterChipColors(containerColor = if (Look.pro) Look.card else Color.Transparent)
