package app.farmmanager

import androidx.compose.foundation.layout.requiredSize
import androidx.compose.ui.draw.clip
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.size
import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.Image
import android.annotation.SuppressLint
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.foundation.layout.FlowRow

private val Dark: Color @Composable @ReadOnlyComposable get() = Look.ink
private val Soft: Color @Composable @ReadOnlyComposable get() = Muted

/** While the engine starts, or if it could not. */
@Composable
fun StartScreen(m: AppModel) {
    Box(Modifier.fillMaxSize()) {
        FarmScene()
        Column(Modifier.align(Alignment.Center).padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            AppLogo()
            Text("Farm Manager", fontSize = 30.sp, fontWeight = FontWeight.Bold, color = Dark)
            Spacer(Modifier.height(16.dp))
            if (m.phase == Phase.Failed) {
                Text(m.startError ?: "The app could not start.", color = MaterialTheme.colorScheme.error)
                Spacer(Modifier.height(12.dp))
                PopButton({ m.start() }) { ButtonText("Try again") }
            } else {
                CircularProgressIndicator(color = Dark)
                Spacer(Modifier.height(8.dp))
                Text("Opening your farm…", color = Soft)
            }
        }
    }
}

/** First run: bring the farm from the laptop, or start a new one on this phone. */
@Composable
fun SetupScreen(m: AppModel) {
    Box(Modifier.fillMaxSize()) {
        FarmScene()
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().imePadding().verticalScroll(rememberScrollState()).padding(24.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Spacer(Modifier.height(24.dp))
            AppLogo()
            Text("Farm Manager", fontSize = 30.sp, fontWeight = FontWeight.Bold, color = Dark)
            Text("Your farm is kept on this phone. Pair it with Farm Manager on your laptop and both keep a full copy, synced whenever they can reach each other.",
                color = Soft)
            Box(Modifier.fillMaxWidth().card()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("💻 Pair with my laptop", fontWeight = FontWeight.Bold, fontSize = 18.sp)
                    PairForm(m)
                }
            }
            Box(Modifier.fillMaxWidth().card()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("📱 Start on this phone only", fontWeight = FontWeight.Bold, fontSize = 18.sp)
                    Text("Make your account and farm here. You can pair with a laptop later; the farms then merge.", color = Muted, fontSize = 13.sp)
                    GhostButton({ m.openFullApp() }, modifier = Modifier.fillMaxWidth()) { ButtonText("Set up a new farm") }
                }
            }
        }
    }
}

/** Find the laptop, compare the fingerprint, type the code. */
@Composable
fun PairForm(m: AppModel) {
    var address by rememberSaveable { mutableStateOf("") }
    var code by rememberSaveable { mutableStateOf("") }
    val p = m.probe
    if (p == null) {
        Text(t("On the laptop, open Farm Manager, then ☰ More, then 📱 Phones, then Pair a phone. Type the Tailscale address it shows (100.…): with Tailscale on in this phone, it syncs at home and away."),
            fontSize = 13.sp, color = Muted)
        InputField(address, { address = it; m.error = null }, label = { Text("Laptop address") }, singleLine = true,
            placeholder = { Text("e.g. 100.101.102.103") },
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), modifier = Modifier.fillMaxWidth())
        m.error?.let { Text(it, color = MaterialTheme.colorScheme.error, fontSize = 13.sp) }
        PopButton({ m.findLaptop(address) }, enabled = !m.busy && address.isNotBlank(), modifier = Modifier.fillMaxWidth()) {
            ButtonText(if (m.busy) "Looking…" else "Find the laptop")
        }
    } else {
        Text("Found ${p.url.removePrefix("https://")}", fontWeight = FontWeight.Bold)
        Text("Check these characters match the laptop's screen. If they don't, stop: something else answered.", fontSize = 13.sp, color = Muted)
        Text(Api.fingerprintLines(p.fingerprint), fontFamily = FontFamily.Monospace, fontSize = 13.sp, color = Dark)
        InputField(code, { code = it.filter { c -> c.isDigit() }.take(8); m.error = null }, label = { Text("8-digit code from the laptop") },
            singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword), modifier = Modifier.fillMaxWidth())
        m.error?.let { Text(it, color = MaterialTheme.colorScheme.error, fontSize = 13.sp) }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            GhostButton({ m.cancelPairing() }, enabled = !m.busy) { ButtonText("Back") }
            PopButton({ m.pair(code) }, enabled = !m.busy && code.length == 8, modifier = Modifier.weight(1f)) {
                ButtonText(if (m.busy) "Pairing and copying…" else "They match: pair")
            }
        }
    }
}

/** Settings → Sync: when the phone last synced with the laptop, sync now, pair or unpair. */
@Composable
fun SyncSection(m: AppModel) {
    var confirm by rememberSaveable { mutableStateOf(false) }
    var moving by rememberSaveable { mutableStateOf(false) }
    var newAddress by rememberSaveable { mutableStateOf("") }
    Column(Modifier.fillMaxWidth().imePadding().padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Box(Modifier.fillMaxWidth().card()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("💻 " + t("Laptop sync"), fontWeight = FontWeight.Bold, fontSize = 18.sp)
                val l = m.link
                if (l == null) {
                    Text(t("Not paired. Everything you enter stays on this phone."), color = Soft)
                    HorizontalDivider()
                    PairForm(m)
                } else {
                    Text(t("Paired with %s").format(l.url.removePrefix("https://")))
                    Text(t("Last sync: %s").format(ago(l.lastSyncAt)), color = Soft)
                    if (l.lastError.isNotEmpty()) Text(t("Last try: %s").format(l.lastError), color = MaterialTheme.colorScheme.error, fontSize = 13.sp)
                    Text(t("The phone syncs when you open the app and about every 15 minutes while the laptop is reachable."), fontSize = 13.sp, color = Muted)
                    PopButton({ m.syncNow() }, enabled = !m.syncing, modifier = Modifier.fillMaxWidth()) {
                        ButtonText(if (m.syncing) t("Syncing…") else "⇅ " + t("Sync now"))
                    }
                    if (!l.url.contains("://100.")) Text(t("Paired over Wi-Fi: it syncs only at home. Switch to the laptop’s Tailscale address to sync anywhere."), fontSize = 13.sp, color = Soft)
                    if (!moving) {
                        TextButton({ moving = true; m.error = null }) { ButtonText("🔀 " + t("Change laptop address")) }
                    } else {
                        Text(t("The same laptop at another address, such as its Tailscale one (☰ More, then 📱 Phones on the laptop). No new code is needed."), fontSize = 13.sp, color = Muted)
                        InputField(newAddress, { newAddress = it; m.error = null }, label = { Text(t("Laptop address")) }, singleLine = true,
                            placeholder = { Text("e.g. 100.101.102.103") },
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), modifier = Modifier.fillMaxWidth())
                        m.error?.let { Text(it, color = MaterialTheme.colorScheme.error, fontSize = 13.sp) }
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            GhostButton({ moving = false; m.error = null }) { ButtonText(t("Cancel")) }
                            PopButton({ m.moveLaptop(newAddress) { moving = false; newAddress = "" } }, enabled = !m.busy && newAddress.isNotBlank()) {
                                ButtonText(if (m.busy) t("Looking…") else t("Switch"))
                            }
                        }
                    }
                    if (!confirm) {
                        TextButton({ confirm = true }) { ButtonText(t("Unpair this phone")) }
                    } else {
                        Text(t("Stop syncing? The farm stays on this phone and on the laptop."), fontSize = 13.sp)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            GhostButton({ confirm = false }) { ButtonText(t("Keep")) }
                            PopButton({ confirm = false; m.unpair() }) { ButtonText(t("Unpair")) }
                        }
                    }
                }
            }
        }
    }
}

/** The full web app, served by the engine on this phone and signed in as the phone's account. */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun FullAppScreen(m: AppModel) {
    var view by rememberSaveable { mutableStateOf<String?>(null) }
    var web: WebView? = null
    BackHandler {
        val w = web
        if (w != null && w.canGoBack()) w.goBack() else m.closeFullApp()
    }
    Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            TextButton({ m.closeFullApp() }) { ButtonText("Done") }
            Text("All features", fontWeight = FontWeight.Bold, color = Dark)
        }
        AndroidView(modifier = Modifier.fillMaxSize().imePadding(), factory = { ctx ->
            val base = m.engineUrl
            CookieManager.getInstance().apply {
                setAcceptCookie(true)
                m.sessionToken?.let { setCookie(base, "fm_session=$it; Path=/") } ?: setCookie(base, "fm_session=; Max-Age=0; Path=/")
                flush()
            }
            WebView(ctx).apply {
                layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                settings.javaScriptEnabled = true
                settings.domStorageEnabled = true
                webViewClient = object : WebViewClient() {
                    // Only the engine on this phone opens inside the app.
                    override fun shouldOverrideUrlLoading(v: WebView, r: WebResourceRequest): Boolean =
                        !r.url.toString().startsWith(base)
                }
                loadUrl(view ?: "$base/${m.fullAppPath}")
                web = this
            }
        }, update = { web = it })
    }
}

/** The app logo: a green sprout at sunrise over ploughed rows, on white. */
@Composable
internal fun AppLogo(size: Int = 96) {
    Box(Modifier.size(size.dp).clip(RoundedCornerShape((size * 0.22f).dp)).background(Color.White), contentAlignment = Alignment.Center) {
        Image(painterResource(R.mipmap.ic_launcher_fg), contentDescription = null, modifier = Modifier.requiredSize((size * 1.5f).dp))
    }
}
