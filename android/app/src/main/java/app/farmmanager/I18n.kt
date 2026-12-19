package app.farmmanager

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.util.Locale

/**
 * The app's words in English, Tamil or Hindi. Buttons, headings and labels are translated; what comes from the
 * farm's records (names, tasks, care advice, outbreak reports) stays as it was written.
 */
object L {
    val languages = listOf("en" to "English", "ta" to "தமிழ்", "hi" to "हिन्दी")

    /** The language shown; screens read it, so changing it redraws them. */
    var lang by mutableStateOf("en")

    /** The phone's own language if the app has it, else English. */
    fun default(): String = Locale.getDefault().language.takeIf { l -> languages.any { it.first == l } } ?: "en"
}

/** [en] in the chosen language, or as it is when there is no translation. Placeholders (%d, %s) are kept. */
fun t(en: String): String {
    val lang = L.lang
    if (lang == "en") return en
    words[en]?.let { return if (lang == "ta") it.first else it.second }
    // "🧪 Feed due": keep the emoji, translate the words.
    val cut = en.indexOf(' ')
    if (cut in 1..4 && !en[0].isLetterOrDigit()) {
        words[en.substring(cut + 1)]?.let { return en.substring(0, cut + 1) + if (lang == "ta") it.first else it.second }
    }
    return en
}

/** English → (Tamil, Hindi). */
internal val words: Map<String, Pair<String, String>> by lazy { Words.all }
