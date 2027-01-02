package app.farmmanager

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

/** First run, one question at a time: the language, then a new farm here or the one on the computer. No email or password. */
@Composable
fun SetupScreen(m: AppModel) {
    var step by rememberSaveable { mutableIntStateOf(0) }
    var pairing by rememberSaveable { mutableStateOf(false) }
    var name by rememberSaveable { mutableStateOf("") }
    var country by rememberSaveable { mutableStateOf("") }
    var picked by rememberSaveable { mutableStateOf(listOf<String>()) }
    LaunchedEffect(Unit) { m.loadSetup() }
    val meta = m.setupMeta
    LaunchedEffect(meta) { if (country.isEmpty() && meta != null) country = guessCountry(meta, java.util.TimeZone.getDefault().id, java.util.Locale.getDefault().country) }
    BackHandler(step > 0 || pairing) { if (pairing) { pairing = false; m.cancelPairing() } else step-- }
    Box(Modifier.fillMaxSize()) {
        FarmScene()
        Column(Modifier.align(Alignment.TopCenter).widthIn(max = 560.dp).fillMaxSize().statusBarsPadding().navigationBarsPadding().imePadding().verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                AppLogo(56)
                Text("Farm Manager", fontSize = 26.sp, fontWeight = FontWeight.Bold)
            }
            Box(Modifier.fillMaxWidth().card()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    when {
                        pairing -> {
                            Head("💻 " + t("Bring my farm from the computer"))
                            PairForm(m)
                            if (m.probe == null) TextButton({ pairing = false; m.cancelPairing() }) { ButtonText(t("Back")) } // once the computer is found, the form has its own Back
                        }
                        step == 0 -> {
                            Head("English · தமிழ் · हिन्दी")
                            Segments(L.languages.map { it.first }, L.lang, listOf { l -> L.languages.first { it.first == l }.second }, { m.setLanguage(it) })
                            Text(t("Your farm is kept on this phone and works without internet."), color = Muted)
                            PopButton({ step = 1 }, Modifier.fillMaxWidth()) { ButtonText("🌱 " + t("Start my farm")) }
                            GhostButton({ pairing = true }, modifier = Modifier.fillMaxWidth()) { ButtonText("💻 " + t("My farm is on a computer"), "💻 " + t("On a computer")) }
                        }
                        step == 1 -> {
                            Head(t("What is your farm called?"))
                            InputField(name, { name = it.take(60) }, label = { Text(t("Farm name")) }, singleLine = true, modifier = Modifier.fillMaxWidth())
                            val lands = meta?.optJSONArray("countries").list { getJSONObject(it) }
                            if (lands.isNotEmpty()) PickField(t("Country"), country, lands.map { Choice(it.s("code"), it.s("name")) }) { country = it }
                            Steps({ step = 0 }, t("Next"), name.isNotBlank() && country.isNotEmpty()) { step = 2 }
                        }
                        else -> {
                            Head(t("What do you keep?"))
                            Text(t("Choose any, or none. Crops, house plants and bees are always there. You can change this later."), color = Muted, fontSize = 14.sp)
                            val all = meta?.optJSONArray("species").list { getJSONObject(it) }
                            for ((kind, title) in listOf("livestock" to "Livestock", "poultry" to "Poultry", "fish_edible" to "Fish to eat", "fish_ornamental" to "Ornamental fish")) {
                                val some = all.filter { it.s("category") == kind }
                                if (some.isEmpty()) continue
                                MicroHeader(t(title))
                                ButtonRow {
                                    some.forEach { s ->
                                        val id = s.s("id"); val on = id in picked
                                        val tap = { picked = if (on) picked - id else picked + id }
                                        val mark = Modifier.semantics { selected = on; role = Role.Checkbox }
                                        if (on) PopButton(tap, mark) { ButtonText("✓ " + t(s.s("name"))) } else GhostButton(tap, mark) { ButtonText(speciesIcon(id) + " " + t(s.s("name"))) }
                                    }
                                }
                            }
                            m.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                            Steps({ step = 1 }, if (m.busy) t("One moment…") else t("Open my farm"), !m.busy) { m.startFarm(name.trim(), country, picked) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun Head(text: String) = Text(text, style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)

@Composable
private fun Steps(back: () -> Unit, next: String, ready: Boolean, go: () -> Unit) {
    Spacer(Modifier.height(4.dp))
    ButtonRow {
        GhostButton(back) { ButtonText(t("Back")) }
        PopButton(go, enabled = ready) { ButtonText(next) }
    }
}

/** The country of the phone's clock, else of its language; "" when the app doesn't list it. */
fun guessCountry(meta: JSONObject, zone: String, region: String): String {
    val known = meta.optJSONArray("countries").list { getJSONObject(it).s("code") }
    return listOf(meta.optJSONObject("zones")?.optString(zone).orEmpty(), region).firstOrNull { it.isNotEmpty() && it in known }.orEmpty()
}

/** Home of a farm with nothing in it yet: the first things to do, ticked off as they are done. */
@Composable
fun FirstSteps(m: AppModel, animals: Boolean, crops: Boolean) {
    val placed = m.landInfo?.let { !it.isNull("latitude") } ?: true // not known yet: say nothing
    if ((animals || crops) && placed || !canSetUp(m)) return
    var land by rememberSaveable { mutableStateOf(false) }
    Panel(t("First steps")) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            StepLine(animals, "🐾", t("Add your animals")) { m.openSpecies(null); Ui.start(if (canSetUp(m)) Quick.NewAnimal else null) }
            StepLine(crops, "🌱", t("Add a field or plot")) { m.openCrops("plots"); Ui.start(Quick.NewPlot) }
            StepLine(placed, "📍", t("Say where your farm is")) { land = true }
            Text(t("The place gives you the weather, watering advice and disease alerts near you."), fontSize = 13.sp, color = Muted)
        }
    }
    if (land) LandDialog(m, closing(m) { land = false })
}

@Composable
private fun StepLine(done: Boolean, icon: String, text: String, go: () -> Unit) {
    if (done) Text("✅ $text", color = Muted, modifier = Modifier.padding(vertical = 6.dp))
    else GhostButton(go, modifier = Modifier.fillMaxWidth()) { ButtonText("$icon $text") }
}

/** After pairing a phone that already had a farm: it may be the computer's farm, set up twice. */
@Composable
fun JoinBox(m: AppModel) {
    val (here, there) = m.joinAsk ?: return
    androidx.compose.material3.AlertDialog({}, title = { Text(t("Is this the same farm?")) },
        text = { Text(t("This phone had “%s” and the computer has “%s”. If they are the same farm, join them: everything you entered on both is kept in one farm.").format(here.name, there.name)) },
        confirmButton = { PopButton({ m.joinFarms(here, there) }, enabled = !m.busy) { ButtonText(t("Yes, join them"), t("Join")) } },
        dismissButton = { TextButton({ m.joinAsk = null }, enabled = !m.busy) { ButtonText(t("No, two farms")) } })
}
