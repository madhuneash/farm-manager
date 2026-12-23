package app.farmmanager

import androidx.compose.material3.Icon
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.Icons
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.ui.Alignment
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Surface
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.AnnotatedString
import org.json.JSONArray
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import kotlinx.coroutines.delay
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.time.LocalDate

/**
 * Setting up the farm on the phone itself: the land, crop plots, feed and other stock, and places (sheds, pens,
 * ponds, tanks). Every hint that says "add one first" opens one of these forms.
 */

/** Square metres in one of each area unit, as the server counts them. */
internal val areaUnits = listOf("acre" to 4046.8564224, "hectare" to 10000.0, "cent" to 40.468564224, "guntha" to 101.17141056, "m2" to 1.0, "sqft" to 0.09290304)
private val unitNames = mapOf("acre" to "acres", "hectare" to "hectares", "cent" to "cents", "guntha" to "guntha", "m2" to "m²", "sqft" to "sq ft")
private val soilNames = listOf("" to "Not sure", "sandy" to "Sandy / light", "loam" to "Loam / medium", "clay" to "Clay / heavy")
private val waterings = listOf("drip" to "💧 Drip", "sprinkler" to "🌦️ Sprinkler", "flood" to "🌊 Flood / furrow", "manual" to "🪣 Hose / can", "rainfed" to "🌧️ Rain only")
private val methods = listOf("organic" to "🍃 Organic", "inorganic" to "🧪 Inorganic (chemical)", "mixed" to "⚖️ Mixed")
private val plotStatuses = listOf("growing" to "🌱 Growing", "planned" to "📝 Planned", "fallow" to "🟫 Resting")
internal val placeKinds = listOf("shed" to "🏠 Shed", "pen" to "🐐 Pen", "pond" to "🐟 Pond", "tank" to "🛢️ Tank", "cage" to "🐇 Cage", "incubator" to "🥚 Incubator", "field" to "🌾 Field", "store" to "📦 Store room")

internal fun unitName(unit: String) = unitNames[unit] ?: unit

fun unitM2(unit: String) = areaUnits.toMap()[unit] ?: 1.0

/** "5 acres", "1 acre", "2.5 ha". */
fun areaText(m2: Double, unit: String): String {
    val v = Math.round(m2 / unitM2(unit) * 100) / 100.0
    val name = if (v == 1.0 && unit == "acre") "acre" else if (v == 1.0 && unit == "cent") "cent" else unitNames[unit] ?: unit
    return (if (v >= 100) "%,.0f".format(v) else plainNumber(v)) + " " + t(name)
}

/** An area as it is typed in a form: exact enough that saving it again changes nothing. */
fun areaInput(m2: Double, unit: String): String = plainNumber(Math.round(m2 / unitM2(unit) * 10_000) / 10_000.0)

/** The land no plot covers yet, in m²; null while the farm's total isn't set. */
fun landLeft(land: JSONObject?): Double? {
    val total = land?.optDouble("total_area_m2", 0.0) ?: 0.0
    return if (total > 0) (total - land!!.optDouble("used_area_m2", 0.0)).coerceAtLeast(0.0) else null
}

/** Every bit is in plots. Rounded sizes leave slivers, so under a thousandth of the land counts as nothing (the engine agrees). */
fun landFull(land: JSONObject?): Boolean = landLeft(land)?.let { it < land!!.optDouble("total_area_m2") / 1000 } == true

/** An area in the farm's own unit, once its land settings are known. */
fun AppModel.area(m2: Double): String = landInfo?.optString("area_unit")?.ifEmpty { null }?.let { areaText(m2, it) } ?: "${"%,.0f".format(m2)} m²"

/** The Crops tab's first card: how much land there is, how much is in plots and what is left for another plot. */
@Composable
fun LandCard(m: AppModel) {
    val land = m.landInfo
    var form by remember { mutableStateOf("") }
    val total = land?.optDouble("total_area_m2", 0.0) ?: 0.0
    Panel("🗺️ " + t("Your land")) {
        val left = landLeft(land)
        if (left == null) Text(t("Set how much land you have, and the app keeps count of what is left as you add plots."), color = Muted, fontSize = 14.sp)
        else {
            Field(t("Total land"), m.area(total))
            Field(t("In plots"), m.area(total - left))
            Field(t("Left to use"), m.area(left))
            Spacer(Modifier.height(6.dp))
            LinearProgressIndicator(progress = { ((total - left) / total).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
            if (landFull(land)) Text("✅ " + t("The total land area is exhausted: every part is in a plot."), fontSize = 13.sp, modifier = Modifier.padding(top = 6.dp))
        }
        Spacer(Modifier.height(8.dp))
        if (!canSetUp(m)) return@Panel AskManager("land and plots")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            PopButton({ form = "plot" }) { ButtonText("＋ " + t("Add a plot")) }
            GhostButton({ form = "land" }) { ButtonText("🗺️ " + t(if (left == null) "Set your land" else "Change your land")) }
        }
    }
    if (form == "land") LandDialog(m) { form = "" }
    if (form == "plot") PlotDialog(m) { form = "" }
}

/** In place of the new-plot form once plots cover all the land. */
@Composable
private fun LandFullSheet(m: AppModel, close: () -> Unit) {
    var landForm by remember { mutableStateOf(false) }
    FormSheet(
        onDismissRequest = close,
        title = { Text("🗺️ " + t("Total land area is exhausted")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(t("All %s of your land are in plots, so there is no room for another one.").format(m.area(m.landInfo?.optDouble("total_area_m2") ?: 0.0)))
                Text(t("If you have more land, change the total. Or make one of the plots smaller."), fontSize = 14.sp, color = Muted)
                Text(t("You can still add more crops inside a plot: open it, then Crops."), fontSize = 14.sp, color = Muted)
            }
        },
        confirmButton = { PopButton({ landForm = true }) { ButtonText(t("Change your land")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    )
    if (landForm) LandDialog(m) { landForm = false }
}

/** Only owners and managers may add land, plots, stock and places; workers are told whom to ask. */
fun canSetUp(m: AppModel) = m.farm?.role != "worker"

/** The farm's land: how much there is, its unit, soil and water, and the district for local alerts. */
@Composable
fun LandDialog(m: AppModel, close: () -> Unit) {
    val land = m.landInfo
    LaunchedEffect(Unit) { if (land == null) m.loadLand() }
    if (land == null) {
        FormSheet(onDismissRequest = close, title = { Text("🗺️ " + t("Your land")) }, text = { Text(t("Loading…")) }, confirmButton = {}, dismissButton = { TextButton(close) { ButtonText(t("Close")) } })
        return
    }
    var unit by rememberSaveable { mutableStateOf(land.optString("area_unit").ifEmpty { "acre" }) }
    val total = land.optDouble("total_area_m2", 0.0)
    var area by rememberSaveable { mutableStateOf(if (total > 0) areaInput(total, unit) else "") }
    var soil by rememberSaveable { mutableStateOf(land.optString("soil")) }
    var water by rememberSaveable { mutableStateOf(land.optString("water_source")) }
    var district by rememberSaveable { mutableStateOf(land.optString("district")) }
    var lat by rememberSaveable { mutableStateOf(if (land.isNull("latitude")) "" else "%.5f".format(java.util.Locale.ROOT, land.optDouble("latitude"))) }
    var lon by rememberSaveable { mutableStateOf(if (land.isNull("longitude")) "" else "%.5f".format(java.util.Locale.ROOT, land.optDouble("longitude"))) }
    var placeQ by rememberSaveable { mutableStateOf("") }
    var placeNote by rememberSaveable { mutableStateOf("") }
    var session by remember { mutableStateOf(java.util.UUID.randomUUID().toString()) }
    var pickedLabel by rememberSaveable { mutableStateOf("") } // the name shown after a pick: not searched again
    var pickedAddress by rememberSaveable { mutableStateOf("") }
    LaunchedEffect(Unit) { m.clearPlaceSearch() }
    LaunchedEffect(placeQ) {
        val q = placeQ.trim()
        if (q == pickedLabel) return@LaunchedEffect
        val pin = q.replace(" ", "").let { it.length == 6 && it.all(Char::isDigit) }
        val pointOrLink = q.startsWith("http") || Regex("^-?\\d+(\\.\\d+)?[ ,]+-?\\d").containsMatchIn(q)
        if (!pin && !pointOrLink && q.length < 3) { m.clearPlaceSearch(); return@LaunchedEffect }
        delay(350) // wait until typing pauses
        if (pointOrLink) m.findPlace(q) else m.suggestPlaces(q, session, if (lat.isNotEmpty() && lon.isNotEmpty()) "$lat,$lon" else "")
    }
    val usePlace = { p: JSONObject, label: String ->
        lat = "%.5f".format(java.util.Locale.ROOT, p.optDouble("latitude")); lon = "%.5f".format(java.util.Locale.ROOT, p.optDouble("longitude"))
        val isPin = p.optString("source") == "pin"
        if (!isPin && p.optString("district").isNotEmpty()) district = p.optString("district")
        pickedLabel = if (isPin) placeQ.trim() else label
        placeQ = pickedLabel
        pickedAddress = if (isPin) t("Exact point from your link") else p.optString("address").ifEmpty { listOf(p.optString("name"), p.optString("district"), p.optString("state")).filter { it.isNotEmpty() }.joinToString(", ") }
        placeNote = ""
        session = java.util.UUID.randomUUID().toString()
        m.clearPlaceSearch()
    }
    val ctx = LocalContext.current
    val fromPhone = {
        placeNote = t("Finding you…")
        phoneLocation(ctx) { p ->
            if (p == null) placeNote = t("Couldn't get the phone's location. Turn on location, or search for the place.")
            else { lat = "%.5f".format(java.util.Locale.ROOT, p.first); lon = "%.5f".format(java.util.Locale.ROOT, p.second); placeNote = "✅ " + t("Exact point filled in from the phone.") }
        }
    }
    val askLocation = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { r ->
        if (r.values.any { it }) fromPhone() else placeNote = t("Location permission was not given. Search for the place instead.")
    }
    val value = area.replace(',', '.').toDoubleOrNull()
    val used = land.optDouble("used_area_m2", 0.0)
    val tooSmall = value != null && used > 0 && value * unitM2(unit) < used * 0.9999
    FormSheet(
        onDismissRequest = close,
        title = { Text("🗺️ " + t("Your land")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(area, { area = it.filter { c -> c.isDigit() || c == '.' || c == ',' }.take(12) }, label = { Text(t("Total land you plan to farm")) },
                    singleLine = true, isError = area.isNotEmpty() && (value == null || tooSmall), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (tooSmall) Text(t("Your plots already cover %s. Make the land at least that big, or shrink the plots first.").format(areaText(used, unit)), fontSize = 12.sp, color = Bad)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    areaUnits.forEach { (k, _) -> PickChip(unit == k, {
                        // Keep the same land when only the unit changes.
                        value?.let { v -> area = areaInput(v * unitM2(unit), k) }
                        unit = k
                    }, label = { ChipText(t(unitNames[k] ?: k)) }) }
                }
                Text(t("Areas are shown in this unit everywhere."), fontSize = 12.sp, color = Muted)
                Text(t("Main soil type"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    soilNames.forEach { (k, l) -> PickChip(soil == k, { soil = k }, label = { ChipText(t(l)) }) }
                }
                InputField(water, { water = it.take(60) }, label = { Text(t("Water source (optional)")) }, placeholder = { Text(t("Borewell, canal, pond, rain…")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                InputField(district, { district = it.take(80) }, label = { Text(t("District (or county)")) }, placeholder = { Text("Coimbatore") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text(t("The district is used to look for animal disease outbreaks and free camps near you."), fontSize = 12.sp, color = Muted)
                Text("📍 " + t("Where is the farm?"), fontWeight = FontWeight.Bold)
                Text(t("The exact spot is used for the weather, the watering plan and feed shops near you."), fontSize = 12.sp, color = Muted)
                PlaceSearchBox(
                    text = placeQ,
                    onText = { placeQ = it.take(400); if (it.trim() != pickedLabel) pickedAddress = "" },
                    searching = m.placeSearching,
                    suggestions = m.placeSuggestions,
                    hits = m.placeHits,
                    error = m.placeError,
                    onSuggestion = { sg -> placeNote = t("Finding it on the map…"); m.pickPlace(sg, session) { p -> usePlace(p, sg.optString("main")) } },
                    onHit = { p -> usePlace(p, p.optString("name")) },
                    onSearch = {
                        val first = m.placeSuggestions?.takeIf { it.length() > 0 }?.getJSONObject(0)
                        val hit = m.placeHits?.takeIf { it.length() > 0 }?.getJSONObject(0)
                        when {
                            first != null -> { placeNote = t("Finding it on the map…"); m.pickPlace(first, session) { p -> usePlace(p, first.optString("main")) } }
                            hit != null -> usePlace(hit, hit.optString("name"))
                            placeQ.trim().length >= 2 -> m.findPlace(placeQ)
                        }
                    },
                    onClear = { placeQ = ""; pickedLabel = ""; pickedAddress = ""; m.clearPlaceSearch() },
                )
                if (placeNote.isNotEmpty()) Text(placeNote, fontSize = 13.sp, color = Muted)
                if (lat.isNotEmpty() && lon.isNotEmpty()) {
                    Surface(shape = RoundedCornerShape(14.dp), color = MaterialTheme.colorScheme.secondaryContainer, modifier = Modifier.fillMaxWidth()) {
                        Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text("📍", fontSize = 22.sp)
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Text(pickedAddress.ifEmpty { t("Farm location") }, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                                Text("$lat, $lon", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.7f))
                            }
                        }
                    }
                } else Text(t("Exact point: not set yet"), fontSize = 12.sp, color = Muted)
                GhostButton({
                    val ok = listOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION).any { ContextCompat.checkSelfPermission(ctx, it) == PackageManager.PERMISSION_GRANTED }
                    if (ok) fromPhone() else askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
                }, modifier = Modifier.fillMaxWidth()) { ButtonText("🎯  " + t("Use my phone's location")) }
                Text(t("Tip: for the exact spot, drop a pin on your farm in Google Maps, tap Share and paste the link above."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val body = JSONObject().put("total_area_m2", (value ?: 0.0) * unitM2(unit)).put("area_unit", unit).put("soil", soil)
                    .put("water_source", water.trim()).put("district", district.trim())
                    .put("latitude", lat.toDoubleOrNull() ?: JSONObject.NULL).put("longitude", lon.toDoubleOrNull() ?: JSONObject.NULL)
                m.clearPlaceSearch()
                m.saveLand(body)
                close()
            }, enabled = (area.isBlank() || (value != null && value > 0)) && !tooSmall) { ButtonText(t("Save")) } // the location can be saved before the land size is known
        },
        dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    )
}

/** A new crop plot: its crop, area, when it was sown, and how it is watered and fed. */
@Composable
fun PlotDialog(m: AppModel, close: () -> Unit) {
    val land = m.landInfo
    LaunchedEffect(Unit) { m.loadLand(); m.loadCrops() }
    val crops = m.cropCatalog
    if (land == null || crops == null) {
        FormSheet(onDismissRequest = close, title = { Text("🌱 " + t("Add a plot")) }, text = { Text(t("Loading…")) }, confirmButton = {}, dismissButton = { TextButton(close) { ButtonText(t("Close")) } })
        return
    }
    if (landFull(land)) return LandFullSheet(m, close)
    val unit = land.optString("area_unit").ifEmpty { "acre" }
    val total = land.optDouble("total_area_m2", 0.0)
    val free = landLeft(land) ?: 0.0
    var name by rememberSaveable { mutableStateOf("") }
    var area by rememberSaveable { mutableStateOf("") }
    var pick by remember { mutableStateOf<CropPick?>(null) }
    var bare by rememberSaveable { mutableStateOf(false) } // nothing planted yet
    var status by rememberSaveable { mutableStateOf("growing") }
    var sown by rememberSaveable { mutableStateOf(LocalDate.now().toString()) }
    var watering by rememberSaveable { mutableStateOf("drip") }
    var method by rememberSaveable { mutableStateOf("organic") }
    var trees by rememberSaveable { mutableStateOf("") }
    var landForm by remember { mutableStateOf(false) }
    val value = area.replace(',', '.').toDoubleOrNull()
    val tooBig = total > 0 && value != null && value * unitM2(unit) > free * 1.0001
    FormSheet(
        onDismissRequest = close,
        title = { Text("🌱 " + t("Add a plot")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (total <= 0) {
                    Text(t("Tip: set your total land first, so plots are kept within it and the free area is shown."), fontSize = 12.sp, color = Muted)
                    GhostButton({ landForm = true }) { ButtonText("🗺️ " + t("Set your land")) }
                }
                Text(t("Crop"), fontWeight = FontWeight.Bold)
                if (!bare) CropPicker(m, pick) { pick = it }
                if (pick == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    PickChip(bare, { bare = !bare; status = if (bare) "fallow" else "growing" }, label = { ChipText("🟫 " + t("Nothing yet")) })
                }
                if (!bare && isTree(m, pick)) TreesField(trees) { trees = it }
                Text(t("More crops can share the field: add them on the plot's page afterwards."), fontSize = 12.sp, color = Muted)
                InputField(area, { area = it.filter { c -> c.isDigit() || c == '.' || c == ',' }.take(12) }, label = { Text(t("Area (%s)").format(t(unitNames[unit] ?: unit))) },
                    singleLine = true, isError = area.isNotEmpty() && (value == null || value <= 0 || tooBig), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (total > 0) Text((if (tooBig) "⚠️ " else "") + t("%s of your land is free").format(areaText(free, unit)), fontSize = 12.sp, color = if (tooBig) Bad else Muted)
                if (total > 0) PickChip(false, { area = plainNumber(kotlin.math.floor(free / unitM2(unit) * 10_000) / 10_000) }, label = { ChipText(t("Use all of it")) })
                InputField(name, { name = it.take(60) }, label = { Text(t("Plot name (optional)")) }, placeholder = { Text(t("e.g. North field, Kitchen garden")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (!bare) {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { plotStatuses.filter { it.first != "fallow" }.forEach { (k, l) -> PickChip(status == k, { status = k }, label = { ChipText(t(l)) }) } }
                    if (status == "growing") DateField(t("Sown or planted on"), sown, { sown = it })
                }
                Text(t("Watering"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { waterings.forEach { (k, l) -> PickChip(watering == k, { watering = k }, label = { ChipText(t(l)) }) } }
                Text(t("Fertilizer approach"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { methods.forEach { (k, l) -> PickChip(method == k, { method = k }, label = { ChipText(t(l)) }) } }
                Text(t("Drippers, sprinkler rate and notes can be added on the plot's page afterwards."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                val body = JSONObject().put("name", name.trim()).put("area_m2", (value ?: 0.0) * unitM2(unit))
                    .put("crop_id", "").put("crop_name", "")
                    .put("status", if (bare) "fallow" else status).put("planted_on", if (status == "growing" && !bare) sown else JSONObject.NULL)
                    .put("method", method).put("irrigation", watering).put("soil", "").put("notes", "")
                if (!bare) pick?.put(body)
                if (!bare && isTree(m, pick)) trees.toIntOrNull()?.let { body.put("trees", it) }
                m.addPlot(body)
                close()
            }, enabled = (bare || pick != null) && value != null && value > 0 && !tooBig) { ButtonText(t("Add plot")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    )
    if (landForm) LandDialog(m) { landForm = false }
}

/** A new stock item, such as a feed, with how much there is now; or changes to [item]. */
@Composable
fun StockDialog(m: AppModel, kind: String = "feed", item: JSONObject? = null, forSpecies: String = "", close: () -> Unit) {
    LaunchedEffect(Unit) { if (m.quick == null) m.loadQuick() }
    var name by rememberSaveable { mutableStateOf(item?.s("name") ?: "") }
    var type by rememberSaveable { mutableStateOf(item?.s("kind") ?: kind) }
    var unit by rememberSaveable { mutableStateOf(item?.s("unit") ?: "kg") }
    var each by rememberSaveable { mutableStateOf(item?.optDouble("kg_per_unit", 0.0)?.takeIf { it > 0 }?.let { plainNumber(it) } ?: "") }
    var species by rememberSaveable { mutableStateOf(item?.s("species_id") ?: forSpecies) }
    var qty by rememberSaveable { mutableStateOf("") }
    var warn by rememberSaveable { mutableStateOf((item?.optInt("low_days_threshold") ?: 7).toString()) }
    val amount = qty.replace(',', '.').toDoubleOrNull()
    val weight = each.replace(',', '.').toDoubleOrNull()
    val kinds = m.quick?.species.orEmpty().filter { it.optBoolean("enabled") || it.s("id") == species }
    FormSheet(
        onDismissRequest = close,
        title = { Text("🌾 " + t(if (item == null) "Add to stock" else "Change this item")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(name, { name = it.take(60) }, label = { Text(t("Name")) }, placeholder = { Text(t("e.g. Layer mash, Cattle feed, Fish pellets 2mm")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("feed" to "🌾 Feed", "medicine" to "💊 Medicine", "bedding" to "🛏️ Bedding", "other" to "📦 Other").forEach { (k, l) -> PickChip(type == k, { type = k }, label = { ChipText(t(l)) }) }
                }
                if (type == "feed") {
                    Text(t("Which animals eat it"), fontWeight = FontWeight.Bold)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        PickChip(species.isEmpty(), { species = "" }, label = { ChipText(t("all animals")) })
                        kinds.forEach { k -> PickChip(species == k.s("id"), { species = k.s("id") }, label = { ChipText("${speciesIcon(k.s("id"))} ${t(speciesName(k.s("id")))}") }) }
                    }
                    Text(t("The app counts these animals and takes their usual daily amount off the stock, even on days you log nothing."), fontSize = 12.sp, color = Muted)
                }
                Text(t("Unit"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("kg", "bag", "litre", "dose", "bale").forEach { u -> PickChip(unit == u, { unit = u }, label = { ChipText(t(u)) }) }
                }
                if (type == "feed" && unit != "kg") InputField(each, { each = it.take(8) }, label = { Text(t("Kg in one %s").format(t(unit))) }, singleLine = true, isError = each.isNotEmpty() && weight == null,
                    supportingText = { Text(t("Needed to work out how long it lasts.")) }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (item == null) InputField(qty, { qty = it.filter { c -> c.isDigit() || c == '.' || c == ',' }.take(10) }, label = { Text(t("How much you have now (%s, optional)").format(t(unit))) },
                    singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                InputField(warn, { warn = it.filter(Char::isDigit).take(3) }, label = { Text(t("Warn when fewer than this many days are left")) },
                    singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val b = JSONObject().put("name", name.trim()).put("kind", type).put("unit", unit).put("species_id", if (type == "feed") species else item?.s("species_id") ?: "")
                    .put("kg_per_unit", if (unit == "kg") 0.0 else weight ?: 0.0)
                    .put("low_days_threshold", warn.toIntOrNull()?.coerceAtLeast(1) ?: 7).put("expiry_date", item?.s("expiry_date")?.ifEmpty { null } ?: JSONObject.NULL)
                if (item == null) m.addStock(b, amount ?: 0.0) else m.editStock(item.getString("id"), b)
                close()
            }, enabled = name.isNotBlank() && (each.isEmpty() || weight != null)) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    )
}

/** A new place: a shed, pen, pond, tank, cage, incubator, field or store room. */
@Composable
fun PlaceDialog(m: AppModel, kind: String = "shed", species: String? = null, close: () -> Unit) {
    var type by rememberSaveable { mutableStateOf(kind) }
    var name by rememberSaveable { mutableStateOf("") }
    var capacity by rememberSaveable { mutableStateOf("") }
    FormSheet(
        onDismissRequest = close,
        title = { Text("📍 " + t("Add a place")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    placeKinds.filter { livesIn(species, it.first) }.forEach { (k, l) -> PickChip(type == k, { type = k }, label = { ChipText(t(l)) }) }
                }
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, placeholder = { Text(t("e.g. Cow shed, Nursery pond")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                InputField(capacity, { capacity = it.filter(Char::isDigit).take(7) }, label = { Text(t("Capacity (optional)")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                Text(t("It gets a code such as SHD-01 or PND-02 that you can paint on the door or a post."), fontSize = 12.sp, color = Muted)
            }
        },
        confirmButton = {
            PopButton({
                m.addPlace(JSONObject().put("kind", type).put("name", name.trim()).put("notes", "").put("capacity", capacity.toIntOrNull() ?: JSONObject.NULL))
                close()
            }) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    )
}

/** For a worker, in place of a setup button: who can add it. */
@Composable
fun AskManager(what: String) = Text(t("Ask the farm's owner or a manager to add %s.").format(t(what)), fontSize = 12.sp, color = Muted)

/** The phone's current position, once, or its last known one; null when location is off. Needs location permission. */
@android.annotation.SuppressLint("MissingPermission")
fun phoneLocation(ctx: android.content.Context, done: (Pair<Double, Double>?) -> Unit) {
    val lm = ctx.getSystemService(android.content.Context.LOCATION_SERVICE) as android.location.LocationManager
    val providers = listOf(android.location.LocationManager.GPS_PROVIDER, android.location.LocationManager.NETWORK_PROVIDER).filter { runCatching { lm.isProviderEnabled(it) }.getOrDefault(false) }
    val last = { providers.mapNotNull { runCatching { lm.getLastKnownLocation(it) }.getOrNull() }.maxByOrNull { it.time }?.let { it.latitude to it.longitude } }
    if (providers.isEmpty()) { done(null); return }
    if (android.os.Build.VERSION.SDK_INT >= 30) {
        val main = ContextCompat.getMainExecutor(ctx)
        var answered = false
        val signal = android.os.CancellationSignal()
        lm.getCurrentLocation(providers.first(), signal, main) { loc -> if (!answered) { answered = true; done(loc?.let { it.latitude to it.longitude } ?: last()) } }
        android.os.Handler(android.os.Looper.getMainLooper()).postDelayed({ if (!answered) { answered = true; signal.cancel(); done(last()) } }, 20_000)
    } else done(last())
}


/** A search box with its suggestions in a card attached right under it, as in map apps. */
@Composable
fun PlaceSearchBox(
    text: String, onText: (String) -> Unit, searching: Boolean, suggestions: JSONArray?, hits: JSONArray?, error: String?,
    onSuggestion: (JSONObject) -> Unit, onHit: (JSONObject) -> Unit, onSearch: () -> Unit, onClear: () -> Unit,
) {
    val rows = mutableListOf<Triple<String, AnnotatedString, String>>() // icon, title, detail
    val kms = mutableListOf<Double>()
    val picks = mutableListOf<() -> Unit>()
    suggestions?.let { for (i in 0 until it.length()) { val sg = it.getJSONObject(i)
        rows += Triple(if (sg.optString("kind") == "pin") "📮" else "📍", highlight(sg.optString("main"), text), sg.optString("secondary")); kms += sg.optDouble("km", 0.0); picks += { onSuggestion(sg) } } }
    hits?.let { for (i in 0 until it.length()) { val p = it.getJSONObject(i)
        val pin = p.optString("source") == "pin"
        val detail = if (pin) t("Tap to use this exact point") else p.optString("address").ifEmpty { listOf(p.optString("district"), p.optString("state")).filter { s -> s.isNotEmpty() }.joinToString(", ") }
        rows += Triple(if (pin) "📌" else "📍", highlight(p.optString("name"), text), detail); kms += 0.0; picks += { onHit(p) } } }
    val open = rows.isNotEmpty() || (hits != null && hits.length() == 0) || error != null
    val corner = 16.dp
    val reveal = remember { BringIntoViewRequester() }
    LaunchedEffect(rows.size, open) { if (open) { delay(150); reveal.bringIntoView() } } // keep the list above the keyboard
    Column(Modifier.fillMaxWidth().bringIntoViewRequester(reveal)) {
        OutlinedTextField(
            text, onText, singleLine = true, modifier = Modifier.fillMaxWidth(),
            placeholder = { Text(t("Search village, PIN code or paste a Maps link"), fontSize = 14.sp) },
            leadingIcon = { Icon(Icons.Rounded.Search, null, tint = Muted) },
            trailingIcon = {
                when {
                    searching -> CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                    text.isNotEmpty() -> IconButton(onClear) { Icon(Icons.Rounded.Close, t("Clear"), tint = Muted) }
                }
            },
            shape = if (open) RoundedCornerShape(topStart = corner, topEnd = corner) else RoundedCornerShape(corner),
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { onSearch() }),
        )
        if (open) {
            Surface(
                shape = RoundedCornerShape(bottomStart = corner, bottomEnd = corner), color = Palette.CardHigh, contentColor = Palette.Text, modifier = Modifier.fillMaxWidth(),
            ) {
                Column {
                    if (suggestions != null && suggestions.length() > 0 && suggestions.getJSONObject(0).optString("kind") == "pin")
                        Text(t("Villages under this PIN code"), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(start = 16.dp, top = 10.dp, end = 16.dp))
                    if (error != null) Text(error, fontSize = 13.sp, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(16.dp))
                    else if (rows.isEmpty()) Text(t("No place found with that name. Try a nearby town, or paste a Google Maps link to the farm."), fontSize = 13.sp, modifier = Modifier.padding(16.dp))
                    rows.forEachIndexed { i, (icon, title, detail) ->
                        if (i > 0) HorizontalDivider(Modifier.padding(start = 56.dp), color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                        Row(Modifier.fillMaxWidth().clickable { picks[i]() }.padding(horizontal = 16.dp, vertical = 11.dp), verticalAlignment = Alignment.CenterVertically) {
                            Surface(shape = CircleShape, color = MaterialTheme.colorScheme.primaryContainer, modifier = Modifier.size(30.dp)) {
                                Box(contentAlignment = Alignment.Center) { Text(icon, fontSize = 15.sp) }
                            }
                            Spacer(Modifier.width(12.dp))
                            Column(Modifier.weight(1f)) {
                                Text(title, fontSize = 15.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                if (detail.isNotEmpty()) Text(detail, fontSize = 12.sp, color = Muted, maxLines = 2, overflow = TextOverflow.Ellipsis)
                            }
                            if (kms[i] >= 1) {
                                Spacer(Modifier.width(8.dp))
                                Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceVariant) {
                                    Text("%.0f km".format(kms[i]), fontSize = 11.sp, modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** The name with the typed part in bold, as search apps show it. */
private fun highlight(name: String, typed: String): AnnotatedString = buildAnnotatedString {
    val q = typed.trim()
    val at = if (q.isEmpty()) -1 else name.indexOf(q, ignoreCase = true)
    if (at < 0) { withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(name) }; return@buildAnnotatedString }
    append(name.substring(0, at))
    withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(name.substring(at, at + q.length)) }
    append(name.substring(at + q.length))
}
