package app.farmmanager

import android.app.Activity
import android.content.Intent
import android.speech.RecognizerIntent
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
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import org.json.JSONObject

/*
 * Saying an entry instead of filling in a form: "Hill flock ate 5 kg today". The phone's own speech service turns the
 * voice into words, the engine (on this phone) reads them, and nothing is saved until the farmer has looked at it.
 */

private val sayKinds = listOf("feed" to "🌾 Feed used", "eggs" to "🥚 Eggs", "milk" to "🥛 Milk", "weight" to "⚖️ Weight", "death" to "🕊️ A death", "expense" to "💸 An expense", "income" to "💵 Money received", "reminder" to "🔔 A reminder")

private fun examples() = when (L.lang) {
    "ta" -> listOf("கோழி இன்று 5 கிலோ தீவனம் சாப்பிட்டது", "நேற்று 12 முட்டை", "மருந்து வாங்கினேன் 350 ரூபாய்")
    "hi" -> listOf("मुर्गियों ने आज 5 किलो दाना खाया", "कल 12 अंडे", "दवा खरीदी 350 रुपये")
    else -> listOf("The chickens ate 5 kg today", "12 eggs yesterday", "Bought medicine for 350 rupees")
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
fun SayForm(m: AppModel, listen: Boolean, close: () -> Unit) {
    val scope = rememberCoroutineScope()
    var text by rememberSaveable { mutableStateOf("") }
    var speech by rememberSaveable { mutableStateOf(L.lang) }
    var draft by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf("") }
    fun read(words: String) { if (words.isNotBlank()) scope.launch {
        val r = m.ask { a, f -> a.post("$f/say", JSONObject().put("text", words)) }
        if (r.has("error")) problem = r.s("error") else { problem = ""; draft = r }
    } }
    val noSpeech = t("This phone has no speech service. Type it instead.")
    val hear = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val heard = if (r.resultCode == Activity.RESULT_OK) r.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull().orEmpty() else ""
        if (heard.isNotEmpty()) { text = heard; read(heard) }
    }
    fun speak() {
        val tag = when (speech) { "ta" -> "ta-IN"; "hi" -> "hi-IN"; else -> "en-IN" }
        val ask = Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
            .putExtra(RecognizerIntent.EXTRA_LANGUAGE, tag).putExtra(RecognizerIntent.EXTRA_LANGUAGE_PREFERENCE, tag)
        runCatching { hear.launch(ask) }.onFailure { problem = noSpeech }
    }
    var begun by rememberSaveable { mutableStateOf(!listen) }
    LaunchedEffect(Unit) { if (m.quick == null) m.loadQuick(); if (!begun) { begun = true; speak() } }
    val d = draft
    if (d != null) return DraftForm(m, d, { draft = null }, close)
    FormSheet(close, title = { Text("🎤 " + t("Say what you did")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Segments(L.languages.map { it.first }, speech, listOf { l -> L.languages.first { it.first == l }.second }, { speech = it })
            InputField(text, { text = it.take(300) }, label = { Text(t("What happened")) }, modifier = Modifier.fillMaxWidth(), isError = problem.isNotEmpty(),
                supportingText = if (problem.isEmpty()) null else ({ Text(problem) }), keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done), keyboardActions = KeyboardActions(onDone = { read(text) }))
            GhostButton({ speak() }, Modifier.fillMaxWidth()) { ButtonText("🎤 " + t("Speak")) }
            Text(t("For example:"), fontSize = 13.sp, color = Muted)
            examples().forEach { Text("“$it”", fontSize = 13.sp, color = Muted) }
        }
    }, confirmButton = { PopButton({ read(text) }, enabled = text.isNotBlank()) { ButtonText(t("Next")) } }, dismissButton = { TextButton(close) { ButtonText(t("Cancel")) } })
}

/** What was understood, as a small form: everything can be put right before it is saved. */
@Composable
private fun DraftForm(m: AppModel, d: JSONObject, again: () -> Unit, close: () -> Unit) {
    val cur = m.farm?.currency ?: "INR"
    var kind by rememberSaveable { mutableStateOf(d.s("kind")) }
    var who by rememberSaveable { mutableStateOf(if (d.s("subject_id").isEmpty()) "" else d.s("subject_type") + "|" + d.s("subject_id")) }
    var item by rememberSaveable { mutableStateOf(d.s("item_id")) }
    var bag by rememberSaveable { mutableStateOf(d.s("unit") == "bag") }
    val was = d.optDouble("qty", 0.0)
    var qty by rememberSaveable { mutableStateOf(if (was > 0) plainNumber(was) else "") }
    var amount by rememberSaveable { mutableStateOf(d.optLong("amount_minor").takeIf { it > 0 }?.let { plainNumber(it / Math.pow(10.0, java.util.Currency.getInstance(cur).defaultFractionDigits.coerceAtLeast(0).toDouble())) }.orEmpty()) }
    var category by rememberSaveable { mutableStateOf(d.s("category").ifEmpty { "other" }) }
    var title by rememberSaveable { mutableStateOf(d.s("title")) }
    var date by rememberSaveable { mutableStateOf(d.s("date")) }
    val money = kind == "expense" || kind == "income"
    val counted = kind in setOf("feed", "eggs", "milk", "weight", "death")
    val q = m.quick
    val batches = q?.batches.orEmpty().filter { kind != "eggs" || it.s("species_id") in poultry }
    val animals = if (kind == "eggs") emptyList() else q?.animals.orEmpty().filter { it.s("status") !in gone && (kind != "milk" || it.s("species_id") in dairy && it.s("sex") == "female") }
    val guessed = d.optJSONArray("subjects").list { getJSONObject(it).let { s -> s.s("type") + "|" + s.s("id") } }.toSet()
    val subjects = (batches.map { Choice("batch|" + it.s("id"), batchLabel(it), t("Flocks and batches")) } + animals.map { Choice("animal|" + it.s("id"), animalLabel(it), t("Animals")) })
        .let { l -> if (kind == "milk") l.filter { it.id.startsWith("animal") } else l }.sortedBy { if (it.id in guessed) 0 else 1 }.sortedBy { it.group == t("Animals") }
    val feeds = q?.stock.orEmpty().filter { it.s("kind") == "feed" }.map { Choice(it.s("id"), it.s("name")) }
    val n = qty.replace(',', '.').toDoubleOrNull()
    val minor = toMinor(amount, cur)
    val ready = kind.isNotEmpty() && (!counted || (n ?: 0.0) > 0) && (!money || (minor ?: 0) > 0) && (kind !in setOf("eggs", "milk", "weight", "death") || who.isNotEmpty()) && (kind != "feed" || item.isNotEmpty()) && (kind != "reminder" || title.isNotBlank())
    FormSheet(close, title = { Text(t("Is this right?")) }, text = {
        Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("“" + d.s("text") + "”", color = Muted, fontSize = 14.sp)
            PickField(t("What it is"), kind, sayKinds.map { (k, w) -> Choice(k, t(w)) }) { kind = it }
            if (kind == "feed") {
                PickField(t("Feed"), item, feeds) { item = it }
                Segments(listOf(false, true), bag, listOf { t(if (it) "bag" else "kg") }, { bag = it })
            }
            if (counted) InputField(qty, { qty = it.take(9) }, label = { Text(t(when (kind) { "milk" -> "Litres"; "eggs" -> "Number of eggs"; "death" -> "How many"; "weight" -> "Weight in kg"; else -> "How much" })) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = sayKeys[kind] ?: "kg_day")
            if (money) {
                InputField(amount, { amount = it.take(12) }, label = { Text(t("Amount") + " ($cur)") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth(), picks = "price")
                val kinds = moneyCategories(kind, QuickContext())
                PickField(t("What for"), if (category in kinds) category else "other", kinds.map { Choice(it, t(it.replace('_', ' ').replaceFirstChar { c -> c.uppercase() })) }) { category = it }
            }
            if (kind == "reminder") InputField(title, { title = it.take(120) }, label = { Text(t("What to do")) }, modifier = Modifier.fillMaxWidth(), picks = "title")
            if (kind.isNotEmpty() && subjects.isNotEmpty()) PickField(t(if (kind == "feed") "Who ate it" else "Which one"), who, (if (kind == "feed" || money || kind == "reminder") listOf(Choice("", t(if (kind == "feed") "All of them" else "The farm"))) else emptyList()) + subjects) { who = it }
            DateField(t("Day"), date, { date = it }, future = kind == "reminder")
        }
    }, confirmButton = {
        PopButton({
            val b = JSONObject(d.toString()).put("kind", kind).put("qty", if (kind == "weight" && who.startsWith("batch") && n != null) n else n ?: 0.0).put("unit", if (kind == "feed" && bag) "bag" else "kg").put("item_id", item)
                .put("amount_minor", if (money) minor else 0L).put("category", category).put("title", title.ifBlank { d.s("text") }).put("date", date)
                .put("subject_type", who.substringBefore('|', "")).put("subject_id", who.substringAfter('|', ""))
            m.change(t("Saved")) { a, f -> a.post("$f/say/save", b) }; close()
        }, enabled = ready) { ButtonText(t("Save")) }
    }, dismissButton = { TextButton(again) { ButtonText(t("Say it again"), t("Again")) } })
}
