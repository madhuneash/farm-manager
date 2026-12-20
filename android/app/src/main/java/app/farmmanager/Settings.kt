package app.farmmanager

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.background
import android.content.Intent
import android.provider.Settings as AndroidSettings
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.material3.OutlinedTextField
import androidx.compose.runtime.remember
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** ⚙ Settings: sync with the laptop, the farm, notifications and about, each in its own tab. */
@Composable
fun SettingsScreen(m: AppModel) {
    var tab by rememberSaveable { mutableStateOf("Sync") }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Row(Modifier.padding(horizontal = 4.dp)) { TextButton({ m.back() }, modifier = Modifier.background(if (Look.pro) Look.card.copy(alpha = 0.9f) else Color.Transparent, RoundedCornerShape(50))) { Text("‹ " + t("Back")) } }
        Text("⚙️ " + t("Settings"), fontSize = 22.sp, fontWeight = FontWeight.Bold, color = Look.ink, modifier = Modifier.padding(horizontal = 16.dp))
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("Sync" to "⇅ Sync", "Farm" to "🏡 Farm", "AI" to "🤖 AI", "Look" to "🎨 Look", "Language" to "🌐 Language", "Alerts" to "🔔 Notifications", "About" to "ℹ️ About").forEach { (k, label) ->
                FilterChip(selected = tab == k, onClick = { tab = k }, colors = chipOnPhoto(), label = { Text(t(label)) })
            }
        }
        when (tab) {
            "Farm" -> FarmSection(m)
            "AI" -> AiSection(m)
            "Look" -> LookSection(m)
            "Language" -> LanguageSection(m)
            "Alerts" -> NotificationSection()
            "About" -> AboutSection()
            else -> SyncSection(m)
        }
        Spacer(Modifier.height(16.dp))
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
                OutlinedButton({ m.pickFarm(other) }, enabled = other.id != f?.id, modifier = Modifier.fillMaxWidth()) { Text(other.name) }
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
        OutlinedButton({ m.openFullApp("#/farm/settings") }, modifier = Modifier.fillMaxWidth()) { Text(if (placed) t("Change location") else t("Set the farm's location")) }
    }
    Panel("🗺️ " + t("Land, places and stock")) {
        val land = m.landInfo
        val unit = land?.optString("area_unit").orEmpty().ifEmpty { "acre" }
        val total = land?.optDouble("total_area_m2", 0.0) ?: 0.0
        Field(t("Total land"), if (total > 0) areaText(total, unit) else t("Not set"))
        if (total > 0) Field(t("In plots"), areaText(land!!.optDouble("used_area_m2", 0.0), unit) + " · " + t("%d plots").format(land.optInt("plot_count")))
        if (!canSetUp(m)) { AskManager("land, places and stock"); return@Panel }
        var form by remember { mutableStateOf("") }
        Spacer(Modifier.height(6.dp))
        OutlinedButton({ form = "land" }, modifier = Modifier.fillMaxWidth()) { Text("🗺️ " + if (total > 0) t("Change your land") else t("Set your land")) }
        OutlinedButton({ form = "plot" }, modifier = Modifier.fillMaxWidth()) { Text("🌱 " + t("Add a plot")) }
        OutlinedButton({ form = "place" }, modifier = Modifier.fillMaxWidth()) { Text("📍 " + t("Add a shed, pen, pond or tank")) }
        OutlinedButton({ form = "stock" }, modifier = Modifier.fillMaxWidth()) { Text("🌾 " + t("Add feed, medicine or other stock")) }
        when (form) {
            "land" -> LandDialog(m) { form = "" }
            "plot" -> PlotDialog(m) { form = "" }
            "place" -> PlaceDialog(m) { form = "" }
            "stock" -> StockDialog(m) { form = "" }
        }
    }
    Panel("🗂️ " + t("Past animals")) {
        Text(t("Animals and flocks that were sold, died, given away or removed, with their full history: breeding, vaccinations, treatments and money."), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(6.dp))
        OutlinedButton({ m.openPast() }, modifier = Modifier.fillMaxWidth()) { Text(t("Open past animals")) }
    }
    Panel(t("🧰 All features")) {
        Text(t("Add animals, record breeding, health, money, feed and stock, fish and water tests, crops and your team: the full Farm Manager, running on this phone."), fontSize = 13.sp, color = Muted)
        Spacer(Modifier.height(6.dp))
        Button({ m.openFullApp() }, modifier = Modifier.fillMaxWidth()) { Text(t("Open all features")) }
    }
}

@Composable
private fun AiSection(m: AppModel) {
    val ctx = LocalContext.current
    LaunchedEffect(Unit) { m.loadAi() }
    var hasKey by remember { mutableStateOf(AiKey.has(ctx)) }
    var key by remember { mutableStateOf("") }
    var nightly by remember { mutableStateOf(AiKey.nightly(ctx)) }
    var limit by remember { mutableStateOf(AiKey.limit(ctx).toString()) }
    Panel("🤖 " + t("Who does the checks")) {
        Field(t("Now"), when (m.aiName) {
            "Claude" -> "Claude (" + t("your API key") + ")"
            "" -> if (m.link != null) t("Your laptop, through sync") else t("Nobody yet")
            else -> m.aiName
        })
        m.aiUsage?.let { (n, cap) -> Field(t("Claude requests this month"), if (cap > 0) "$n / $cap" else "$n") }
        Spacer(Modifier.height(4.dp))
        Text(t("Disease alerts, free camps and schemes, crop advice, plant photos and finding animals' heads in photos need an AI. Use your laptop's local agent through sync, or your own Claude API key so the phone does it alone."), fontSize = 13.sp, color = Muted)
    }
    Panel("🔑 " + t("Claude API key")) {
        if (hasKey) {
            Text("✅ " + t("A key is saved on this phone."), fontWeight = FontWeight.Bold)
            Spacer(Modifier.height(6.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button({ m.testAi() }, enabled = !m.busy) { Text(t("Test connection")) }
                OutlinedButton({ m.setClaudeKey(""); hasKey = false }, enabled = !m.busy) { Text(t("Remove key")) }
            }
            m.aiTest?.let { Text(it, fontSize = 13.sp, color = Look.primary, modifier = Modifier.padding(top = 6.dp)) }
        } else {
            InputField(key, { key = it }, label = { Text(t("Key from console.anthropic.com")) }, singleLine = true,
                visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth())
            if (key.isNotBlank() && !AiKey.looksValid(key)) Text(t("Claude keys start with sk-ant-"), fontSize = 12.sp, color = Bad)
            Spacer(Modifier.height(6.dp))
            Button({ m.setClaudeKey(key); key = ""; hasKey = true }, enabled = AiKey.looksValid(key) && !m.busy, modifier = Modifier.fillMaxWidth()) { Text(t("Save key")) }
        }
        Spacer(Modifier.height(6.dp))
        Text(t("The key is encrypted on this phone, never synced or backed up, and only sent to Anthropic. Requests are billed to your Anthropic account: a night's check is two or three requests."), fontSize = 12.sp, color = Muted)
    }
    if (hasKey) Panel("🌙 " + t("Overnight check")) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(t("Check every night"), fontWeight = FontWeight.Bold)
                Text(t("While the phone is online, after 2 am. Turn off if your paired laptop already does it, or to check only when you press Check now."), fontSize = 12.sp, color = Muted)
            }
            Switch(nightly, { nightly = it; m.setAiOptions(it, limit.toIntOrNull() ?: 0) })
        }
        Spacer(Modifier.height(6.dp))
        InputField(limit, { limit = it.filter(Char::isDigit).take(4) }, label = { Text(t("Most requests a month (0 = no limit)")) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
        OutlinedButton({ m.setAiOptions(nightly, limit.toIntOrNull() ?: 0) }, enabled = !m.busy && limit.toIntOrNull() != AiKey.limit(ctx)) { Text(t("Save limit")) }
    }
}

@Composable
private fun LookSection(m: AppModel) {
    Panel(t("Look")) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(t("Professional look"), fontWeight = FontWeight.Bold, fontSize = 16.sp)
                Text(t("Plain colours and no moving background. Turn off for the animated farm look."), fontSize = 13.sp, color = Muted)
            }
            Switch(checked = Look.pro, onCheckedChange = { m.setLook(it) })
        }
        if (Look.pro && android.os.Build.VERSION.SDK_INT >= 31) Text(t("Its colours come from your phone's wallpaper."), fontSize = 13.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
        Spacer(Modifier.height(16.dp))
        Text(t("Light or dark"), style = MaterialTheme.typography.titleSmall)
        Spacer(Modifier.height(8.dp))
        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
            val modes = listOf("system" to "📱 " + t("Phone"), "light" to "☀️ " + t("Light"), "dark" to "🌙 " + t("Dark"))
            modes.forEachIndexed { i, (k, label) ->
                SegmentedButton(selected = Look.mode == k, onClick = { m.setTheme(k) }, shape = SegmentedButtonDefaults.itemShape(i, modes.size)) { Text(label, maxLines = 1) }
            }
        }
    }
}

@Composable
private fun LanguageSection(m: AppModel) {
    Panel(t("Language")) {
        L.languages.forEach { (code, name) ->
            FilterChip(selected = L.lang == code, onClick = { m.setLanguage(code) }, label = { Text(name, fontSize = 16.sp) }, modifier = Modifier.fillMaxWidth())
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
        OutlinedButton({
            ctx.startActivity(Intent(AndroidSettings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(AndroidSettings.EXTRA_APP_PACKAGE, ctx.packageName).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }, modifier = Modifier.fillMaxWidth()) { Text(t("Turn notifications on or off")) }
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
