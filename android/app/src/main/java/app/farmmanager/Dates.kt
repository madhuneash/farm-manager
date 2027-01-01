package app.farmmanager

import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.unit.Density
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.Alignment
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.material3.Surface
import androidx.compose.material3.DatePickerDefaults
import androidx.compose.material3.BasicAlertDialog
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DisplayMode
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.SelectableDates
import androidx.compose.material3.Text
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter

/** The farm's own clock, so "today" is the farm's day even while the phone is in another country. */
@Volatile private var farmZone: ZoneId? = null
fun useFarmZone(name: String) { farmZone = runCatching { ZoneId.of(name) }.getOrNull() }
fun farmClock(): ZoneId = farmZone ?: ZoneId.systemDefault()
fun farmToday(): LocalDate = LocalDate.now(farmClock())
fun farmNow(): java.time.LocalDateTime = java.time.LocalDateTime.now(farmClock())

/** "18 Dec", with the year when it isn't this year. */
fun dayText(iso: String, today: LocalDate = farmToday()): String = runCatching {
    val d = LocalDate.parse(iso)
    d.format(DateTimeFormatter.ofPattern(if (d.year == today.year) "d MMM" else "d MMM yyyy", L.locale))
}.getOrDefault(iso)

/**
 * When something happened: Today, Yesterday, or any day from a calendar, so a week's entries can be made in one
 * sitting. With [optional] nothing is chosen at first, and tapping the chosen day clears it. Days still to come
 * can be picked only with [future]. [days] replaces the two usual days, for a form that offers more of them.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DateField(label: String, value: String, change: (String) -> Unit, optional: Boolean = false, future: Boolean = false, days: List<Pair<LocalDate, String>>? = null) {
    var open by remember { mutableStateOf(false) }
    val today = farmToday()
    val quick = days ?: if (optional) emptyList() else listOf(today to t("Today"), if (future) today.plusDays(1) to t("Tomorrow") else today.minusDays(1) to t("Yesterday"))
    val other = value.isNotEmpty() && quick.none { it.first.toString() == value }
    Column {
        Text(label, fontSize = 13.sp, color = Muted)
        ChipRow {
            quick.forEach { (d, l) -> PickChip(value == d.toString(), { change(d.toString()) }, label = { ChipText(l) }) }
            PickChip(other, { open = true }, label = { ChipText("📅 " + if (other) dayText(value) else t("Choose a day")) })
            if (optional && other) PickChip(false, { change("") }, label = { ChipText("✕ " + t("Clear")) })
        }
    }
    if (!open) return
    val start = runCatching { LocalDate.parse(value) }.getOrDefault(today)
    val last = if (future) today.plusYears(5) else today
    val state = rememberDatePickerState(
        initialSelectedDateMillis = start.atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli(), yearRange = 1970..last.year,
        initialDisplayMode = if (isCramped() || isShort()) DisplayMode.Input else DisplayMode.Picker, // the calendar needs a tall screen
        selectableDates = object : SelectableDates {
            override fun isSelectableDate(utcTimeMillis: Long) = !dayOf(utcTimeMillis).isAfter(last)
            override fun isSelectableYear(year: Int) = year <= last.year
        },
    )
    // The calendar is always 360dp wide: on a narrower phone the whole of it is drawn a little smaller, so no button runs off the side.
    val shrink = (LocalConfiguration.current.screenWidthDp / 376f).coerceAtMost(1f)
    BasicAlertDialog({ open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        val d = LocalDensity.current
        CompositionLocalProvider(LocalDensity provides Density(d.density * shrink, d.fontScale)) {
            Surface(Modifier.width(360.dp), shape = DatePickerDefaults.shape, color = DatePickerDefaults.colors().containerColor) {
                Column {
                    Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) { DatePicker(state, title = null, showModeToggle = !isShort()) }
                    FlowRow(Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, bottom = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End)) {
                        TextButton({ open = false }) { ButtonText(t("Cancel")) }
                        TextButton({ state.selectedDateMillis?.let { change(dayOf(it).toString()) }; open = false }, enabled = state.selectedDateMillis != null) { ButtonText(t("Choose")) }
                    }
                }
            }
        }
    }
}

private fun dayOf(millis: Long): LocalDate = Instant.ofEpochMilli(millis).atZone(ZoneOffset.UTC).toLocalDate()
