package app.farmmanager

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay

private val ideas = listOf("What needs doing today?", "How much feed is left?", "Which animals need a vaccine soon?", "Remind me to clean the shed tomorrow", "We used 5 kg of feed today")

/**
 * "Ask your farm": a conversation about the farm's own records, answered by the farmer's own AI key, or by the paired
 * laptop's AI. A reminder it adds is shown from what was saved, not from what the AI says about it.
 */
@Composable
fun AskScreen(m: AppModel) {
    var q by rememberSaveable { mutableStateOf("") }
    val scroll = rememberScrollState()
    LaunchedEffect(Unit) { m.loadAi() }
    LaunchedEffect(m.farmTalk.size, m.farmTalkBusy, scroll.maxValue) { if (m.farmTalk.isNotEmpty()) scroll.animateScrollTo(scroll.maxValue) }
    Column(Modifier.fillMaxSize().verticalScroll(scroll)) {
        if (m.farmTalk.isEmpty()) Panel("💬 " + t("Ask about your farm")) {
            Text(t("Answers come from your own records. It can add reminders and fill in an entry for you to save, and nothing else."), color = Muted)
            if (!m.aiHasKey && m.link == null && !m.aiChat) Text("⚠️ " + t("No AI is connected yet, so it can't answer. Add a key in Settings, or pair with a computer that has one."), color = Warn, modifier = Modifier.padding(top = 8.dp))
            Spacer(Modifier.height(8.dp))
            ChipRow { ideas.forEach { i -> PickChip(false, { q = t(i) }, label = { ChipText(t(i)) }) } }
        }
        m.farmTalk.forEach { x ->
            Panel(if (x.s("role") == "user") t("You") else null) {
                SelectionContainer { Text(x.s("text"), fontWeight = if (x.s("role") == "user") FontWeight.Bold else null) }
                x.optJSONArray("reminders").list { getJSONObject(it) }.forEach { r ->
                    Text("🔔 " + t("Reminder added") + ": " + listOf(r.s("title"), dayText(r.s("due_on")), r.s("due_time"), r.s("about")).filter { it.isNotEmpty() }.joinToString(" · "),
                        fontWeight = FontWeight.Bold, modifier = Modifier.padding(top = 8.dp))
                }
                if (x.s("entry").isNotEmpty()) PopButton({ Ui.sheet = { c -> SayForm(m, false, c, x.s("entry")) } }, Modifier.padding(top = 8.dp)) { ButtonText("✍️ " + t("Check and save the entry"), "✍️ " + t("Check and save")) }
            }
        }
        Panel {
            if (m.farmTalkBusy) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 3.dp)
                var slow by remember { mutableStateOf(false) }
                LaunchedEffect(Unit) { delay(30_000); slow = true }
                Text(t(if (slow) "Still waiting. The AI does one job at a time, so it may be finishing another one first. You can leave this open for up to 4 minutes." else "Looking through your records…"), modifier = Modifier.weight(1f))
            } else {
                InputField(q, { q = it.take(1500) }, label = { Text(t("Your question")) }, minLines = 2, modifier = Modifier.fillMaxWidth())
                m.farmTalkError?.let { Text(it, color = Bad, modifier = Modifier.padding(top = 6.dp)) }
                Spacer(Modifier.height(8.dp))
                ButtonRow {
                    PopButton({ val ask = q; q = ""; m.askFarm(ask) { back -> if (q.isEmpty()) q = back } }, enabled = q.isNotBlank()) { ButtonText(t("Ask")) }
                    if (m.farmTalk.isNotEmpty()) GhostButton({ m.farmTalk = emptyList(); m.farmTalkError = null }) { ButtonText(t("Start again")) }
                }
                Text(t("It can make mistakes, so check anything important. What it looks up is sent to the AI you use."), fontSize = 12.sp, color = Muted, modifier = Modifier.padding(top = 6.dp))
            }
        }
        Spacer(Modifier.height(16.dp))
    }
}
