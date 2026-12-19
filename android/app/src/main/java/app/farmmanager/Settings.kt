package app.farmmanager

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
        Row(Modifier.padding(horizontal = 4.dp)) { TextButton({ m.back() }) { Text("‹ " + t("Back")) } }
        Text("⚙️ " + t("Settings"), fontSize = 22.sp, fontWeight = FontWeight.Bold, color = Look.ink, modifier = Modifier.padding(horizontal = 16.dp))
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp, vertical = 6.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("Sync" to "⇅ Sync", "Farm" to "🏡 Farm", "Look" to "🎨 Look", "Language" to "🌐 Language", "Alerts" to "🔔 Notifications", "About" to "ℹ️ About").forEach { (k, label) ->
                FilterChip(selected = tab == k, onClick = { tab = k }, label = { Text(t(label)) })
            }
        }
        when (tab) {
            "Farm" -> FarmSection(m)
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
    Panel("🗂️ " + t("Past animals")) {
        Text(t("Animals and flocks that were sold, died, given away or removed, with their full history: breeding, vaccinations, treatments and money."), fontSize = 13.sp, color = Color.Gray)
        Spacer(Modifier.height(6.dp))
        OutlinedButton({ m.openPast() }, modifier = Modifier.fillMaxWidth()) { Text(t("Open past animals")) }
    }
    Panel(t("🧰 All features")) {
        Text(t("Add animals, record breeding, health, money, feed and stock, fish and water tests, crops and your team: the full Farm Manager, running on this phone."), fontSize = 13.sp, color = Color.Gray)
        Spacer(Modifier.height(6.dp))
        Button({ m.openFullApp() }, modifier = Modifier.fillMaxWidth()) { Text(t("Open all features")) }
    }
}

@Composable
private fun LookSection(m: AppModel) {
    Panel(t("Look")) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(t("Professional look"), fontWeight = FontWeight.Bold, fontSize = 16.sp)
                Text(t("Plain colours and no moving background. Turn off for the animated farm look."), fontSize = 13.sp, color = Color.Gray)
            }
            Switch(checked = Look.pro, onCheckedChange = { m.setLook(it) })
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
        Text(t("Buttons, headings and labels change. Names, notes, care advice and alerts stay as they were written."), fontSize = 13.sp, color = Color.Gray)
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
        Text(t("Nothing is shown between 10 pm and 6 am."), fontSize = 13.sp, color = Color.Gray)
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
        Text(t("Your farm's records are kept on this phone and on your laptop, and nowhere else. Open source: github.com/madhuneash/farm-manager"), fontSize = 13.sp, color = Color.Gray)
    }
}
