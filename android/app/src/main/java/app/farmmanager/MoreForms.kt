package app.farmmanager

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import kotlinx.coroutines.launch
import org.json.JSONObject

// The entries the + offers beside births, sales and feed: what happens to an animal or flock day to day, medicine,
// pond water, money in and out, and house plants by name.

// ---------------------------------------------------------------- one form for most things that happen

internal enum class In { Count, Number, Words, Choice, Place, Price }

/** One question of an entry form. [must] ones have to be answered. */
internal data class Ask(val key: String, val label: String, val kind: In, val must: Boolean = false, val options: List<Pair<String, String>> = emptyList(), val start: String = "")

/** The entry's type in the farm's records. Fish are weighed by a sample of them. */
internal fun eventType(q: Quick, fish: Boolean = false): String = when (q) {
    Quick.Weigh -> if (fish) "sample" else "weigh"
    Quick.Heat -> "heat"; Quick.PregCheck -> "preg_check"; Quick.LostPregnancy -> "abortion"; Quick.DryOff -> "dry_off"
    Quick.Condition -> "status"; Quick.Move -> "move"; Quick.Slaughter -> "slaughter"; Quick.GivenAway -> "given_away"
    Quick.Candling -> "candling"; Quick.Hatch -> "hatch"; Quick.AddMore -> "stock"; Quick.Stage -> "stage"; Quick.Split -> "split"
    Quick.KeepBreeder -> "promote"; Quick.Cull -> "cull"
    Quick.Labour -> "labour"; Quick.Cleaning -> "cleaning"; Quick.Illness -> "illness"; Quick.VetVisit -> "vet_visit"
    else -> ""
}

/** Who the entry can be about: one animal, a flock or batch, or either. */
internal fun aboutAnimals(q: Quick) = q !in setOf(Quick.Candling, Quick.Hatch, Quick.AddMore, Quick.Stage, Quick.Split, Quick.KeepBreeder, Quick.Cull)
internal fun aboutGroups(q: Quick) = q !in setOf(Quick.Heat, Quick.PregCheck, Quick.LostPregnancy, Quick.DryOff, Quick.Condition, Quick.Slaughter, Quick.GivenAway)

internal fun asks(q: Quick, group: Boolean, fish: Boolean, stages: List<String> = emptyList()): List<Ask> = when (q) {
    Quick.Weigh -> when {
        !group -> listOf(Ask("weight_kg", "Weight (kg)", In.Number, true))
        fish -> listOf(Ask("sample_count", "Fish weighed", In.Count, true), Ask("sample_weight_g", "Their total weight (g)", In.Number, true))
        else -> listOf(Ask("avg_weight_g", "Average weight of one (g)", In.Number, true))
    }
    Quick.PregCheck -> listOf(Ask("result", "Result", In.Choice, true, listOf("positive" to "✅ Pregnant", "negative" to "❌ Not pregnant")))
    Quick.Condition -> listOf(Ask("status", "How is it now?", In.Choice, true, listOf("active" to "💚 Healthy", "sick" to "🤒 Sick", "quarantine" to "🚧 Kept apart")))
    Quick.Move -> listOf(Ask("location_id", "New place", In.Place, true))
    Quick.Slaughter -> listOf(Ask("weight_kg", "Meat weight (kg, optional)", In.Number), Ask("price_minor", "Price received", In.Price))
    Quick.Candling -> listOf(Ask("eggs_set", "Eggs checked", In.Count, true), Ask("fertile", "Fertile eggs", In.Count, true))
    Quick.Hatch -> listOf(Ask("count", "How many hatched", In.Count, true))
    Quick.AddMore -> listOf(Ask("count", "How many added", In.Count, true))
    Quick.Stage -> listOf(Ask("stage", "New stage", In.Choice, true, stages.ifEmpty { listOf("growing", "laying", "market") }.map { it to it.replace('_', ' ') }))
    Quick.Split -> listOf(Ask("count", "How many move to the new batch", In.Count, true), Ask("location_id", "New place", In.Place))
    Quick.KeepBreeder -> listOf(Ask("sex", "Sex", In.Choice, true, listOf("female" to "Female", "male" to "Male", "unknown" to "Not sure")), Ask("nickname", "Name (optional)", In.Words))
    Quick.Cull -> listOf(Ask("count", "How many", In.Count, true), Ask("cause", "Reason", In.Words))
    Quick.Labour -> listOf(Ask("work", "Which work", In.Choice, true, listOf("Feeding", "Cleaning", "Milking", "Grazing", "Collecting eggs", "Carrying", "Other").filter { if (group) it !in setOf("Milking", "Grazing") else it != "Collecting eggs" }.map { it to it }),
        Ask("people", "How many people", In.Count), Ask("cost_minor", "Paid (optional)", In.Price))
    Quick.Cleaning -> listOf(Ask("work", "What was cleaned", In.Choice, true, listOf("Shed or pen", "Bedding changed", "Feed and water pots", "Disinfected", "Other").map { it to it }))
    Quick.Illness -> listOfNotNull(Ask("illness", "Disease, or what you see", In.Words, true), if (group) Ask("sick", "How many are sick", In.Count) else null)
    Quick.VetVisit -> listOf(Ask("reason", "Reason", In.Words), Ask("cost_minor", "Paid (optional)", In.Price))
    else -> emptyList()
} + (if (q in setOf(Quick.Move, Quick.KeepBreeder, Quick.Split, Quick.Stage, Quick.Candling, Quick.Cull)) emptyList() else listOf(Ask("notes", "Notes (optional)", In.Words)))

/** The entry's data from what was typed, or null while an answer is missing or isn't a number. */
internal fun eventData(asks: List<Ask>, said: Map<String, String>, currency: String): JSONObject? {
    val d = JSONObject()
    for (a in asks) {
        val v = said[a.key]?.trim().orEmpty()
        if (v.isEmpty()) { if (a.must) return null else continue }
        when (a.kind) {
            In.Count -> d.put(a.key, v.toIntOrNull()?.takeIf { it > 0 || a.key in setOf("fertile", "count") && it == 0 } ?: return null)
            In.Number -> d.put(a.key, v.replace(',', '.').toDoubleOrNull()?.takeIf { it > 0 } ?: return null)
            In.Price -> (toMinor(v, currency)?.takeIf { it >= 0 } ?: return null).let { if (it > 0) d.put(a.key, it) }
            else -> d.put(a.key, v)
        }
    }
    if (d.has("eggs_set") && d.optInt("fertile") > d.optInt("eggs_set")) return null
    return d
}

/** Chooses the animal or group an entry is about; from its own page it is already known. */
@Composable
internal fun WhichOne(animals: List<JSONObject>, batches: List<JSONObject>, group: Boolean, sel: String?, c: QuickContext, pick: (Boolean, String?) -> Unit) {
    if (c.subjectId != null) return Text(c.label, fontWeight = FontWeight.Bold)
    if (animals.isNotEmpty() && batches.isNotEmpty()) ChipRow {
        PickChip(!group, { pick(false, animals.singleOrNull()?.s("id")) }, label = { ChipText(t("An animal")) })
        PickChip(group, { pick(true, batches.singleOrNull()?.s("id")) }, label = { ChipText(t("A flock or batch")) })
    }
    val list = if (group) batches.map { it.s("id") to batchLabel(it) } else animals.map { it.s("id") to animalLabel(it) }
    if (list.isEmpty()) Text(t("No animals here yet."), color = Muted) else Picker(list, sel) { pick(group, it) }
}

@Composable
internal fun EventForm(m: AppModel, q: Quick, data: QuickData, animals: List<JSONObject>, batches: List<JSONObject>, c: QuickContext, close: () -> Unit) {
    val female = q in setOf(Quick.Heat, Quick.PregCheck, Quick.LostPregnancy, Quick.DryOff)
    val ones = if (!aboutAnimals(q)) emptyList() else animals.filter { !female || (it.s("sex") == "female" && it.s("species_id") in mammals && (q != Quick.Heat || it.s("species_id") != "rabbit")) }
    val groups = if (!aboutGroups(q)) emptyList() else batches.filter { (q != Quick.Hatch && q != Quick.Candling) || it.s("stage") == "incubating" }
    var group by remember { mutableStateOf(c.subjectType == "batch" || (c.subjectType == null && ones.isEmpty())) }
    var sel by remember { mutableStateOf(c.subjectId ?: (if (group) groups else ones).singleOrNull()?.s("id")) }
    val about = (if (group) batches else animals).firstOrNull { it.s("id") == sel }
    val kind = data.species.firstOrNull { it.s("id") == (about?.s("species_id") ?: c.species) }
    val fish = group && kind?.s("category")?.startsWith("fish") == true
    val asks = asks(q, group, fish, kind?.optJSONArray("stages").list { getString(it) }).filter { it.kind != In.Price || canSetUp(m) }
    val said = remember { mutableStateMapOf<String, String>() }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var addPlace by remember { mutableStateOf(false) }
    val currency = m.farm?.currency ?: "INR"
    val entry = eventData(asks, said, currency)
    val sp = kind?.s("id") ?: c.species
    if (addPlace) return PlaceDialog(m, if (isFish(sp)) "pond" else "shed", sp, closing(m) { addPlace = false })
    FormSheet(
        onDismissRequest = close,
        title = { Text("${q.icon} " + t(q.label)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (c.subjectId == null && ones.isEmpty() && groups.isEmpty()) Text(t(when {
                    female -> "No females here yet. Add the mother first with ➕ New animal."
                    q == Quick.Hatch || q == Quick.Candling -> "No eggs are set to hatch now. Add them with 🐣 New flock or batch."
                    else -> "No animals here yet."
                }), color = Muted)
                else {
                    WhichOne(ones, groups, group, sel, c) { g, id -> if (g != group) said.clear(); group = g; sel = id }
                    asks.forEach { a ->
                        val v = said[a.key] ?: ""
                        when (a.kind) {
                            In.Choice -> {
                                Text(t(a.label), fontSize = 13.sp, color = Muted)
                                ChipRow { a.options.forEach { (k, l) -> PickChip(v == k, { said[a.key] = k }, label = { ChipText(t(l)) }) } }
                            }
                            In.Place -> {
                                Text(t(a.label), fontSize = 13.sp, color = Muted)
                                Picker(data.locations.filter { livesIn(sp, it.s("kind")) }.map { it.s("id") to placeLabel(it) }, v) { said[a.key] = it }
                                if (canSetUp(m)) TextButton({ addPlace = true }) { ButtonText("＋ " + t("Add a place")) }
                            }
                            else -> InputField(v, { said[a.key] = if (a.kind == In.Count) it.filter(Char::isDigit).take(6) else it.take(if (a.kind == In.Words) 300 else 12) },
                                label = { Text(t(a.label) + if (a.kind == In.Price) " ($currency)" else "") }, singleLine = a.kind != In.Words,
                                keyboardOptions = KeyboardOptions(keyboardType = when (a.kind) { In.Count -> KeyboardType.Number; In.Words -> KeyboardType.Text; else -> KeyboardType.Decimal }), modifier = Modifier.fillMaxWidth(), picks = when { a.kind == In.Price -> "price"; a.key == "illness" -> "illness:" + if (fish) "fish" else sp; else -> keptKeys[a.key] ?: "" })
                        }
                    }
                    DateField(t("Day"), date, { date = it })
                    hintFor(q, fish)?.let { Text(t(it), fontSize = 12.sp, color = Muted) }
                }
            }
        },
        confirmButton = {
            PopButton({
                m.recordEvent(eventType(q, fish), if (group) "batch" else "animal", sel!!, entry!!, "${q.icon} " + t("Saved for %s").format(about?.let(::callName) ?: c.label), date)
                close()
            }, enabled = sel != null && entry != null) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

private fun hintFor(q: Quick, fish: Boolean): String? = when (q) {
    Quick.Weigh -> if (fish) "The app works out the average weight and the total weight in the pond." else null
    Quick.PregCheck -> "If she is pregnant, the birth date is worked out from her last mating."
    Quick.KeepBreeder -> "Takes one out of the batch and gives it its own ID, so you can track its breeding."
    Quick.Split -> "The ones that move become a new batch with its own ID."
    Quick.Slaughter, Quick.GivenAway -> "The animal moves to Past animals, with its history kept."
    else -> null
}

/** The farmer's own name first, then the code. */
internal fun placeLabel(l: JSONObject) = listOf(l.s("name").takeIf { it != l.s("code") }.orEmpty(), l.s("code")).filter { it.isNotEmpty() }.joinToString(" · ")

// ---------------------------------------------------------------- medicine

/** Medicine or deworming given: from the farm's list, or a new one with how long milk, meat and eggs must wait. */
@Composable
internal fun TreatmentForm(m: AppModel, animals: List<JSONObject>, batches: List<JSONObject>, c: QuickContext, close: () -> Unit) {
    var group by remember { mutableStateOf(c.subjectType == "batch" || (c.subjectType == null && animals.isEmpty())) }
    var sel by remember { mutableStateOf(c.subjectId ?: (if (group) batches else animals).singleOrNull()?.s("id")) }
    var worms by remember { mutableStateOf(false) }
    var known by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var product by remember { mutableStateOf<String?>(null) }
    var name by remember { mutableStateOf("") }
    val wait = remember { mutableStateMapOf<String, String>() }
    var dose by remember { mutableStateOf("") }
    var next by remember { mutableStateOf("") }
    var notes by remember { mutableStateOf("") }
    var cost by remember { mutableStateOf("") }
    val currency = m.farm?.currency ?: "INR"
    val minor = if (cost.isBlank()) 0L else toMinor(cost, currency)?.takeIf { it >= 0 }
    var date by remember { mutableStateOf(farmToday().toString()) }
    LaunchedEffect(Unit) { known = m.ask { a, f -> JSONObject().put("list", a.getArray("$f/health-products")) }.optJSONArray("list").list { getJSONObject(it) } }
    val sp = (if (group) batches else animals).firstOrNull { it.s("id") == sel }?.s("species_id") ?: c.species
    val offered = known.filter { fits(it, sp) && it.s("kind") in if (worms) listOf("dewormer") else listOf("medicine", "supplement") }
    FormSheet(
        onDismissRequest = close,
        title = { Text("💊 " + t(Quick.Treatment.label)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                WhichOne(animals, batches, group, sel, c) { g, id -> group = g; sel = id; product = null }
                ChipRow {
                    PickChip(!worms, { worms = false; product = null }, label = { ChipText("💊 " + t("Medicine")) })
                    PickChip(worms, { worms = true; product = null }, label = { ChipText("🪱 " + t("Deworming")) })
                }
                if (offered.isNotEmpty()) Picker(offered.map { it.s("id") to it.s("name") }, product) { product = if (product == it) null else it }
                if (product == null) {
                    InputField(name, { name = it.take(80) }, label = { Text(t("Name of the medicine")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "medicine")
                    if (canSetUp(m)) {
                        Text(t("Days to wait before using its milk, meat or eggs (from the label)"), fontSize = 13.sp, color = Muted)
                        listOf("milk" to "Milk (days)", "meat" to "Meat (days)", "eggs" to "Eggs (days)").filter { it.first in waitsFor(sp) }.forEach { (k, l) ->
                            InputField(wait[k] ?: "", { wait[k] = it.filter(Char::isDigit).take(3) }, label = { Text(t(l)) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "days0")
                        }
                        Text(t("With days filled in, it joins your medicine list and the app warns you until they are over."), fontSize = 12.sp, color = Muted)
                        Text(t("Left empty, the legal minimum is used: 7 days for milk and eggs, 28 for meat."), fontSize = 12.sp, color = Muted)
                    }
                }
                InputField(dose, { dose = it.take(60) }, label = { Text(t("Dose (optional)")) }, placeholder = { Text(t("e.g. 10 ml")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "dose")
                DateField(t("Day given"), date, { date = it })
                DateField(t("Next dose"), next, { next = it }, optional = true, future = true)
                if (canSetUp(m)) InputField(cost, { cost = it.take(12) }, label = { Text(t("Cost (optional)") + " ($currency)") }, singleLine = true, isError = minor == null,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
                InputField(notes, { notes = it.take(300) }, label = { Text(t("Notes (optional)")) }, modifier = Modifier.fillMaxWidth())
            }
        },
        confirmButton = {
            PopButton({
                val data = JSONObject()
                product?.let { data.put("product_id", it) } ?: data.put("product_name", name.trim())
                if (dose.isNotBlank()) data.put("dose", dose.trim())
                if (next.isNotEmpty()) data.put("next_due", next)
                if (minor != null && minor > 0) data.put("cost_minor", minor)
                if (notes.isNotBlank()) data.put("notes", notes.trim())
                val days = wait.filterKeys { it in waitsFor(sp) }.mapValues { it.value.toIntOrNull() ?: 0 }.filterValues { it > 0 }
                val list = if (product == null && days.isNotEmpty()) JSONObject().put("name", name.trim()).put("kind", if (worms) "dewormer" else "medicine").put("notes", "").put("species_id", sp ?: "").also { p ->
                    listOf("milk", "meat", "eggs").forEach { p.put("withdrawal_${it}_days", days[it] ?: 0) } } else null
                val tag = (if (group) batches else animals).firstOrNull { it.s("id") == sel }?.let(::callName) ?: c.label
                m.recordTreatment(if (worms) "deworming" else "treatment", if (group) "batch" else "animal", sel!!, data, list, tag, date)
                close()
            }, enabled = sel != null && minor != null && (product != null || name.isNotBlank())) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

// ---------------------------------------------------------------- pond water

internal val waterFields = listOf("temp_c" to "Temperature (°C)", "ph" to "pH", "do_mg_l" to "Dissolved oxygen (mg/L)", "ammonia" to "Ammonia (mg/L)", "nitrite" to "Nitrite (mg/L)")

/** A water test in a pond or tank; what is out of range for the fish there is said at once. */
@Composable
internal fun WaterTestForm(m: AppModel, places: List<JSONObject>, own: String? = null, close: () -> Unit) {
    // From a fish batch, only its own pond; one with no pond yet chooses from all.
    val waters = places.filter { it.s("kind") in setOf("pond", "tank") }.let { all -> all.filter { it.s("id") == own }.ifEmpty { all } }
    var pond by remember { mutableStateOf(waters.singleOrNull()?.s("id")) }
    val said = remember { mutableStateMapOf<String, String>() }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var last by remember { mutableStateOf<JSONObject?>(null) }
    var result by remember { mutableStateOf<List<String>?>(null) }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var addPond by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    LaunchedEffect(pond) {
        last = pond?.let { p -> m.ask { a, f -> JSONObject().put("list", a.getArray("$f/water?location=$p")) }.optJSONArray("list")?.optJSONObject(0) }
    }
    val numbers = said.filterValues { it.isNotBlank() }.mapValues { it.value.replace(',', '.').toDoubleOrNull() }
    if (addPond) return PlaceDialog(m, "pond", close = closing(m) { addPond = false })
    FormSheet(
        onDismissRequest = close,
        title = { Text("💧 " + t("Water test")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                result?.let { r ->
                    Text(t(if (r.isEmpty()) "Saved. The water suits the fish there." else "Saved. The water needs attention:"), fontWeight = FontWeight.Bold)
                    r.forEach { Text("⚠️ $it", fontSize = 14.sp) }
                    return@Column
                }
                if (waters.isEmpty()) {
                    Text(t("Add your pond or tank first."), color = Muted)
                    if (canSetUp(m)) PopButton({ addPond = true }) { ButtonText("＋ " + t("Add a pond or tank")) } else AskManager("land, places and stock")
                    return@Column
                }
                Picker(waters.map { it.s("id") to placeLabel(it) }, pond) { pond = it }
                last?.let { l -> Text(t("Last test %s").format(shortDay(l.s("date"))) + ": " + waterFields.filter { !l.isNull(it.first) }.joinToString(" · ") { (k, n) -> "${t(n).substringBefore(" (")} ${plainNumber(l.optDouble(k))}" }, fontSize = 12.sp, color = Muted) }
                waterFields.forEach { (k, l) -> InputField(said[k] ?: "", { said[k] = it.take(8) }, label = { Text(t(l)) }, singleLine = true, isError = k in numbers && numbers[k] == null,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = waterKeys[k].orEmpty()) }
                DateField(t("Day"), date, { date = it })
                Text(t("Fill in what you measured; the rest can stay empty."), fontSize = 12.sp, color = Muted)
                if (error.isNotEmpty()) Text(error, color = Bad, fontSize = 13.sp)
            }
        },
        confirmButton = {
            if (result == null && waters.isNotEmpty()) PopButton({
                busy = true
                scope.launch {
                    val body = JSONObject().put("location_id", pond).put("date", date).put("notes", "")
                    waterFields.forEach { (k, _) -> body.put(k, numbers[k] ?: JSONObject.NULL) }
                    val r = m.ask { a, f -> a.post("$f/water", body) }
                    busy = false
                    error = r.optString("error")
                    if (error.isEmpty()) { result = r.optJSONArray("alerts").list { getString(it) }; m.refresh() }
                }
            }, enabled = !busy && pond != null && numbers.isNotEmpty() && numbers.values.all { it != null }) { ButtonText(t("Save")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t(if (result == null) "Cancel" else "Close")) } },
    )
}

// ---------------------------------------------------------------- money

internal val incomeCategories = listOf("milk", "eggs", "animal_sale", "bird_sale", "fish_sale", "meat_sale", "crop_sale", "plant_sale", "honey", "beeswax", "manure", "compost", "vermicompost", "fodder_sale", "breeding_fee", "subsidy", "other")
internal val setupCategories = listOf("land_preparation", "housing", "ponds_tanks", "irrigation", "nursery", "equipment", "beehives", "compost_beds", "utilities", "livestock_purchase", "fencing", "vehicle", "other")

/** Money spent, invested or received. From a page of its own, it counts for that animal, flock, plot, hive or plant. */
@Composable
internal fun MoneyForm(m: AppModel, c: QuickContext, income: Boolean, close: () -> Unit) {
    var kind by remember { mutableStateOf(if (income) "income" else if (c.subjectType == "location") "setup" else "running") }
    val cats = moneyCategories(kind, c)
    var cat by remember(kind) { mutableStateOf(when { kind == "income" -> firstIncome(c).takeIf { it in cats } ?: cats.first(); kind == "running" && c.subjectType == "plot" -> "seeds"; kind == "running" && c.subjectType == "location" -> "repairs"; else -> cats.first() }) }
    var amount by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    var date by remember { mutableStateOf(farmToday().toString()) }
    val currency = m.farm?.currency ?: "INR"
    val minor = toMinor(amount, currency)
    val link = c.subjectType?.takeIf { it in setOf("animal", "batch", "plot", "hive", "houseplant", "location") && c.subjectId != null }
    var stock by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var from by remember(kind, cat) { mutableStateOf("") }
    var sold by remember(kind, cat) { mutableStateOf("") }
    LaunchedEffect(Unit) { stock = stockLeft(m) }
    val stocked = kind == "income" && cat in stockedSales
    val soldNo = if (sold.isBlank()) 0.0 else sold.replace(',', '.').toDoubleOrNull()
    FormSheet(
        onDismissRequest = close,
        title = { Text(if (kind == "income") "💵 " + t("Money received") else "💸 " + t("An expense")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (link != null) Text(t("For %s").format(c.label), fontWeight = FontWeight.Bold)
                if (canSetUp(m)) ChipRow {
                    listOf("running" to "Day-to-day cost", "setup" to "One-time cost", "income" to "Money received").forEach { (k, l) -> PickChip(kind == k, { kind = k }, label = { ChipText(t(l)) }) }
                }
                ChipRow {
                    cats.forEach { k -> PickChip(selected = cat == k, onClick = { cat = k }, label = { ChipText(t(k.replace('_', ' ').replaceFirstChar { it.uppercase() })) }) }
                }
                InputField(amount, { amount = it.take(12) }, label = { Text(t("Amount") + " ($currency)") }, singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "money")
                if (stocked) {
                    FromStock(stock, cat, from) { from = it }
                    if (from != "none") InputField(sold, { sold = it.take(10) }, label = { Text(t("How much was sold") + " (" + t(stockWord(stockedSales.getValue(cat))) + ")") }, singleLine = true, isError = soldNo == null,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = if (cat == "eggs") "eggs" else "litres")
                }
                DateField(t("Day"), date, { date = it })
                InputField(note, { note = it.take(200) }, label = { Text(t("What for (optional)")) }, modifier = Modifier.fillMaxWidth(), picks = "money_for")
            }
        },
        confirmButton = { PopButton({ m.addMoney(kind, cat, minor!!, note, date, link, c.subjectId, if (stocked) from else "", if (stocked) soldNo ?: 0.0 else 0.0); close() }, enabled = minor != null && minor > 0 && soldNo != null) { ButtonText(t("Save")) } },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Sales that come out of what the farm has logged, and the kind of stock they come from. */
internal val stockedSales = mapOf("milk" to "milk", "eggs" to "eggs", "crop_sale" to "crop", "honey" to "honey")
internal fun stockWord(kind: String) = when (kind) { "eggs" -> "eggs"; "milk" -> "litres"; else -> "kg" }
internal suspend fun stockLeft(m: AppModel, except: String = ""): List<JSONObject> =
    m.ask { a, f -> JSONObject().put("list", a.getArray("$f/stock-left" + if (except.isEmpty()) "" else "?except=$except")) }.optJSONArray("list").list { getJSONObject(it) }

/** What a sale is taken from, so the website can't sell it again. */
@Composable
internal fun FromStock(stock: List<JSONObject>, category: String, value: String, pick: (String) -> Unit) {
    val kind = stockedSales[category] ?: return
    PickField(t("Taken from your stock"), value, listOf(Choice("", t("Work it out from the words"))) + stock.filter { it.s("key").substringBefore(':') == kind }.map { Choice(it.s("key"), "${said(it.s("label"))} · ${plainNumber(it.optDouble("left"))} ${t(stockWord(kind))}") } + Choice("none", t("Not from stock")), onPick = pick)
}

/** What was most likely sold, from where the + was pressed. */
internal fun firstIncome(c: QuickContext): String = when {
    c.crops || c.subjectType == "plot" -> "crop_sale"
    c.plants || c.subjectType == "houseplant" -> "plant_sale"
    c.species in poultry -> "eggs"
    c.species != null && c.species !in mammals -> "fish_sale"
    c.species != null && c.species !in dairy -> "animal_sale"
    else -> "milk"
}

// ---------------------------------------------------------------- a house plant by its name

@Composable
internal fun NewPlantForm(m: AppModel, close: () -> Unit) {
    var book by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var name by remember { mutableStateOf("") }
    var guide by remember { mutableStateOf<JSONObject?>(null) }
    var nickname by remember { mutableStateOf("") }
    var room by remember { mutableStateOf("") }
    var light by remember { mutableStateOf("medium") }
    var planted by remember { mutableStateOf("") }
    var stage by remember { mutableStateOf("") }
    LaunchedEffect(Unit) { book = m.ask { a, _ -> a.getJson("/api/houseplant-catalog") }.optJSONArray("plants").list { getJSONObject(it) } }
    val q = name.trim()
    val found = if (q.length < 2 || guide != null) emptyList() else book.filter { it.s("name").contains(q, true) || it.s("scientific").contains(q, true) }.take(6)
    FormSheet(
        onDismissRequest = close,
        title = { Text("🪴 " + t("New house plant")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                InputField(name, { name = it.take(60); guide = null }, label = { Text(t("Plant name")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (found.isNotEmpty()) ChipRow {
                    found.forEach { g -> PickChip(false, { guide = g; name = g.s("name") }, label = { ChipText("${g.s("icon")} ${g.s("name")}") }) }
                }
                Text(when {
                    guide != null -> "✅ " + t("It comes with a care guide and watering reminders.")
                    q.length >= 2 && found.isEmpty() -> t("Not in the care guide. It can still be added by name; for a care guide, identify it from a photo instead.")
                    else -> t("Type a name and pick it from the list to get its care guide.")
                }, fontSize = 12.sp, color = Muted)
                InputField(nickname, { nickname = it.take(60) }, label = { Text(t("Nickname (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                InputField(room, { room = it.take(60) }, label = { Text(t("Room or place (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "room")
                Text(t("Light where it is"), fontSize = 13.sp, color = Muted)
                ChipRow {
                    listOf("low", "medium", "bright_indirect", "direct").forEach { l -> PickChip(light == l, { light = l }, label = { ChipText(t(l.replace('_', ' '))) }) }
                }
                DateField(t("Planted or rooted on (optional)"), planted, { planted = it }, optional = true)
                StageChips(stage, plant = true) { stage = it }
            }
        },
        confirmButton = {
            PopButton({
                m.addPlant(JSONObject().put("plant_id", guide?.s("id") ?: "").put("custom_name", if (guide == null) q else "").put("nickname", nickname.trim()).put("room", room.trim()).put("light", light)
                    .put("planted_on", planted.ifEmpty { null } ?: JSONObject.NULL).put("growth", stage))
                close()
            }, enabled = q.length >= 2) { ButtonText(t("Add")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** Splits a strong colony: some of its frames go into a new box. */
@Composable
internal fun SplitHiveForm(m: AppModel, h: JSONObject, close: () -> Unit) {
    var name by remember { mutableStateOf("") }
    var site by remember { mutableStateOf(h.s("site")) }
    var date by remember { mutableStateOf(farmToday().toString()) }
    var queen by remember { mutableStateOf("") }
    FormSheet(
        onDismissRequest = close,
        title = { Text("✂️ " + t("Split this hive")) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(t("Frames of brood and bees go into a new box. Without a queen, the new colony is marked queenless until it has one."), fontSize = 13.sp, color = Muted)
                InputField(name, { name = it.take(60) }, label = { Text(t("Name (optional)")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "bed_name")
                InputField(site, { site = it.take(80) }, label = { Text(t("Where it stands")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "site")
                DateField(t("Day"), date, { date = it })
                DateField(t("Queen given on (empty if none)"), queen, { queen = it }, optional = true)
            }
        },
        confirmButton = {
            PopButton({
                m.splitHive(h.s("id"), JSONObject().put("name", name.trim()).put("site", site.trim()).put("date", date).put("queen_born_on", queen.ifEmpty { null } ?: JSONObject.NULL).put("queen_source", if (queen.isEmpty()) "" else "bought"))
                close()
            }) { ButtonText(t("Split")) }
        },
        dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } },
    )
}

/** On a page, the button for an entry that belongs there; hidden where the + has nothing to offer either. */
@Composable
internal fun AddHere(m: AppModel, q: Quick, words: String = q.label) {
    if (quickContext(m) == null || (q.manager && !canSetUp(m))) return
    GhostButton({ Ui.sheet = { close -> quickContext(m)?.let { QuickAdd(m, it, q, close) } } }) { ButtonText("${q.icon} " + t(words)) }
}
