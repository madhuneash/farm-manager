package app.farmmanager

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import org.json.JSONObject

/** The services that can take a background away. Claude looks at pictures but can't edit them. */
internal val pictureServices = listOf(AiService.Gemini, AiService.OpenAI)

/**
 * The farmer's own key for cutting products out of photos. The laptop does the cutting, so the key is sent to it over the
 * paired link and kept there, encrypted. Nothing but the paid button uses it.
 */
@Composable
internal fun PictureKey(m: AppModel, saved: () -> Unit = {}) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var now by remember { mutableStateOf<JSONObject?>(null) }
    var service by remember { mutableStateOf(AiService.Gemini) }
    var key by remember(service) { mutableStateOf("") }
    var limit by remember(now) { mutableStateOf((now?.optInt("limit") ?: 50).toString()) }
    var problem by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    fun send(method: String, body: JSONObject?, then: () -> Unit = {}) { scope.launch {
        busy = true; problem = ""
        val r = m.shopSend(method, "/picture-key", body)
        busy = false
        if (r.has("error")) { problem = r.s("error"); return@launch }
        now = r; key = ""
        if (method != "GET") { if (m.shop.markets != null) m.marketSend("GET", "/markets"); then() }
    } }
    LaunchedEffect(Unit) { send("GET", null) }
    fun save(k: String) = send("PUT", JSONObject().put("provider", service.id).put("key", k).put("limit", limit.toIntOrNull() ?: 0), saved)

    @Composable fun limitBox() {
        InputField(limit, { limit = it.filter(Char::isDigit).take(4) }, label = { Text(t("Pictures a month")) }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.fillMaxWidth())
        Text(t("The most it may make. 0 = no limit."), fontSize = 12.sp, color = Muted)
    }

    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(t("Cuts a product out of its photo and puts it on white. Your laptop can do this free; a key is for photos it gets wrong, or when it is short of memory."), fontSize = 13.sp, color = Muted)
        val have = pictureServices.firstOrNull { it.id == now?.s("provider") }
        if (have != null) {
            Text("✅ " + t("A %s key is saved on your laptop.").format(have.label), fontWeight = FontWeight.Bold)
            Text(t("Paid pictures this month") + ": " + now!!.optInt("used") + (if (now!!.optInt("limit") > 0) " / ${now!!.optInt("limit")}" else ""), fontSize = 13.sp)
        } else if (now != null) Segments(pictureServices, service, listOf({ it.label }), { if (!busy) service = it })
        if (have != null) limitBox()
        if (have != null) ButtonRow {
            GhostButton({ send("PUT", JSONObject().put("key", "").put("limit", limit.toIntOrNull() ?: 0)) }, enabled = !busy && limit.toIntOrNull() != now!!.optInt("limit")) { ButtonText(t("Save limit")) }
            GhostButton({ send("DELETE", null) }, enabled = !busy) { ButtonText(t("Remove key")) }
        } else if (now != null) {
            InputField(key, { key = it }, label = { Text(t("Key from %s").format(service.keys)) }, singleLine = true, visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth())
            if (key.isNotBlank() && !service.looksValid(key)) Text(t("This doesn't look like a %s key").format(service.label), fontSize = 12.sp, color = Bad)
            limitBox()
            PopButton({ save(key) }, enabled = service.looksValid(key) && !busy, modifier = Modifier.fillMaxWidth()) { ButtonText(t("Check and save")) }
            if (AiKey.has(ctx, service)) GhostButton({ AiKey.read(ctx, service)?.let { save(it) } }, enabled = !busy, modifier = Modifier.fillMaxWidth()) { ButtonText(t("Use the %s key saved on this phone").format(service.label), t("Use this phone's key")) }
            Text(t(if (service == AiService.Gemini) "Gemini needs billing turned on for pictures. About 3 US cents each." else "OpenAI may ask you to verify your organization first. It bills you for each picture."), fontSize = 12.sp, color = Muted)
        }
        if (busy) Text(t("Working…"), color = Muted)
        if (problem.isNotEmpty()) Text("⚠️ $problem", color = Bad)
        Text(t("The key is sent to your paired laptop and kept there, encrypted. It is used only when you press the paid button, and the photo then goes to that service."), fontSize = 12.sp, color = Muted)
    }
}

/** The same, opened from a photo. */
@Composable
internal fun PictureKeySheet(m: AppModel, close: () -> Unit) = FormSheet(close, title = { Text("☁️ " + t("Key for cutting out photos")) }, confirmButton = {}, dismissButton = { TextButton(close) { ButtonText(t("Close")) } },
    text = { Column(Modifier.verticalScroll(rememberScrollState())) { PictureKey(m, close) } })
