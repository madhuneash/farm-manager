package app.farmmanager

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class FormsTest {
    private val acre = unitM2("acre")
    private fun land(total: Double, used: Double) = JSONObject().put("total_area_m2", total * acre).put("used_area_m2", used * acre).put("area_unit", "acre")

    @Test fun landIsCountedDownUntilItIsUsedUp() {
        assertNull(landLeft(null)); assertNull(landLeft(land(0.0, 1.0))); assertFalse(landFull(null)); assertFalse(landFull(land(0.0, 1.0)))
        assertEquals("1.5 acres", areaText(landLeft(land(3.0, 1.5))!!, "acre"))
        assertFalse(landFull(land(3.0, 2.9)))
        assertTrue(landFull(land(3.0, 3.0))); assertTrue(landFull(land(3.0, 2.9999))); assertTrue("more planned than there is", landFull(land(3.0, 3.2)))
        assertEquals(0.0, landLeft(land(3.0, 3.2))!!, 0.0)
    }

    @Test fun areasKeepTheirDecimals() {
        assertEquals("0.25 acres", areaText(0.25 * acre, "acre")); assertEquals("1 acre", areaText(acre, "acre"))
        assertEquals("2.47", areaInput(2.47 * acre, "acre")); assertEquals("1250.5", areaInput(1250.5, "m2"))
    }

    @Test fun formsAskForWhatTheFarmNeeds() {
        fun data(q: Quick, group: Boolean, fish: Boolean, vararg said: Pair<String, String>) = eventData(asks(q, group, fish), mapOf(*said), "INR")
        assertNull("no weight yet", data(Quick.Weigh, false, false))
        assertEquals(212.5, data(Quick.Weigh, false, false, "weight_kg" to "212,5")!!.getDouble("weight_kg"), 0.0)
        assertEquals("sample", eventType(Quick.Weigh, true)); assertEquals(20, data(Quick.Weigh, true, true, "sample_count" to "20", "sample_weight_g" to "9000")!!.getInt("sample_count"))
        assertNull("not a number", data(Quick.Weigh, true, false, "avg_weight_g" to "heavy"))
        assertEquals("sick", data(Quick.Condition, false, false, "status" to "sick")!!.getString("status"))
        assertNull("more fertile than checked", data(Quick.Candling, true, false, "eggs_set" to "10", "fertile" to "12"))
        assertEquals(0, data(Quick.Candling, true, false, "eggs_set" to "10", "fertile" to "0")!!.getInt("fertile"))
        assertEquals(150000L, data(Quick.Slaughter, false, false, "price_minor" to "1,500")!!.getLong("price_minor"))
        // Heat has nothing that must be filled in.
        assertEquals(0, data(Quick.Heat, false, false)!!.length())
        val simple = Quick.entries.filter { eventType(it).isNotEmpty() }
        assertTrue(simple.all { aboutAnimals(it) || aboutGroups(it) })
    }

    @Test fun thePlusFitsItsPlace() {
        assertEquals(Quick.NewPlot, quickOptions(QuickContext(crops = true)).first())
        assertTrue(Quick.NewPlant in quickOptions(QuickContext(plants = true)))
        assertEquals("+ goes straight to the reminder form", listOf(Quick.Reminder), quickOptions(QuickContext(planning = true)))
        val home = quickOptions(QuickContext())
        for (q in listOf(Quick.NewPlot, Quick.NewHive, Quick.NewPlace, Quick.Treatment, Quick.Weigh, Quick.Water, Quick.Income, Quick.NewCompost)) assertTrue("$q on the home +", q in home)
        assertEquals(home.distinct().size, quickGroups(home).sumOf { it.second.size })
        val cow = QuickContext("cow", "animal", "1", female = true, status = "served")
        assertTrue(quickOptions(cow).containsAll(listOf(Quick.PregCheck, Quick.Birth, Quick.Treatment)))
        assertFalse(Quick.DryOff in quickOptions(cow)); assertTrue(Quick.DryOff in quickOptions(cow.copy(status = "lactating")))
        val hen = QuickContext("chicken", "animal", "1", female = true)
        assertTrue(quickOptions(hen).none { it == Quick.Birth || it == Quick.Heat })
        val eggs = quickOptions(QuickContext("chicken", "batch", "1", status = "incubating"))
        assertTrue(Quick.Hatch in eggs); assertFalse(Quick.Eggs in eggs)
        assertTrue(Quick.Water in quickOptions(QuickContext("rohu", "batch", "1", status = "growing")))
    }

    @Test fun moneyStartsFromWhatIsSoldThere() {
        assertEquals("crop_sale", firstIncome(QuickContext(crops = true))); assertEquals("eggs", firstIncome(QuickContext("chicken")))
        assertEquals("fish_sale", firstIncome(QuickContext("rohu"))); assertEquals("milk", firstIncome(QuickContext("cow")))
    }

    @Test fun helpGoesToTheRightThing() {
        assertEquals(Page.Help("animal", "7", "COW-7"), QuickContext("cow", "animal", "7", "COW-7").helpPage())
        assertEquals("species" to "goat", QuickContext("goat").helpPage().let { it.type to it.id })
        assertEquals("species" to "bees", QuickContext(bees = true).helpPage().let { it.type to it.id })
        assertEquals("crops", QuickContext(crops = true).helpPage().type)
        assertEquals("plot", QuickContext(subjectType = "plot", subjectId = "3", crops = true).helpPage().type)
        assertEquals("", QuickContext().helpPage().type)
        for (c in listOf(QuickContext(), QuickContext("cow"), QuickContext(crops = true), QuickContext("chicken", "batch", "1"), QuickContext(subjectType = "plot", subjectId = "3"))) assertTrue(Quick.Help in quickOptions(c))
        assertFalse(Quick.Help in quickOptions(QuickContext(feed = true)))
    }
}
