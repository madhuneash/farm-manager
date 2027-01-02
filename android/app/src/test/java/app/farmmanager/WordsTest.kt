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

    /** The kinds of entry, and the labels that change with them, in "Say what you did". */
    @Test fun sayingAnEntryIsTranslated() {
        val code = File("src/main/java/app/farmmanager/Say.kt").readText()
        val said = Regex("\"([A-Z][A-Za-z ,()]+|[^\"A-Za-z]+ [A-Z][a-z ]+)\"").findAll(code.substringAfter("private val sayGroups").substringBefore("/** The kinds of entry") + code.substringAfter("private fun DraftFields")).map { it.groupValues[1] }.filter { it != "INR" }.distinct().toList()
        assertTrue("found the words", said.size > 45)
        for (lang in listOf("ta", "hi")) { L.lang = lang; assertEquals("still in English in $lang", emptyList<String>(), said.filter { t(it) == it }.sorted()) }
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

    /** The online markets' rules, needs and steps come from the engine too. */
    @Test fun marketRulesAreTranslated() {
        val src = File("../../internal/markets/markets.go").readText()
        val said = Regex(""""([A-Z][^"]*(?: [^"]+)+)"""").findAll(src.substringAfter("var All = ").substringBefore("// Get finds") + src.substringAfter("const unclear = ").substringBefore("func rank") + File("../../internal/markets/countries.go").readText().substringAfter("func For(")).map { it.groupValues[1] }
            .filter { it != "Facebook Marketplace" }.toList() + marketDetails.values.flatten().map { it.second }
        assertTrue("found the rules", said.size > 80)
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), said.filter { t(it) == it }.distinct().sorted())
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
                literal.findAll(text.substring(m.range.first, end)).map { it.groupValues[1].replace("\\$", "$") } // as the app reads it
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

    /** The shop's kinds, steps and warnings come from the engine; the Shop tab's own choices from lists. */
    @Test fun shopWordsAreTranslated() {
        fun engine(f: String) = File("../../internal/shop/$f.go").readText()
        val said = weekdays +
            Regex("""\{"[a-z]+", "([^"]+)", "[a-z_]+", (?:true|false)}""").findAll(engine("listings")).map { it.groupValues[1] } +
            Regex("""return "([A-Z][^"]*)"""").findAll(engine("orders").substringAfter("func statusLabel").substringBefore("\n}\n")).map { it.groupValues[1] } +
            Regex("""Group: "([A-Z][^"]*)"""").findAll(engine("manage")).map { it.groupValues[1] } +
            Regex("""= "((?:kept|in a|at room)[^"]*)"""").findAll(engine("shelf")).map { it.groupValues[1] } +
            Regex("""why = "([A-Z][^"]*)"|[Ww]hy = "([A-Z][^"]*[a-z])"\n|": "([A-Z][^"]*)"""").findAll(engine("stock")).map { m -> m.groupValues.drop(1).first { it.isNotEmpty() } } +
            Regex(""" to "([A-Z][^"]*)"""").findAll(File("src/main/java/app/farmmanager/Shop.kt").readText()).map { it.groupValues[1] }.filter { it.any(Char::isLowerCase) } +
            Regex("""listOf\((".*)\)""").find(File("src/main/java/app/farmmanager/ShopForms.kt").readText().substringAfter("private val reasons = "))!!.groupValues[1].split("\", \"").map { it.trim('"') } +
            Regex(""""([A-Z][a-z]+[^"]*|[A-Z] [a-z][^"]*[a-z])"""").findAll(engine("ways").substringAfter("type grown").replace(Regex("(strings|catalog)\\.[^)]*"), "")).map { it.groupValues[1] }.filter { it.last() != ' ' } +
            listOf("Cash", "UPI", "Bank transfer", "Paused", "Expired", "Reserved", "For sale", "Sold out", "Real payments (Razorpay)", "Email", "Sign in with Google", "Sign in with Instagram")
        assertTrue("found the words", said.size > 60)
        for (lang in listOf("ta", "hi")) { L.lang = lang; assertEquals("still in English in $lang", emptyList<String>(), said.filter { wayName(it) == it }.distinct().sorted()) }
        for (s in listOf("Send out website order W1001", "Last day to send website order W1001", "Website order W1001 is late: send it today", "It must leave by Tue 5 Jan.", "It should have left by Tue 5 Jan.", "Website order FS-26-0001 is paid but not packed", "Website order FS-26-0001 wasn't collected", "Hen eggs expired and is off the website", "Sell soon: Hen eggs", "42 should be sold by Fri 1 Jan.",
            "Past its 12 days, so it is off the website until you log fresh", "Hen eggs: fewer on the farm than you put on sale", "Your records have 42, so only that is sold."))
            assertTrue(s + " -> " + said(s), said(s) != s)
        for (s in listOf("25 at a time", "A breeding set: 1 male and 5 females", "About 1 kg at a time, 2 fish", "6 eggs", "Tray of 30", "500 ml", "1 kg", "For hatching, 12 fertile eggs"))
            assertTrue(s + " -> " + wayName(s), wayName(s) != s && '%' !in wayName(s) && s.filter { it.isDigit() }.all { it in wayName(s) })
    }

    /** The drop-downs' usual answers come from the engine. Medicines, breeds and varieties keep their own names. */
    @Test fun usualAnswersAreTranslated() {
        val all = org.json.JSONObject(File("../../internal/catalog/picks.json").readText())
        val names = setOf("variety", "medicine", "vaccine", "vaccine_disease", "bee_treatment", "bee_disease", "fertilizer", "spray", "fodder_crop", "feed_name", "medicine_name", "clock")
        val said = all.keys().asSequence().filter { it !in names && !it.startsWith("breed:") && '@' !in it }.flatMap { k -> (0 until all.getJSONArray(k).length()).map { all.getJSONArray(k).getString(it) } }
            .filter { v -> !Regex("[\\d.]+( ?(ml|g|kg|litre))?").matches(v) && v.any(Char::isLetter) }.distinct().toList()
        assertTrue("found the words", said.size > 150)
        for (lang in listOf("ta", "hi")) { L.lang = lang; assertEquals("still in English in $lang", emptyList<String>(), said.filter { t(it) == it }.sorted()) }
    }

    /** What each plant is sold as, and in which unit. What the agent finds besides stays as it wrote it. */
    @Test fun plantProduceIsTranslated() {
        val book = org.json.JSONObject(File("../../internal/catalog/produce.json").readText())
        val plants = book.getJSONArray("plants"); val kinds = book.getJSONObject("kinds")
        val items = (0 until plants.length()).map { plants.getJSONObject(it).getJSONArray("items") } + kinds.keys().asSequence().map { kinds.getJSONArray(it) }
        val said = items.flatMap { l -> (0 until l.length()).map { l.getJSONObject(it) } }.flatMap { i ->
            listOf(i.getString("name"), i.optString("needs")) + i.getJSONArray("units").let { u -> (0 until u.length()).map { u.getJSONObject(it).getString("label") } } }.filter { it.isNotEmpty() }.distinct()
        assertTrue("found the words", said.size > 130)
        for (lang in listOf("ta", "hi")) { L.lang = lang; assertEquals("still in English in $lang", emptyList<String>(), said.filter { wayName(it) == it }.sorted()) }
        L.lang = "ta"; assertEquals("the nut, not the palm", "தேங்காய்", produceName("Coconut")); assertEquals("கொப்பரை", produceName("Copra")); L.lang = "en"; assertEquals("Coconut", produceName("Coconut"))
    }

    /** Names, choices and advice of the pages that help to do better, and every sentence the engine makes for them. */
    @Test fun improveAdviceIsTranslated() {
        val shown = Improve.entries.flatMap { listOf(it.label, it.sub) } +
            Regex(""""([^"]*)"""").findAll(File("src/main/java/app/farmmanager/Improve.kt").readText().lines().filter { l -> listOf("val verdicts", "val sellWords", "val weekWords", "val orderKinds", "val signalNames", "\"warm\" to", "Say what you get", "Cost of one").any { it in l } }.joinToString("\n"))
                .map { it.groupValues[1] }.filter { Regex("[A-Z]").containsMatchIn(it) }
        val made = listOf("drops", "deaths", "earners", "selltime", "weekly", "animalweather", "rotation", "market").flatMap { f ->
            File("../../internal/farm/$f.go").readLines().filterNot { l -> listOf("Invalid(", "SELECT", "INSERT", "UPDATE", "WHERE", "import").any { it in l } }.map { it.substringBefore(" // ") }
                .flatMap { l -> Regex(""""([A-Z%][^"]*[.a-z)%\d])"""").findAll(l).map { it.groupValues[1] } }
        }.filter { it.count { c -> c == ' ' } >= 3 && "%s %s a day" !in it }
            // those the phone words itself, from the figures
            .filterNot { s -> listOf("fewer eggs", "less milk", "less feed", "is being used", "no longer pay", "only just pays", "pays well for", "A little more is needed", "stopped gaining", "went up %d%%, to %s", "went down %d%%, to %s").any { it in s && !s.startsWith("Feed use") && !s.startsWith("Income") } }
        assertTrue("found the advice", made.size > 80)
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), shown.filter { t(it) == it }.distinct().sorted())
            assertEquals("engine words still in English in $lang", emptyList<String>(), made.map { it.replace("%%", "%").replace(Regex("%(d|s|\\.0f)"), "7") }.filter { said(it) == it }.distinct().sorted())
        }
        L.lang = "hi"
        for (s in listOf("Kutty laid 20% fewer eggs and ate 12% less feed than usual", "Kutty laid 20% fewer eggs than usual", "Gauri gave 31% less milk than usual", "Goats ate 15% less feed than usual",
            "Mash: 25% less is being used than usual", "About 3.2 kg a day in the last days, usually 4.1. Check that every drinker gives clean, cool water.", "Order for Ravi: 30 eggs", "Ravi still owes you for an order from 20 days ago"))
            assertTrue(s + " -> " + said(s), said(s) != s && !Regex("[A-Za-z]{4,} [a-z]{3,}").containsMatchIn(said(s)))
        assertEquals("CHK-26-B001: आज खुरपका-मुँहपका (FMD) का टीका लगना है। Foot-and-mouth disease (FMD) से बचाता है", said("FMD vaccine due today for CHK-26-B001: protects against Foot-and-mouth disease (FMD)"))
        assertEquals("PLT-01: खुरपका-मुँहपका (FMD) का टीका लगाना है, Mon 28 Dec को। FMD से बचाता है", said("FMD vaccine due on Mon 28 Dec for PLT-01: protects against FMD"))
        assertEquals("पशुओं के लिए गर्मी, 26 Dec को: 39 °C तक", said("Hot for your animals on 26 Dec: up to 39 °C"))
        assertEquals("9 में से 4 पहले 3 हफ़्तों में मरे", said("4 of 9 died in their first 3 weeks"))
    }
}
