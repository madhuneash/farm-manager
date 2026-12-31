package app.farmmanager

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.core.content.FileProvider
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

// Help with a sick animal, a pest or a crop disease: type what you see, add photos, and the AI helper (this phone's own,
// or the laptop's) finds the likely causes with organic and inorganic remedies. Answers stay on the record they are about.

const val HELP_PHOTOS = 3

/** A photo waiting to be sent with a question. */
data class HelpPhoto(val picture: Bitmap, val base64: String)

/** The engine keeps photos up to 600 KB: a very detailed one is made smaller until it fits. */
private fun helpPhoto(ctx: Context, uri: Uri): HelpPhoto {
    for ((px, quality) in listOf(1280 to 82, 1100 to 72, 900 to 60)) {
        val (bmp, b64) = preparePhoto(ctx, uri, px, quality)
        if (b64.length < 800_000) return HelpPhoto(bmp, b64)
    }
    error(t("That photo couldn't be read."))
}

/** What a question can be about: the kinds on this farm first, then every other animal the app knows, as a farmer may ask for a friend. */
internal fun helpChoices(m: AppModel): List<Choice> {
    val counts = m.dashboard?.optJSONObject("counts")
    fun here(id: String) = (counts?.optJSONObject(id)?.optInt("total") ?: 0) > 0
    val bees = Choice("bees", "🐝 " + t("Bees"), t("On your farm").takeIf { (m.apiary?.optJSONObject("apiary")?.optInt("kept") ?: 0) > 0 } ?: t("Bees"))
    fun choice(x: JSONObject, group: String) = Choice(x.s("id"), speciesIcon(x.s("id")) + " " + t(x.s("name")), t(group))
    val (mine, others) = allSpecies.partition { here(it.s("id")) }
    val ownBees = bees.group == t("On your farm")
    return mine.map { choice(it, "On your farm") } + listOfNotNull(bees.takeIf { ownBees }, Choice("crops", "🌾 " + t("Crops"), t("On your farm"))) +
        helpKinds.flatMap { (g, words) -> others.filter { it.s("category").ifEmpty { "fish" } == g }.map { choice(it, words) } } + listOfNotNull(bees.takeIf { !ownBees })
}

private val helpKinds = listOf("poultry" to "Poultry", "livestock" to "Livestock", "fish_edible" to "Fish and prawns for food", "fish_ornamental" to "Ornamental fish", "fish" to "Fish")

/** The way in on a record's own page. */
@Composable
fun HelpPanel(m: AppModel, type: String, id: String, label: String) = Panel {
    OpenRow("🩺", t("Ask for help"), t("Describe it or add a photo to get the likely cause and the remedies.")) { m.open(Page.Help(type, id, label)) }
}

@Composable
fun HelpScreen(m: AppModel, start: Page.Help) {
    // Opened without a subject, the farmer first says what it is about.
    var about by remember(start) { mutableStateOf(start.takeIf { it.type.isNotEmpty() }) }
    LazyColumn(Modifier.fillMaxSize()) {
        item { AskPanel(m, start, about) { about = it } }
        val list = m.helpList
        if (list == null) item { Loading(2) }
        else if (list.isEmpty()) item { ListHead(t("Earlier questions"), t("Nothing asked yet.")) }
        else {
            item { SectionHead(t("Earlier questions") + " (${list.size})") }
            items(list, key = { it.s("id") }) { h -> HelpCard(m, h, start.type.isEmpty(), h === list.first()) }
        }
        item { Spacer(Modifier.height(80.dp)) }
    }
}

@Composable
private fun AskPanel(m: AppModel, start: Page.Help, about: Page.Help?, pick: (Page.Help) -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val draft = "help $start"
    val question = Drafts[draft]
    var problem by remember { mutableStateOf<String?>(null) }
    val shot = remember { File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("help.jpg") }
    val shotUri = remember { FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", shot) }
    fun add(uris: List<Uri>) {
        problem = null
        scope.launch {
            try {
                for (u in uris.take(HELP_PHOTOS - m.helpPhotos.size)) m.helpPhotos = m.helpPhotos + withContext(Dispatchers.IO) { helpPhoto(ctx, u) }
            } catch (e: Exception) {
                problem = e.message ?: t("That photo couldn't be read.")
            } finally {
                if (shotUri in uris) shot.delete()
            }
        }
    }
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok -> if (ok) add(listOf(shotUri)) }
    val gallery = rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia(HELP_PHOTOS)) { add(it) }

    Panel("🩺 " + (if (start.type.isEmpty()) t("Ask for help") else start.label)) {
        if (m.helpBusy) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 3.dp)
                Text(t("Looking for the answer. This can take a few minutes. You can leave this page: the answer is kept here."), modifier = Modifier.weight(1f))
            }
            return@Panel
        }
        if (start.type.isEmpty()) {
            Text(t("What is it about?"), fontWeight = FontWeight.Bold)
            PickField(t("Animal or crop"), about?.let { it.id.ifEmpty { it.type } }.orEmpty(), helpChoices(m)) { id ->
                pick(if (id == "crops") Page.Help("crops", "", t("Crops")) else Page.Help("species", id, t(speciesName(id))))
            }
            Text(t("For one animal, flock or plot, ask on its own page: its age and treatments then go with the question."), fontSize = 13.sp, color = Muted)
            Spacer(Modifier.height(8.dp))
        }
        InputField(question, { Drafts[draft] = it.take(1000) }, label = { Text(t("What do you see, or want to know?")) }, minLines = 3, modifier = Modifier.fillMaxWidth())
        Spacer(Modifier.height(8.dp))
        if (m.helpPhotos.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            m.helpPhotos.forEach { p ->
                Box {
                    Image(p.picture.asImageBitmap(), t("Photo"), contentScale = ContentScale.Crop, modifier = Modifier.size(96.dp).clip(RoundedCornerShape(12.dp)))
                    IconButton({ m.helpPhotos = m.helpPhotos - p }, Modifier.align(Alignment.TopEnd)) {
                        Box(Modifier.size(24.dp).clip(RoundedCornerShape(12.dp)), contentAlignment = Alignment.Center) {
                            Image(androidx.compose.ui.graphics.painter.ColorPainter(Palette.Deep), null, Modifier.size(24.dp))
                            Icon(Icons.Rounded.Close, t("Remove"), Modifier.size(16.dp))
                        }
                    }
                }
            }
        }
        if (m.helpPhotos.size < HELP_PHOTOS) ButtonRow(Modifier.padding(top = 6.dp)) {
            GhostButton({ runCatching { camera.launch(shotUri) }.onFailure { problem = t("The camera could not be opened.") } }) { ButtonText("📷 " + t("Take a photo")) }
            GhostButton({ runCatching { gallery.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }.onFailure { problem = t("The gallery could not be opened.") } }) { ButtonText("🖼️ " + t("Choose from gallery"), "🖼️ " + t("Choose")) }
        }
        Text(t("Up to 3 photos, close and sharp, in daylight: the sore part, the leaf's both sides, or the whole animal."), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(10.dp))
        PopButton({ about?.let { a -> problem = null; m.askHelp(a, question) { Drafts[draft] = "" } } }, enabled = about != null && (question.isNotBlank() || m.helpPhotos.isNotEmpty()), modifier = Modifier.fillMaxWidth()) { ButtonText("🔎 " + t("Find the cause and remedy"), "🔎 " + t("Find out")) }
        (problem ?: m.helpError)?.let { Text(it, color = Bad, modifier = Modifier.padding(top = 6.dp)) }
        Text(t("The question, the photos and this record's details go to the AI helper, and crop photos to Pl@ntNet."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
    }
}

/** One question with its answer; the newest is open, the others open with a tap. */
@Composable
private fun HelpCard(m: AppModel, h: JSONObject, showLabel: Boolean, newest: Boolean) {
    var open by rememberSaveable(h.s("id")) { mutableStateOf(newest) }
    var big by remember { mutableStateOf<String?>(null) }
    var ask by remember { mutableStateOf(false) }
    val res = h.optJSONObject("result") ?: JSONObject()
    val status = h.s("status")
    Panel {
        Column(Modifier.fillMaxWidth().clickable { open = !open }) {
            Text(h.s("question").ifEmpty { t("Photo question") }, fontWeight = FontWeight.Bold, maxLines = if (open) Int.MAX_VALUE else 2, overflow = TextOverflow.Ellipsis)
            Text(listOf(if (showLabel) t(h.s("label")) else "", dayText(h.s("created_at").take(10))).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
            if (!open && status == "done") Text(causes(res).firstOrNull()?.s("name") ?: res.s("summary"), fontSize = 14.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        if (status == "pending") Row(Modifier.padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 3.dp)
            Text(t("Still looking for the answer."), modifier = Modifier.weight(1f))
        }
        if (status == "failed") Text(h.s("error").ifEmpty { t("No answer came. Ask again.") }, color = Bad, modifier = Modifier.padding(top = 6.dp))
        if (open) {
            val photos = h.optJSONArray("photos").list { getString(it) }
            if (photos.isNotEmpty()) FlowRow(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                photos.forEach { id -> PhotoImage(m, id, Modifier.size(80.dp).clip(RoundedCornerShape(12.dp)).clickable { big = id }) }
            }
            if (status == "done") HelpAnswer(res)
            if (status != "pending" && canSetUp(m)) TextButton({ ask = true }) { ButtonText("🗑️ " + t("Delete this question"), "🗑️ " + t("Delete")) }
        }
    }
    big?.let { id ->
        Dialog(onDismissRequest = { big = null }) {
            Column(Modifier.clip(RoundedCornerShape(28.dp))) { PhotoImage(m, id, Modifier.fillMaxWidth().heightIn(min = 200.dp, max = 520.dp).clickable { big = null }) }
        }
    }
    if (ask) FormSheet({ ask = false }, title = { Text(t("Delete this question?")) }, text = { Text(t("The answer and its photos are deleted too.")) },
        confirmButton = { PopButton({ ask = false; m.deleteHelp(h.s("id")) }) { ButtonText(t("Yes, delete")) } },
        dismissButton = { TextButton({ ask = false }) { ButtonText(t("Cancel")) } })
}

private fun causes(res: JSONObject) = res.optJSONArray("causes").list { getJSONObject(it) }

/** How fast to act, in words; the colour only repeats it. */
fun urgencyText(u: String): String = when (u) {
    "now" -> "🔴 " + t("Act now")
    "soon" -> "🟠 " + t("Act within 2 or 3 days")
    "watch" -> "🟡 " + t("Keep watching")
    else -> "🟢 " + t("Nothing to worry about")
}

fun causeKind(k: String): String = when (k) {
    "disease" -> t("Disease"); "pest" -> t("Pest"); "parasite" -> t("Parasite"); "deficiency" -> t("Lack of a nutrient"); "injury" -> t("Injury")
    "weather" -> t("Weather"); "poisoning" -> t("Poisoning"); "care" -> t("Care"); else -> ""
}

fun likelihoodText(l: String): String = when (l) { "high" -> t("Very likely"); "medium" -> t("Possible"); else -> t("Less likely") }

@Composable
private fun HelpAnswer(res: JSONObject) {
    val ctx = LocalContext.current
    @Composable fun head(s: String) { Spacer(Modifier.height(14.dp)); MicroHeader(s); Spacer(Modifier.height(4.dp)) }
    @Composable fun points(title: String, key: String) {
        val l = res.optJSONArray(key).list { getString(it) }
        if (l.isNotEmpty()) { head(title); l.forEach { Point(it) } }
    }
    @Composable fun remedies(title: String, key: String) {
        val l = res.optJSONArray(key).list { getJSONObject(it) }
        if (l.isEmpty()) return
        head(title)
        l.forEach { r ->
            Column(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
                Text(r.s("name"), fontWeight = FontWeight.Bold)
                if (r.s("for").isNotEmpty()) Text(r.s("for"), fontSize = 13.sp, color = Muted)
                if (r.optBoolean("vet")) Text("⚕️ " + t("Only as a vet prescribes"), fontSize = 14.sp, fontWeight = FontWeight.Bold, color = Warn)
                if (r.s("amount").isNotEmpty()) Labelled(t("How much to use"), r.s("amount"))
                if (r.s("how").isNotEmpty()) Labelled(t("How to use"), r.s("how"))
                if (r.s("wait").isNotEmpty()) Labelled("⏳ " + t("Waiting time"), r.s("wait"))
                if (r.s("safety").isNotEmpty()) Labelled("🧤 " + t("Safety"), r.s("safety"))
            }
        }
    }
    val urgency = res.s("urgency")
    Spacer(Modifier.height(10.dp))
    if (res.optBoolean("photo_unread")) { Text("📷 " + t("The AI helper could not see the photo. This answer comes only from the words and the records: describe the marks, colours and swelling, and ask again."), color = Warn, fontSize = 14.sp); Spacer(Modifier.height(8.dp)) }
    if (urgency.isNotEmpty() && (urgency != "none" || causes(res).isNotEmpty())) {
        Text(urgencyText(urgency), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, color = when (urgency) { "now" -> Bad; "none" -> Good; else -> Warn })
        if (res.s("urgency_why").isNotEmpty()) Text(res.s("urgency_why"), fontSize = 14.sp)
        Spacer(Modifier.height(6.dp))
    }
    Text(res.s("summary"))
    points(t("Do this now"), "do_now")
    if (causes(res).isNotEmpty()) {
        head(t("What it may be"))
        causes(res).forEach { c ->
            Column(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
                Text(c.s("name"), fontWeight = FontWeight.Bold)
                Text(listOf(likelihoodText(c.s("likelihood")), causeKind(c.s("kind")), c.s("english").takeIf { it != c.s("name") }.orEmpty()).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Muted)
                if (c.s("why").isNotEmpty()) Text(c.s("why"), fontSize = 15.sp)
                val check = c.optJSONArray("check").list { getString(it) }
                if (check.isNotEmpty()) { Text("🔍 " + t("To be sure, check"), Modifier.padding(top = 4.dp), fontSize = 12.sp, color = Muted); check.forEach { Point(it) } }
            }
        }
    }
    if (res.optBoolean("unchecked")) { Spacer(Modifier.height(10.dp)); Text("⚠️ " + t("No web page could be checked for this answer, so amounts of medicines and sprays are left out. Ask a vet or an agriculture officer."), color = Warn, fontSize = 14.sp) }
    remedies("🌿 " + t("Organic and home remedies"), "organic")
    remedies("💊 " + t("Medicines and chemicals"), "inorganic")
    points("🚫 " + t("Avoid"), "avoid")
    points(t("To prevent it"), "prevention")
    points(t("For a surer answer"), "ask")
    val sources = res.optJSONArray("sources").list { getJSONObject(it) }.filter { it.s("url").startsWith("https://") || it.s("url").startsWith("http://") }
    if (sources.isNotEmpty()) {
        head(t("Where this comes from"))
        sources.forEach { s ->
            Text("🔗 " + s.s("title").ifEmpty { Uri.parse(s.s("url")).host.orEmpty() }, Modifier.fillMaxWidth()
                .clickable { runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(s.s("url"))).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } }.padding(vertical = 10.dp),
                fontSize = 13.sp, color = Palette.Steel, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
    }
    Spacer(Modifier.height(8.dp))
    Text(t("The AI helper can be wrong. Check with a vet before giving a medicine, and follow the label of every spray."), fontSize = 13.sp, color = Muted)
}

/** One point of a list; its second line starts under the first word. */
@Composable
private fun Point(text: String) = Row(Modifier.padding(vertical = 2.dp)) {
    Text("•", Modifier.padding(end = 8.dp), fontSize = 15.sp)
    Text(text, Modifier.weight(1f), fontSize = 15.sp)
}

/** A small label with its text under it, for words too long to sit at the right edge. */
@Composable
private fun Labelled(label: String, text: String) = Column(Modifier.padding(top = 4.dp)) {
    Text(label, fontSize = 12.sp, color = Muted)
    Text(text, fontSize = 15.sp)
}
