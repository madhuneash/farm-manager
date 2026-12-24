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

    /** The breeding planner's names, needs, steps and feeds come from the engine too. */
    @Test fun breedingAdviceIsTranslated() {
        val book = org.json.JSONObject(File("../../internal/catalog/breeding.json").readText())
        val kinds = book.getJSONArray("kinds").list { getJSONObject(it) }
        val lines = kinds.flatMap { it.getJSONArray("needs").list { i -> getJSONObject(i) } } + listOf("steps_hatching", "steps_births", "steps_fish", "steps_bees").flatMap { book.getJSONArray(it).list { i -> getJSONObject(i) } }
        val stages = org.json.JSONObject(File("../../internal/catalog/growth.json").readText()).getJSONArray("plans").list { getJSONObject(it) }
            .filter { g -> kinds.any { it.s("species") == g.s("species") && (it.s("purpose").isEmpty() || g.optJSONArray("purposes").list { i -> getString(i) }.contains(it.s("purpose"))) } }.flatMap { it.getJSONArray("stages").list { i -> getJSONObject(i) } }
        val said = kinds.flatMap { listOf(it.s("name"), it.s("note")) } + book.s("note") + "Until sold" + (lines).flatMap { listOf(it.s("title"), it.s("detail")) } + stages.flatMap { listOf(it.s("name"), it.s("feed")) }
            .plus(kinds.flatMap { it.optJSONArray("stages").list { i -> getJSONObject(i) } }.flatMap { listOf(it.s("name"), it.s("feed")) })
            .plus(org.json.JSONObject(File("../../internal/catalog/species.json").readText()).let { sp -> sp.keys().asSequence().mapNotNull { sp.optJSONArray(it) }.flatMap { it.list { i -> optJSONObject(i) ?: org.json.JSONObject() } }.filter { it.has("scientific_name") }
                .flatMap { f -> listOf(f.s("name")) + f.optJSONArray("stages").list { i -> getJSONObject(i).s("name").replace('_', ' ') } }.toList() })
            .plus(org.json.JSONObject(File("../../internal/catalog/growth.json").readText()).getJSONObject("fish_feeds").let { f -> f.keys().asSequence().map { f.getString(it) }.toList() })
            .plus(Regex(""""([A-Z][^"]*)"""").findAll(File("src/main/java/app/farmmanager/BreedingPlan.kt").readText().substringAfter("private val periods").substringBefore("@Composable")).map { it.groupValues[1] })
            .plus(listOf("every month", "every 3 months", "every 6 months", "every year"))
        assertTrue("found the advice", said.size > 300)
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), said.filter { it.any(Char::isLetter) && t(it) == it }.distinct().sorted())
        }
    }

    /** Menu entries, form questions and money categories reach t() from lists, so the first test can't see them. */
    @Test fun formsAreTranslated() {
        val questions = Quick.entries.flatMap { q -> listOf(true, false).flatMap { g -> asks(q, g, false) + asks(q, g, true) } }
        val said = Quick.entries.flatMap { listOf(it.label, it.group) } + questions.flatMap { a -> listOf(a.label) + a.options.map { it.second } } +
            (expenseCategories + incomeCategories + setupCategories).map { it.replace('_', ' ').replaceFirstChar { c -> c.uppercase() } } + waterFields.map { it.second }
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), said.filter { it.any(Char::isLetter) && it != "pH" && t(it) == it }.distinct().sorted())
        }
    }

    /** Phrases picked inside t(if … else …) or t(when …), and labels kept in lists of "key" to "Label". */
    @Test fun phrasesChosenInCodeAreTranslated() {
        val sources = File("src/main/java/app/farmmanager").listFiles { f -> f.extension == "kt" && !f.name.startsWith("Words") }!!
        val literal = Regex(""""((?:[^"\\$]|\\.)*)"""")
        val said = sources.flatMap { f -> val text = f.readText()
            Regex("""\bt\((?:if|when)\b""").findAll(text).flatMap { m ->
                var depth = 0; var end = m.range.first + 1
                do { if (text[end] == '(') depth++ else if (text[end] == ')') depth--; end++ } while (depth > 0)
                literal.findAll(text.substring(m.range.first, end)).map { it.groupValues[1] }
            }.toList() + (if (f.name in setOf("MoreForms.kt", "Apiary.kt", "Stores.kt")) Regex(""" to "((?:[^"\\$]|\\.)*)"""").findAll(text).map { it.groupValues[1] }.toList() else emptyList())
        }.filter { Regex("[A-Z][a-z]").containsMatchIn(it) }.distinct()
        assertTrue("found the phrases", said.size > 40)
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), said.filter { t(it) == it }.sorted())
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
