package app.farmmanager

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExposedDropdownMenu
import androidx.compose.material3.ExposedDropdownMenuAnchorType
import androidx.compose.material3.ExposedDropdownMenuBox
import androidx.compose.material3.ExposedDropdownMenuDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import org.json.JSONObject

/** The usual answers the forms offer, by the kind of answer: what this farm entered before, then the common ones. */
internal object Picks {
    private var all by mutableStateOf<Map<String, List<String>>>(emptyMap())

    fun load(j: JSONObject) { all = j.keys().asSequence().associateWith { k -> j.optJSONArray(k).list { getString(it) } } }

    fun of(key: String): List<String> = all[key].orEmpty()
}

// These are read by the app or the engine, or seen by customers, so they are kept in English and only shown translated.
private val keptInEnglish = setOf("unit", "shop_unit", "purpose", "courier", "customer_note", "refund_reason", "box_name", "medicine", "feed_name", "vaccine", "vaccine_disease")

internal fun keepsEnglish(key: String) = key in keptInEnglish || key.startsWith("care:")

private fun asNumber(s: String) = s.trim().replace(',', '.').toDoubleOrNull()

/** The entry of [list] that [value] stands for: the same words in either language, or the same number (2 and 2.0). */
internal fun pickOf(list: List<String>, value: String): String? {
    if (value.isBlank()) return null
    val v = value.trim()
    val n = asNumber(v)
    return list.firstOrNull { it == v } ?: list.firstOrNull { it.equals(v, ignoreCase = true) || t(it) == v || n != null && asNumber(it) == n }
}

/** What a box offers: [first] before the usual ones, each once, and only numbers where a number is asked. */
internal fun offered(first: List<String>, usual: List<String>, type: KeyboardType): List<String> =
    (first + usual).filter { it.isNotBlank() && when (type) { KeyboardType.Number -> it.toIntOrNull() != null || ':' in it; KeyboardType.Decimal -> asNumber(it) != null; else -> true } }
        .distinctBy { asNumber(it)?.toString() ?: t(it).lowercase() }

/**
 * One box to pick from or type into. A tap drops the list down, typing narrows it, and the arrow opens the whole list
 * without the keyboard.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ComboBox(
    text: String, rows: List<Choice>, chosen: String?, type: (String) -> Unit, pick: (Choice) -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, label: (@Composable () -> Unit)? = null,
    empty: (() -> Unit)? = null, supportingText: (@Composable () -> Unit)? = null, isError: Boolean = false, keyboardOptions: KeyboardOptions = KeyboardOptions.Default, keyboardActions: KeyboardActions = KeyboardActions.Default,
) {
    var open by remember { mutableStateOf(false) }
    var narrow by remember { mutableStateOf(false) }
    val focus = LocalFocusManager.current
    val fits = if (narrow && text.isNotBlank()) rows.filter { it.words.contains(text.trim(), ignoreCase = true) } else rows
    val show = open && enabled && fits.isNotEmpty() && !(narrow && fits.any { it.words.equals(text.trim(), ignoreCase = true) })
    // An open list takes the next tap, so Save would need pressing twice: a number being typed needs no list.
    val number = keyboardOptions.keyboardType == KeyboardType.Number || keyboardOptions.keyboardType == KeyboardType.Decimal
    ExposedDropdownMenuBox(show, { narrow = false; open = it }, modifier) {
        InputField(text, { narrow = true; open = !number; type(it) }, Modifier.fillMaxWidth().menuAnchor(ExposedDropdownMenuAnchorType.PrimaryEditable, enabled), enabled = enabled, label = label, singleLine = true,
            supportingText = supportingText, isError = isError, keyboardOptions = keyboardOptions, keyboardActions = keyboardActions,
            trailingIcon = { ExposedDropdownMenuDefaults.TrailingIcon(show, Modifier.menuAnchor(ExposedDropdownMenuAnchorType.SecondaryEditable, enabled)) })
        ExposedDropdownMenu(show, { open = false }, shape = MaterialTheme.shapes.medium) {
            if (empty != null && !narrow && text.isNotBlank()) DropdownMenuItem({ Text(t("Leave empty"), color = Muted) }, { open = false; empty(); focus.clearFocus() })
            fits.forEach { c ->
                DropdownMenuItem({ Text(c.words, fontWeight = if (c.id == chosen) FontWeight.Bold else null) }, { open = false; narrow = false; pick(c); focus.clearFocus() },
                    trailingIcon = if (c.id == chosen) { { Text("✓") } } else null)
            }
        }
    }
}

/** The usual answers in a box that also takes anything else; what was typed is in the list the next time. */
@Composable
internal fun PickOrType(
    list: List<String>, english: Boolean, value: String, change: (String) -> Unit, modifier: Modifier, enabled: Boolean, label: (@Composable () -> Unit)?,
    supportingText: (@Composable () -> Unit)?, isError: Boolean, keyboardOptions: KeyboardOptions, keyboardActions: KeyboardActions,
) {
    var typed by remember { mutableStateOf("" to "") } // what was handed on, and the words in the box: they stay as the farmer writes them
    val text = if (value.isNotEmpty() && typed.first == value) typed.second else list.firstOrNull { it == value }?.let { t(it) } ?: value
    ComboBox(text, list.map { Choice(it, t(it)) }, pickOf(list, value), { new ->
        val v = if (english) list.firstOrNull { t(it).equals(new.trim(), ignoreCase = true) } ?: new else new
        typed = v to new; change(v)
    }, { c -> typed = "" to ""; change(if (english) c.id else c.words) }, modifier, enabled, label, { typed = "" to ""; change("") }, supportingText, isError, keyboardOptions, keyboardActions)
}

/** As [PickField], where anything not in the list can be typed too: then [chosen] is [other] and [typed] has the words. */
@Composable
internal fun PickOrName(label: String, chosen: String, typed: String, choices: List<Choice>, other: String, max: Int = 40, change: (id: String, typed: String) -> Unit) {
    val form = LocalForm.current
    ComboBox(if (chosen == other) typed else choices.firstOrNull { it.id == chosen }?.words.orEmpty(), choices, chosen, { new ->
        form.touch()
        val hit = choices.firstOrNull { it.words.equals(new.trim(), ignoreCase = true) || it.id.equals(new.trim(), ignoreCase = true) }
        if (hit != null && new == new.trim()) change(hit.id, "") else change(other, new.take(max))
    }, { form.touch(); change(it.id, "") }, Modifier.fillMaxWidth(), label = { Text(label) })
}

// Which list each written answer has. The same names are used on the forms and when an entry is corrected.
internal val hiveKeys = mapOf("brood_frames" to "frames0", "honey_frames" to "frames0", "queen_cells" to "count0", "varroa" to "count0", "honey_kg" to "kg_day", "wax_kg" to "kg_day", "pollen_kg" to "kg_day", "propolis_g" to "weight_g",
    "qty_kg" to "kg_day", "withdrawal_days" to "days0", "pests" to "bee_pests", "disease" to "bee_disease", "product" to "bee_treatment", "mark" to "queen_mark", "site" to "site")
internal val keptKeys = mapOf("cause" to "death_cause", "buyer" to "buyer", "dose" to "dose", "sire_note" to "sire_note", "site" to "site", "mark" to "queen_mark", "pests" to "bee_pests", "for" to "fed_to", "qty" to "kg_day", "qty_kg" to "kg_day",
    "kg" to "kg_day", "honey_kg" to "kg_day", "wax_kg" to "kg_day", "litres" to "litres", "weight_kg" to "kg_one", "avg_weight_g" to "weight_g", "sample_weight_g" to "weight_g", "sample_count" to "count", "count" to "count",
    "eggs_set" to "eggs", "fertile" to "eggs", "withdrawal_days" to "days0")
internal val waterKeys = mapOf("temp_c" to "temp", "temp" to "temp", "ph" to "ph", "do_mg_l" to "oxygen", "ammonia" to "ammonia", "nitrite" to "nitrite")
internal val sayKeys = mapOf("sale" to "count", "birth" to "young", "hatch" to "count", "watering" to "litres", "milk" to "litres", "eggs" to "eggs", "death" to "count", "weight" to "kg_one", "feed" to "kg_day")
internal val ownKeys = mapOf("hatch_pct" to "percent", "young_born" to "young")
