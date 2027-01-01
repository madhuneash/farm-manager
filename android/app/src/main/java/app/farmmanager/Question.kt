package app.farmmanager

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** "Is that right?": the engine's question about an unlikely entry, put to the farmer before it is saved. */
object Question {
    private val one = Mutex()
    private var answer: CompletableDeferred<Boolean>? = null
    var text by mutableStateOf<String?>(null)
        private set

    suspend fun ask(question: String): Boolean = one.withLock {
        withContext(Dispatchers.Main) {
            val a = CompletableDeferred<Boolean>()
            answer = a
            text = question
            try { a.await() } finally { text = null; answer = null }
        }
    }

    fun reply(yes: Boolean) { answer?.complete(yes) }
}

@Composable
fun QuestionBox() {
    val q = Question.text ?: return
    AlertDialog({ Question.reply(false) }, title = { Text(t("Please check")) }, text = { Text(said(q)) },
        confirmButton = { PopButton({ Question.reply(true) }) { ButtonText(t("Yes, save it"), t("Yes")) } },
        dismissButton = { TextButton({ Question.reply(false) }) { ButtonText(t("No, don't save"), t("No")) } })
}
