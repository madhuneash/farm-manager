package app.farmmanager

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

private fun kgText(v: Double) = (if (v >= 10) Math.round(v).toString() else "%.1f".format(v)) + " kg"

private fun perDay(v: Double) = if (v < 1) "${Math.round(v * 1000)} g" else "%.1f kg".format(v)

/** Where one animal or flock is in its growth: the stage, its feed, the totals and the next change. */
@Composable
fun GrowthPanel(m: AppModel, id: String) {
    val g = m.growth.firstOrNull { it.s("subject_id") == id } ?: return
    val stage = g.optJSONObject("stage") ?: return
    val next = g.optJSONObject("next")
    val stages = g.optJSONArray("stages").list { getJSONObject(it) }
    val head = g.optInt("head")
    val total = { v: Double -> if (head > 1) t("%1\$s each (%2\$s for all %3\$d)").format(kgText(v), kgText(v * head), head) else kgText(v) }
    Panel("🌱 " + t("Growth and feed")) {
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            stages.forEach { s ->
                val now = s.s("id") == stage.s("id")
                Text(t(s.s("name")), fontSize = 11.sp, fontWeight = if (now) FontWeight.Bold else FontWeight.Normal,
                    color = if (now) Color.White else Color.DarkGray,
                    modifier = Modifier.weight(1f).background(if (now) Color(0xFF2E7D32) else Color(0x1A2E7D32), RoundedCornerShape(8.dp)).padding(vertical = 4.dp, horizontal = 2.dp))
            }
        }
        Spacer(Modifier.height(6.dp))
        val age = g.optInt("age_days")
        val ageText = when {
            g.optBoolean("in_stage") -> t("%d days in this stage").format(age)
            age < 60 -> t("%d days old").format(age)
            age < 730 -> t("%d weeks old").format(age / 7)
            else -> t("%s years old").format("%.1f".format(age / 365.0))
        }
        Text(t(stage.s("name")) + " · " + ageText, fontWeight = FontWeight.Bold)
        if (g.optBoolean("from_start")) Text(t("No hatch date: counted from the start date. Add it under Edit for exact advice."), fontSize = 12.sp, color = Color.Gray)
        Text("🍽️ " + stage.s("feed") + (if (stage.optDouble("kg_per_day") > 0) " · " + t("about %s each a day").format(perDay(stage.optDouble("kg_per_day"))) else ""), fontSize = 14.sp)
        val sk = g.optDouble("stage_kg")
        if (sk > 0) Text(t("Feed for this stage: about %s").format(total(sk)) +
            (g.optDouble("stage_left_kg").takeIf { it > 0 }?.let { ", " + t("about %s of it still to come").format(kgText(it * maxOf(head, 1))) } ?: ""), fontSize = 13.sp)
        val ck = g.optDouble("cycle_kg")
        if (ck > 0) Text(t("Feed to the %1\$s stage: about %2\$s").format(t(stages.last().s("name")).lowercase(), total(ck)), fontSize = 13.sp)
        if (next != null) {
            val days = g.optInt("days_to_next")
            Spacer(Modifier.height(4.dp))
            Text("🔁 " + (if (days <= 0) t("Due now") else t("In %1\$d days (%2\$s)").format(days, shortDay(g.s("next_on")))) + ": " + t(next.s("name")) + ". " +
                t("Switch to: %s").format(next.s("feed")) + ". " + t("Mix it in over 5–7 days."),
                fontSize = 13.sp, color = if (days <= 7) Color(0xFFB26A00) else Color.Unspecified)
        }
        if (stage.s("weight").isNotEmpty()) Text("⚖️ " + t("Typical weight: %s").format(stage.s("weight")), fontSize = 13.sp)
        stage.optJSONArray("care").list { getString(it) }.forEach { Text("• $it", fontSize = 13.sp) }
    }
}

/** Feed changes due in the next two weeks across the farm. */
@Composable
fun SwitchesPanel(m: AppModel) {
    val soon = m.growth.filter { it.optJSONObject("next") != null && it.optInt("days_to_next") <= 14 &&
        it.optJSONObject("next")?.s("feed") != it.optJSONObject("stage")?.s("feed") }.sortedBy { it.optInt("days_to_next") }
    if (soon.isEmpty()) return
    Panel("🔁 " + t("Feed changes coming up")) {
        soon.forEach { g ->
            val next = g.getJSONObject("next")
            val days = g.optInt("days_to_next")
            Row(Modifier.fillMaxWidth().clickable {
                m.open(if (g.s("subject_type") == "animal") Page.Animal(g.s("subject_id")) else Page.Batch(g.s("subject_id")))
            }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(speciesIcon(g.s("species_id")), fontSize = 22.sp)
                Spacer(Modifier.width(8.dp))
                Column(Modifier.weight(1f)) {
                    Text(g.s("label"), fontWeight = FontWeight.Bold, fontSize = 14.sp)
                    Text(t(g.getJSONObject("stage").s("name")) + " › " + t(next.s("name")) + ": " + next.s("feed"), fontSize = 12.sp)
                }
                Text(if (days <= 0) t("now") else t("in %d d").format(days), fontSize = 13.sp, color = if (days <= 7) Color(0xFFB26A00) else Color.Gray)
            }
        }
    }
}

/** Feeds the farm can grow itself, for the animals it keeps. */
@Composable
fun DiyFeedsPanel(m: AppModel) {
    val d = m.diyFeeds ?: return
    val feeds = d.optJSONArray("feeds").list { getJSONObject(it) }
    if (feeds.isEmpty()) return
    val ctx = LocalContext.current
    Panel("🌿 " + t("Grow your own feed")) {
        Text(if (d.optBoolean("all")) t("Ideas for any animals you might keep.") else t("For the animals on your farm."), fontSize = 13.sp, color = Color.Gray)
    }
    feeds.forEach { f ->
        var open by remember(f.s("id")) { mutableStateOf(false) }
        Panel {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(f.s("icon") + " " + f.s("name"), fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                Text(if (f.s("space") == "backyard") t("Backyard") else t("Needs land"), fontSize = 12.sp, color = Color.Gray)
            }
            Text(f.s("what"), fontSize = 13.sp)
            Text(t("First harvest in about %d days").format(f.optInt("start_days")) + " · " + f.s("yield"), fontSize = 12.sp, color = Color.Gray)
            f.optDouble("saves_kg_month").takeIf { !it.isNaN() && it > 0 }?.let {
                Text(t("Could replace about %s of bought feed a month.").format(kgText(it)), fontSize = 13.sp, color = Color(0xFF2E7D32))
            }
            f.optJSONArray("for_farm").list { getJSONObject(it) }.forEach { u ->
                Text(u.s("icon") + " " + t(u.s("name")) + ": " + u.s("how"), fontSize = 13.sp)
            }
            TextButton({ open = !open }) { Text((if (open) "▾ " else "▸ ") + t("How to grow it"), fontSize = 13.sp) }
            if (open) {
                f.optJSONArray("grow").list { getString(it) }.forEachIndexed { i, s -> Text("${i + 1}. $s", fontSize = 13.sp) }
                f.optJSONArray("care").list { getString(it) }.forEach { Text("⚠️ $it", fontSize = 12.sp) }
                f.optJSONArray("sources").list { getString(it) }.forEach { u ->
                    TextButton({ runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(u))) } }) {
                        Text("🔗 " + (Uri.parse(u).host ?: t("source")), fontSize = 12.sp)
                    }
                }
            }
        }
    }
}
