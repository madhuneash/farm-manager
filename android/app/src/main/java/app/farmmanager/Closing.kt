package app.farmmanager

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/**
 * A form asks to close as it sends its entry. It really closes once the entry is saved; when the engine refuses it, the form
 * stays with everything that was typed, and the reason is shown over it.
 */
internal object Closing {
    var waiting by mutableStateOf(false)
        private set
    var refused by mutableStateOf<String?>(null)

    fun close(m: AppModel, scope: CoroutineScope, gone: () -> Unit) =
        close(m.saving, scope, { m.error.also { m.error = null; m.saved() }.takeIf { it != t("Not saved.") } }, gone) // after "No, don't save" the form is enough

    fun close(end: CompletableDeferred<Boolean>?, scope: CoroutineScope, why: () -> String?, gone: () -> Unit) {
        if (waiting) return
        if (end == null || end.isCompleted && end.getCompleted()) return gone()
        waiting = true
        scope.launch {
            val ok = try { end.await() } finally { waiting = false }
            if (ok) gone() else refused = why()
        }
    }
}

/** How a form opened inside a page closes: [gone] runs once its entry is saved. */
@Composable
internal fun closing(m: AppModel, gone: () -> Unit): () -> Unit {
    val scope = rememberCoroutineScope()
    return { Closing.close(m, scope, gone) }
}

@Composable
internal fun RefusedBox() {
    val why = Closing.refused ?: return
    AlertDialog({ Closing.refused = null }, title = { Text(t("Not saved")) }, text = { Text(said(why)) },
        confirmButton = { PopButton({ Closing.refused = null }) { ButtonText(t("OK")) } })
}
