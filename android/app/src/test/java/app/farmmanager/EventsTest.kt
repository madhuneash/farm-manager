package app.farmmanager

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class EventsTest {
    @Test
    fun milkReadsAsLitres() {
        val e = JSONObject("""{"type":"production","data":{"product":"milk","qty":8.5}}""")
        assertEquals("Milk" to "8.5 L", describeEvent(e))
    }

    @Test
    fun bookkeepingIsHidden() {
        val e = JSONObject("""{"type":"birth","data":{"undo":{"status":"pregnant"},"created":["COW-26-0004"],"alive":1,"dead":0,
            "offspring":[{"nickname":"Nandini","sex":"female"}],"dam_id":"x"}}""")
        val (title, detail) = describeEvent(e)
        assertEquals("Birth", title)
        assertFalse(detail, detail.contains("undo") || detail.contains("{") || detail.contains("dam id"))
        assertTrue(detail, detail.contains("offspring: Nandini female"))
    }

    @Test
    fun harvestWindowHasDates() {
        val h = JSONObject("""{"from":"2031-01-20","to":"2031-02-15","days_left":33,"label":"Harvest"}""")
        assertEquals("Harvest 20 Jan 2031 to 15 Feb 2031 (in 33 days)", harvestLine(h))
        assertEquals(null, harvestLine(JSONObject("""{"label":"Harvest"}""")))
    }

    @Test
    fun moneyShowsWholeOrTwoDecimals() {
        assertTrue(money(4555000, "INR").endsWith("45,550"))
        assertTrue(money(-2771760, "INR").endsWith("27,717.60"))
    }

    @Test
    fun dueDaysReadNaturally() {
        assertEquals("Today", whenDue(0))
        assertEquals("Tomorrow", whenDue(1))
        assertEquals("In 3 days", whenDue(3))
        assertEquals("1 day overdue", whenDue(-1))
        assertEquals("4 days overdue", whenDue(-4))
    }
}
