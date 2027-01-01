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

    /** For the names of months and days. */
    val locale: Locale get() = Locale(lang, "IN")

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

/** A sentence the engine made, with names and figures in it ("Eggs went up 20%, to 84"): found by its pattern, {} standing for each. */
fun said(en: String): String {
    if (L.lang == "en" || en.isEmpty()) return en
    t(en).let { if (it != en) return it }
    for ((rule, both) in patterns) {
        val parts = rule.matchEntire(en)?.groupValues?.drop(1) ?: continue
        val inWords = if (L.lang == "ta") both.first else both.second // {1}, {2}: their order can differ
        return Regex("\\{(\\d)\\}").replace(inWords) { m -> Regex.escapeReplacement(said(parts[m.groupValues[1].toInt() - 1])) }
    }
    // Several sentences in one: each by itself.
    val each = en.split(Regex("(?<=[.])\\s+(?=[A-Z])"))
    return if (each.size > 1) each.joinToString(" ") { s -> said(s).let { if (it == s) said(s.dropLast(1)).let { w -> if (w == s.dropLast(1)) s else "$w." } else it } } else en
}

private val patterns: List<Pair<Regex, Pair<String, String>>> by lazy {
    (WordsChecks.sentences + WordsShop.sentences + WordsImprove.sentences).map { (k, v) -> Regex(k.split("{}").joinToString("(.+?)") { Regex.escape(it) }) to v }
}

/** English → (Tamil, Hindi). */
internal val words: Map<String, Pair<String, String>> by lazy { Words.all }
