package app.farmmanager

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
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

fun unitM2(unit: String) = areaUnits.toMap()[unit] ?: 1.0

/** "5 acres", "1 acre", "2.5 ha". */
fun areaText(m2: Double, unit: String): String {
    val v = m2 / unitM2(unit)
    val name = if (v == 1.0 && unit == "acre") "acre" else if (v == 1.0 && unit == "cent") "cent" else unitNames[unit] ?: unit
    return fmtQty(v) + " " + t(name)
}

/** Only owners and managers may add land, plots, stock and places; workers are told whom to ask. */
fun canSetUp(m: AppModel) = m.farm?.role != "worker"

/** The farm's land: how much there is, its unit, soil and water, and the district for local alerts. */
@Composable
fun LandDialog(m: AppModel, close: () -> Unit) {
    val land = m.landInfo
    LaunchedEffect(Unit) { if (land == null) m.loadLand() }
    if (land == null) {
        AlertDialog(onDismissRequest = close, title = { Text("🗺️ " + t("Your land")) }, text = { Text(t("Loading…")) }, confirmButton = {}, dismissButton = { TextButton(close) { Text(t("Close")) } })
        return
    }
    var unit by rememberSaveable { mutableStateOf(land.optString("area_unit").ifEmpty { "acre" }) }
    val total = land.optDouble("total_area_m2", 0.0)
    var area by rememberSaveable { mutableStateOf(if (total > 0) fmtQty(total / unitM2(unit)).replace(",", "") else "") }
    var soil by rememberSaveable { mutableStateOf(land.optString("soil")) }
    var water by rememberSaveable { mutableStateOf(land.optString("water_source")) }
    var district by rememberSaveable { mutableStateOf(land.optString("district")) }
    var lat by rememberSaveable { mutableStateOf(if (land.isNull("latitude")) "" else "%.5f".format(java.util.Locale.ROOT, land.optDouble("latitude"))) }
    var lon by rememberSaveable { mutableStateOf(if (land.isNull("longitude")) "" else "%.5f".format(java.util.Locale.ROOT, land.optDouble("longitude"))) }
    var placeQ by rememberSaveable { mutableStateOf("") }
    var placeNote by rememberSaveable { mutableStateOf("") }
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
    AlertDialog(
        onDismissRequest = close,
        title = { Text("🗺️ " + t("Your land")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(area, { area = it.filter { c -> c.isDigit() || c == '.' || c == ',' }.take(12) }, label = { Text(t("Total land you plan to farm")) },
                    singleLine = true, isError = area.isNotEmpty() && (value == null || tooSmall), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (tooSmall) Text(t("Your plots already cover %s. Make the land at least that big, or shrink the plots first.").format(areaText(used, unit)), fontSize = 12.sp, color = Color(0xFFC62828))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    areaUnits.forEach { (k, _) -> FilterChip(unit == k, {
                        // Keep the same land when only the unit changes.
                        value?.let { v -> area = fmtQty(v * unitM2(unit) / unitM2(k)).replace(",", "") }
                        unit = k
                    }, label = { Text(t(unitNames[k] ?: k)) }) }
                }
                Text(t("Areas are shown in this unit everywhere."), fontSize = 12.sp, color = Color.Gray)
                Text(t("Main soil type"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    soilNames.forEach { (k, l) -> FilterChip(soil == k, { soil = k }, label = { Text(t(l)) }) }
                }
                OutlinedTextField(water, { water = it.take(60) }, label = { Text(t("Water source (optional)")) }, placeholder = { Text(t("Borewell, canal, pond, rain…")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(district, { district = it.take(80) }, label = { Text(t("District (or county)")) }, placeholder = { Text("Coimbatore") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text(t("The district is used to look for animal disease outbreaks and free camps near you."), fontSize = 12.sp, color = Color.Gray)
                Text("📍 " + t("Where is the farm?"), fontWeight = FontWeight.Bold)
                Text(t("The exact spot is used for the weather, the watering plan and feed shops near you."), fontSize = 12.sp, color = Color.Gray)
                OutlinedTextField(placeQ, { placeQ = it.take(400) }, label = { Text(t("Village, address, Maps link or 10.87, 79.09")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    OutlinedButton({ placeNote = ""; m.findPlace(placeQ) }, enabled = placeQ.trim().length >= 2) { Text("🔎 " + t("Find")) }
                    OutlinedButton({
                        val ok = listOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION).any { ContextCompat.checkSelfPermission(ctx, it) == PackageManager.PERMISSION_GRANTED }
                        if (ok) fromPhone() else askLocation.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
                    }) { Text("📍 " + t("Use my phone's location")) }
                }
                Text(t("For the exact spot: in Google Maps, press and hold on your farm to drop a pin, tap Share, copy the link and paste it here. Or stand on the farm and use the phone's location."), fontSize = 12.sp, color = Color.Gray)
                m.placeHits?.let { hits ->
                    if (hits.length() == 0) Text(t("No place found with that name. Try a nearby town, or paste a Google Maps link to the farm."), fontSize = 12.sp)
                    for (i in 0 until hits.length()) {
                        val p = hits.getJSONObject(i)
                        val label = p.optString("address").ifEmpty { listOf(p.optString("name"), p.optString("district"), p.optString("state")).filter { it.isNotEmpty() }.joinToString(", ") }
                        TextButton({
                            lat = "%.5f".format(java.util.Locale.ROOT, p.optDouble("latitude")); lon = "%.5f".format(java.util.Locale.ROOT, p.optDouble("longitude"))
                            if (p.optString("source") != "pin" && p.optString("district").isNotEmpty()) district = p.optString("district")
                            placeNote = "✅ " + (if (p.optString("source") == "pin") t("Exact point filled in.") else label)
                            m.placeHits = null
                        }) { Text("📍 " + label, fontSize = 13.sp) }
                    }
                }
                if (placeNote.isNotEmpty()) Text(placeNote, fontSize = 13.sp)
                Text(if (lat.isNotEmpty() && lon.isNotEmpty()) t("Exact point: %s").format("$lat, $lon") else t("Exact point: not set yet"), fontSize = 12.sp, color = Color.Gray)
            }
        },
        confirmButton = {
            Button({
                val body = JSONObject().put("total_area_m2", (value ?: 0.0) * unitM2(unit)).put("area_unit", unit).put("soil", soil)
                    .put("water_source", water.trim()).put("district", district.trim())
                    .put("latitude", lat.toDoubleOrNull() ?: JSONObject.NULL).put("longitude", lon.toDoubleOrNull() ?: JSONObject.NULL)
                m.placeHits = null
                m.saveLand(body)
                close()
            }, enabled = (area.isBlank() || (value != null && value > 0)) && !tooSmall) { Text(t("Save")) } // the location can be saved before the land size is known
        },
        dismissButton = { TextButton(close) { Text(t("Close")) } },
    )
}

/** A new crop plot: its crop, area, when it was sown, and how it is watered and fed. */
@Composable
fun PlotDialog(m: AppModel, close: () -> Unit) {
    val land = m.landInfo
    LaunchedEffect(Unit) { m.loadLand(); m.loadCrops() }
    val crops = m.cropCatalog
    if (land == null || crops == null) {
        AlertDialog(onDismissRequest = close, title = { Text("🌱 " + t("Add a plot")) }, text = { Text(t("Loading…")) }, confirmButton = {}, dismissButton = { TextButton(close) { Text(t("Close")) } })
        return
    }
    val unit = land.optString("area_unit").ifEmpty { "acre" }
    val total = land.optDouble("total_area_m2", 0.0)
    val free = (total - land.optDouble("used_area_m2", 0.0)).coerceAtLeast(0.0)
    var name by rememberSaveable { mutableStateOf("") }
    var area by rememberSaveable { mutableStateOf("") }
    var crop by rememberSaveable { mutableStateOf("") }
    var custom by rememberSaveable { mutableStateOf("") }
    var search by rememberSaveable { mutableStateOf("") }
    var status by rememberSaveable { mutableStateOf("growing") }
    var sown by rememberSaveable { mutableStateOf(LocalDate.now().toString()) }
    var watering by rememberSaveable { mutableStateOf("drip") }
    var method by rememberSaveable { mutableStateOf("organic") }
    var landForm by remember { mutableStateOf(false) }
    val value = area.replace(',', '.').toDoubleOrNull()
    val tooBig = total > 0 && value != null && value * unitM2(unit) > free * 1.0001
    val sownOk = status != "growing" || runCatching { LocalDate.parse(sown) }.isSuccess
    val cropOk = crop.isNotEmpty() && (crop != "custom" || custom.isNotBlank())
    val shown = crops.filter { search.isBlank() || it.s("name").contains(search.trim(), ignoreCase = true) }
    AlertDialog(
        onDismissRequest = close,
        title = { Text("🌱 " + t("Add a plot")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (total <= 0) {
                    Text(t("Tip: set your total land first, so plots are kept within it and the free area is shown."), fontSize = 12.sp, color = Color.Gray)
                    OutlinedButton({ landForm = true }) { Text("🗺️ " + t("Set your land")) }
                }
                Text(t("Crop"), fontWeight = FontWeight.Bold)
                OutlinedTextField(search, { search = it.take(30) }, label = { Text(t("Find a crop")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    shown.take(if (search.isBlank()) 18 else 40).forEach { c -> FilterChip(crop == c.s("id"), { crop = c.s("id") }, label = { Text("${c.s("icon")} ${t(c.s("name"))}") }) }
                    FilterChip(crop == "custom", { crop = "custom" }, label = { Text("🌱 " + t("Other crop")) })
                    FilterChip(crop == "fallow", { crop = "fallow"; status = "fallow" }, label = { Text("🟫 " + t("Nothing yet")) })
                }
                if (search.isBlank() && crops.size > 18) Text(t("Type to find more crops (%d in all).").format(crops.size), fontSize = 12.sp, color = Color.Gray)
                if (crop == "custom") OutlinedTextField(custom, { custom = it.take(40) }, label = { Text(t("Crop name")) }, placeholder = { Text(t("e.g. Taro, Drumstick, Marigold")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(area, { area = it.filter { c -> c.isDigit() || c == '.' || c == ',' }.take(12) }, label = { Text(t("Area (%s)").format(t(unitNames[unit] ?: unit))) },
                    singleLine = true, isError = area.isNotEmpty() && (value == null || value <= 0 || tooBig), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                if (total > 0) Text((if (tooBig) "⚠️ " else "") + t("%s of your land is free").format(areaText(free, unit)), fontSize = 12.sp, color = if (tooBig) Color(0xFFC62828) else Color.Gray)
                OutlinedTextField(name, { name = it.take(60) }, label = { Text(t("Plot name (optional)")) }, placeholder = { Text(t("e.g. North field, Kitchen garden")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (crop != "fallow") {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { plotStatuses.filter { it.first != "fallow" }.forEach { (k, l) -> FilterChip(status == k, { status = k }, label = { Text(t(l)) }) } }
                    if (status == "growing") OutlinedTextField(sown, { sown = it.take(10) }, label = { Text(t("Sown or planted on")) }, placeholder = { Text("YYYY-MM-DD") }, singleLine = true, isError = !sownOk, modifier = Modifier.fillMaxWidth())
                }
                Text(t("Watering"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { waterings.forEach { (k, l) -> FilterChip(watering == k, { watering = k }, label = { Text(t(l)) }) } }
                Text(t("Fertilizer approach"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { methods.forEach { (k, l) -> FilterChip(method == k, { method = k }, label = { Text(t(l)) }) } }
                Text(t("Drippers, sprinkler rate and notes can be added on the plot's page afterwards."), fontSize = 12.sp, color = Color.Gray)
            }
        },
        confirmButton = {
            Button({
                val body = JSONObject().put("name", name.trim()).put("area_m2", (value ?: 0.0) * unitM2(unit))
                    .put("crop_id", if (crop == "fallow") "" else crop).put("crop_name", if (crop == "custom") custom.trim() else "")
                    .put("status", if (crop == "fallow") "fallow" else status).put("planted_on", if (status == "growing" && crop != "fallow") sown else JSONObject.NULL)
                    .put("method", method).put("irrigation", watering).put("soil", "").put("notes", "")
                m.addPlot(body)
                close()
            }, enabled = cropOk && value != null && value > 0 && !tooBig && sownOk) { Text(t("Add plot")) }
        },
        dismissButton = { TextButton(close) { Text(t("Close")) } },
    )
    if (landForm) LandDialog(m) { landForm = false }
}

/** A new stock item, such as a feed, with how much there is now. */
@Composable
fun StockDialog(m: AppModel, kind: String = "feed", close: () -> Unit) {
    var name by rememberSaveable { mutableStateOf("") }
    var type by rememberSaveable { mutableStateOf(kind) }
    var unit by rememberSaveable { mutableStateOf("kg") }
    var qty by rememberSaveable { mutableStateOf("") }
    var warn by rememberSaveable { mutableStateOf("7") }
    val amount = qty.replace(',', '.').toDoubleOrNull()
    AlertDialog(
        onDismissRequest = close,
        title = { Text("🌾 " + t("Add to stock")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(name, { name = it.take(60) }, label = { Text(t("Name")) }, placeholder = { Text(t("e.g. Layer mash, Cattle feed, Fish pellets 2mm")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("feed" to "🌾 Feed", "medicine" to "💊 Medicine", "bedding" to "🛏️ Bedding", "other" to "📦 Other").forEach { (k, l) -> FilterChip(type == k, { type = k }, label = { Text(t(l)) }) }
                }
                Text(t("Unit"), fontWeight = FontWeight.Bold)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("kg", "bag", "litre", "dose", "bale").forEach { u -> FilterChip(unit == u, { unit = u }, label = { Text(t(u)) }) }
                }
                OutlinedTextField(qty, { qty = it.filter { c -> c.isDigit() || c == '.' || c == ',' }.take(10) }, label = { Text(t("How much you have now (%s, optional)").format(t(unit))) },
                    singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                OutlinedTextField(warn, { warn = it.filter(Char::isDigit).take(3) }, label = { Text(t("Warn when fewer than this many days are left")) },
                    singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            Button({
                m.addStock(JSONObject().put("name", name.trim()).put("kind", type).put("unit", unit).put("species_id", "")
                    .put("low_days_threshold", warn.toIntOrNull()?.coerceAtLeast(1) ?: 7).put("expiry_date", JSONObject.NULL), amount ?: 0.0)
                close()
            }, enabled = name.isNotBlank()) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Close")) } },
    )
}

/** A new place: a shed, pen, pond, tank, cage, incubator, field or store room. */
@Composable
fun PlaceDialog(m: AppModel, kind: String = "shed", close: () -> Unit) {
    var type by rememberSaveable { mutableStateOf(kind) }
    var name by rememberSaveable { mutableStateOf("") }
    var capacity by rememberSaveable { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = close,
        title = { Text("📍 " + t("Add a place")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    placeKinds.forEach { (k, l) -> FilterChip(type == k, { type = k }, label = { Text(t(l)) }) }
                }
                OutlinedTextField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, placeholder = { Text(t("e.g. Cow shed, Nursery pond")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(capacity, { capacity = it.filter(Char::isDigit).take(7) }, label = { Text(t("Capacity (optional)")) }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
                Text(t("It gets a code such as SHD-01 or PND-02 that you can paint on the door or a post."), fontSize = 12.sp, color = Color.Gray)
            }
        },
        confirmButton = {
            Button({
                m.addPlace(JSONObject().put("kind", type).put("name", name.trim()).put("notes", "").put("capacity", capacity.toIntOrNull() ?: JSONObject.NULL))
                close()
            }) { Text(t("Save")) }
        },
        dismissButton = { TextButton(close) { Text(t("Close")) } },
    )
}

/** For a worker, in place of a setup button: who can add it. */
@Composable
fun AskManager(what: String) = Text(t("Ask the farm's owner or a manager to add %s.").format(t(what)), fontSize = 12.sp, color = Color.Gray)

/** Buttons under an empty crop list: set the land, add a plot. */
@Composable
fun CropSetupButtons(m: AppModel) {
    var landForm by remember { mutableStateOf(false) }
    var plotForm by remember { mutableStateOf(false) }
    if (!canSetUp(m)) return AskManager("land and plots")
    Spacer(Modifier.height(6.dp))
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedButton({ landForm = true }) { Text("🗺️ " + t("Your land")) }
        Button({ plotForm = true }) { Text("＋ " + t("Add a plot")) }
    }
    if (landForm) LandDialog(m) { landForm = false }
    if (plotForm) PlotDialog(m) { plotForm = false }
}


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
