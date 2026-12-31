package app.farmmanager

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExposedDropdownMenu
import androidx.compose.material3.ExposedDropdownMenuAnchorType
import androidx.compose.material3.ExposedDropdownMenuBox
import androidx.compose.material3.ExposedDropdownMenuDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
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
 * A drop-down of usual answers. "Other" opens a box under it to type anything else, and what was typed is in the list
 * the next time.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun PickOrType(
    list: List<String>, english: Boolean, value: String, change: (String) -> Unit, modifier: Modifier, enabled: Boolean, label: (@Composable () -> Unit)?,
    supportingText: (@Composable () -> Unit)?, isError: Boolean, keyboardOptions: KeyboardOptions, keyboardActions: KeyboardActions,
) {
    val hit = pickOf(list, value)
    var other by rememberSaveable { mutableStateOf(false) }
    var typeNow by remember { mutableStateOf(false) }
    var open by remember { mutableStateOf(false) }
    val typing = other || value.isNotBlank() && hit == null
    val focus = remember { FocusRequester() }
    Column(modifier, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        ExposedDropdownMenuBox(open, { if (enabled) open = it }) {
            InputField(if (typing) t("Other") else hit?.let { t(it) }.orEmpty(), {}, Modifier.fillMaxWidth().menuAnchor(ExposedDropdownMenuAnchorType.PrimaryNotEditable), enabled = enabled, readOnly = true, label = label,
                singleLine = true, supportingText = if (typing) null else supportingText, isError = isError && !typing, trailingIcon = { ExposedDropdownMenuDefaults.TrailingIcon(open) })
            ExposedDropdownMenu(open, { open = false }, shape = MaterialTheme.shapes.medium) {
                if (value.isNotBlank()) DropdownMenuItem({ Text(t("Leave empty"), color = Muted) }, { open = false; other = false; change("") })
                list.forEach { v ->
                    val on = !typing && v == hit
                    DropdownMenuItem({ Text(t(v), fontWeight = if (on) FontWeight.Bold else null) }, { open = false; other = false; change(if (english) v else t(v)) }, trailingIcon = if (on) { { Text("✓") } } else null)
                }
                HorizontalDivider()
                DropdownMenuItem({ Text("✏️ " + t("Other…"), fontWeight = FontWeight.SemiBold) }, { open = false; if (!typing) change(""); other = true; typeNow = true })
            }
        }
        if (typing) {
            InputField(value, { other = true; change(it) }, Modifier.fillMaxWidth().focusRequester(focus), enabled = enabled, label = { Text(t("Type it here")) }, singleLine = true, supportingText = supportingText, isError = isError,
                keyboardOptions = keyboardOptions, keyboardActions = keyboardActions)
            LaunchedEffect(typeNow) { if (typeNow) { runCatching { focus.requestFocus() }; typeNow = false } }
        }
    }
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
