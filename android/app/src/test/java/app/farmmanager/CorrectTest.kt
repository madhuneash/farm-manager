package app.farmmanager

import java.time.LocalDate
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Correcting entries, and the words for ages, crops and mixes. */
class CorrectTest {
    @After fun english() { L.lang = "en" }

    private val death = JSONObject().put("count", 3).put("cause", "Heat").put("count_after", 97).put("location_id", "x").put("notes", "n")

    @Test fun offersOnlyWhatCanBeCorrected() {
        assertEquals(setOf("count", "cause"), entryFields("event", "death", death).map { it.key }.toSet())
        // A price nobody typed at the sale can still be added.
        assertEquals(Kept.Money, entryFields("event", "sale", JSONObject().put("count", 2)).first { it.key == "price_minor" }.kind)
    }

    @Test fun sendsOnlyWhatChanged() {
        val f = entryFields("event", "death", death)
        assertEquals(0, entryChanges(f, death, mapOf("count" to "3", "cause" to "Heat"), "INR")!!.length())
        val c = entryChanges(f, death, mapOf("count" to "2", "cause" to "Heat"), "INR")!!
        assertEquals(1, c.length()); assertEquals(2.0, c.getDouble("count"), 0.0)
        assertNull("not a number", entryChanges(f, death, mapOf("count" to "two"), "INR"))
        assertNull("a count can't be emptied", entryChanges(f, death, mapOf("count" to ""), "INR"))
    }

    @Test fun anEntryOpensWithEverythingInIt() {
        val nuts = JSONObject("""{"date":"2026-12-30","type":"harvest","data":{"qty":100,"qty_kg":60,"unit":"nuts","unit_g":600,"price_minor":0,"plot_crop_id":"x","_undo":"y"}}""")
        val l = entryLines("plot", nuts, "INR").toMap()
        assertEquals("100 nuts", l["Quantity"]); assertEquals("60", l["Weight of all of it (kg)"]); assertEquals("0.6 kg", l["One weighs about"])
        assertEquals("no ids, no empty price", 4, l.size)
        val sale = entryLines("event", JSONObject("""{"date":"2026-12-30","type":"sale","data":{"count":2,"price_minor":80000,"buyer":"Ravi","withdrawal_until":"2020-01-03"}}"""), "INR").toMap()
        assertEquals("2", sale["How many"]); assertEquals("Ravi", sale["Buyer"]); assertTrue(sale["Price received"]!!.contains("800")); assertTrue("3 Jan 2020" in sale.values)
        val cost = moneyLines(JSONObject("""{"date":"2026-12-30","category":"labour","amount_minor":90000,"link_label":"East field"}"""), "INR").toMap()
        assertEquals("Labour", cost["Category"]); assertEquals("East field", cost["For"])
    }

    @Test fun moneyIsTypedInRupeesAndKeptInPaise() {
        val sale = JSONObject().put("price_minor", 123450)
        val f = entryFields("event", "sale", sale)
        assertEquals("1234.5", minorText(123450, "INR")); assertEquals("500", minorText(500, "JPY"))
        assertEquals(0, entryChanges(f, sale, mapOf("price_minor" to "1234.5"), "INR")!!.length())
        assertEquals(200000L, entryChanges(f, sale, mapOf("price_minor" to "2000"), "INR")!!.getLong("price_minor"))
        assertEquals("emptied: no price", 0L, entryChanges(f, sale, mapOf("price_minor" to ""), "INR")!!.getLong("price_minor"))
    }

    @Test fun daysAndAgesInWords() {
        val today = LocalDate.parse("2026-12-22")
        assertEquals("18 Dec", dayText("2026-12-18", today)); assertEquals("3 Jan 2025", dayText("2025-01-03", today)); assertEquals("?", dayText("?", today))
        assertEquals("7 days", ageWords(7)); assertEquals("42 days (6 weeks)", ageWords(42))
        assertEquals("180 days (6 months)", ageWords(180)); assertEquals("365 days (1 year)", ageWords(365)); assertEquals("730 days (2 years)", ageWords(730))
    }

    @Test fun namesEveryCropStillGrowing() {
        val more = JSONArray().put(JSONObject().put("id", "a").put("crop_name", "Marigold").put("status", "growing")).put(JSONObject().put("id", "b").put("crop_name", "Onion").put("status", "harvested"))
        val plot = JSONObject().put("crop_name", "Tomato").put("crops", more)
        assertEquals("Tomato + Marigold", cropNames(plot))
        assertEquals("Onion", cropOfLog(plot, JSONObject().put("data", JSONObject().put("plot_crop_id", "b"))))
        assertEquals("", cropOfLog(plot, JSONObject()))
        assertEquals("ready to cut in 8–12 years", harvestWait(JSONObject().put("rotation_years", JSONArray("[8,12]")).put("first_harvest_days", 2920)))
        assertEquals("growth period not known yet", harvestWait(JSONObject()))
    }

    @Test fun saysTheReasonInTheChosenLanguage() {
        val r = JSONObject().put("text", "Maize will shade Onion").put("key", "%s will shade %s: leave wide rows and run them north to south.").put("args", JSONArray("[\"Maize\",\"Onion\"]"))
        assertEquals("Maize will shade Onion: leave wide rows and run them north to south.", mixText(r))
        L.lang = "ta"
        assertTrue(mixText(r), mixText(r).any { it in '\u0B80'..'\u0BFF' } && !mixText(r).contains("%"))
    }

    @Test fun birdsHaveTheirOwnWords() {
        assertEquals("Hen", sexWord("chicken", "female")); assertEquals("Drake", sexWord("duck", "male")); assertEquals("female", sexWord("cow", "female"))
    }
}
