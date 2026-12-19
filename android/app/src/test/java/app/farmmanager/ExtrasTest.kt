package app.farmmanager

import java.time.LocalDate
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ExtrasTest {
    @After fun english() { L.lang = "en" }

    @Test fun readsEveryKindOfLabel() {
        assertEquals("COW-26-0001", tagFromCode("http://192.168.1.20:8080/#/find/COW-26-0001"))
        assertEquals("CHK-26-B001", tagFromCode("farm-manager:CHK-26-B001"))
        assertEquals("GOT 7", tagFromCode("https://farm.example/#/find/GOT%207"))
        assertEquals("PLT-01", tagFromCode("  PLT-01 "))
    }

    @Test fun amountsInMinorUnits() {
        assertEquals(125050L, toMinor("1,250.50", "INR"))
        assertEquals(500L, toMinor("500", "JPY"))
        assertNull(toMinor("abc", "INR"))
    }

    private fun milk(date: String, qty: Double) = JSONObject().put("type", "production").put("date", date).put("data", JSONObject().put("product", "milk").put("qty", qty))

    @Test fun sumsEachDayAndSpotsADrop() {
        val today = LocalDate.parse("2026-12-19")
        val ev = buildList {
            for (i in 0 until 14) {
                val d = today.minusDays(i.toLong()).toString()
                add(milk(d, if (i < 7) 6.0 else 10.0))
            }
            add(milk(today.toString(), 1.0)) // a second milking today
            add(JSONObject().put("type", "production").put("date", today.toString()).put("data", JSONObject().put("product", "eggs").put("qty", 40)))
        }
        val s = dailyTotals(ev, "milk", today)
        assertEquals(30, s.size)
        assertEquals(today, s.last().first)
        assertEquals(7.0, s.last().second!!, 0.001)
        assertNull(s.first().second)
        val change = weekChange(s)!!
        assertTrue("expected a fall, got $change", change <= -30)
    }

    @Test fun translatesAndKeepsPlaceholders() {
        L.lang = "ta"
        assertEquals("இன்று", t("Today"))
        assertEquals("🧪 உரமிட வேண்டும்", t("🧪 Feed due"))
        assertEquals("Not in the list", t("Not in the list"))
        L.lang = "hi"
        assertEquals("COW-1 के लिए 8 ली. दर्ज", t("%s L recorded for %s").format("8", "COW-1"))
        // every translation keeps the English placeholders
        val ph = Regex("%(\\d\\$)?[sd]")
        words.forEach { (en, tr) ->
            val n = ph.findAll(en).count()
            assertEquals("Tamil for '$en'", n, ph.findAll(tr.first).count())
            assertEquals("Hindi for '$en'", n, ph.findAll(tr.second).count())
        }
    }
}
