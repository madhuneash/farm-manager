package app.farmmanager

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import org.json.JSONObject

/*
 * Saying an entry instead of filling in a form: "Hill flock ate 5 kg today". The phone's own speech service turns the
 * voice into words (see Listen.kt), the engine (on this phone) reads them, and nothing is saved until the farmer has looked at it.
 */

private val sayGroups = listOf(
    "Animals" to listOf("feed" to "🌾 Feed used", "eggs" to "🥚 Eggs", "milk" to "🥛 Milk", "weight" to "⚖️ Weight", "treatment" to "💊 Medicine given", "vaccination" to "💉 Vaccine given",
        "deworming" to "🪱 Deworming", "sick" to "🤒 Fell sick", "heat" to "🌡️ In heat", "mating" to "💞 Mating", "birth" to "🍼 A birth", "hatch" to "🐣 Chicks hatched", "death" to "🕊️ A death", "sale" to "🤝 Animals or young plants sold"),
    "Crops and plants" to listOf("harvest" to "🧺 Harvest", "watering" to "💧 Watering", "fertilizer" to "🌱 Fertilizer", "spray" to "🧴 Spraying", "weeding" to "🌿 Weeding", "pruning" to "✂️ Pruning", "ploughing" to "🚜 Ploughing", "sowing" to "🌰 Sowing or planting",
        "compost" to "🟤 Compost taken out", "turning" to "🔄 Compost turned"),
    "Bees" to listOf("honey" to "🍯 Honey", "inspection" to "🔍 Hive checked"),
    "Money and the rest" to listOf("feed_bought" to "🛍️ Feed bought", "expense" to "💸 An expense", "income" to "💵 Money received", "credit" to "🧾 Sold, to be paid later", "note" to "📝 A note", "reminder" to "🔔 A reminder"),
)

/** The kinds of entry this farm can have now: a farm without hives isn't offered honey. */
internal fun sayChoices(options: JSONObject, worker: Boolean, keep: String = ""): List<Pair<String, List<Pair<String, String>>>> {
    val fits = options.optJSONArray("subjects").list { getJSONObject(it) }.flatMap { it.optJSONArray("kinds").list { i -> getString(i) } }.toSet()
    val who = options.optJSONArray("kinds").list { getJSONObject(it) }.filter { it.optBoolean("who") }.map { it.s("kind") }.toSet()
    return sayGroups.map { (g, l) -> g to l.filter { (k, _) -> k == keep || (k !in who || k in fits) && !(worker && k in setOf("income", "credit")) } }.filter { it.second.isNotEmpty() }
}

/** The things an entry can be about, as type|id|crop. */
internal fun saySubjects(options: JSONObject, kind: String): List<JSONObject> =
    options.optJSONArray("subjects").list { getJSONObject(it) }.filter { x -> x.optJSONArray("kinds").list { getString(it) }.contains(kind) }

internal fun sayKey(x: JSONObject) = listOf(x.s("type"), x.s("id"), x.s("crop_id")).joinToString("|")

private fun examples() = when (L.lang) {
    "ta" -> listOf("கோழி இன்று 5 கிலோ தீவனம் சாப்பிட்டது", "நேற்று 12 முட்டை", "மருந்து வாங்கினேன் 350 ரூபாய்")
    "hi" -> listOf("मुर्गियों ने आज 5 किलो दाना खाया", "कल 12 अंडे", "दवा खरीदी 350 रुपये")
    else -> listOf("The chickens ate 5 kg today", "12 eggs yesterday", "Bought medicine for 350")
}

/** The card on Today. */
@Composable
fun SayPanel(m: AppModel) = Panel {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text("🎤", fontSize = 26.sp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(t("Say what you did"), fontWeight = FontWeight.Bold)
            Text("“" + examples()[0] + "”", fontSize = 13.sp, color = Muted)
        }
    }
    ButtonRow(Modifier.padding(top = 8.dp)) {
        PopButton({ Ui.sheet = { c -> SayForm(m, true, c) } }) { ButtonText("🎤 " + t("Speak")) }
        GhostButton({ Ui.sheet = { c -> SayForm(m, false, c) } }) { ButtonText("⌨️ " + t("Type it")) }
    }
}

@Composable
fun SayForm(m: AppModel, listen: Boolean, close: () -> Unit, words: String = "") {
    val scope = rememberCoroutineScope()
    var text by rememberSaveable { mutableStateOf(words) }
    val context = LocalContext.current
    val kept = remember { context.getSharedPreferences("say", Context.MODE_PRIVATE) }
    var speech by rememberSaveable { mutableStateOf(kept.getString("language", null) ?: L.lang) }
    var draft by remember { mutableStateOf<JSONObject?>(null) }
    var place by remember { mutableIntStateOf(0) } // which of the things said is being looked at
    var problem by remember { mutableStateOf("") }
    fun read(words: String) { if (words.isNotBlank()) scope.launch {
        val r = m.ask { a, f -> a.post("$f/say", JSONObject().put("text", words)) }
        if (r.has("error")) problem = r.s("error") else { problem = ""; place = 0; draft = r }
    } }
    LaunchedEffect(words) { if (draft == null) read(words) } // said elsewhere, such as to the AI
    val noSpeech = t("This phone has no speech service. Type it instead.")
    val hear = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val heard = if (r.resultCode == Activity.RESULT_OK) r.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull().orEmpty() else ""
        if (heard.isNotEmpty()) text = heard // to look at, or say more; Next goes on
    }
    fun tag() = when (speech) { "ta" -> "ta-IN"; "hi" -> "hi-IN"; else -> "en-IN" }
    /** The phone's own speech window, for a phone where listening in the app doesn't work. */
    fun window() {
        val ask = Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
            .putExtra(RecognizerIntent.EXTRA_LANGUAGE, tag()).putExtra(RecognizerIntent.EXTRA_LANGUAGE_PREFERENCE, tag())
        runCatching { hear.launch(ask) }.onFailure { problem = noSpeech }
    }
    var missed by rememberSaveable { mutableStateOf(false) }
    var cut by rememberSaveable { mutableStateOf(false) } // something went wrong halfway: speaking again adds to what was understood
    val ears = remember { Listener.on(context, { problem = ""; cut = false; text = it; read(it) }, { why, said -> problem = t(why); missed = true; if (said.isNotEmpty()) { text = said; cut = true } }) }
    DisposableEffect(Unit) { onDispose { ears.stop() } }
    val view = LocalView.current
    DisposableEffect(ears.on) { view.keepScreenOn = ears.on; onDispose { view.keepScreenOn = false } }
    val allow = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { yes ->
        if (yes) ears.start(tag(), if (cut) text else "") else { problem = t(speechProblem(SpeechRecognizer.ERROR_INSUFFICIENT_PERMISSIONS, false)); missed = true }
    }
    fun speak() {
        problem = ""
        if (Listener.stand != null) ears.start(tag())
        else if (!SpeechRecognizer.isRecognitionAvailable(context)) window()
        else if (context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) ears.start(tag(), if (cut) text else "")
        else allow.launch(Manifest.permission.RECORD_AUDIO)
    }
    var begun by rememberSaveable { mutableStateOf(!listen) }
    LaunchedEffect(Unit) { if (!begun) { begun = true; speak() } }
    val d = draft
    if (d != null) {
        val all = listOf(d) + d.optJSONArray("more").list { getJSONObject(it) }
        key(place) {
            DraftForm(m, all[place], if (all.size > 1) "${place + 1}/${all.size}" else "", if (place == 0) d.s("left") else "", { draft = null }, close, closing(m) { if (place + 1 < all.size) place++ else close() })
        }
        return
    }
    FormSheet(close, title = { Text("🎤 " + t("Say what you did")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Segments(L.languages.map { it.first }, speech, listOf { l -> L.languages.first { it.first == l }.second }, { speech = it; kept.edit().putString("language", it).apply(); if (ears.on) speak() })
            if (!ears.on) InputField(text, { text = it.take(300) }, label = { Text(t("What happened")) }, modifier = Modifier.fillMaxWidth(), isError = problem.isNotEmpty(),
                supportingText = if (problem.isEmpty()) null else ({ Text(problem) }), keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done), keyboardActions = KeyboardActions(onDone = { read(text) }))
            if (ears.on) {
                Text("🎤 " + t("Listening… speak now"), fontWeight = FontWeight.Bold)
                LinearProgressIndicator(progress = { ears.level }, modifier = Modifier.fillMaxWidth())
                if (ears.words.isNotEmpty()) Text("“${ears.words}”")
                Text(if (ears.left > 5) t("Take your time, pauses are fine. Press the button when you have finished.") else t("Nothing more heard. It finishes by itself in %d seconds.").format(ears.left),
                    fontSize = 13.sp, color = if (ears.left > 5) Muted else Warn)
            } else {
                GhostButton({ speak() }, Modifier.fillMaxWidth()) { ButtonText("🎤 " + t("Speak")) }
                if (missed) GhostButton({ problem = ""; window() }, Modifier.fillMaxWidth()) { ButtonText(t("Use the phone's speech window"), t("Speech window")) }
            }
            if (ears.words.isEmpty() || !ears.on) Text(t("For example:"), fontSize = 13.sp, color = Muted)
            if (ears.words.isEmpty() || !ears.on) examples().forEach { Text("“$it”", fontSize = 13.sp, color = Muted) }
        }
    }, confirmButton = {
        if (ears.on) PopButton({ ears.finish() }) { ButtonText("✓ " + t("I have finished"), "✓ " + t("Finished")) }
        else PopButton({ read(text) }, enabled = text.isNotBlank()) { ButtonText(t("Next")) }
    }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** What was understood, as a small form: everything can be put right before it is saved. */
@Composable
private fun DraftForm(m: AppModel, d: JSONObject, place: String, left: String, again: () -> Unit, close: () -> Unit, next: () -> Unit) {
    var options by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf("") }
    LaunchedEffect(Unit) { val r = m.ask { a, f -> a.getObject("$f/say/options") }; if (r.has("error")) problem = r.s("error") else options = r }
    val o = options
    if (o == null) FormSheet(close, title = { Text(t("Is this right?")) }, text = { if (problem.isEmpty()) Loading() else Text(problem, color = Bad) }, confirmButton = {}, dismissButton = { TextButton(again) { ButtonText(t("Say it again"), t("Again")) } })
    else DraftFields(m, d, o, place, left, again, close, next)
}

private const val OTHER_UNIT = "~other"

@Composable
private fun DraftFields(m: AppModel, d: JSONObject, o: JSONObject, place: String, left: String, again: () -> Unit, close: () -> Unit, next: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    val worker = m.farm?.role == "worker"
    val rules = o.optJSONArray("kinds").list { getJSONObject(it) }.associateBy { it.s("kind") }
    var kind by rememberSaveable { mutableStateOf(d.s("kind").ifEmpty { "note" }) }
    var who by rememberSaveable { mutableStateOf(if (d.s("subject_id").isEmpty()) "" else sayKey(JSONObject().put("type", d.s("subject_type")).put("id", d.s("subject_id")).put("crop_id", d.s("crop_id")))) }
    var item by rememberSaveable { mutableStateOf(d.s("item_id")) }
    var bag by rememberSaveable { mutableStateOf(d.s("unit") == "bag") }
    val was = d.optDouble("qty", 0.0)
    var qty by rememberSaveable { mutableStateOf(if (was > 0) plainNumber(was) else "") }
    var amount by rememberSaveable { mutableStateOf(d.optLong("amount_minor").takeIf { it > 0 }?.let { plainNumber(it / Math.pow(10.0, java.util.Currency.getInstance(cur).defaultFractionDigits.coerceAtLeast(0).toDouble())) }.orEmpty()) }
    var category by rememberSaveable { mutableStateOf(d.s("category").ifEmpty { "other" }) }
    var title by rememberSaveable { mutableStateOf(d.s("title").ifEmpty { if (d.s("kind").isEmpty()) d.s("text") else "" }) }
    var product by rememberSaveable { mutableStateOf(d.s("product")) }
    var date by rememberSaveable { mutableStateOf(d.s("date")) }
    val rule = rules[kind] ?: JSONObject()
    val fits = saySubjects(o, kind)
    val subject = fits.firstOrNull { sayKey(it) == who } ?: fits.singleOrNull()?.takeIf { rule.optBoolean("who") }
    val chosen = subject?.let { sayKey(it) }.orEmpty()
    val money = rule.s("money").isNotEmpty() && !(worker && rule.s("money") == "may")
    val one = subject?.s("type") == "animal" && kind in setOf("death", "sale") // it is that animal
    val counted = rule.s("qty").isNotEmpty() && !one && !(kind == "watering" && subject != null && subject.s("type") != "plot") && !(kind in setOf("fertilizer", "spray") && subject?.s("type") == "houseplant")
    // A harvest is counted the way its crop is; the unit said is kept even when the crop isn't usually counted in it.
    val units = subject?.optJSONArray("units").list { getJSONObject(it) }.let { l ->
        val said = d.s("unit")
        if (d.s("kind") == "harvest" && said.isNotEmpty() && l.none { it.s("label") == said }) l + JSONObject().put("label", said).put("grams", d.optDouble("unit_g", 0.0)) else l
    }
    var unit by rememberSaveable { mutableStateOf(if (d.s("kind") == "harvest") d.s("unit") else "") }
    var ownUnit by rememberSaveable { mutableStateOf("") }
    val inUnit = units.firstOrNull { it.s("label") == unit } ?: units.firstOrNull().takeIf { unit != OTHER_UNIT }
    var weight by rememberSaveable(inUnit?.s("label"), chosen) { mutableStateOf(inUnit?.optDouble("grams", 0.0)?.takeIf { it > 0 }?.let { plainNumber(it / 1000) }.orEmpty()) }
    val guessed = d.optJSONArray("subjects").list { sayKey(getJSONObject(it)) }.toSet()
    val groups = mapOf("batch" to t("Flocks and batches"), "animal" to t("Animals"), "plot" to t("Crops"), "hive" to t("Beehives"), "houseplant" to t("House plants"), "propagation" to t("Young plants"), "store" to t("Compost and fodder"))
    val order = groups.keys.toList()
    val subjects = fits.map { Choice(sayKey(it), (if (it.s("species").isNotEmpty()) speciesIcon(it.s("species")) + " " else "") + it.s("name"), groups[it.s("type")].orEmpty()) }
        .sortedBy { if (it.id in guessed) 0 else 1 }.sortedBy { order.indexOf(it.id.substringBefore('|')) }
    val feeds = o.optJSONArray("items").list { getJSONObject(it) }.map { Choice(it.s("id"), it.s("name")) }
    val n = qty.replace(',', '.').toDoubleOrNull()
    val minor = toMinor(amount, cur)
    val ready = kind.isNotEmpty() && (rule.s("qty") != "need" || !counted || (n ?: 0.0) > 0) && (qty.isEmpty() || !counted || n != null) && (rule.s("money") != "need" || (minor ?: 0) > 0) && (amount.isEmpty() || !money || minor != null) &&
        (!rule.optBoolean("who") || subject != null) && (!rule.optBoolean("item") || item.isNotEmpty()) && (!rule.optBoolean("title") || title.isNotBlank() || kind !in setOf("reminder", "note", "credit")) &&
        (rule.s("product") != "need" || product.isNotBlank()) && (kind != "harvest" || unit != OTHER_UNIT || ownUnit.isNotBlank())
    FormSheet(close, title = { Text(t("Is this right?") + if (place.isEmpty()) "" else "  $place") }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("“" + d.s("text") + "”", color = Muted, fontSize = 14.sp)
            if (left.isNotEmpty()) Text(t("Not understood, so not included: “%s”. Say that part again afterwards.").format(left), color = Warn, fontSize = 14.sp)
            PickField(t("What it is"), kind, sayChoices(o, worker, d.s("kind")).flatMap { (g, l) -> l.map { (k, w) -> Choice(k, t(w), t(g)) } }) { kind = it }
            if (kind.isNotEmpty() && kind != "feed_bought" && subjects.isNotEmpty()) PickField(t(if (kind == "feed") "Who ate it" else "Which one"), chosen,
                (if (!rule.optBoolean("who")) listOf(Choice("", t(if (kind == "feed") "All of them" else "The farm"))) else emptyList()) + subjects) { who = it }
            if (rule.optBoolean("item")) {
                PickField(t("Feed"), item, feeds) { item = it }
                Segments(listOf(false, true), bag, listOf { t(if (it) "bag" else "kg") }, { bag = it })
            }
            if (rule.s("product").isNotEmpty()) InputField(product, { product = it.take(120) }, label = { Text(t(when (kind) { "vaccination" -> "Vaccine"; "treatment", "deworming" -> "Medicine"; "credit" -> "What they took"; else -> "What was used (optional)" })) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            if (counted) InputField(qty, { qty = it.take(9) }, label = { Text(t(when (kind) { "milk" -> "Litres"; "eggs" -> "Number of eggs"; "death", "sale", "harvest", "birth", "hatch" -> "How many"; "watering" -> "Litres (optional)"; "sowing" -> "How many (optional)"; "credit" -> "How much (litres, eggs or kg)"
                "fertilizer", "spray" -> "Kg used (optional)"; "weight" -> if (subject?.s("type") == "batch") "Weight of one in kg" else "Weight in kg"; "honey", "compost" -> "How many kg"; else -> "How much" })) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = sayKeys[kind] ?: "kg_day")
            if (kind == "harvest" && units.isNotEmpty()) {
                PickOrName(t("Counted in"), if (unit == OTHER_UNIT) unit else inUnit?.s("label").orEmpty(), ownUnit, units.map { Choice(it.s("label"), t(it.s("label")).replaceFirstChar { c -> c.uppercase() }) }, OTHER_UNIT) { id, words -> unit = id; ownUnit = words }
                if (inUnit?.optBoolean("weight") != true) InputField(weight, { weight = it.take(9) }, label = { Text(t("About what one weighs (kg)")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
            }
            if (money) InputField(amount, { amount = it.take(12) }, label = { Text(t(if (rule.s("money") == "need") "Amount" else if (kind == "feed_bought") "Price paid (optional)" else "Sold for (optional)") + " ($cur)") }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
            if (rule.s("money") == "need" && kind != "credit") {
                val kinds = moneyCategories(kind, QuickContext())
                PickField(t("What for"), if (category in kinds) category else "other", kinds.map { Choice(it, t(it.replace('_', ' ').replaceFirstChar { c -> c.uppercase() })) }) { category = it }
            }
            if (kind == "reminder") InputField(title, { title = it.take(120) }, label = { Text(t("What to do")) }, modifier = Modifier.fillMaxWidth(), picks = "title")
            if (kind == "credit") InputField(title, { title = it.take(80) }, label = { Text(t("Who took it")) }, singleLine = true, modifier = Modifier.fillMaxWidth(), picks = "customer")
            if (kind == "note") InputField(title, { title = it.take(500) }, label = { Text(t("Note")) }, modifier = Modifier.fillMaxWidth())
            if (kind != "note") DateField(t("Day"), date, { date = it }, future = kind == "reminder")
        }
    }, confirmButton = {
        PopButton({
            val b = JSONObject(d.toString()).put("kind", kind).put("qty", if (one) 1.0 else if (counted) n ?: 0.0 else 0.0).put("item_id", item).put("product", if (rule.s("product").isEmpty()) "" else product.trim())
                .put("unit", when { kind == "harvest" -> if (unit == OTHER_UNIT) ownUnit.trim() else inUnit?.s("label").orEmpty(); rule.optBoolean("item") && bag -> "bag"; else -> "kg" })
                .put("unit_g", if (kind != "harvest") 0.0 else if (inUnit?.optBoolean("weight") == true) inUnit.optDouble("grams", 0.0) else (weight.replace(',', '.').toDoubleOrNull() ?: 0.0) * 1000)
                .put("amount_minor", if (money) minor ?: 0L else 0L).put("category", category).put("title", title.ifBlank { d.s("text") }).put("date", if (kind == "note") "" else date)
                .put("subject_type", chosen.substringBefore('|', "")).put("subject_id", chosen.split('|').getOrElse(1) { "" }).put("crop_id", chosen.split('|').getOrElse(2) { "" })
            m.change(t("Saved")) { a, f -> a.post("$f/say/save", b) }; next()
        }, enabled = ready) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(again) { ButtonText(t("Say it again"), t("Again")) } })
}
