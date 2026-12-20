package app.farmmanager

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.background
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import android.media.ExifInterface
import android.net.Uri
import android.util.Base64
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import java.io.ByteArrayOutputStream
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * A photo, made ready to send: turned upright, at most [maxPx] on its long side, re-saved as JPEG. Re-saving
 * drops the photo's EXIF data, so its location never leaves the phone.
 */
fun preparePhoto(ctx: Context, uri: Uri, maxPx: Int = 1600, quality: Int = 85): Pair<Bitmap, String> {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    ctx.contentResolver.openInputStream(uri).use { BitmapFactory.decodeStream(it, null, bounds) }
    var sample = 1
    while (maxOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= maxPx) sample *= 2
    var bmp = ctx.contentResolver.openInputStream(uri).use { BitmapFactory.decodeStream(it, null, BitmapFactory.Options().apply { inSampleSize = sample }) }
        ?: error("That photo couldn't be opened.")
    val turn = runCatching {
        ctx.contentResolver.openInputStream(uri).use { s ->
            when (ExifInterface(s!!).getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL)) {
                ExifInterface.ORIENTATION_ROTATE_90 -> 90f
                ExifInterface.ORIENTATION_ROTATE_180 -> 180f
                ExifInterface.ORIENTATION_ROTATE_270 -> 270f
                else -> 0f
            }
        }
    }.getOrDefault(0f)
    val scale = minOf(1f, maxPx.toFloat() / maxOf(bmp.width, bmp.height))
    if (turn != 0f || scale < 1f) {
        val mx = Matrix().apply { postScale(scale, scale); postRotate(turn) }
        bmp = Bitmap.createBitmap(bmp, 0, 0, bmp.width, bmp.height, mx, true)
    }
    val out = ByteArrayOutputStream()
    bmp.compress(Bitmap.CompressFormat.JPEG, quality, out)
    return bmp to Base64.encodeToString(out.toByteArray(), Base64.NO_WRAP)
}

/** Identify a plant from a photo (by the laptop's local agent), then add it to the plant list. */
@Composable
fun IdentifyScreen(m: AppModel) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var note by rememberSaveable { mutableStateOf("") }
    var name by rememberSaveable { mutableStateOf("") }
    var preview by remember { mutableStateOf<Bitmap?>(null) }
    var problem by remember { mutableStateOf<String?>(null) }
    val shot = remember { File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("plant.jpg") }
    val shotUri = remember { FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", shot) }

    fun send(uri: Uri) {
        problem = null
        scope.launch {
            try {
                val (bmp, b64) = withContext(Dispatchers.IO) { preparePhoto(ctx, uri) }
                preview = bmp
                m.identify(b64, note)
            } catch (e: Exception) {
                problem = e.message ?: "That photo couldn't be read."
            } finally {
                if (uri == shotUri) shot.delete()
            }
        }
    }
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok -> if (ok) send(shotUri) }
    val gallery = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri -> if (uri != null) send(uri) }

    val run = m.idRun
    // The photo kept on the phone for the identification being shown.
    val kept = remember(run?.optString("id")) {
        run?.optString("id")?.let { m.idPhoto(it) }?.let { b -> runCatching { Base64.decode(b, Base64.DEFAULT).let { BitmapFactory.decodeByteArray(it, 0, it.size) } }.getOrNull() }
    }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Row(Modifier.padding(horizontal = 4.dp)) { TextButton({ m.back() }, modifier = Modifier.background(if (Look.pro) Look.card.copy(alpha = 0.9f) else Color.Transparent, RoundedCornerShape(50))) { Text("‹ Back") } }
        (preview ?: kept)?.let {
            Image(it.asImageBitmap(), "The plant photo", contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxWidth().heightIn(max = 260.dp).padding(horizontal = 12.dp))
        }
        when {
            run == null -> Panel("📷 What plant is this?") {
                Text(t("Take a photo of the plant, or choose one. Your laptop identifies it, through Pl@ntNet or its AI agent, and sends the answer straight back with how to care for it. Only the photo is sent: no location."), fontSize = 14.sp, color = Muted)
                Spacer(Modifier.height(8.dp))
                InputField(note, { note = it.take(300) }, label = { Text("Anything to add? (optional)") }, modifier = Modifier.fillMaxWidth())
                Spacer(Modifier.height(8.dp))
                Button({ camera.launch(shotUri) }, modifier = Modifier.fillMaxWidth(), enabled = !m.busy) { Text("📷 Take a photo") }
                FilledTonalButton({ gallery.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }, modifier = Modifier.fillMaxWidth(), enabled = !m.busy) { Text("🖼️ Choose from the gallery") }
                if (m.busy) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 3.dp)
                    Text(t("Your laptop is identifying it. The answer appears here, usually within seconds."), fontSize = 14.sp)
                }
                problem?.let { Text(it, color = Bad) }
                if (!m.busy) m.error?.let { Text(it, color = Bad) }
                if (m.link == null) Text("This needs the laptop: pair it in ⚙ Settings › Sync first.", fontSize = 13.sp, color = Warn)
            }
        }
        if (run == null) {
            Panel("⌨️ " + t("Know its name?")) {
                Text(t("Type the name and the agent finds how to care for it. This works even when the photo can't be read."), fontSize = 13.sp, color = Muted)
                InputField(name, { name = it.take(100) }, label = { Text(t("Plant name, e.g. Money plant")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Spacer(Modifier.height(6.dp))
                FilledTonalButton({ m.identify("", note, name) }, enabled = !m.busy && name.isNotBlank(), modifier = Modifier.fillMaxWidth()) { Text("🔎 " + t("Look it up")) }
            }
            RecentIds(m)
        }
        when {
            run == null -> {}
            run.optString("status") == "pending" -> Panel {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(Modifier.padding(end = 12.dp), color = Leaf)
                    Column {
                        Text("Identifying…", fontWeight = FontWeight.Bold)
                        Text(t("Your laptop's local agent is working on it. This can take a few minutes. You can leave this page: it stays under Recent identifications here and on the Plants tab."), fontSize = 13.sp, color = Muted)
                    }
                }
            }
            run.optString("status") == "failed" -> Panel("It couldn't be identified") {
                Text(run.optString("error").ifEmpty { "Something went wrong." })
                Spacer(Modifier.height(8.dp))
                val id = run.optString("id")
                if (m.idPhoto(id) != null) Button({ preview = null; m.retryIdentify(id) }, enabled = !m.busy) { Text("🔁 " + t("Try this photo again")) }
                if (run.optString("kind") == "name" && run.optString("query").isNotEmpty()) Button({ m.identify("", "", run.optString("query")) }, enabled = !m.busy) { Text("🔁 " + t("Look it up again")) }
                FilledTonalButton({ m.clearIdentify(); preview = null }) { Text(t("Type the name or try another photo")) }
            }
            else -> IdentifyResult(m, run.optJSONObject("result")) { m.clearIdentify(); preview = null }
        }
    }
}

@Composable
private fun IdentifyResult(m: AppModel, res: org.json.JSONObject?, again: () -> Unit) {
    if (res == null || !res.optBoolean("is_plant", true)) {
        Panel("No plant found") {
            Text(res?.optString("note").orEmpty().ifEmpty { "The photo doesn't seem to show a plant. Try a clearer photo of its leaves." })
            Spacer(Modifier.height(8.dp))
            Button(again) { Text("Try another photo") }
        }
        return
    }
    val matches = res.optJSONArray("matches").list { getJSONObject(it) }
    val care = res.optJSONObject("care")
    Panel("🌿 ${matches.firstOrNull()?.s("common_name") ?: care?.s("name") ?: "Plant"}") {
        matches.forEachIndexed { i, mt ->
            Text("${if (i == 0) "Most likely" else "Or"}: ${mt.s("common_name")} (${mt.s("scientific_name")}), ${(mt.optDouble("confidence") * 100).toInt()} % sure",
                fontSize = 14.sp, fontWeight = if (i == 0) FontWeight.Bold else FontWeight.Normal)
        }
        if (res.optString("note").isNotEmpty()) Text(res.optString("note"), fontSize = 13.sp, color = Muted)
    }
    care?.let { g ->
        Panel("How to care for it") {
            Field("Light", g.s("light").replace('_', ' '))
            g.optJSONArray("water_days")?.let { w -> Field("Water", "every ${w.optInt(0)}–${w.optInt(1)} days") }
            if (g.s("water_how").isNotEmpty()) Text(g.s("water_how"), fontSize = 13.sp, color = Muted)
            Field("Humidity", g.s("humidity"))
            g.optJSONArray("temp_c")?.let { t -> Field("Temperature", "${t.optInt(0)}–${t.optInt(1)} °C") }
            g.optJSONObject("fertilizer")?.let { f -> Field("Feed", "${f.s("kind")}, every ${f.optInt("every_days")} days") }
            Field("Soil", g.s("soil"))
            Field("Pets", if (g.has("pet_safe")) (if (g.optBoolean("pet_safe")) "Safe for pets" else g.s("toxicity").ifEmpty { "Not safe for pets" }) else "")
        }
    }
    var nickname by rememberSaveable { mutableStateOf("") }
    var room by rememberSaveable { mutableStateOf("") }
    Panel("Add it to your plants?") {
        if (m.farm?.role == "worker") Text("A manager or the owner can add plants.", color = Muted)
        else {
            InputField(nickname, { nickname = it.take(60) }, label = { Text("Its name (optional)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            // Type-ahead from the rooms the other plants are in.
            val rooms = remember(m.plants) { m.plants?.optJSONArray("plants").list { getJSONObject(it).s("room") } }
            AutoField(room, { room = it.take(60) }, rooms, Modifier.fillMaxWidth(), label = { Text(t("Room or spot (optional)")) })
            Spacer(Modifier.height(8.dp))
            Button({ m.addIdentified(nickname, room) }, modifier = Modifier.fillMaxWidth(), enabled = care != null || res.optString("catalog_id").isNotEmpty()) { Text("🪴 Add to my plants") }
        }
        Spacer(Modifier.height(4.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { TextButton(again) { Text("Identify another") } }
    }
}


/** The last few identifications, so a slow or failed one can always be opened again. */
@Composable
fun RecentIds(m: AppModel, limit: Int = 8) {
    val list = m.idList.take(limit)
    if (list.isEmpty()) return
    Panel("🕘 " + t("Recent identifications")) {
        if (list.any { it.optString("status") != "pending" })
            TextButton({ m.clearIds(null) }) { Text("🧹 " + t("Clear finished")) }
        list.forEach { r ->
            val res = r.optJSONObject("result")
            val label = when (r.optString("status")) {
                "pending" -> "⏳ " + t("Identifying…")
                "failed" -> "⚠️ " + t("Couldn't identify")
                else -> "✅ " + (res?.optJSONArray("matches")?.optJSONObject(0)?.optString("common_name").orEmpty()
                    .ifEmpty { res?.optJSONObject("care")?.optString("name").orEmpty() }.ifEmpty { t("Done") })
            }
            val what = if (r.optString("kind") == "name") "⌨️ " + r.optString("query") else "📷 " + t("Photo")
            Row(Modifier.fillMaxWidth().clickable { m.showIdentify(r) }.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(label, fontWeight = FontWeight.Bold)
                    Text(what + " · " + shortDay(r.optString("created_at").take(10)), fontSize = 12.sp, color = Muted)
                }
                if (r.optString("status") != "pending")
                    TextButton({ m.clearIds(r.optString("id")) }) { Text("✕", fontSize = 18.sp, color = Muted) }
                else Text("›", fontSize = 22.sp, color = Muted)
            }
        }
    }
}
