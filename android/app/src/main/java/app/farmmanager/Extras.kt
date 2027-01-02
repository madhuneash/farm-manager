package app.farmmanager

import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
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
import androidx.compose.material3.AssistChip
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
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
            .clickable { Ui.parts["settings"] = "sync"; m.open(Page.Settings) }.padding(horizontal = 10.dp, vertical = 4.dp))
}

// ---------------------------------------------------------------- quick add

/** Everything the + can add. [group] is its heading in a long menu; [manager] ones are for owners and managers. */
enum class Quick(val icon: String, val label: String, val group: String, val manager: Boolean = false) {
    Eggs("🥚", "Eggs collected", "Every day"), Milk("🥛", "Milk", "Every day"), Feed("🌾", "Feed used", "Every day"), Work("📝", "Log work", "Every day"), Say("🎤", "Say what you did", "Every day"), Order("📦", "Orders and dues", "Money", true), Wages("👷", "Workers and wages", "Money", true), Trees("🌳", "Trees died or replaced", "Every day"),
    Water("💧", "Water test", "Every day"), Note("📝", "A note", "Every day"), Reminder("🔔", "A reminder", "Planning"),
    Labour("👷", "Labour", "Every day"), Cleaning("🧹", "Cleaning", "Every day"), Illness("🤒", "Disease seen", "Health"), VetVisit("🩺", "Vet visit", "Health"),
    Help("🩺", "Ask for help", "Health"), Treatment("💊", "Medicine or deworming", "Health"), Vaccines("💉", "Vaccines", "Health"), Weigh("⚖️", "Weight", "Health"), Condition("🏷️", "Sick or well", "Health"),
    Heat("💗", "Heat seen", "Breeding"), Mating("💞", "Mating / AI", "Breeding"), PregCheck("🩺", "Pregnancy check", "Breeding"), Birth("🍼", "A birth", "Breeding"),
    LostPregnancy("💔", "Lost pregnancy", "Breeding"), DryOff("🥛", "Stopped milking", "Breeding"), Candling("🔦", "Eggs checked by light", "Breeding"), Hatch("🐣", "Eggs hatched", "Breeding"),
    KeepBreeder("⭐", "Keep one as a breeder", "Breeding"), PlanBreeding("🐣", "Plan breeding", "Planning"),
    AddMore("➕", "More added", "Changes"), Stage("📈", "New stage", "Changes"), Move("🚚", "Move to another place", "Changes"), Split("➗", "Split the batch", "Changes"),
    FeedBought("🛒", "Feed bought", "Money"), Expense("💸", "An expense", "Money"), Income("💵", "Money received", "Money", true),
    Sale("💰", "A sale", "Leaving the farm"), Website("🛒", "Sell on the website", "Leaving the farm", true), Death("🕊️", "A death", "Leaving the farm"), Cull("✂️", "Culled", "Leaving the farm"),
    Slaughter("🔪", "Slaughtered", "Leaving the farm"), GivenAway("🎁", "Given away", "Leaving the farm"),
    NewAnimal("➕", "New animal", "New on the farm"), NewBatch("🐣", "New flock or batch", "New on the farm"), Breeder("🐓", "New breeding bird", "New on the farm"),
    NewFish("🐟", "New fish batch", "New on the farm"), NewHive("🐝", "New bee box", "New on the farm", true), NewPlot("🌱", "New crop plot", "New on the farm", true),
    Identify("📷", "Identify and add a plant", "New on the farm"), NewPlant("🪴", "New house plant", "New on the farm", true), NewStock("🌾", "New feed or other stock", "New on the farm", true),
    NewPlace("🏠", "New shed, pen or pond", "New on the farm", true), PlanFarm("📐", "Plan a new farm", "Planning", true), NewCompost("🪱", "New compost bed", "New on the farm", true), NewFodder("🌿", "New fodder store", "New on the farm", true),
}

/** What a reminder added from this + is on: the page's animal, hive, plot or plant, or the farm. */
fun QuickContext.noteSubject(): NoteSubject =
    if (subjectType != null && subjectId != null) NoteSubject(subjectType, subjectId, label, species ?: "") else NoteSubject("farm", "", t("The farm"))

/** Where a question asked from this + goes: the record, the kind of animal, the crops, or a page that asks what it is about. */
fun QuickContext.helpPage(): Page.Help = when {
    subjectType != null && subjectId != null -> Page.Help(subjectType, subjectId, label)
    bees -> Page.Help("species", "bees", t("Bees"))
    species != null -> Page.Help("species", species, t(speciesName(species)))
    crops -> Page.Help("crops", "", t("Crops"))
    else -> Page.Help("", "", "")
}

/** Where the + was pressed: a tab, one species on the Animals tab, or one animal's or batch's page. */
data class QuickContext(
    val species: String? = null, val subjectType: String? = null, val subjectId: String? = null,
    val label: String = "", val female: Boolean = false, val plants: Boolean = false, val crops: Boolean = false,
    val bees: Boolean = false, val storeGroup: String? = null, val feed: Boolean = false, val planning: Boolean = false,
    val shop: Boolean = false,
    val animals: Boolean = false, // the Animals tab: nothing about crops, compost or wages
    val trees: Boolean = false, // a plot with trees to count
    val status: String = "", // the animal's status, or the batch's stage
)

internal val mammals = setOf("cow", "buffalo", "goat", "sheep", "pig", "horse", "rabbit", "dog")
private val litters = setOf("rabbit") // young kept as a litter; breeders have their own IDs

/** The entries that fit where the + was pressed. Every place offers a reminder. */
fun quickOptions(c: QuickContext): List<Quick> = baseOptions(c) + listOfNotNull(Quick.Help.takeIf { !c.feed && !c.planning && !(c.plants && c.subjectId == null) && c.subjectType != "location" }, Quick.Reminder.takeIf { c.subjectType != "location" })

private fun baseOptions(c: QuickContext): List<Quick> {
    val sp = c.species
    val dam = c.female && sp in mammals
    val expecting = c.status == "served" || c.status == "pregnant"
    return when {
        c.subjectType == "plot" -> listOfNotNull(Quick.Work, Quick.Note, Quick.Trees.takeIf { c.trees }, Quick.Expense, Quick.Income, Quick.Website)
        c.subjectType == "houseplant" -> listOf(Quick.Work, Quick.Note, Quick.Expense, Quick.Income, Quick.Website)
        c.subjectType == "location" -> listOf(Quick.Expense, Quick.Note)
        c.plants -> listOf(Quick.NewPlant, Quick.Expense) // the page has the button for identifying one
        c.planning -> emptyList() // the planners are on the page, so + opens the reminder form
        c.feed -> listOf(Quick.Feed, Quick.FeedBought, Quick.NewStock)
        c.crops -> listOf(Quick.NewPlot, Quick.Expense, Quick.Income)
        c.subjectType == "animal" -> listOfNotNull(
            Quick.Milk.takeIf { c.female && sp in dairy }, Quick.Feed, Quick.Labour, Quick.Cleaning, Quick.Note, Quick.Illness, Quick.VetVisit, Quick.Treatment, Quick.Vaccines.takeIf { sp !in litters }, Quick.Weigh, Quick.Condition,
            Quick.Heat.takeIf { dam && sp !in litters && c.status != "pregnant" }, Quick.Mating.takeIf { dam && c.status != "pregnant" }, Quick.PregCheck.takeIf { dam && expecting },
            Quick.Birth.takeIf { dam }, Quick.LostPregnancy.takeIf { dam && expecting }, Quick.DryOff.takeIf { dam && c.status == "lactating" },
            Quick.Move, Quick.Expense, Quick.Income, Quick.Sale, Quick.Website, Quick.Death, Quick.Slaughter, Quick.GivenAway,
        )
        c.subjectType == "batch" -> {
            val fish = sp !in poultry && sp !in mammals
            val eggs = c.status == "incubating"
            listOfNotNull(Quick.Eggs.takeIf { sp in poultry && !eggs }, Quick.Candling.takeIf { eggs }, Quick.Hatch.takeIf { eggs }, Quick.Feed.takeIf { !eggs }, Quick.Water.takeIf { fish }, Quick.Labour, Quick.Cleaning, Quick.Note, Quick.Illness.takeIf { !eggs }, Quick.VetVisit.takeIf { !eggs },
                Quick.Treatment, Quick.Vaccines.takeIf { !fish && !eggs && sp !in litters }, Quick.Weigh.takeIf { !eggs }, Quick.KeepBreeder.takeIf { !fish && !eggs }, Quick.AddMore, Quick.Stage, Quick.Move, Quick.Split, Quick.Expense, Quick.Income, Quick.Website.takeIf { !eggs }, Quick.Sale, Quick.Death, Quick.Cull)
        }
        sp == null && c.animals -> listOf(Quick.NewAnimal, Quick.NewBatch, Quick.Breeder, Quick.NewFish, Quick.NewHive, Quick.NewPlace, Quick.Eggs, Quick.Milk, Quick.Feed, Quick.Water, Quick.Treatment, Quick.Vaccines,
            Quick.Weigh, Quick.Condition, Quick.Heat, Quick.Mating, Quick.PregCheck, Quick.Birth, Quick.Hatch, Quick.PlanBreeding, Quick.Move, Quick.Sale, Quick.Death)
        sp == null -> listOf(Quick.Say, Quick.Eggs, Quick.Milk, Quick.Feed, Quick.Water, Quick.Treatment, Quick.Vaccines, Quick.Weigh, Quick.Condition,
            Quick.Heat, Quick.Mating, Quick.PregCheck, Quick.Birth, Quick.Hatch, Quick.PlanBreeding, Quick.Move, Quick.FeedBought, Quick.Expense, Quick.Income, Quick.Order, Quick.Wages, Quick.Sale, Quick.Website, Quick.Death,
            Quick.NewAnimal, Quick.NewBatch, Quick.Breeder, Quick.NewFish, Quick.NewHive, Quick.NewPlot, Quick.NewPlant, Quick.NewStock, Quick.NewPlace, Quick.PlanFarm, Quick.NewCompost, Quick.NewFodder)
        sp in poultry -> listOf(Quick.Eggs, Quick.Feed, Quick.Labour, Quick.Cleaning, Quick.Illness, Quick.VetVisit, Quick.Treatment, Quick.Vaccines, Quick.Weigh, Quick.Hatch, Quick.PlanBreeding, Quick.Move, Quick.Sale, Quick.Death, Quick.Cull, Quick.NewBatch, Quick.Breeder, Quick.NewPlace)
        sp in mammals -> listOfNotNull(Quick.Milk.takeIf { sp in dairy }, Quick.Feed, Quick.Labour, Quick.Cleaning, Quick.Illness, Quick.VetVisit, Quick.Treatment, Quick.Vaccines.takeIf { sp !in litters }, Quick.Weigh, Quick.Condition,
            Quick.Heat.takeIf { sp !in litters }, Quick.Mating, Quick.PregCheck, Quick.Birth, Quick.PlanBreeding.takeIf { sp in setOf("rabbit", "goat", "sheep", "pig") }, Quick.Move, Quick.Sale, Quick.Death, Quick.NewAnimal, Quick.NewBatch.takeIf { sp in litters }, Quick.NewPlace)
        else -> listOf(Quick.Water, Quick.Feed, Quick.Labour, Quick.Cleaning, Quick.Illness, Quick.VetVisit, Quick.Treatment, Quick.Weigh, Quick.Move, Quick.Sale, Quick.Death, Quick.NewFish, Quick.NewPlace) // fish
    }
}

/** A long menu under its headings, in the order the headings first come. */
fun quickGroups(options: List<Quick>): List<Pair<String, List<Quick>>> = options.distinct().groupBy { it.group }.toList()

/** The + button's menu, then the form for the entry chosen. */
@Composable
fun QuickAdd(m: AppModel, c: QuickContext, start: Quick? = null, close: () -> Unit) {
    if (c.shop) return SellSheet(m, null, close)
    if (c.bees) return BeeQuickAdd(m, c, close)
    if (c.storeGroup != null) return StoreQuickAdd(m, c, close)
    val options = quickOptions(c).filter { !it.manager || canSetUp(m) }
    var kind by remember { mutableStateOf(start ?: options.singleOrNull()) }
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
                    if (options.size <= 6) options.forEach { q ->
                        GhostButton({ kind = q }, modifier = Modifier.fillMaxWidth()) { ButtonText("${q.icon}  ${t(q.label)}", fontSize = 16.sp) }
                    } else quickGroups(options).forEach { (head, list) ->
                        Text(t(head).uppercase(), style = MaterialTheme.typography.labelMedium, color = Muted, modifier = Modifier.padding(top = 8.dp))
                        ButtonRow {
                            list.forEach { q -> GhostButton({ kind = q }) { ButtonText("${q.icon} ${t(q.label)}") } }
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
        )
        return
    }
    if (addFeed) return StockDialog(m, "feed", forSpecies = c.species ?: "", close = closing(m) { addFeed = false })
    if (k == Quick.Identify) { LaunchedEffect(Unit) { close(); m.open(Page.Identify) }; return }
    if (k == Quick.Help) { LaunchedEffect(Unit) { close(); m.open(c.helpPage()) }; return }
    if (k == Quick.Vaccines) { LaunchedEffect(Unit) { close(); m.open(Page.Vaccines(c.species, c.subjectId?.let { "${c.subjectType}|$it" }, c.label)) }; return }
    if (k == Quick.Say) return SayForm(m, false, close)
    if (k == Quick.Website) return SellSheet(m, c.subjectId?.let { c.subjectType!! to it }, close)
    if (k == Quick.Order || k == Quick.Wages) { LaunchedEffect(Unit) { close(); m.open(Page.Improve(if (k == Quick.Order) Improve.Orders else Improve.Workers)) }; return }
    if (k == Quick.PlanBreeding) { LaunchedEffect(Unit) { close(); m.open(Page.Breeding) }; return }
    if (k == Quick.PlanFarm) { LaunchedEffect(Unit) { close(); m.newPlan(); m.open(Page.Planner()) }; return }
    if (k == Quick.NewHive) return NewHiveForm(m, close = close)
    if (k == Quick.Work) return if (c.subjectType == "houseplant") PlantWorkForm(m, close = close) else PlotWorkForm(m, close = close)
    if (k == Quick.Trees) return TreeForm(m, "died", close = close)
    if (k == Quick.Expense || k == Quick.Income) return MoneyForm(m, c, k == Quick.Income, close)
    if (k == Quick.NewPlot) return PlotDialog(m, close)
    if (k == Quick.NewPlace) return PlaceDialog(m, if (c.species != null && c.species !in mammals && c.species !in poultry) "pond" else "shed", c.species, close)
    if (k == Quick.NewStock) return StockDialog(m, "feed", close = close)
    if (k == Quick.NewPlant) return NewPlantForm(m, close)
    if (k == Quick.NewCompost || k == Quick.NewFodder) return NewStoreForm(m, if (k == Quick.NewCompost) "compost" else "fodder", close = close)
    if (k == Quick.Reminder) return NoteForm(m, c.noteSubject(), null, close)
    if (k == Quick.Note) return WrittenForm(m, c.noteSubject(), null, close)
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
            PickAndQty(m, "🥚 " + t("Eggs collected"), flocks.map { it.getString("id") to batchLabel(it) },
                t("No laying flock yet."), t("Number of eggs"), close, pre, t("Add a flock") to { kind = Quick.NewBatch }, "eggs") { id, qty, day ->
                m.logProduction("batch", id, "eggs", qty, callName(flocks.first { it.getString("id") == id }), day)
            }
        }
        Quick.Milk -> {
            val cows = animals.filter { it.s("species_id") in dairy && it.s("sex") == "female" }
                .sortedBy { if (it.s("status") == "lactating") 0 else 1 }
            PickAndQty(m, "🥛 " + t("Milk"), cows.map { it.getString("id") to animalLabel(it) },
                t("No milking animals yet."), t("Litres"), close, pre, t("Add an animal") to { kind = Quick.NewAnimal }, "litres") { id, qty, day ->
                m.logProduction("animal", id, "milk", qty, callName(cows.first { it.getString("id") == id }), day)
            }
        }
        Quick.Death -> DeathForm(m, animals, batches, c, close)
        Quick.Sale -> SaleForm(m, animals, batches, c, close)
        Quick.Birth -> BirthForm(m, animals.filter { it.s("sex") == "female" && it.s("species_id") in mammals }, pre, close)
        Quick.Mating -> MatingForm(m, animals, pre, close)
        Quick.NewAnimal -> NewAnimalForm(m, q, sp, close = close)
        Quick.Breeder -> NewAnimalForm(m, q, sp, birds = true, close = close)
        Quick.NewBatch -> NewBatchForm(m, q, sp, close)
        Quick.NewFish -> NewFishForm(m, q, sp, close)
        Quick.Feed -> {
            val feed = q.stock.filter { it.s("kind") == "feed" && fits(it, sp) }.sortedBy { if (sp != null && it.s("species_id") == sp) 0 else 1 }
            var chosen by remember { mutableStateOf(feed.singleOrNull()) }
            val f = chosen
            // The Feed tab's own form, with this flock or animal already chosen.
            if (f != null) FeedMoveDialog(m, m.feedTracks.firstOrNull { it.s("id") == f.s("id") } ?: f, "out", pre?.let { "${c.subjectType}|$it" } ?: sp?.takeIf { f.s("species_id").isEmpty() }?.let { "species|$it" }, close)
            else FormSheet(
                onDismissRequest = close,
                title = { Text("🌾 " + t("Feed used")) },
                text = {
                    Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (feed.isEmpty()) Text(t(if (sp == null) "No feed in stock yet." else "No feed for this animal in stock yet."), color = Muted)
                        feed.forEach { s -> GhostButton({ chosen = s }, modifier = Modifier.fillMaxWidth()) { ButtonText("${s.s("name")} (${feedAmount(s, s.optDouble("on_hand"))})", s.s("name")) } }
                        if (canSetUp(m)) TextButton({ addFeed = true }) { ButtonText("＋ " + t("Add a feed")) }
                    }
                },
                confirmButton = {},
                dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
            )
        }
        Quick.FeedBought -> {
            val feed = q.stock.filter { it.s("kind") == "feed" }
            var chosen by remember { mutableStateOf(feed.singleOrNull()) }
            val f = chosen
            if (f != null) FeedMoveDialog(m, f, "in", close = close)
            else FormSheet(
                onDismissRequest = close,
                title = { Text("🛒 " + t("Feed bought")) },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (feed.isEmpty()) Text(t("No feed in stock yet."))
                        feed.forEach { s -> GhostButton({ chosen = s }, modifier = Modifier.fillMaxWidth()) { ButtonText(s.s("name")) } }
                        if (canSetUp(m)) TextButton({ addFeed = true }) { ButtonText("＋ " + t("Add a feed")) }
                    }
                },
                confirmButton = {},
                dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
            )
        }
        Quick.Treatment -> TreatmentForm(m, animals, batches, c, close)
        Quick.Water -> WaterTestForm(m, q.locations, batches.firstOrNull { it.s("id") == pre }?.s("location_id"), close)
        else -> EventForm(m, k, q, animals, batches, c, close)
    }
}

/** What the farmer calls it: its own name, or its number until it has one. */
internal fun callName(o: JSONObject) = o.s("nickname").ifEmpty { o.s("name").ifEmpty { o.s("tag").ifEmpty { o.s("code") } } }

/** A plot's own name; the engine keeps its number there until it has one. */
internal fun plotOwn(p: JSONObject) = p.s("name").takeIf { it != p.s("code") && it != p.s("crop_name") }.orEmpty()
internal fun plotCall(p: JSONObject) = plotOwn(p).ifEmpty { t(p.s("crop_name")).ifEmpty { p.s("code") } }
internal fun plotLabel(p: JSONObject) = listOf(plotCall(p), p.s("code")).distinct().joinToString(" · ")

internal fun animalLabel(a: JSONObject) = listOf(a.s("nickname"), a.s("tag")).filter { it.isNotEmpty() }.joinToString(" · ")
internal fun batchLabel(b: JSONObject) = listOf(b.s("name"), b.s("tag")).filter { it.isNotEmpty() }.joinToString(" · ")

/** Choices as buttons; past 8, a search box narrows them. */
@Composable
internal fun Picker(items: List<Pair<String, String>>, selected: String?, pick: (String) -> Unit) {
    var needle by remember { mutableStateOf("") }
    // Once one of many is chosen, the rest fold away, so the form below is in sight.
    var all by remember { mutableStateOf(false) }
    val one = items.firstOrNull { it.first == selected }
    if (items.size > 8 && one != null && !all) return ChipRow {
        PickChip(selected = true, onClick = { all = true }, label = { ChipText(one.second) })
        PickChip(selected = false, onClick = { all = true }, label = { ChipText(t("Change")) })
    }
    if (items.size > 8) InputField(needle, { needle = it }, label = { Text(t("Search")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
    val found = items.filter { needle.isBlank() || it.second.contains(needle.trim(), ignoreCase = true) }
    ChipRow {
        found.take(40).forEach { (id, label) -> PickChip(selected = id == selected, onClick = { all = false; pick(id) }, label = { ChipText(label) }) }
    }
    if (found.size > 40) Text(said("${found.size - 40} more: search for them."), fontSize = 13.sp, color = Muted)
}

@Composable
private fun PickAndQty(m: AppModel, title: String, items: List<Pair<String, String>>, none: String, qtyLabel: String,
                       close: () -> Unit, pre: String? = null, add: Pair<String, () -> Unit>? = null, picks: String = "", save: (String, Double, String) -> Unit) {
    var sel by remember { mutableStateOf(pre?.takeIf { id -> items.any { it.first == id } } ?: items.singleOrNull()?.first) }
    var text by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(farmToday().toString()) }
    val qty = text.replace(',', '.').toDoubleOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (items.isEmpty()) {
                    Text(none, color = Muted)
                    add?.let { (label, go) -> PopButton(go) { ButtonText("＋ $label") } }
                } else {
                    Picker(items, sel) { sel = it }
                    DateField(t("Day"), date, { date = it })
                    InputField(text, { text = it }, label = { Text(qtyLabel) }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = picks)
                }
            }
        },
        confirmButton = { PopButton({ save(sel!!, qty!!, date); close() }, enabled = sel != null && qty != null && qty > 0 && qty < 100_000) { ButtonText(t("Save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

private fun onlyOne(list: List<JSONObject>): String? = list.singleOrNull()?.getString("id")

/** An animal, or a number from a flock or batch: the death and sale forms both start here. */
@Composable
private fun AnimalOrBatch(animals: List<JSONObject>, batches: List<JSONObject>, group: Boolean, sel: String?, count: String,
                          setGroup: (Boolean) -> Unit, pick: (String) -> Unit, setCount: (String) -> Unit) {
    if (animals.isNotEmpty() && batches.isNotEmpty()) ChipRow {
        PickChip(selected = !group, onClick = { setGroup(false) }, label = { ChipText(t("An animal")) })
        PickChip(selected = group, onClick = { setGroup(true) }, label = { ChipText(t("From a flock or batch")) })
    }
    if (group) {
        Picker(batches.map { it.getString("id") to "${batchLabel(it)} (${it.optInt("live_count")})" }, sel, pick)
        InputField(count, { setCount(it.filter(Char::isDigit).take(6)) }, label = { Text(t("How many")) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "count")
    } else if (animals.isEmpty()) Text(t("No animals here yet."), color = Muted)
    else Picker(animals.map { it.getString("id") to animalLabel(it) }, sel, pick)
}

@Composable
private fun DeathForm(m: AppModel, animals: List<JSONObject>, batches: List<JSONObject>, c: QuickContext, close: () -> Unit) {
    var group by remember { mutableStateOf(c.subjectType == "batch" || (c.subjectType == null && animals.isEmpty())) }
    var sel by remember { mutableStateOf(c.subjectId ?: onlyOne(if (group) batches else animals)) }
    var count by remember { mutableStateOf("1") }
    var cause by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(farmToday().toString()) }
    val n = count.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🕊️ " + t("Record a death")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                AnimalOrBatch(animals, batches, group, sel, count, { group = it; sel = onlyOne(if (it) batches else animals) }, { sel = it }, { count = it })
                DateField(t("Day"), date, { date = it })
                InputField(cause, { cause = it.take(200) }, label = { Text(t("Cause, if known (optional)")) }, modifier = Modifier.fillMaxWidth(), picks = "death_cause")
                Text(t("Several deaths close together are watched for signs of disease spreading."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val id = sel!!
                if (group) m.recordDeath("batch", id, n, cause, callName(batches.first { it.getString("id") == id }), date)
                else m.recordDeath("animal", id, null, cause, callName(animals.first { it.getString("id") == id }), date)
                close()
            }, enabled = sel != null && (!group || (n != null && n > 0))) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

@Composable
private fun SaleForm(m: AppModel, animals: List<JSONObject>, batches: List<JSONObject>, c: QuickContext, close: () -> Unit) {
    var group by remember { mutableStateOf(c.subjectType == "batch" || (c.subjectType == null && animals.isEmpty())) }
    var sel by remember { mutableStateOf(c.subjectId ?: onlyOne(if (group) batches else animals)) }
    var count by remember { mutableStateOf("1") }
    var price by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(farmToday().toString()) }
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
                DateField(t("Day"), date, { date = it })
                InputField(price, { price = it.take(12) }, label = { Text(t("Price received") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
                InputField(buyer, { buyer = it.take(120) }, label = { Text(t("Buyer (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "buyer")
                InputField(phone, { phone = it.take(24) }, label = { Text(t("Buyer phone (optional)")) }, singleLine = true, isError = phone.isNotBlank() && !phoneOk(phone),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone), modifier = Modifier.fillMaxWidth())
                InputField(email, { email = it.take(120).trim() }, label = { Text(t("Buyer email (optional)")) }, singleLine = true, isError = email.isNotBlank() && !emailOk(email),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), modifier = Modifier.fillMaxWidth())
                if (buyer.isBlank() && (phone.isNotBlank() || email.isNotBlank())) Text(t("Add the buyer's name too."), fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
                if (!group) Text(t("The animal moves to Past animals, with its breeding and vaccination history kept for the buyer."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val id = sel!!
                val data = JSONObject()
                if (minor != null && minor > 0) data.put("price_minor", minor)
                if (buyer.isNotBlank()) data.put("buyer", buyer.trim())
                if (phone.isNotBlank()) data.put("buyer_phone", phone.trim())
                if (email.isNotBlank()) data.put("buyer_email", email.trim())
                if (group) {
                    data.put("count", n)
                    val b = batches.first { it.getString("id") == id }
                    m.recordEvent(if (isFish) "harvest" else "sale", "batch", id, data, "💰 " + t("Sale recorded for %s").format(callName(b)), date)
                } else {
                    val a = animals.first { it.getString("id") == id }
                    m.recordEvent("sale", "animal", id, data, "💰 " + t("Sale recorded for %s").format(callName(a)), date)
                }
                close()
            }, enabled = sel != null && contactOk && (!group || (n != null && n > 0)) && (price.isBlank() || (minor != null && minor >= 0))) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

@Composable
private fun BirthForm(m: AppModel, mothers: List<JSONObject>, pre: String?, close: () -> Unit) {
    var sel by remember { mutableStateOf(pre?.takeIf { id -> mothers.any { it.getString("id") == id } } ?: mothers.singleOrNull()?.getString("id")) }
    var alive by remember { mutableStateOf("1") }
    var dead by remember { mutableStateOf("0") }
    var date by remember { mutableStateOf(farmToday().toString()) }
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
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f), picks = "young")
                        InputField(dead, { dead = it.filter(Char::isDigit).take(2) }, label = { Text(t("Born dead")) }, singleLine = true,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f), picks = "young")
                    }
                    DateField(t("Day"), date, { date = it })
                    Text(t("Each one born alive gets its own ID, with this mother and the father from her last mating."), fontSize = 12.sp, color = Muted)
                }
            }
        },
        confirmButton = {
            PopButton({
                val a = mothers.first { it.getString("id") == sel }
                m.recordEvent("birth", "animal", sel!!, JSONObject().put("alive", nAlive).put("dead", nDead), "🍼 " + t("Birth recorded for %s").format(callName(a)), date)
                close()
            }, enabled = sel != null && nAlive != null && nDead != null && nAlive + nDead > 0) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

@Composable
private fun MatingForm(m: AppModel, animals: List<JSONObject>, pre: String?, close: () -> Unit) {
    val females = animals.filter { it.s("sex") == "female" && it.s("species_id") in mammals && it.s("status") != "pregnant" }
    var sel by remember { mutableStateOf(pre?.takeIf { id -> females.any { it.getString("id") == id } } ?: females.singleOrNull()?.getString("id")) }
    var sire by remember { mutableStateOf<String?>(null) }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var related by remember { mutableStateOf("") }
    LaunchedEffect(sel, sire) { related = if (sel != null && sire != null) m.relation(sel!!, sire!!) else "" }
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
                    if (related.isNotEmpty()) Text("⚠️ " + t("These two are related: %s. Choose another male if you can.").format(t(related)), fontSize = 13.sp, color = Warn)
                    DateField(t("Day"), date, { date = it })
                    InputField(note, { note = it.take(120) }, label = { Text(t("Or: AI straw, or a male from elsewhere (optional)")) }, modifier = Modifier.fillMaxWidth(), picks = "sire_note")
                    Text(t("The app works out the pregnancy check and due date from this."), fontSize = 12.sp, color = Muted)
                }
            }
        },
        confirmButton = {
            PopButton({
                val data = JSONObject()
                sire?.let { data.put("sire_id", it) }
                if (note.isNotBlank()) data.put("sire_note", note.trim())
                m.recordEvent("service", "animal", sel!!, data, "💞 " + t("Mating recorded for %s").format(callName(dam!!)), date)
                close()
            }, enabled = sel != null) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Birds wear a ring on the leg, the rest a tag in the ear. */
internal fun tagWord(species: String) = if (species in poultry) "Own leg ring" else "Own ear tag"

@Composable
private fun NewAnimalForm(m: AppModel, q: QuickData, preset: String?, birds: Boolean = false, close: () -> Unit) {
    // Animals and breeding birds with an ID of their own: the farm's own kinds first, then the rest of the catalog.
    val kinds = q.species.filter { it.s("category") == "poultry" || (!birds && it.s("category") == "livestock") }
        .sortedBy { if (it.optBoolean("enabled")) 0 else 1 }.map { it.s("id") }.ifEmpty { mammals.toList() }.let { all -> if (preset in all) listOf(preset!!) else all }
    // With more than one kind on the farm none is chosen yet, so that adding too soon can't add the wrong animal.
    val own = q.species.filter { it.optBoolean("enabled") && it.s("id") in kinds }.map { it.s("id") }
    var sp by remember { mutableStateOf(preset?.takeIf { it in kinds } ?: own.singleOrNull() ?: kinds.singleOrNull()) }
    var sex by remember { mutableStateOf("female") }
    var ownTag by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    var breed by remember { mutableStateOf("") }
    var dob by remember { mutableStateOf("") }
    var source by remember { mutableStateOf("purchased") }
    var mother by remember { mutableStateOf<String?>(null) }
    var father by remember { mutableStateOf<String?>(null) }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var price by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(price, currency)
    val manager = m.farm?.role != "worker"
    val mothers = q.animals.filter { it.s("species_id") == sp && it.s("sex") == "female" && it.s("status") !in gone }
    val fathers = q.animals.filter { it.s("species_id") == sp && it.s("sex") == "male" && it.s("status") !in gone }
    val bird = sp in poultry
    FormSheet(
        onDismissRequest = close,
        title = { Text(if (birds) "🐓 " + t("New breeding bird") else "➕ " + t("New animal")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ChipRow {
                    kinds.forEach { k -> PickChip(selected = sp == k, onClick = { sp = k; mother = null; father = null }, label = { ChipText("${speciesIcon(k)} ${t(speciesName(k))}") }) }
                }
                ChipRow {
                    listOf("female", "male", "unknown").forEach { v -> PickChip(selected = sex == v, onClick = { sex = v }, label = { ChipText(sexWord(sp ?: "", v)) }) }
                }
                if (bird) Text(t("For breeders you follow one by one. Keep the rest as a flock."), fontSize = 12.sp, color = Muted)
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                InputField(ownTag, { ownTag = it.take(40) }, label = { Text(t(tagWord(sp.orEmpty()))) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                // Type-ahead from the breeds already on the farm for this kind of animal.
                val breeds = remember(sp, m.animals) { m.animals.list { getJSONObject(it) }.filter { it.s("species_id") == sp }.map { it.s("breed") } }
                AutoField(breed, { breed = it.take(60) }, breeds, Modifier.fillMaxWidth(), label = { Text(t("Breed (optional)")) }, picks = "breed:$sp")
                DateField(t(if (bird) "Hatched on, if known" else "Born on, if known"), dob, { dob = it }, optional = true)
                Text(t("The date of birth sets its vaccination schedule."), fontSize = 12.sp, color = Muted)
                ChipRow {
                    listOf("purchased" to "Bought", "born" to "Born here", "gift" to "Gift").forEach { (v, l) ->
                        PickChip(selected = source == v, onClick = { source = v }, label = { ChipText(t(l)) })
                    }
                }
                if (source == "born" && mothers.isNotEmpty()) {
                    Text(t("Mother (optional)"), fontSize = 13.sp, color = Muted)
                    Picker(mothers.map { it.getString("id") to animalLabel(it) }, mother) { mother = if (mother == it) null else it }
                }
                if (source == "born" && fathers.isNotEmpty()) {
                    Text(t("Father (optional)"), fontSize = 13.sp, color = Muted)
                    Picker(fathers.map { it.getString("id") to animalLabel(it) }, father) { father = if (father == it) null else it }
                }
                if (source != "born") DateField(t("Came to the farm on"), date, { date = it })
                if (source == "purchased" && manager) InputField(price, { price = it.take(12) }, label = { Text(t("Price paid (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "money")
                Text(t("It gets the next ID for its kind, such as COW-26-0004."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("species_id", sp).put("sex", sex).put("nickname", name.trim()).put("own_tag", ownTag.trim()).put("breed", breed.trim()).put("source", source)
                if (dob.isNotBlank()) b.put("dob", dob.trim())
                if (source == "born") { mother?.let { b.put("dam_id", it) }; father?.let { b.put("sire_id", it) } } else b.put("date", date)
                if (source == "purchased" && minor != null && minor > 0) b.put("purchase_price_minor", minor).put("purchase_kind", "setup")
                m.addAnimal(b)
                close()
            }, enabled = sp != null && (price.isBlank() || minor != null)) { ButtonText(t("Add")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

@Composable
private fun NewBatchForm(m: AppModel, q: QuickData, preset: String?, close: () -> Unit) {
    // Kept in groups: poultry and rabbit litters. Fish have their own form.
    val kinds = q.species.filter { (it.s("mode") == "batch" || it.s("category") == "livestock" && it.s("id") !in setOf("dog", "horse")) && !it.s("category").startsWith("fish") }
        .sortedBy { if (it.optBoolean("enabled")) 0 else 1 }.let { all -> all.filter { it.s("id") == preset }.ifEmpty { all } } // from one kind's page, only that kind
    var sp by remember { mutableStateOf(preset?.takeIf { p -> kinds.any { it.s("id") == p } } ?: kinds.firstOrNull { it.optBoolean("enabled") }?.s("id")) }
    val cfg = kinds.firstOrNull { it.s("id") == sp }
    val purposes = cfg?.optJSONArray("purposes").list { getString(it) }
    val stages = cfg?.optJSONArray("stages").list { getString(it) }.ifEmpty { cfg?.optJSONArray("fish_stages").list { getJSONObject(it).s("name") } }
    var purpose by remember(sp) { mutableStateOf(purposes.firstOrNull() ?: "") }
    var stage by remember(sp) { mutableStateOf(stages.firstOrNull { it == "brooding" || it == "fingerling" } ?: stages.firstOrNull() ?: "") }
    var name by remember { mutableStateOf("") }
    var count by remember { mutableStateOf("") }
    var cost by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var born by remember { mutableStateOf("") }
    var family by remember { mutableStateOf(false) }
    var parents by remember(sp) { mutableStateOf(Parents()) }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(cost, currency)
    val n = count.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🐣 " + t("New flock or batch")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Picker(kinds.map { it.s("id") to "${it.s("icon").ifEmpty { speciesIcon(it.s("id")) }} ${t(it.s("name"))}" }, sp) { sp = it }
                if (purposes.isNotEmpty()) ChipRow {
                    purposes.forEach { v -> PickChip(selected = purpose == v, onClick = { purpose = v }, label = { ChipText(t(v)) }) }
                }
                if (stages.isNotEmpty()) {
                    Text(t("Stage now"), fontSize = 13.sp, color = Muted)
                    ChipRow {
                        stages.forEach { v -> PickChip(selected = stage == v, onClick = { stage = v }, label = { ChipText(t(v.replace('_', ' '))) }) }
                    }
                }
                InputField(count, { count = it.filter(Char::isDigit).take(7) }, label = { Text(t("How many")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "count")
                DateField(t(if (stage == "incubating") "Eggs set on" else "Started on"), date, { date = it })
                if (stage != "incubating") DateField(t("Hatched or born on, if known"), born, { born = it }, optional = true)
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "batch_name")
                if (!family) GhostButton({ family = true }) { ButtonText("👪 " + t("Add its parents (optional)"), "👪 " + t("Parents")) }
                else sp?.let { ParentsFields(m, q, it, null, parents) { p -> parents = p } }
                if (m.farm?.role != "worker") InputField(cost, { cost = it.take(12) }, label = { Text(t("Price paid (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "money")
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("species_id", sp).put("live_count", n).put("name", name.trim()).put("purpose", purpose).put("stage", stage).put("start_date", date)
                if (born.isNotEmpty() && stage != "incubating") b.put("born_on", born)
                if (parents.any) parents.put(b)
                if (minor != null && minor > 0) b.put("cost_minor", minor).put("cost_kind", "setup")
                m.addBatch(b)
                close()
            }, enabled = sp != null && n != null && n > 0 && (cost.isBlank() || minor != null)) { ButtonText(t("Add")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

internal val expenseCategories = listOf("feed", "medicine", "vet", "labour", "electricity", "water", "transport", "repairs", "bedding", "fertilizer", "seeds", "other")

/** An amount typed in the farm's currency, in minor units (paise), or null if it isn't a number. */
/** How many minor units make one: 100 paise in a rupee. */
fun minorIn(currency: String): Double = Math.pow(10.0, runCatching { Currency.getInstance(currency).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0).toDouble())

fun toMinor(text: String, currency: String): Long? {
    val v = text.replace(",", "").trim().toDoubleOrNull() ?: return null
    val digits = runCatching { Currency.getInstance(currency).defaultFractionDigits }.getOrDefault(2).coerceAtLeast(0)
    return (v * Math.pow(10.0, digits.toDouble())).roundToLong()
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
fun ScanButton(m: AppModel, label: String = "📷", compact: Boolean = false) {
    val ctx = LocalContext.current
    val go = { scanTag(ctx, { m.openByTag(it) }, { m.error = it }) }
    val pad = if (compact) PaddingValues(horizontal = 12.dp) else ButtonDefaults.ContentPadding
    if (compact) GhostButton(go, Modifier.size(52.dp).semantics { contentDescription = t("Scan a tag") }, contentPadding = PaddingValues(0.dp)) { Text(label, fontSize = 20.sp) }
    else GhostButton(go) { ButtonText(label) }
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
    FoldPanel("qr", "🏷️ " + t("QR label")) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            qr?.let { Image(it.asImageBitmap(), t("QR label"), modifier = Modifier.size(110.dp)) } ?: Box(Modifier.size(110.dp))
            Spacer(Modifier.width(10.dp))
            Column(Modifier.weight(1f)) {
                Text(t("Print it and fix it to the pen, cage or ear tag. Scan it with 📷 on the Animals tab to open this page."), fontSize = 13.sp, color = Muted)
                Spacer(Modifier.height(6.dp))
                GhostButton({
                    val code = qr ?: return@GhostButton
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
                }, enabled = qr != null) { ButtonText("🖨️ " + t("Print or share")) }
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
    else Box(modifier.background(Palette.CardHigh))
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
    if (menu) FormSheet({ menu = false }, title = { Text(t("Profile picture")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (id != null) GhostButton({ menu = false; viewing = true }, modifier = Modifier.fillMaxWidth()) { ButtonText("🔍 " + t("View picture")) }
                PopButton({ menu = false; picker.camera() }, enabled = !m.busy, modifier = Modifier.fillMaxWidth()) { ButtonText("📷 " + t("Take a photo")) }
                GhostButton({ menu = false; picker.gallery() }, enabled = !m.busy, modifier = Modifier.fillMaxWidth()) { ButtonText("🖼️ " + t("Choose from gallery")) }
            }
        },
        confirmButton = {}, dismissButton = { TextButton({ menu = false }) { ButtonText(t("Close")) } })
    if (viewing && id != null) Dialog(onDismissRequest = { viewing = false }) {
        Column(Modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(28.dp)).padding(8.dp)) {
            PhotoImage(m, id, Modifier.fillMaxWidth().heightIn(min = 200.dp, max = 480.dp).clip(RoundedCornerShape(12.dp)))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                TextButton({ viewing = false; menu = true }) { ButtonText(t("Change")) }
                TextButton({ viewing = false }) { ButtonText(t("Close")) }
            }
        }
    }
    picker.problem?.let { m.error = it }
}

/** Taking a photo with the camera or choosing one from the gallery, for an animal, batch or plant. */
class PhotoPicker(val camera: () -> Unit, val gallery: () -> Unit, val problem: String?)

@Composable
fun rememberPhotoPicker(m: AppModel, type: String, id: String): PhotoPicker = rememberPhotoPicker(800) { m.addPhoto(type, id, it.base64) }

/** The same, giving the photo to [take] instead of saving it. */
@Composable
fun rememberPhotoPicker(maxPx: Int = 1280, take: (HelpPhoto) -> Unit): PhotoPicker {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var problem by remember { mutableStateOf<String?>(null) }
    val shot = remember { File(ctx.cacheDir, "photos").apply { mkdirs() }.resolve("subject.jpg") }
    val shotUri = remember { FileProvider.getUriForFile(ctx, ctx.packageName + ".photos", shot) }
    fun send(uri: Uri) {
        problem = null
        scope.launch {
            try {
                val (bmp, b64) = withContext(Dispatchers.IO) { preparePhoto(ctx, uri, maxPx, quality = 80) }
                take(HelpPhoto(bmp, b64))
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
        ButtonRow {
            PopButton({ camera() }, enabled = !m.busy) { ButtonText("📷 " + t("Take a photo")) }
            GhostButton({ gallery() }, enabled = !m.busy) { ButtonText("🖼️ " + t("Choose")) }
        }
        problem?.let { Text(it, color = Bad) }
    }
    big?.let { pid ->
        Dialog(onDismissRequest = { big = null }) {
            Column(Modifier.background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(28.dp)).padding(8.dp)) {
                PhotoImage(m, pid, Modifier.fillMaxWidth().heightIn(min = 200.dp, max = 480.dp).clip(RoundedCornerShape(12.dp)))
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    if (m.farm?.role != "worker") TextButton({ m.deletePhoto(pid); big = null }) { ButtonText(t("Remove"), color = Bad) }
                    TextButton({ big = null }) { ButtonText(t("Close")) }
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
        FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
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
    val fish = q.species.filter { it.s("category").startsWith("fish") }.sortedBy { if (it.optBoolean("enabled")) 0 else 1 }.let { all -> all.filter { it.s("id") == preset }.ifEmpty { all } }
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
    var date by remember { mutableStateOf(farmToday().toString()) }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(cost, currency)
    val n = count.toIntOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text("🐟 " + t("New fish batch")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (presetCat == null) ChipRow {
                    PickChip(selected = cat == "fish_edible", onClick = { cat = "fish_edible" }, label = { ChipText("🐟 " + t("Edible")) })
                    PickChip(selected = cat == "fish_ornamental", onClick = { cat = "fish_ornamental" }, label = { ChipText("🐠 " + t("Ornamental")) })
                }
                Picker(kinds.map { it.s("id") to t(it.s("name")) }, sp) { sp = it }
                if (stages.isNotEmpty()) {
                    Text(t("Stage now"), fontSize = 13.sp, color = Muted)
                    ChipRow {
                        stages.forEach { v -> PickChip(selected = stage == v, onClick = { stage = v }, label = { ChipText(t(v.replace('_', ' '))) }) }
                    }
                }
                InputField(count, { count = it.filter(Char::isDigit).take(7) }, label = { Text(t("How many")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "count")
                DateField(t("Stocked on"), date, { date = it })
                Text(t("Pond or tank"), fontSize = 13.sp, color = Muted)
                if (ponds.isEmpty()) Text(t("No pond or tank yet. You can add one now, or leave it and move the batch later."), fontSize = 12.sp, color = Muted)
                ChipRow {
                    ponds.forEach { p -> PickChip(selected = pond == p.s("id"), onClick = { pond = if (pond == p.s("id")) null else p.s("id") },
                        label = { ChipText(placeLabel(p), p.s("code")) }) }
                    if (canSetUp(m)) PickChip(false, { addPond = true }, label = { ChipText("＋ " + t("Pond or tank")) })
                }
                if (addPond) PlaceDialog(m, "pond", sp, closing(m) { addPond = false })
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "batch_name")
                if (m.farm?.role != "worker") InputField(cost, { cost = it.take(12) }, label = { Text(t("Price paid (optional)") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "money")
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("species_id", sp).put("live_count", n).put("name", name.trim()).put("stage", stage).put("start_date", date)
                cfg?.optJSONArray("purposes").list { getString(it) }.firstOrNull()?.let { b.put("purpose", it) }
                pond?.let { b.put("location_id", it) }
                if (minor != null && minor > 0) b.put("cost_minor", minor).put("cost_kind", "setup")
                m.addBatch(b)
                close()
            }, enabled = sp != null && n != null && n > 0 && (cost.isBlank() || minor != null)) { ButtonText(t("Add")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}
