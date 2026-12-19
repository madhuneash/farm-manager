package app.farmmanager

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.text.NumberFormat
import java.util.Currency
import org.json.JSONArray
import org.json.JSONObject

private val Leaf = Color(0xFF3E7B27)
private val CardBg = Color(0xF2FFFFFF)

// ---------------------------------------------------------------- scene

/** Sky, a bobbing sun, drifting clouds and rolling hills, like the web app's background. */
@Composable
fun FarmScene() {
    val t = rememberInfiniteTransition(label = "scene")
    val drift by t.animateFloat(0f, 1f, infiniteRepeatable(tween(60_000, easing = LinearEasing)), label = "clouds")
    val bob by t.animateFloat(0f, 1f, infiniteRepeatable(tween(4_000), RepeatMode.Reverse), label = "sun")
    val sway by t.animateFloat(-1f, 1f, infiniteRepeatable(tween(3_000), RepeatMode.Reverse), label = "grass")
    Canvas(Modifier.fillMaxSize()) {
        val w = size.width
        val h = size.height
        drawRect(Brush.verticalGradient(listOf(Color(0xFF9FD3F5), Color(0xFFDDF0FB), Color(0xFFEAF4DF))))
        drawCircle(Color(0xFFFFD54F), radius = w * 0.09f, center = Offset(w * 0.8f, h * 0.12f + bob * 12f))
        drawCircle(Color(0x33FFD54F), radius = w * 0.15f, center = Offset(w * 0.8f, h * 0.12f + bob * 12f))
        for (i in 0..2) {
            val x = ((drift + i / 3f) % 1f) * (w + 300f) - 150f
            val y = h * (0.08f + i * 0.07f)
            for ((dx, r) in listOf(0f to 34f, 40f to 44f, 85f to 30f)) drawCircle(Color(0xE6FFFFFF), r, Offset(x + dx, y))
        }
        val far = Path().apply {
            moveTo(0f, h * 0.72f)
            cubicTo(w * 0.3f, h * 0.62f, w * 0.6f, h * 0.7f, w, h * 0.64f)
            lineTo(w, h); lineTo(0f, h); close()
        }
        drawPath(far, Color(0xFF9CCB6E))
        val near = Path().apply {
            moveTo(0f, h * 0.82f)
            cubicTo(w * 0.35f, h * 0.74f + sway * 4f, w * 0.7f, h * 0.86f, w, h * 0.78f)
            lineTo(w, h); lineTo(0f, h); close()
        }
        drawPath(near, Color(0xFF6DB24A))
    }
}

// ---------------------------------------------------------------- sign in

@Composable
fun SignInScreen(m: AppModel) {
    var address by rememberSaveable { mutableStateOf(m.server.ifEmpty { "http://" }) }
    var email by rememberSaveable { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    Box(Modifier.fillMaxSize()) {
        FarmScene()
        Column(Modifier.fillMaxSize().statusBarsPadding().padding(24.dp), verticalArrangement = Arrangement.Center) {
            Text("🌾 Farm Manager", fontSize = 30.sp, fontWeight = FontWeight.Bold, color = Color(0xFF234D12))
            Text("Sign in to your farm's server", color = Color(0xFF3A5A2A))
            Spacer(Modifier.height(16.dp))
            Card(colors = CardDefaults.cardColors(containerColor = CardBg)) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(address, { address = it; m.error = null }, label = { Text("Server address") }, singleLine = true,
                        supportingText = { Text("e.g. http://192.168.1.20:8080 at home, or https://your-farm.example") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(email, { email = it }, label = { Text("Email") }, singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(password, { password = it }, label = { Text("Password") }, singleLine = true,
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password), modifier = Modifier.fillMaxWidth())
                    m.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                    Button({ m.signIn(address, email, password) }, enabled = !m.busy && email.isNotBlank() && password.isNotEmpty(),
                        modifier = Modifier.fillMaxWidth()) { Text(if (m.busy) "Signing in…" else "Sign in") }
                    Text("Your password is sent only to this server and never saved on the phone.", fontSize = 12.sp, color = Color.Gray)
                }
            }
        }
    }
}

// ---------------------------------------------------------------- main frame

@Composable
fun MainScreen(m: AppModel) {
    val snack = remember { SnackbarHostState() }
    // Back closes an open animal, then returns to Today, before it leaves the app.
    BackHandler(enabled = m.animal != null) { m.closeAnimal() }
    BackHandler(enabled = m.animal == null && m.tab != Tab.Today) { m.openTab(Tab.Today) }
    LaunchedEffect(m.message) { m.message?.let { snack.showSnackbar(it); m.message = null } }
    LaunchedEffect(m.error) { m.error?.let { snack.showSnackbar(it); m.error = null } }
    Box(Modifier.fillMaxSize()) {
        FarmScene()
        Scaffold(
            containerColor = Color.Transparent,
            snackbarHost = { SnackbarHost(snack) },
            topBar = { TopBar(m) },
            bottomBar = {
                NavigationBar(containerColor = CardBg) {
                    Tab.entries.forEach { t ->
                        NavigationBarItem(selected = m.tab == t, onClick = { m.openTab(t) },
                            icon = { Text(t.icon, fontSize = 20.sp) }, label = { Text(t.label) })
                    }
                }
            },
        ) { pad ->
            Box(Modifier.padding(pad).fillMaxSize()) {
                val open = m.animal
                when {
                    open != null -> AnimalScreen(m, open)
                    m.tab == Tab.Today -> TodayScreen(m)
                    m.tab == Tab.Animals -> AnimalsScreen(m)
                    m.tab == Tab.Plants -> PlantsScreen(m)
                    m.tab == Tab.Crops -> CropsScreen(m)
                }
                if (m.busy) CircularProgressIndicator(Modifier.align(Alignment.TopCenter).padding(8.dp), color = Leaf)
            }
        }
    }
}

@Composable
private fun TopBar(m: AppModel) {
    var menu by remember { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).clickable(enabled = m.farms.size > 1) { menu = true }) {
            Text(m.farm?.name ?: "Farm Manager", fontSize = 20.sp, fontWeight = FontWeight.Bold, color = Color(0xFF234D12), maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (m.farms.size > 1) Text("Tap to switch farm ▾", fontSize = 12.sp, color = Color(0xFF3A5A2A))
            DropdownMenu(menu, { menu = false }) {
                m.farms.forEach { f -> DropdownMenuItem(text = { Text(f.name) }, onClick = { menu = false; m.pickFarm(f) }) }
            }
        }
        TextButton({ m.refresh() }) { Text("↻", fontSize = 22.sp) }
        TextButton({ m.signOut() }) { Text("Sign out") }
    }
}

// ---------------------------------------------------------------- helpers

private val speciesIcons = mapOf(
    "cow" to "🐄", "buffalo" to "🐃", "goat" to "🐐", "sheep" to "🐑", "pig" to "🐖", "horse" to "🐎", "rabbit" to "🐇",
    "chicken" to "🐔", "duck" to "🦆", "quail" to "🐦",
)

fun speciesIcon(id: String): String = speciesIcons[id] ?: "🐟"

fun speciesName(id: String): String = id.replace('_', ' ').replaceFirstChar { it.uppercase() }

/** An amount in minor units (paise, pence) shown in the farm's currency. */
fun money(minor: Long, code: String): String {
    val c = runCatching { Currency.getInstance(code) }.getOrNull()
    val digits = c?.defaultFractionDigits?.coerceAtLeast(0) ?: 2
    val f = NumberFormat.getCurrencyInstance().apply {
        c?.let { currency = it }
        maximumFractionDigits = digits
        minimumFractionDigits = if (minor % Math.pow(10.0, digits.toDouble()).toLong() == 0L) 0 else digits
    }
    return f.format(minor / Math.pow(10.0, digits.toDouble()))
}

fun <T> JSONArray?.list(pick: JSONArray.(Int) -> T): List<T> = if (this == null) emptyList() else (0 until length()).map { pick(it) }

private fun JSONObject.s(k: String) = if (isNull(k)) "" else optString(k)

@Composable
private fun Panel(title: String? = null, content: @Composable () -> Unit) {
    AnimatedVisibility(true, enter = fadeIn() + slideInVertically { it / 4 }) {
        Card(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp), colors = CardDefaults.cardColors(containerColor = CardBg)) {
            Column(Modifier.padding(14.dp)) {
                title?.let { Text(it, fontWeight = FontWeight.Bold, fontSize = 17.sp, color = Color(0xFF234D12)); Spacer(Modifier.height(6.dp)) }
                content()
            }
        }
    }
}

@Composable
private fun Empty(text: String) = Panel { Text(text, color = Color.Gray) }

// ---------------------------------------------------------------- Today

@Composable
fun TodayScreen(m: AppModel) {
    val d = m.dashboard ?: return Empty("Loading…")
    val currency = m.farm?.currency ?: "INR"
    LazyColumn {
        item {
            val counts = d.optJSONObject("counts")
            Panel("Animals") {
                val keys = counts?.keys()?.asSequence()?.toList()?.sorted().orEmpty()
                if (keys.isEmpty()) Text("No animals yet.", color = Color.Gray)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    keys.forEach { k ->
                        val c = counts!!.getJSONObject(k)
                        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.width(84.dp)) {
                            Text(speciesIcon(k), fontSize = 28.sp)
                            Text(c.optInt("total").toString(), fontWeight = FontWeight.Bold, fontSize = 18.sp)
                            Text(speciesName(k), fontSize = 12.sp, maxLines = 1)
                        }
                    }
                }
            }
        }
        d.optJSONObject("money")?.optJSONObject("totals")?.let { t ->
            item {
                Panel("Money, last 12 months") {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Stat("Income", money(t.optLong("income"), currency))
                        Stat("Running costs", money(t.optLong("running"), currency))
                        Stat("Profit", money(t.optLong("profit"), currency))
                    }
                }
            }
        }
        val tasks = d.optJSONArray("reminders").list { getJSONObject(it) }
        item { Panel("Today's tasks (${tasks.size})") { if (tasks.isEmpty()) Text("Nothing due. 🌤️", color = Color.Gray) } }
        items(tasks) { r ->
            val icon = when (r.s("level")) { "alert" -> "🔴"; "warn" -> "🟠"; else -> "🟢" }
            Panel {
                Row {
                    Text(icon)
                    Spacer(Modifier.width(8.dp))
                    Column {
                        Text(r.s("title"))
                        val days = r.optInt("days_left")
                        Text(whenDue(days), fontSize = 12.sp, color = Color.Gray)
                    }
                }
            }
        }
    }
}

@Composable
private fun Stat(label: String, value: String) = Column {
    Text(value, fontWeight = FontWeight.Bold)
    Text(label, fontSize = 12.sp, color = Color.Gray)
}

// ---------------------------------------------------------------- Animals

@Composable
fun AnimalsScreen(m: AppModel) {
    var q by rememberSaveable { mutableStateOf(m.query) }
    var eggsFor by remember { mutableStateOf<JSONObject?>(null) }
    LazyColumn {
        item {
            Row(Modifier.padding(horizontal = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(q, { q = it }, label = { Text("Tag, ear tag or name") }, singleLine = true, modifier = Modifier.weight(1f),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search), keyboardActions = KeyboardActions(onSearch = { m.search(q) }))
                Spacer(Modifier.width(8.dp))
                FilledTonalButton({ m.search(q) }) { Text("Find") }
            }
        }
        val needle = m.query.trim().lowercase()
        val batches = m.batches.list { getJSONObject(it) }.filter { it.s("status") != "closed" }
            .filter { needle.isEmpty() || it.s("tag").lowercase().contains(needle) || it.s("name").lowercase().contains(needle) }
        val animals = m.animals.list { getJSONObject(it) }
        if (m.animals != null && animals.isEmpty() && (needle.isEmpty() || batches.isEmpty())) item { Empty(if (m.query.isBlank()) "No animals tracked one by one yet." else "No animal matches \"${m.query}\".") }
        items(animals) { a ->
            Panel {
                Row(Modifier.fillMaxWidth().clickable { m.openAnimal(a.getString("id")) }, verticalAlignment = Alignment.CenterVertically) {
                    Text(speciesIcon(a.s("species_id")), fontSize = 28.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(listOf(a.s("tag"), a.s("nickname")).filter { it.isNotEmpty() }.joinToString(" · "), fontWeight = FontWeight.Bold)
                        Text(listOf(a.s("breed"), a.s("sex"), a.s("status"), a.s("location_code")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 13.sp, color = Color.Gray)
                    }
                    Text("›", fontSize = 22.sp, color = Color.Gray)
                }
            }
        }
        if (batches.isNotEmpty()) item { Panel("Flocks and fish batches") {} }
        items(batches) { b ->
            Panel {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(speciesIcon(b.s("species_id")), fontSize = 28.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text("${b.s("tag")} · ${b.s("name")}".trimEnd(' ', '·'), fontWeight = FontWeight.Bold)
                        Text("${b.optInt("live_count")} alive · ${b.s("stage").replace('_', ' ')}", fontSize = 13.sp, color = Color.Gray)
                    }
                    if (b.s("species_id") in setOf("chicken", "duck", "quail")) FilledTonalButton({ eggsFor = b }) { Text("🥚 Eggs") }
                }
            }
        }
    }
    eggsFor?.let { b ->
        QtyDialog("Eggs collected today", "Number of eggs", { eggsFor = null }) { qty ->
            m.logProduction("batch", b.getString("id"), "eggs", qty, b.s("tag"))
        }
    }
}

@Composable
fun AnimalScreen(m: AppModel, d: JSONObject) {
    val a = d.getJSONObject("animal")
    val currency = m.farm?.currency ?: "INR"
    var milk by remember { mutableStateOf(false) }
    LazyColumn {
        item {
            Row(Modifier.padding(horizontal = 8.dp)) { TextButton({ m.closeAnimal() }) { Text("‹ Back to animals") } }
            Panel {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(speciesIcon(a.s("species_id")), fontSize = 44.sp)
                    Spacer(Modifier.width(12.dp))
                    Column {
                        Text(a.s("tag"), fontWeight = FontWeight.Bold, fontSize = 20.sp)
                        if (a.s("nickname").isNotEmpty()) Text(a.s("nickname"), fontSize = 16.sp)
                        Text(a.s("status").replace('_', ' '), color = Leaf)
                    }
                }
                Spacer(Modifier.height(8.dp))
                Field("Breed", a.s("breed"))
                Field("Sex", a.s("sex"))
                Field("Born", a.s("dob") + if (a.optBoolean("dob_estimated")) " (estimated)" else "")
                Field("Shed", a.s("location_code"))
                Field("Mother", a.s("dam_tag"))
                Field("Father", a.s("sire_tag").ifEmpty { a.s("sire_note") })
                Field("Own ear tag", a.s("own_tag"))
                if (a.s("sex") == "female" && a.s("species_id") in setOf("cow", "buffalo", "goat", "sheep")) {
                    Spacer(Modifier.height(8.dp))
                    FilledTonalButton({ milk = true }) { Text("🥛 Record milk today") }
                }
            }
        }
        val wd = d.optJSONArray("withdrawals").list { getJSONObject(it) }
        if (wd.isNotEmpty()) item {
            Panel("⚠️ Withdrawal periods") {
                wd.forEach { Text("No ${it.s("product")} until ${it.s("until")} (${it.s("reason")})") }
            }
        }
        d.optJSONObject("money")?.let { mo ->
            item {
                Panel("Money") {
                    Field("Spent on it", money(mo.optLong("direct_cost"), currency))
                    Field("Share of shared costs", money(mo.optLong("shared_cost"), currency))
                    Field("Earned", money(mo.optLong("direct_income"), currency))
                    Field("Net", money(mo.optLong("net"), currency))
                }
            }
        }
        val kids = d.optJSONArray("offspring").list { getJSONObject(it) }
        if (kids.isNotEmpty()) item { Panel("Offspring (${kids.size})") { kids.forEach { Text("${it.s("tag")} ${it.s("nickname")} · ${it.s("sex")} · born ${it.s("dob")}") } } }
        val events = d.optJSONArray("events").list { getJSONObject(it) }.filter { it.isNull("voided_at") }
        item { Panel("History") { if (events.isEmpty()) Text("Nothing recorded yet.", color = Color.Gray) } }
        items(events.take(30)) { e ->
            Panel {
                val (title, detail) = describeEvent(e)
                Text("${e.s("date")} · $title", fontWeight = FontWeight.Bold)
                if (detail.isNotEmpty()) Text(detail, fontSize = 13.sp, color = Color.Gray)
            }
        }
    }
    if (milk) QtyDialog("Milk today", "Litres", { milk = false }) { qty -> m.logProduction("animal", a.getString("id"), "milk", qty, a.s("tag")) }
}

@Composable
private fun Field(label: String, value: String) {
    if (value.isBlank()) return
    Row(Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Text(label, color = Color.Gray, modifier = Modifier.width(150.dp))
        Text(value)
    }
}

@Composable
private fun QtyDialog(title: String, label: String, dismiss: () -> Unit, save: (Double) -> Unit) {
    var text by remember { mutableStateOf("") }
    val qty = text.replace(',', '.').toDoubleOrNull()
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text(title) },
        text = {
            OutlinedTextField(text, { text = it }, label = { Text(label) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
        },
        confirmButton = { Button({ save(qty!!); dismiss() }, enabled = qty != null && qty > 0 && qty < 100_000) { Text("Save") } },
        dismissButton = { TextButton(dismiss) { Text("Cancel") } },
    )
}

// ---------------------------------------------------------------- Plants

@Composable
fun PlantsScreen(m: AppModel) {
    val d = m.plants ?: return Empty("Loading…")
    val plants = d.optJSONArray("plants").list { getJSONObject(it) }.filter { it.s("status") == "active" }
    val props = d.optJSONArray("propagations").list { getJSONObject(it) }.filter { it.s("stage") != "closed" }
    LazyColumn {
        item { Panel("House plants (${plants.size})") { if (plants.isEmpty()) Text("No house plants yet. Add them in the web app.", color = Color.Gray) } }
        items(plants) { p ->
            val s = p.optJSONObject("schedule")
            val status = s?.s("water_status").orEmpty()
            val name = p.s("nickname").ifEmpty { p.s("name") }
            Panel {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(p.s("icon").ifEmpty { "🪴" }, fontSize = 30.sp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(name, fontWeight = FontWeight.Bold)
                        Text(listOf(p.s("code"), p.s("room")).filter { it.isNotEmpty() }.joinToString(" · "), fontSize = 12.sp, color = Color.Gray)
                        Text(when (status) {
                            "due" -> "💧 Check the water today"
                            "unknown" -> "Log a watering to start its schedule"
                            "" -> "No care guide"
                            else -> "Water around ${s!!.s("next_water")}"
                        }, fontSize = 13.sp)
                        if (s?.s("feed_status") == "due") Text("🧪 Feed due", fontSize = 13.sp)
                        if (s?.s("light_match") == "too_dark") Text("🌥️ Wants more light", fontSize = 13.sp)
                    }
                    val thirsty = status == "due" || status == "unknown"
                    if (thirsty) Button({ m.water(p.getString("id"), name) }) { Text("💧 Watered") }
                    else FilledTonalButton({ m.water(p.getString("id"), name) }) { Text("💧") }
                }
            }
        }
        if (props.isNotEmpty()) item {
            Panel("Propagation batches") {
                props.forEach { pr ->
                    Text("${pr.s("code")} · ${pr.s("name")}: ${pr.optInt("rooted")} of ${pr.optInt("started")} rooted, ${pr.optInt("sellable")} ready to sell")
                }
            }
        }
    }
}

// ---------------------------------------------------------------- Crops

@Composable
fun CropsScreen(m: AppModel) {
    val plots = m.plots.list { getJSONObject(it) }
    if (m.plots == null) return Empty("Loading…")
    LazyColumn {
        item { Panel("Crop plots (${plots.size})") { if (plots.isEmpty()) Text("No plots yet. Add land and plots in the web app.", color = Color.Gray) } }
        items(plots) { p ->
            Panel {
                Row {
                    Text(p.s("icon").ifEmpty { "🌱" }, fontSize = 30.sp)
                    Spacer(Modifier.width(10.dp))
                    Column {
                        Text("${p.s("code")} · ${p.s("name").ifEmpty { p.s("crop_name") }}", fontWeight = FontWeight.Bold)
                        Text("${p.s("crop_name")} · ${"%,.0f".format(p.optDouble("area_m2"))} m² · ${p.s("status")}", fontSize = 13.sp, color = Color.Gray)
                        val stage = p.optJSONObject("stage")?.s("name").orEmpty()
                        if (p.optInt("day_of_crop") > 0) Text("Day ${p.optInt("day_of_crop")}${if (stage.isNotEmpty()) " · $stage" else ""}", fontSize = 13.sp)
                        p.optJSONObject("harvest")?.let { hv -> harvestLine(hv)?.let { Text("🧺 $it", fontSize = 13.sp) } }
                        if (p.s("next_water").isNotEmpty()) Text("💧 Next watering ${p.s("next_water")}, about ${"%,.0f".format(p.optDouble("water_l"))} L", fontSize = 13.sp)
                        if (p.optInt("due_doses") > 0) Text("🧪 ${p.optInt("due_doses")} fertilizer dose(s) due", fontSize = 13.sp)
                    }
                }
            }
        }
    }
}
