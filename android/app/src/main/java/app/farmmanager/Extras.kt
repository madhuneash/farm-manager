package app.farmmanager

import androidx.compose.material3.FilledTonalIconButton
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Paint
import android.graphics.Typeface
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.core.content.FileProvider
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.codescanner.GmsBarcodeScannerOptions
import com.google.mlkit.vision.codescanner.GmsBarcodeScanning
import com.google.mlkit.common.sdkinternal.MlKitContext
import java.io.File
import java.net.URLDecoder
import java.time.LocalDate
import java.util.Currency
import kotlin.math.roundToInt
import kotlin.math.roundToLong
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

// The quick-add button, QR labels and scanning, photos, milk and egg charts, and the offline badge.

internal val dairy = setOf("cow", "buffalo", "goat", "sheep")
internal val poultry = setOf("chicken", "duck", "quail")
internal val gone = setOf("sold", "died", "dead", "slaughtered", "given_away", "culled", "removed")

// ---------------------------------------------------------------- offline badge

/** Shown under the farm name while the phone can't sync with the laptop. Entries still save on the phone. */
@Composable
fun OfflineBadge(m: AppModel) {
    val l = m.link ?: return
    if (l.lastError.isEmpty() || m.syncing) return
    Text("📴 " + t("Laptop not reachable · entries are saved on this phone"), fontSize = 12.sp, color = MaterialTheme.colorScheme.onTertiaryContainer,
        modifier = Modifier.fillMaxWidth().padding(bottom = 3.dp).background(MaterialTheme.colorScheme.tertiaryContainer, RoundedCornerShape(12.dp))
            .clickable { m.open(Page.Settings) }.padding(horizontal = 10.dp, vertical = 4.dp))
}

// ---------------------------------------------------------------- quick add

enum class Quick(val icon: String, val label: String) {
    NewAnimal("➕", "New animal"), NewBatch("🐣", "New flock or batch"), NewFish("🐟", "New fish batch"), Birth("🍼", "A birth"), Mating("💞", "Mating / AI"),
    Eggs("🥚", "Eggs collected"), Milk("🥛", "Milk"), Death("🕊️", "A death"), Sale("💰", "A sale"),
    Feed("🌾", "Feed used"), FeedBought("🛒", "Feed bought"), Expense("💸", "An expense"), Identify("📷", "Identify and add a plant"), Reminder("🔔", "A reminder"),
}

/** What a reminder added from this + is on: the page's animal, hive, plot or plant, or the farm. */
fun QuickContext.noteSubject(): NoteSubject =
    if (subjectType != null && subjectId != null) NoteSubject(subjectType, subjectId, label, species ?: "") else NoteSubject("farm", "", t("The farm"))

/** Where the + was pressed: a tab, one species on the Animals tab, or one animal's or batch's page. */
data class QuickContext(
    val species: String? = null, val subjectType: String? = null, val subjectId: String? = null,
    val label: String = "", val female: Boolean = false, val plants: Boolean = false, val crops: Boolean = false,
    val bees: Boolean = false, val storeGroup: String? = null, val feed: Boolean = false,
)

internal val mammals = setOf("cow", "buffalo", "goat", "sheep", "pig", "horse", "rabbit", "dog")
private val litters = setOf("rabbit") // young kept as a litter; breeders have their own IDs

/** The entries that fit where the + was pressed, most likely first. Every place offers a reminder last. */
fun quickOptions(c: QuickContext): List<Quick> = baseOptions(c) + Quick.Reminder

private fun baseOptions(c: QuickContext): List<Quick> {
    val sp = c.species
    return when {
        c.subjectType == "houseplant" || c.subjectType == "plot" -> listOf(Quick.Expense)
        c.plants -> listOf(Quick.Identify, Quick.Expense)
        c.feed -> listOf(Quick.Feed, Quick.FeedBought)
        c.crops -> listOf(Quick.Expense)
        c.subjectType == "animal" -> listOfNotNull(
            Quick.Milk.takeIf { c.female && sp in dairy }, Quick.Birth.takeIf { c.female }, Quick.Mating.takeIf { c.female },
            Quick.Death, Quick.Sale,
        )
        c.subjectType == "batch" -> listOfNotNull(Quick.Eggs.takeIf { sp in poultry }, Quick.Death, Quick.Sale, Quick.Feed)
        sp == null -> listOf(Quick.NewAnimal, Quick.NewBatch, Quick.NewFish, Quick.Birth, Quick.Death, Quick.Eggs, Quick.Milk, Quick.Sale, Quick.Feed, Quick.FeedBought, Quick.Expense)
        sp in poultry -> listOf(Quick.Eggs, Quick.Death, Quick.Sale, Quick.NewBatch, Quick.Feed)
        sp in litters -> listOf(Quick.NewAnimal, Quick.Birth, Quick.Mating, Quick.Death, Quick.Sale, Quick.NewBatch, Quick.Feed)
        sp in mammals -> listOfNotNull(Quick.Milk.takeIf { sp in dairy }, Quick.NewAnimal, Quick.Birth, Quick.Mating, Quick.Death, Quick.Sale, Quick.Feed)
        else -> listOf(Quick.NewFish, Quick.Death, Quick.Sale, Quick.Feed) // fish
    }
}

/** The + button's menu, then the form for the entry chosen. */
@Composable
fun QuickAdd(m: AppModel, c: QuickContext, close: () -> Unit) {
    if (c.bees) return BeeQuickAdd(m, c, close)
    if (c.storeGroup != null) return StoreQuickAdd(m, c, close)
    val options = quickOptions(c)
    var kind by remember { mutableStateOf(options.singleOrNull()) }
    var addFeed by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { m.loadQuick() }
    val k = kind
    if (k == null) {
        val title = when {
            c.subjectType != null -> t("Add for %s").format(c.label)
            c.species != null -> t("Add for %s").format("${speciesIcon(c.species)} ${t(speciesName(c.species))}")
            else -> t("Add an entry")
        }
        FormSheet(
            onDismissRequest = close,
            title = { Text(title) },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    options.forEach { q ->
                        FilledTonalButton({ kind = q }, modifier = Modifier.fillMaxWidth()) { Text("${q.icon}  ${t(q.label)}", fontSize = 16.sp) }
                    }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(close) { Text(t("Cancel")) } },
        )
        return
    }
    if (addFeed) return StockDialog(m, "feed") { addFeed = false }
    if (k == Quick.Identify) { LaunchedEffect(Unit) { close(); m.open(Page.Identify) }; return }
    if (k == Quick.Expense) return ExpenseForm(m, close)
    if (k == Quick.Reminder) return NoteForm(m, c.noteSubject(), null, close)
    val q = m.quick
    if (q == null) {
        FormSheet(onDismissRequest = close, title = { Text("${k.icon} ${t(k.label)}") }, text = { Text(t("Loading…")) }, confirmButton = {})
        return
    }
    // Pickers show this species only, with this animal or batch already chosen.
    val sp = c.species
    val animals = q.animals.filter { it.s("status") !in gone && (sp == null || it.s("species_id") == sp) }
    val batches = q.batches.filter { sp == null || it.s("species_id") == sp }
    val pre = c.subjectId
    when (k) {
        Quick.Eggs -> {
            val flocks = batches.filter { it.s("species_id") in poultry }
            PickAndQty(m, "🥚 " + t("Eggs collected today"), flocks.map { it.getString("id") to batchLabel(it) },
                t("No laying flock yet."), t("Number of eggs"), close, pre, t("Add a flock") to { kind = Quick.NewBatch }) { id, qty, _ ->
                m.logProduction("batch", id, "eggs", qty, flocks.first { it.getString("id") == id }.s("tag"))
            }
        }
        Quick.Milk -> {
            val cows = animals.filter { it.s("species_id") in dairy && it.s("sex") == "female" }
                .sortedBy { if (it.s("status") == "lactating") 0 else 1 }
            PickAndQty(m, "🥛 " + t("Milk today"), cows.map { it.getString("id") to animalLabel(it) },
                t("No milking animals yet."), t("Litres"), close, pre, t("Add an animal") to { kind = Quick.NewAnimal }) { id, qty, _ ->
                m.logProduction("animal", id, "milk", qty, cows.first { it.getString("id") == id }.s("tag"))
            }
        }
        Quick.Death -> DeathForm(m, animals, batches, c, close)
        Quick.Sale -> SaleForm(m, animals, batches, c, close)
        Quick.Birth -> BirthForm(m, animals.filter { it.s("sex") == "female" && it.s("species_id") in mammals }, pre, close)
        Quick.Mating -> MatingForm(m, animals, pre, close)
        Quick.NewAnimal -> NewAnimalForm(m, q, sp, close)
        Quick.NewBatch -> NewBatchForm(m, q, sp, close)
        Quick.NewFish -> NewFishForm(m, q, sp, close)
        Quick.Feed -> {
            val feed = q.stock.filter { it.s("kind") == "feed" }.ifEmpty { q.stock }
            PickAndQty(m, "🌾 " + t("Feed used today"), feed.map { it.getString("id") to "${it.s("name")} (${fmtQty(it.optDouble("on_hand"))} ${it.s("unit")})" },
                t("No feed in stock yet."), t("How much"), close, null, if (canSetUp(m)) t("Add a feed") to { addFeed = true } else null) { id, qty, _ ->
                val item = feed.first { it.getString("id") == id }
                m.useStock(id, qty, "${fmtQty(qty)} ${item.s("unit")} ${item.s("name")}")
            }
        }
        Quick.FeedBought -> {
            val feed = q.stock.filter { it.s("kind") == "feed" }
            var chosen by remember { mutableStateOf(feed.singleOrNull()) }
            val f = chosen
            if (f != null) FeedMoveDialog(m, f, "in", close)
            else FormSheet(
                onDismissRequest = close,
                title = { Text("🛒 " + t("Feed bought")) },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (feed.isEmpty()) Text(t("No feed in stock yet."))
                        feed.forEach { s -> FilledTonalButton({ chosen = s }, modifier = Modifier.fillMaxWidth()) { Text(s.s("name")) } }
                        if (canSetUp(m)) TextButton({ addFeed = true }) { Text("＋ " + t("Add a feed")) }
                    }
                },
                confirmButton = {},
                dismissButton = { TextButton(close) { Text(t("Cancel")) } },
            )
        }
        Quick.Expense, Quick.Identify -> {}
    }
}

private fun animalLabel(a: JSONObject) = listOf(a.s("tag"), a.s("nickname")).filter { it.isNotEmpty() }.joinToString(" · ")
private fun batchLabel(b: JSONObject) = listOf(b.s("tag"), b.s("name")).filter { it.isNotEmpty() }.joinToString(" · ")

/** Choices as buttons; past 8, a search box narrows them. */
@Composable
private fun Picker(items: List<Pair<String, String>>, selected: String?, pick: (String) -> Unit) {
    var needle by remember { mutableStateOf("") }
    if (items.size > 8) InputField(needle, { needle = it }, label = { Text(t("Search")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
    val shown = items.filter { needle.isBlank() || it.second.contains(needle.trim(), ignoreCase = true) }.take(40)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        shown.forEach { (id, label) -> FilterChip(selected = id == selected, onClick = { pick(id) }, label = { Text(label) }) }
    }
}

@Composable
private fun PickAndQty(m: AppModel, title: String, items: List<Pair<String, String>>, none: String, qtyLabel: String,
                       close: () -> Unit, pre: String? = null, add: Pair<String, () -> Unit>? = null, save: (String, Double, String) -> Unit) {
    var sel by remember { mutableStateOf(pre?.takeIf { id -> items.any { it.first == id } } ?: items.singleOrNull()?.first) }
    var text by remember { mutableStateOf("") }
    val qty = text.replace(',', '.').toDoubleOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (items.isEmpty()) {
                    Text(none, color = Muted)
                    add?.let { (label, go) -> Button(go) { Text("＋ $label") } }
                } else {
                    Picker(items, sel) { sel = it }
                    InputField(text, { text = it }, label = { Text(qtyLabel) }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                }
            }
        },
        confirmButton = { Button({ save(sel!!, qty!!, ""); close() }, enabled = sel != null && qty != null && qty > 0 && qty < 100_000) { Text(t("Save")) } },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

private fun onlyOne(list: List<JSONObject>): String? = list.singleOrNull()?.getString("id")

/** An animal, or a number from a flock or batch: the death and sale forms both start here. */
@Composable
private fun AnimalOrBatch(animals: List<JSONObject>, batches: List<JSONObject>, group: Boolean, sel: String?, count: String,
                          setGroup: (Boolean) -> Unit, pick: (String) -> Unit, setCount: (String) -> Unit) {
    if (animals.isNotEmpty() && batches.isNotEmpty()) Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        FilterChip(selected = !group, onClick = { setGroup(false) }, label = { Text(t("An animal")) })
        FilterChip(selected = group, onClick = { setGroup(true) }, label = { Text(t("From a flock or batch")) })
    }
    if (group) {
        Picker(batches.map { it.getString("id") to "${batchLabel(it)} (${it.optInt("live_count")})" }, sel, pick)
        InputField(count, { setCount(it.filter(Char::isDigit).take(6)) }, label = { Text(t("How many")) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
    } else if (animals.isEmpty()) Text(t("No animals here yet."), color = Muted)
    else Picker(animals.map { it.getString("id") to animalLabel(it) }, sel, pick)
}

@Composable
private fun DeathForm(m: AppModel, animals: List<JSONObject>, batches: List<JSONObject>, c: QuickContext, close: () -> Unit) {
    var group by remember { mutableStateOf(c.subjectType == "batch" || (c.subjectType == null && animals.isEmpty())) }
    var sel by remember { mutableStateOf(c.subjectId ?: onlyOne(if (group) batches else animals)) }
    var count by remember { mutableStateOf("1") }
    var cause by remember { mutableStateOf("") }
    val n = count.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🕊️ " + t("Record a death")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                AnimalOrBatch(animals, batches, group, sel, count, { group = it; sel = onlyOne(if (it) batches else animals) }, { sel = it }, { count = it })
                InputField(cause, { cause = it.take(200) }, label = { Text(t("Cause, if known (optional)")) }, modifier = Modifier.fillMaxWidth())
                Text(t("Several deaths close together are watched for signs of disease spreading."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            Button({
                val id = sel!!
                if (group) m.recordDeath("batch", id, n, cause, batches.first { it.getString("id") == id }.s("tag"))
                else m.recordDeath("animal", id, null, cause, animals.first { it.getString("id") == id }.s("tag"))
                close()
            }, enabled = sel != null && (!group || (n != null && n > 0))) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

@Composable
private fun SaleForm(m: AppModel, animals: List<JSONObject>, batches: List<JSONObject>, c: QuickContext, close: () -> Unit) {
    var group by remember { mutableStateOf(c.subjectType == "batch" || (c.subjectType == null && animals.isEmpty())) }
    var sel by remember { mutableStateOf(c.subjectId ?: onlyOne(if (group) batches else animals)) }
    var count by remember { mutableStateOf("1") }
    var price by remember { mutableStateOf("") }
    var buyer by remember { mutableStateOf("") }
    var phone by remember { mutableStateOf("") }
    var email by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(price, currency)
    val n = count.toIntOrNull()
    val contactOk = (phone.isBlank() || phoneOk(phone)) && (email.isBlank() || emailOk(email)) && (buyer.isNotBlank() || (phone.isBlank() && email.isBlank()))
    val isFish = group && batches.firstOrNull { it.getString("id") == sel }?.s("species_id")?.let { it !in poultry && it !in mammals } == true
    FormSheet(
        onDismissRequest = close,
        title = { Text("💰 " + t("A sale")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                AnimalOrBatch(animals, batches, group, sel, count, { group = it; sel = onlyOne(if (it) batches else animals) }, { sel = it }, { count = it })
                InputField(price, { price = it.take(12) }, label = { Text(t("Price received") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                InputField(buyer, { buyer = it.take(120) }, label = { Text(t("Buyer (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                InputField(phone, { phone = it.take(24) }, label = { Text(t("Buyer phone (optional)")) }, singleLine = true, isError = phone.isNotBlank() && !phoneOk(phone),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone), modifier = Modifier.fillMaxWidth())
                InputField(email, { email = it.take(120).trim() }, label = { Text(t("Buyer email (optional)")) }, singleLine = true, isError = email.isNotBlank() && !emailOk(email),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), modifier = Modifier.fillMaxWidth())
                if (buyer.isBlank() && (phone.isNotBlank() || email.isNotBlank())) Text(t("Add the buyer's name too."), fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
                if (!group) Text(t("The animal moves to Past animals, with its breeding and vaccination history kept for the buyer."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            Button({
                val id = sel!!
                val data = JSONObject()
                if (minor != null && minor > 0) data.put("price_minor", minor)
                if (buyer.isNotBlank()) data.put("buyer", buyer.trim())
                if (phone.isNotBlank()) data.put("buyer_phone", phone.trim())
                if (email.isNotBlank()) data.put("buyer_email", email.trim())
                if (group) {
                    data.put("count", n)
                    val b = batches.first { it.getString("id") == id }
                    m.recordEvent(if (isFish) "harvest" else "sale", "batch", id, data, "💰 " + t("Sale recorded for %s").format(b.s("tag")))
                } else {
                    val a = animals.first { it.getString("id") == id }
                    m.recordEvent("sale", "animal", id, data, "💰 " + t("Sale recorded for %s").format(a.s("tag")))
                }
                close()
            }, enabled = sel != null && contactOk && (!group || (n != null && n > 0)) && (price.isBlank() || (minor != null && minor >= 0))) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

@Composable
private fun BirthForm(m: AppModel, mothers: List<JSONObject>, pre: String?, close: () -> Unit) {
    var sel by remember { mutableStateOf(pre?.takeIf { id -> mothers.any { it.getString("id") == id } } ?: mothers.singleOrNull()?.getString("id")) }
    var alive by remember { mutableStateOf("1") }
    var dead by remember { mutableStateOf("0") }
    val nAlive = alive.toIntOrNull()
    val nDead = dead.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🍼 " + t("A birth")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (mothers.isEmpty()) Text(t("No females here yet. Add the mother first with ➕ New animal."), color = Muted)
                else {
                    Text(t("Mother"), fontSize = 13.sp, color = Muted)
                    Picker(mothers.map { it.getString("id") to animalLabel(it) }, sel) { sel = it }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        InputField(alive, { alive = it.filter(Char::isDigit).take(2) }, label = { Text(t("Born alive")) }, singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                        InputField(dead, { dead = it.filter(Char::isDigit).take(2) }, label = { Text(t("Born dead")) }, singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                    }
                    Text(t("Each one born alive gets its own ID, with this mother and the father from her last mating."), fontSize = 12.sp, color = Muted)
                }
            }
        },
        confirmButton = {
            Button({
                val a = mothers.first { it.getString("id") == sel }
                m.recordEvent("birth", "animal", sel!!, JSONObject().put("alive", nAlive).put("dead", nDead), "🍼 " + t("Birth recorded for %s").format(a.s("tag")))
                close()
            }, enabled = sel != null && nAlive != null && nDead != null && nAlive + nDead > 0) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

@Composable
private fun MatingForm(m: AppModel, animals: List<JSONObject>, pre: String?, close: () -> Unit) {
    val females = animals.filter { it.s("sex") == "female" && it.s("species_id") in mammals && it.s("status") != "pregnant" }
    var sel by remember { mutableStateOf(pre?.takeIf { id -> females.any { it.getString("id") == id } } ?: females.singleOrNull()?.getString("id")) }
    var sire by remember { mutableStateOf<String?>(null) }
    var note by remember { mutableStateOf("") }
    val dam = females.firstOrNull { it.getString("id") == sel }
    val males = animals.filter { it.s("sex") == "male" && dam != null && it.s("species_id") == dam.s("species_id") }
    FormSheet(
        onDismissRequest = close,
        title = { Text("💞 " + t("Mating / AI")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (females.isEmpty()) Text(t("No females ready for mating here."), color = Muted)
                else {
                    Text(t("Female"), fontSize = 13.sp, color = Muted)
                    Picker(females.map { it.getString("id") to animalLabel(it) }, sel) { sel = it; sire = null }
                    if (males.isNotEmpty()) {
                        Text(t("Male on this farm (optional)"), fontSize = 13.sp, color = Muted)
                        Picker(males.map { it.getString("id") to animalLabel(it) }, sire) { sire = if (sire == it) null else it }
                    }
                    InputField(note, { note = it.take(120) }, label = { Text(t("Or: AI straw, or a male from elsewhere (optional)")) }, modifier = Modifier.fillMaxWidth())
                    Text(t("The app works out the pregnancy check and due date from this."), fontSize = 12.sp, color = Muted)
                }
            }
        },
        confirmButton = {
            Button({
                val data = JSONObject()
                sire?.let { data.put("sire_id", it) }
                if (note.isNotBlank()) data.put("sire_note", note.trim())
                m.recordEvent("service", "animal", sel!!, data, "💞 " + t("Mating recorded for %s").format(dam!!.s("tag")))
                close()
            }, enabled = sel != null) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

private val dateRe = Regex("""\d{4}-\d{2}-\d{2}""")

@Composable
private fun NewAnimalForm(m: AppModel, q: QuickData, preset: String?, close: () -> Unit) {
    // Individually tracked species: the farm's own first, then the rest of the catalog.
    val kinds = q.species.filter { it.s("mode") == "individual" && it.s("category") == "livestock" }
        .sortedBy { if (it.optBoolean("enabled")) 0 else 1 }.map { it.s("id") }.ifEmpty { mammals.toList() }
    var sp by remember { mutableStateOf(preset?.takeIf { it in kinds } ?: kinds.firstOrNull()) }
    var sex by remember { mutableStateOf("female") }
    var name by remember { mutableStateOf("") }
    var breed by remember { mutableStateOf("") }
    var dob by remember { mutableStateOf("") }
    var source by remember { mutableStateOf("purchased") }
    var mother by remember { mutableStateOf<String?>(null) }
    var price by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(price, currency)
    val manager = m.farm?.role != "worker"
    val mothers = q.animals.filter { it.s("species_id") == sp && it.s("sex") == "female" && it.s("status") !in gone }
    val dobOk = dob.isBlank() || dateRe.matches(dob.trim())
    FormSheet(
        onDismissRequest = close,
        title = { Text("➕ " + t("New animal")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    kinds.forEach { k -> FilterChip(selected = sp == k, onClick = { sp = k; mother = null }, label = { Text("${speciesIcon(k)} ${t(speciesName(k))}") }) }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("female", "male", "unknown").forEach { v -> FilterChip(selected = sex == v, onClick = { sex = v }, label = { Text(t(v)) }) }
                }
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                // Type-ahead from the breeds already on the farm for this kind of animal.
                val breeds = remember(sp, m.animals) { m.animals.list { getJSONObject(it) }.filter { it.s("species_id") == sp }.map { it.s("breed") } }
                AutoField(breed, { breed = it.take(60) }, breeds, Modifier.fillMaxWidth(), label = { Text(t("Breed (optional)")) })
                InputField(dob, { dob = it.take(10) }, label = { Text(t("Born (YYYY-MM-DD), if known")) }, singleLine = true, isError = !dobOk, modifier = Modifier.fillMaxWidth())
                Text(t("The date of birth sets its vaccination schedule."), fontSize = 12.sp, color = Muted)
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("purchased" to "Bought", "born" to "Born here", "gift" to "Gift").forEach { (v, l) ->
                        FilterChip(selected = source == v, onClick = { source = v }, label = { Text(t(l)) })
                    }
                }
                if (source == "born" && mothers.isNotEmpty()) {
                    Text(t("Mother (optional)"), fontSize = 13.sp, color = Muted)
                    Picker(mothers.map { it.getString("id") to animalLabel(it) }, mother) { mother = if (mother == it) null else it }
                }
                if (source == "purchased" && manager) InputField(price, { price = it.take(12) }, label = { Text(t("Price paid (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                Text(t("It gets the next ID for its kind, such as COW-26-0004."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            Button({
                val b = JSONObject().put("species_id", sp).put("sex", sex).put("nickname", name.trim()).put("breed", breed.trim()).put("source", source)
                if (dob.isNotBlank()) b.put("dob", dob.trim())
                mother?.let { b.put("dam_id", it) }
                if (source == "purchased" && minor != null && minor > 0) b.put("purchase_price_minor", minor).put("purchase_kind", "setup")
                m.addAnimal(b)
                close()
            }, enabled = sp != null && dobOk && (price.isBlank() || minor != null)) { Text(t("Add")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

@Composable
private fun NewBatchForm(m: AppModel, q: QuickData, preset: String?, close: () -> Unit) {
    // Kept in groups: poultry and rabbit litters. Fish have their own form.
    val kinds = q.species.filter { (it.s("mode") == "batch" || it.s("id") in litters) && !it.s("category").startsWith("fish") }
        .sortedBy { if (it.optBoolean("enabled")) 0 else 1 }
    var sp by remember { mutableStateOf(preset?.takeIf { p -> kinds.any { it.s("id") == p } } ?: kinds.firstOrNull { it.optBoolean("enabled") }?.s("id")) }
    val cfg = kinds.firstOrNull { it.s("id") == sp }
    val purposes = cfg?.optJSONArray("purposes").list { getString(it) }
    val stages = cfg?.optJSONArray("stages").list { getString(it) }.ifEmpty { cfg?.optJSONArray("fish_stages").list { getJSONObject(it).s("name") } }
    var purpose by remember(sp) { mutableStateOf(purposes.firstOrNull() ?: "") }
    var stage by remember(sp) { mutableStateOf(stages.firstOrNull { it == "brooding" || it == "fingerling" } ?: stages.firstOrNull() ?: "") }
    var name by remember { mutableStateOf("") }
    var count by remember { mutableStateOf("") }
    var cost by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(cost, currency)
    val n = count.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🐣 " + t("New flock or batch")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Picker(kinds.map { it.s("id") to "${it.s("icon").ifEmpty { speciesIcon(it.s("id")) }} ${t(it.s("name"))}" }, sp) { sp = it }
                if (purposes.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    purposes.forEach { v -> FilterChip(selected = purpose == v, onClick = { purpose = v }, label = { Text(t(v)) }) }
                }
                if (stages.isNotEmpty()) {
                    Text(t("Stage now"), fontSize = 13.sp, color = Muted)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        stages.forEach { v -> FilterChip(selected = stage == v, onClick = { stage = v }, label = { Text(t(v.replace('_', ' '))) }) }
                    }
                }
                InputField(count, { count = it.filter(Char::isDigit).take(7) }, label = { Text(t("How many")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (m.farm?.role != "worker") InputField(cost, { cost = it.take(12) }, label = { Text(t("Price paid (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            Button({
                val b = JSONObject().put("species_id", sp).put("live_count", n).put("name", name.trim()).put("purpose", purpose).put("stage", stage)
                if (minor != null && minor > 0) b.put("cost_minor", minor).put("cost_kind", "setup")
                m.addBatch(b)
                close()
            }, enabled = sp != null && n != null && n > 0 && (cost.isBlank() || minor != null)) { Text(t("Add")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

internal val expenseCategories = listOf("feed", "medicine", "vet", "labour", "electricity", "water", "transport", "repairs", "bedding", "fertilizer", "seeds", "other")

/** An amount typed in the farm's currency, in minor units (paise), or null if it isn't a number. */
fun toMinor(text: String, currency: String): Long? {
    val v = text.replace(",", "").trim().toDoubleOrNull() ?: return null
    val digits = runCatching { Currency.getInstance(currency).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0)
    return (v * Math.pow(10.0, digits.toDouble())).roundToLong()
}

@Composable
private fun ExpenseForm(m: AppModel, close: () -> Unit) {
    var cat by remember { mutableStateOf("feed") }
    var amount by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(amount, currency)
    FormSheet(
        onDismissRequest = close,
        title = { Text("💸 " + t("An expense")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    expenseCategories.forEach { c -> FilterChip(selected = cat == c, onClick = { cat = c }, label = { Text(t(c.replace('_', ' ').replaceFirstChar { it.uppercase() })) }) }
                }
                InputField(amount, { amount = it.take(12) }, label = { Text(t("Amount") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                InputField(note, { note = it.take(200) }, label = { Text(t("What for (optional)")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = { Button({ m.addExpense(cat, minor!!, note); close() }, enabled = minor != null && minor > 0) { Text(t("Save")) } },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}

// ---------------------------------------------------------------- QR labels and scanning

/** The tag in a scanned code: a web label's link (…/#/find/TAG), a phone label (farm-manager:TAG) or a bare tag. */
fun tagFromCode(raw: String): String {
    val v = raw.trim()
    return when {
        v.contains("#/find/") -> URLDecoder.decode(v.substringAfter("#/find/").substringBefore('?').substringBefore('/'), "UTF-8")
        v.startsWith("farm-manager:") -> v.removePrefix("farm-manager:")
        else -> v
    }.trim()
}

/** Opens Google's code scanner (no camera permission needed: the scanner runs in Google Play services). */
fun scanTag(ctx: Context, found: (String) -> Unit, failed: (String) -> Unit) {
    try {
        MlKitContext.initializeIfNeeded(ctx.applicationContext)
        val opts = GmsBarcodeScannerOptions.Builder().setBarcodeFormats(Barcode.FORMAT_QR_CODE).build()
        GmsBarcodeScanning.getClient(ctx, opts).startScan()
            .addOnSuccessListener { b -> b.rawValue?.let { found(tagFromCode(it)) } }
            .addOnFailureListener { e -> failed(e.message ?: t("The scanner could not start.")) }
    } catch (e: Exception) { // a missing or old Google Play services must not close the app
        failed(t("The scanner could not start. Type the tag instead."))
    }
}

/** A button that scans a QR label and opens the animal, batch, plant or plot it names. */
@Composable
fun ScanButton(m: AppModel, label: String = "📷", tonal: Boolean = true, compact: Boolean = false) {
    val ctx = LocalContext.current
    val go = { scanTag(ctx, { m.openByTag(it) }, { m.error = it }) }
    val pad = if (compact) PaddingValues(horizontal = 12.dp) else ButtonDefaults.ContentPadding
    if (compact) FilledTonalIconButton(go, modifier = Modifier.size(52.dp)) { Text(label, fontSize = 20.sp) }
    else if (tonal) FilledTonalButton(go, contentPadding = pad) { Text(label) } else OutlinedButton(go, contentPadding = pad) { Text(label) }
}

/** A printable label: the QR code with the tag written under it. */
private fun labelBitmap(qr: Bitmap, tag: String, name: String): Bitmap {
    val w = 640
    val out = Bitmap.createBitmap(w, 800, Bitmap.Config.ARGB_8888)
    val c = android.graphics.Canvas(out)
    c.drawColor(android.graphics.Color.WHITE)
    c.drawBitmap(Bitmap.createScaledBitmap(qr, 560, 560, false), 40f, 30f, null)
    val p = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = android.graphics.Color.BLACK; textAlign = Paint.Align.CENTER; textSize = 64f; typeface = Typeface.DEFAULT_BOLD }
    c.drawText(tag, w / 2f, 660f, p)
    if (name.isNotEmpty()) c.drawText(name.take(24), w / 2f, 740f, p.apply { textSize = 44f; typeface = Typeface.DEFAULT })
    return out
}

@Composable
fun QrPanel(m: AppModel, tag: String, name: String) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var qr by remember(tag) { mutableStateOf<Bitmap?>(null) }
    LaunchedEffect(tag) { qr = m.qrCode(tag) }
    Panel("🏷️ " + t("QR label")) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            qr?.let { Image(it.asImageBitmap(), t("QR label"), modifier = Modifier.size(110.dp)) } ?: Box(Modifier.size(110.dp))
            Spacer(Modifier.width(10.dp))
            Column(Modifier.weight(1f)) {
                Text(t("Print it and fix it to the pen, cage or ear tag. Scan it with 📷 on the Animals tab to open this page."), fontSize = 13.sp, color = Muted)
                Spacer(Modifier.height(6.dp))
                FilledTonalButton({
                    val code = qr ?: return@FilledTonalButton
                    scope.launch {
                        val uri = withContext(Dispatchers.IO) {
                            val f = File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("label-${tag.filter { it.isLetterOrDigit() || it == '-' }}.png")
                            f.outputStream().use { labelBitmap(code, tag, name).compress(Bitmap.CompressFormat.PNG, 100, it) }
                            FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", f)
                        }
                        val send = Intent(Intent.ACTION_SEND).setType("image/png").putExtra(Intent.EXTRA_STREAM, uri)
                            .putExtra(Intent.EXTRA_TEXT, tag).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        ctx.startActivity(Intent.createChooser(send, t("Print or share the label")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    }
                }, enabled = qr != null) { Text("🖨️ " + t("Print or share")) }
            }
        }
    }
}

// ---------------------------------------------------------------- photos

/** A photo from the engine, square-cropped; grey until it arrives. */
@Composable
fun PhotoImage(m: AppModel, id: String, modifier: Modifier) {
    var bmp by remember(id) { mutableStateOf(m.cachedPhoto(id)) }
    LaunchedEffect(id) { if (bmp == null) bmp = m.photo(id) }
    val b = bmp
    if (b != null) Image(b, t("Photo"), contentScale = ContentScale.Crop, modifier = modifier)
    else Box(modifier.background(Color(0x223E7B27)))
}

/** The big round picture at the top of a page: the newest photo, or the species icon. */
@Composable
fun Avatar(m: AppModel, icon: String, type: String? = null, subjectId: String? = null) {
    val id = m.detailPhotos.firstOrNull()?.s("id")
    if (type == null || subjectId == null) {
        if (id != null) PhotoImage(m, id, Modifier.size(64.dp).clip(CircleShape)) else Text(icon, fontSize = 44.sp)
        return
    }
    var menu by remember { mutableStateOf(false) }
    var viewing by remember { mutableStateOf(false) }
    val picker = rememberPhotoPicker(m, type, subjectId) // a new photo becomes the profile picture
    Box(Modifier.size(64.dp).clip(CircleShape).clickable { menu = true }, contentAlignment = Alignment.Center) {
        if (id != null) PhotoImage(m, id, Modifier.fillMaxSize()) else Text(icon, fontSize = 44.sp)
    }
    if (menu) Dialog(onDismissRequest = { menu = false }) {
        Column(Modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(28.dp)).padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(t("Profile picture"), fontWeight = FontWeight.Bold, fontSize = 18.sp, color = Look.ink)
            if (id != null) FilledTonalButton({ menu = false; viewing = true }, modifier = Modifier.fillMaxWidth()) { Text("🔍 " + t("View picture")) }
            Button({ menu = false; picker.camera() }, enabled = !m.busy, modifier = Modifier.fillMaxWidth()) { Text("📷 " + t("Take a photo")) }
            FilledTonalButton({ menu = false; picker.gallery() }, enabled = !m.busy, modifier = Modifier.fillMaxWidth()) { Text("🖼️ " + t("Choose from gallery")) }
            TextButton({ menu = false }, modifier = Modifier.align(Alignment.End)) { Text(t("Close")) }
        }
    }
    if (viewing && id != null) Dialog(onDismissRequest = { viewing = false }) {
        Column(Modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(28.dp)).padding(8.dp)) {
            PhotoImage(m, id, Modifier.fillMaxWidth().heightIn(min = 200.dp, max = 480.dp).clip(RoundedCornerShape(12.dp)))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                TextButton({ viewing = false; menu = true }) { Text(t("Change")) }
                TextButton({ viewing = false }) { Text(t("Close")) }
            }
        }
    }
    picker.problem?.let { m.error = it }
}

/** Taking a photo with the camera or choosing one from the gallery, for an animal, batch or plant. */
class PhotoPicker(val camera: () -> Unit, val gallery: () -> Unit, val problem: String?)

@Composable
fun rememberPhotoPicker(m: AppModel, type: String, id: String): PhotoPicker {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var problem by remember { mutableStateOf<String?>(null) }
    val shot = remember { File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("subject.jpg") }
    val shotUri = remember { FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", shot) }
    fun send(uri: Uri) {
        problem = null
        scope.launch {
            try {
                val (_, b64) = withContext(Dispatchers.IO) { preparePhoto(ctx, uri, maxPx = 800, quality = 80) }
                m.addPhoto(type, id, b64)
            } catch (e: Exception) {
                problem = e.message ?: t("That photo couldn't be read.")
            } finally {
                if (uri == shotUri) shot.delete()
            }
        }
    }
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok -> if (ok) send(shotUri) }
    val gallery = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri -> if (uri != null) send(uri) }
    return PhotoPicker(
        camera = { runCatching { camera.launch(shotUri) }.onFailure { problem = t("The camera could not be opened.") } },
        gallery = { runCatching { gallery.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }.onFailure { problem = t("The gallery could not be opened.") } },
        problem = problem,
    )
}

/** Photos of an animal, batch or plant: take or choose one, tap to see it big. */
@Composable
fun PhotosPanel(m: AppModel, type: String, id: String) {
    var big by remember { mutableStateOf<String?>(null) }
    val picker = rememberPhotoPicker(m, type, id)
    val camera = picker.camera
    val gallery = picker.gallery
    val problem = picker.problem
    val photos = m.detailPhotos
    Panel("📸 " + t("Photos") + " (${photos.size})") {
        if (photos.isEmpty()) Text(t("No photos yet. A clear side view helps tell similar animals apart."), fontSize = 13.sp, color = Muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            photos.forEach { p ->
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    PhotoImage(m, p.s("id"), Modifier.size(96.dp).clip(RoundedCornerShape(12.dp)).clickable { big = p.s("id") })
                    Text(shortDay(p.s("taken_on")), fontSize = 11.sp, color = Muted)
                }
            }
        }
        Spacer(Modifier.height(6.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button({ camera() }, enabled = !m.busy) { Text("📷 " + t("Take a photo")) }
            FilledTonalButton({ gallery() }, enabled = !m.busy) { Text("🖼️ " + t("Choose")) }
        }
        problem?.let { Text(it, color = Bad) }
    }
    big?.let { pid ->
        Dialog(onDismissRequest = { big = null }) {
            Column(Modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(28.dp)).padding(8.dp)) {
                PhotoImage(m, pid, Modifier.fillMaxWidth().heightIn(min = 200.dp, max = 480.dp).clip(RoundedCornerShape(12.dp)))
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    if (m.farm?.role != "worker") TextButton({ m.deletePhoto(pid); big = null }) { Text(t("Remove"), color = Bad) }
                    TextButton({ big = null }) { Text(t("Close")) }
                }
            }
        }
    }
}

// ---------------------------------------------------------------- milk and egg charts

/** Each day's total of one product (milk litres, eggs) over the last [days] days, oldest first; null where nothing was recorded. */
fun dailyTotals(events: List<JSONObject>, product: String, today: LocalDate, days: Int = 30): List<Pair<LocalDate, Double?>> {
    val sums = HashMap<LocalDate, Double>()
    events.filter { it.s("type") == "production" && it.optJSONObject("data")?.s("product") == product && it.isNull("voided_at") }.forEach { e ->
        val d = runCatching { LocalDate.parse(e.s("date")) }.getOrNull() ?: return@forEach
        sums[d] = (sums[d] ?: 0.0) + (e.optJSONObject("data")?.optDouble("qty") ?: 0.0)
    }
    return (days - 1 downTo 0).map { today.minusDays(it.toLong()) }.map { it to sums[it] }
}

/** How the last 7 days compare with the 7 before, from the days with a record; null when there is too little to say. */
fun weekChange(series: List<Pair<LocalDate, Double?>>): Int? {
    if (series.size < 14) return null
    val last = series.takeLast(7).mapNotNull { it.second }
    val before = series.dropLast(7).takeLast(7).mapNotNull { it.second }
    if (last.size < 3 || before.size < 3) return null
    val a = last.average()
    val b = before.average()
    if (b <= 0) return null
    return ((a - b) / b * 100).roundToInt()
}

/** A bar for each of the last 30 days; tap a bar for its figure. A fall of 15 % or more on the week before is called out. */
@Composable
fun ProductionChart(title: String, unit: String, series: List<Pair<LocalDate, Double?>>) {
    val recorded = series.mapNotNull { it.second }
    if (recorded.isEmpty()) return
    var picked by remember(series) { mutableStateOf<Int?>(null) }
    val max = recorded.max().coerceAtLeast(1.0)
    val week = series.takeLast(7).mapNotNull { it.second }
    val change = weekChange(series)
    Panel(title) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Stat(t("Last 7 days"), "${fmtQty(week.sum())} $unit")
            Stat(t("Average a day"), "${fmtQty(recorded.average())} $unit")
            Stat(t("Best day"), "${fmtQty(recorded.max())} $unit")
        }
        if (change != null && change <= -15) Text("⬇️ " + t("Down %d%% on the week before").format(-change), color = Warn, fontWeight = FontWeight.Bold, fontSize = 14.sp, modifier = Modifier.padding(top = 6.dp))
        else if (change != null && change >= 15) Text("⬆️ " + t("Up %d%% on the week before").format(change), color = Good, fontSize = 14.sp, modifier = Modifier.padding(top = 6.dp))
        val sel = picked
        Text(if (sel != null) "${shortDay(series[sel].first.toString())}: ${series[sel].second?.let { "${fmtQty(it)} $unit" } ?: t("nothing recorded")}" else t("Tap a bar to see the day."),
            fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
        Text(fmtQty(max), fontSize = 11.sp, color = Muted)
        val inkColor = Look.ink
        val barColor = Leaf
        val baseColor = MaterialTheme.colorScheme.outlineVariant
        Canvas(Modifier.fillMaxWidth().height(110.dp).pointerInput(series) {
            detectTapGestures { pos -> picked = (pos.x / (size.width / series.size)).toInt().coerceIn(0, series.size - 1) }
        }) {
            val slot = size.width / series.size
            val gap = 2.dp.toPx()
            val r = 4.dp.toPx().coerceAtMost((slot - gap) / 2)
            drawLine(baseColor, Offset(0f, size.height), Offset(size.width, size.height), 1.dp.toPx())
            series.forEachIndexed { i, (_, v) ->
                if (v == null || v <= 0) return@forEachIndexed
                val h = (v / max * size.height).toFloat().coerceAtLeast(2f)
                val color = if (i == sel) inkColor else barColor
                val x = i * slot + gap / 2
                drawRoundRect(color, Offset(x, size.height - h), Size(slot - gap, h), CornerRadius(r, r))
                if (h > r) drawRect(color, Offset(x, size.height - r), Size(slot - gap, r)) // square at the baseline
            }
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(shortDay(series.first().first.toString()), fontSize = 11.sp, color = Muted)
            Text(t("Today"), fontSize = 11.sp, color = Muted)
        }
    }
}

/** Matches the server's check: 5 to 15 digits, with spaces, + - ( ) allowed. */
internal fun phoneOk(p: String): Boolean {
    val s = p.trim()
    val digits = s.count { it.isDigit() }
    return s.all { it.isDigit() || it in "+ -()." } && digits in 5..15 && s.length <= 24
}

internal fun emailOk(e: String): Boolean = Regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$").matches(e.trim())

/** A new lot of fish: edible or ornamental, the kind, its stage, how many and which pond or tank. */
@Composable
private fun NewFishForm(m: AppModel, q: QuickData, preset: String?, close: () -> Unit) {
    val fish = q.species.filter { it.s("category").startsWith("fish") }.sortedBy { if (it.optBoolean("enabled")) 0 else 1 }
    val presetCat = fish.firstOrNull { it.s("id") == preset }?.s("category")
    var cat by remember { mutableStateOf(presetCat ?: "fish_edible") }
    val kinds = fish.filter { it.s("category") == cat }
    var sp by remember(cat) { mutableStateOf(preset?.takeIf { p -> kinds.any { it.s("id") == p } } ?: kinds.firstOrNull()?.s("id")) }
    val cfg = kinds.firstOrNull { it.s("id") == sp }
    val stages = cfg?.optJSONArray("fish_stages").list { getJSONObject(it).s("name") }.ifEmpty { cfg?.optJSONArray("stages").list { getString(it) } }
    var stage by remember(sp) { mutableStateOf(stages.firstOrNull { it == "fingerling" } ?: stages.firstOrNull() ?: "") }
    val ponds = q.locations.filter { it.s("kind") in setOf("pond", "tank", "aquarium", "cage", "hatchery") }
    var pond by remember { mutableStateOf(ponds.singleOrNull()?.s("id")) }
    var addPond by remember { mutableStateOf(false) }
    var name by remember { mutableStateOf("") }
    var count by remember { mutableStateOf("") }
    var cost by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(cost, currency)
    val n = count.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🐟 " + t("New fish batch")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(selected = cat == "fish_edible", onClick = { cat = "fish_edible" }, label = { Text("🐟 " + t("Edible")) })
                    FilterChip(selected = cat == "fish_ornamental", onClick = { cat = "fish_ornamental" }, label = { Text("🐠 " + t("Ornamental")) })
                }
                Picker(kinds.map { it.s("id") to t(it.s("name")) }, sp) { sp = it }
                if (stages.isNotEmpty()) {
                    Text(t("Stage now"), fontSize = 13.sp, color = Muted)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        stages.forEach { v -> FilterChip(selected = stage == v, onClick = { stage = v }, label = { Text(t(v.replace('_', ' '))) }) }
                    }
                }
                InputField(count, { count = it.filter(Char::isDigit).take(7) }, label = { Text(t("How many")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                Text(t("Pond or tank"), fontSize = 13.sp, color = Muted)
                if (ponds.isEmpty()) Text(t("No pond or tank yet. You can add one now, or leave it and move the batch later."), fontSize = 12.sp, color = Muted)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    ponds.forEach { p -> FilterChip(selected = pond == p.s("id"), onClick = { pond = if (pond == p.s("id")) null else p.s("id") },
                        label = { Text(p.s("code") + " · " + p.s("name")) }) }
                    if (canSetUp(m)) AssistChip({ addPond = true }, label = { Text("＋ " + t("Pond or tank")) })
                }
                if (addPond) PlaceDialog(m, "pond") { addPond = false }
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (m.farm?.role != "worker") InputField(cost, { cost = it.take(12) }, label = { Text(t("Price paid (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            Button({
                val b = JSONObject().put("species_id", sp).put("live_count", n).put("name", name.trim()).put("stage", stage)
                cfg?.optJSONArray("purposes").list { getString(it) }.firstOrNull()?.let { b.put("purpose", it) }
                pond?.let { b.put("location_id", it) }
                if (minor != null && minor > 0) b.put("cost_minor", minor).put("cost_kind", "setup")
                m.addBatch(b)
                close()
            }, enabled = sp != null && n != null && n > 0 && (cost.isBlank() || minor != null)) { Text(t("Add")) }
        },
        dismissButton = { TextButton(close) { Text(t("Cancel")) } },
    )
}
