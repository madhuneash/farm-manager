package app.farmmanager

import java.io.File
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Every phrase the screens show has its Tamil and Hindi, with the same blanks to fill in. */
class WordsTest {
    @After fun english() { L.lang = "en" }

    private val sameInEveryLanguage = setOf("Farm Manager")

    @Test fun everyPhraseIsTranslated() {
        val sources = File("src/main/java/app/farmmanager").listFiles { f -> f.extension == "kt" && f.name != "Words.kt" }!!
        val phrase = Regex("""\bt\(\s*"((?:[^"\\$]|\\.)*)"""")
        val phrases = sources.flatMap { f -> phrase.findAll(f.readText()).map { it.groupValues[1].replace("\\\"", "\"").replace("\\n", "\n").replace("\\$", "$") } }.toSet() - sameInEveryLanguage
        assertTrue("found the phrases", phrases.size > 300)
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), phrases.filter { it.any(Char::isLetter) && t(it) == it }.sorted())
        }
    }

    /** What the engine says about crops reaches the screens as it is: its names, tips and reasons need their words too. */
    @Test fun cropAdviceIsTranslated() {
        val facts = org.json.JSONObject(File("../../internal/catalog/cropfacts.json").readText())
        val said = facts.getJSONArray("crops").list { getJSONObject(it) }.flatMap { listOf(it.s("name"), it.s("spacing").takeIf { s -> Regex("[a-z]{3}").containsMatchIn(s) }.orEmpty()) + it.optJSONArray("tips").list { i -> getString(i) } } +
            facts.getJSONArray("pairs").list { getJSONObject(it) }.map { it.s("note") } +
            org.json.JSONObject(File("../../internal/catalog/crops.json").readText()).getJSONArray("crops").list { getJSONObject(it) }.map { it.s("name") } +
            Regex("""add\("[a-z]+", "([^"]*)"""").findAll(File("../../internal/catalog/cropfacts.go").readText()).map { it.groupValues[1] }
        assertTrue("found the advice", said.size > 80)
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), said.filter { it.any(Char::isLetter) && t(it) == it }.distinct().sorted())
        }
    }

    @Test fun translationsKeepTheirBlanks() {
        val blank = Regex("""%(?:(\d+)\$)?([sd])""")
        /** The kinds of blank in the order the values are given. */
        fun blanks(s: String): List<String> {
            var next = 0
            return blank.findAll(s).map { m -> (m.groupValues[1].toIntOrNull() ?: ++next) to m.groupValues[2] }.sortedBy { it.first }.map { it.second }.toList()
        }
        val wrong = words.flatMap { (en, both) -> listOf(both.first, both.second).filter { blanks(it) != blanks(en) } }
        assertEquals(emptyList<String>(), wrong)
    }

    @Test fun countsReadWell() {
        assertEquals("1 colony", countOf(1, "colony"))
        assertEquals("2 colonies", countOf(2, "colony"))
        L.lang = "ta"; assertEquals("2 கூட்டங்கள்", countOf(2, "colony"))
        L.lang = "hi"; assertEquals("3 पशु", countOf(3, "animal"))
    }
}
