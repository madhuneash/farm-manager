package app.farmmanager

import androidx.compose.material3.MaterialTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.background
import android.content.Intent
import android.provider.Settings as AndroidSettings
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.Switch
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.material3.OutlinedTextField
import androidx.compose.runtime.remember
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.layout.FlowRow

/** The tabs of Settings, each short enough to take in at a glance. */
internal val settingsParts = listOf("farm" to "Farm", "ai" to "Assistant", "look" to "Look", "sync" to "Sync", "alerts" to "Notifications", "about" to "About").map { (id, name) -> Part<Unit>(id, name, emptyList(), null) }

/** Settings, behind the gear: one tab for each group. */
@Composable
fun SettingsScreen(m: AppModel) {
    val open = settingsParts.shown("settings")
    Column(Modifier.fillMaxSize()) {
        PartTabs("settings", settingsParts, open)
        androidx.compose.runtime.key(open.id) {
            Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
                when (open.id) {
                    "farm" -> FarmSection(m)
                    "ai" -> AiSection(m)
                    "look" -> { LookSection(m); LanguageSection(m) }
                    "sync" -> SyncSection(m)
                    "alerts" -> NotificationSection()
                    else -> AboutSection()
                }
                Spacer(Modifier.height(16.dp))
            }
        }
    }
}

@Composable
private fun FarmSection(m: AppModel) {
    val f = m.farm
    Panel(t("This farm")) {
        Field(t("Farm"), f?.name.orEmpty())
        Field(t("Your role"), f?.role.orEmpty())
        Field(t("Currency"), f?.currency.orEmpty())
        if (m.farms.size > 1) {
            Spacer(Modifier.height(8.dp))
            Text(t("Switch farm"), fontWeight = FontWeight.Bold)
            m.farms.forEach { other ->
                GhostButton({ m.pickFarm(other) }, enabled = other.id != f?.id, modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText(other.name) }
            }
        }
    }
    LaunchedEffect(f?.id) { if (f != null) m.loadLand() }
    Panel("📍 " + t("Farm location")) {
        val land = m.landInfo
        val district = land?.optString("district").orEmpty()
        val placed = land != null && !land.isNull("latitude")
        Field(t("District"), district.ifEmpty { t("Not set") })
        Field(t("Exact location"), if (placed) "%.3f, %.3f".format(land!!.optDouble("latitude"), land.optDouble("longitude")) else t("Not set"))
        Text(t("Used for the weather, the watering plan, and disease alerts and government schemes near you."), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(6.dp))
        var landForm by remember { mutableStateOf(false) }
        if (landForm) LandDialog(m, closing(m) { landForm = false })
        if (!canSetUp(m)) AskManager("land, places and stock")
        else GhostButton({ landForm = true }, modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText(if (placed) t("Change location") else t("Set the farm's location")) }
    }
    Panel("🗺️ " + t("Your land")) {
        val land = m.landInfo
        val unit = land?.optString("area_unit").orEmpty().ifEmpty { "acre" }
        val total = land?.optDouble("total_area_m2", 0.0) ?: 0.0
        Field(t("Total land"), if (total > 0) areaText(total, unit) else t("Not set"))
        if (total > 0) Field(t("In plots"), areaText(land!!.optDouble("used_area_m2", 0.0), unit) + " · " + t("%d plots").format(land.optInt("plot_count")))
        if (!canSetUp(m)) { AskManager("land, places and stock"); return@Panel }
        var form by remember { mutableStateOf("") }
        Spacer(Modifier.height(6.dp))
        GhostButton({ form = "land" }, modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText("🗺️ " + if (total > 0) t("Change your land") else t("Set your land")) }
        when (form) {
            "land" -> LandDialog(m, closing(m) { form = "" })
        }
    }
    Panel(t("🧰 All features")) {
        Text(t("Add animals, record breeding, health, money, feed and stock, fish and water tests, crops and your team: the full Farm Manager, running on this phone."), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(6.dp))
        PopButton({ m.openFullApp() }, modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText(t("Open all features")) }
    }
}

@Composable
private fun AiSection(m: AppModel) {
    val ctx = LocalContext.current
    LaunchedEffect(Unit) { m.loadAi() }
    val service = m.aiService
    var key by remember(service) { mutableStateOf("") }
    var nightly by remember { mutableStateOf(AiKey.nightly(ctx)) }
    var limit by remember { mutableStateOf(AiKey.limit(ctx).toString()) }
    Panel("🤖 " + t("Who does the checks")) {
        Field(t("Now"), when (m.aiName) {
            "" -> if (m.link != null) t("Your laptop, through sync") else t("Nobody yet")
            in AiService.entries.map { it.label } -> m.aiName + " (" + t("your API key") + ")"
            else -> m.aiName
        })
        m.aiUsage?.let { (n, cap) -> Field(t("Paid requests this month"), if (cap > 0) "$n / $cap" else "$n") }
        Spacer(Modifier.height(4.dp))
        Text(t("Disease alerts, camps and schemes, prices, crop advice, photos and questions need an AI. Use your laptop's through sync, or a key of your own so the phone does it alone."), fontSize = 13.sp, color = Muted)
    }
    Panel("🔑 " + t("Your own AI key")) {
        Segments(AiService.entries.toList(), service, listOf({ it.label }), { if (!m.busy) m.pickAiService(it) })
        Spacer(Modifier.height(10.dp))
        if (m.aiHasKey) {
            Text("✅ " + t("A key is saved on this phone."), fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(8.dp))
            val names = (listOf(m.aiModel) + m.aiModels).filter { it.isNotEmpty() }.distinct()
            PickField(t("Model"), m.aiModel.ifEmpty { "-" }, listOf(Choice("-", t("Recommended"))) + names.map { Choice(it, it) }) { m.pickAiModel(if (it == "-") "" else it) }
            Spacer(Modifier.height(8.dp))
            ButtonRow {
                PopButton({ m.testAi() }, enabled = !m.busy) { ButtonText(t("Test connection")) }
                if (m.aiModels.isEmpty()) GhostButton({ m.findAiModels() }, enabled = !m.busy) { ButtonText(t("Show models")) }
                GhostButton({ m.removeAiKey() }, enabled = !m.busy) { ButtonText(t("Remove key")) }
            }
            m.aiTest?.let { Text(it, fontSize = 13.sp, color = Look.primary, modifier = Modifier.padding(top = 6.dp)) }
        } else {
            InputField(key, { key = it }, label = { Text(t("Key from %s").format(service.keys)) }, singleLine = true,
                visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth())
            if (key.isNotBlank() && !service.looksValid(key)) Text(t("This doesn't look like a %s key").format(service.label), fontSize = 12.sp, color = Bad)
            PopButton({ m.setAiKey(key) { key = "" } }, enabled = service.looksValid(key) && !m.busy, modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) { ButtonText(t("Check and save")) }
        }
        Spacer(Modifier.height(6.dp))
        Text(t("The key is encrypted on this phone, never synced or backed up, and only sent to %s, which bills you for the requests. A night's check is two or three.").format(service.label), fontSize = 12.sp, color = Muted)
        if (service == AiService.Gemini) Text(t("On Gemini's free plan, Google may use what is sent to improve its products."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 4.dp))
    }
    if (m.link != null && canSetUp(m)) Panel("☁️ " + t("Key for cutting out photos")) { PictureKey(m) }
    if (m.aiHasKey) Panel("🌙 " + t("Overnight check")) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(t("Check every night"), fontWeight = FontWeight.Bold)
                Text(t("While the phone is online, after 2 am. Turn off if your paired laptop already does it, or to check only when you press Check now."), fontSize = 12.sp, color = Muted)
            }
            Spacer(Modifier.width(12.dp))
            Switch(nightly, { nightly = it; m.setAiOptions(it, limit.toIntOrNull() ?: 0) })
        }
        Spacer(Modifier.height(6.dp))
        InputField(limit, { limit = it.filter(Char::isDigit).take(4) }, label = { Text(t("Most requests a month (0 = no limit)")) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth(), picks = "ai_limit")
        GhostButton({ m.setAiOptions(nightly, limit.toIntOrNull() ?: 0) }, enabled = !m.busy && limit.toIntOrNull() != AiKey.limit(ctx)) { ButtonText(t("Save limit")) }
    }
}

@Composable
private fun LookSection(m: AppModel) {
    Panel(t("Colours")) {
        val full = mapOf("silver" to "Navy & silver", "farm" to "Farm scene", "photos" to "My photos")
        val brief = mapOf("silver" to "Navy", "farm" to "Farm", "photos" to "Photos")
        Segments(Look.styles, Look.style, listOf({ t(full.getValue(it)) }, { t(brief.getValue(it)) }), { m.setLook(it) })
        Spacer(Modifier.height(8.dp))
        Text(t(when (Look.style) {
            "farm" -> "Leaf green, over a moving farm scene."
            "photos" -> "Your phone's wallpaper colours, over a slow show of your own animal photos."
            else -> "Deep navy and brushed silver, with a plain, still background."
        }), style = MaterialTheme.typography.bodyMedium, color = Muted)
        Spacer(Modifier.height(16.dp))
        MicroHeader(t("Light or dark"))
        Spacer(Modifier.height(8.dp))
        val modes = mapOf("system" to "Phone", "dark" to "Dark", "light" to "Daylight")
        Segments(modes.keys.toList(), Look.mode, listOf { t(modes.getValue(it)) }, { m.setTheme(it) })
    }
}

@Composable
private fun LanguageSection(m: AppModel) {
    Panel(t("Language")) {
        ChipRow {
            L.languages.forEach { (code, name) -> PickChip(selected = L.lang == code, onClick = { m.setLanguage(code) }, label = { ChipText(name) }) }
        }
        Spacer(Modifier.height(6.dp))
        Text(t("Buttons, headings and labels change. Names, notes, care advice and alerts stay as they were written."), fontSize = 13.sp, color = Muted)
    }
}

@Composable
private fun NotificationSection() {
    val ctx = LocalContext.current
    Panel(t("What the phone tells you")) {
        Text(t("🌅 A farm update each morning from 6 am: disease alerts near the farm, free camps and government schemes found overnight, and vaccines due."), fontSize = 14.sp)
        Spacer(Modifier.height(4.dp))
        Text(t("💧 The morning watering plan for your crop plots, and when rain means skipping."), fontSize = 14.sp)
        Spacer(Modifier.height(4.dp))
        Text(t("Nothing is shown between 10 pm and 6 am."), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(8.dp))
        GhostButton({
            ctx.startActivity(Intent(AndroidSettings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(AndroidSettings.EXTRA_APP_PACKAGE, ctx.packageName).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }, modifier = Modifier.fillMaxWidth()) { ButtonText(t("Turn notifications on or off")) }
    }
}

@Composable
private fun AboutSection() {
    val ctx = LocalContext.current
    val version = runCatching { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName }.getOrNull().orEmpty()
    Panel(t("Farm Manager")) {
        Field(t("Version"), version)
        Text(t("Your farm's records are kept on this phone and on your laptop, and nowhere else. Open source: github.com/madhuneash/farm-manager"), fontSize = 13.sp, color = Muted)
    }
}
