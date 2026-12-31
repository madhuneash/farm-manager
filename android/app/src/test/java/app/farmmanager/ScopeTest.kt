package app.farmmanager

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ScopeTest {
    private val hens = QuickContext("chicken", "batch", "1")
    private val cow = QuickContext("cow", "animal", "2", female = true)

    @Test fun aMedicineOrFeedOfOneKindStaysWithIt() {
        val cattle = JSONObject().put("species_id", "cow"); val any = JSONObject().put("species_id", "")
        assertTrue(fits(cattle, "cow")); assertFalse(fits(cattle, "chicken")); assertTrue(fits(any, "chicken"))
        assertTrue("home shows everything", fits(cattle, null))
    }

    @Test fun placesSuitTheAnimal() {
        assertFalse(livesIn("chicken", "pond")); assertTrue(livesIn("duck", "pond")); assertFalse(livesIn("rohu", "shed")); assertTrue(livesIn("rohu", "tank"))
        assertFalse(livesIn("cow", "incubator")); assertTrue(livesIn("chicken", "incubator"))
        assertTrue(placeKinds.all { livesIn(null, it.first) })
        for (sp in listOf("cow", "chicken", "duck", "rohu", "rabbit")) assertTrue(placeKinds.any { livesIn(sp, it.first) })
    }

    @Test fun waitingDaysSuitTheAnimal() {
        assertEquals(listOf("milk", "meat"), waitsFor("cow")); assertEquals(listOf("meat", "eggs"), waitsFor("chicken"))
        assertEquals(listOf("meat"), waitsFor("rohu")); assertEquals(emptyList<String>(), waitsFor("dog")); assertEquals(3, waitsFor(null).size)
    }

    @Test fun moneySuitsWhatItIsFor() {
        val eggs = moneyCategories("income", hens)
        assertTrue("eggs" in eggs); assertFalse("milk" in eggs); assertFalse("honey" in eggs)
        assertTrue("milk" in moneyCategories("income", cow)); assertFalse("milk" in moneyCategories("income", cow.copy(female = false)))
        assertFalse("seeds" in moneyCategories("running", cow)); assertFalse("vet" in moneyCategories("running", QuickContext(subjectType = "plot", subjectId = "3", crops = true)))
        assertEquals(incomeCategories, moneyCategories("income", QuickContext()))
        val hive = QuickContext(subjectType = "hive", subjectId = "4", bees = true)
        for (c in listOf(hens, cow, hive, QuickContext(), QuickContext("rohu"), QuickContext(crops = true), QuickContext(plants = true))) for (k in listOf("running", "setup", "income")) {
            assertTrue("other for $c", "other" in moneyCategories(k, c)); assertTrue(moneyCategories(k, c).size > 1)
        }
    }

    @Test fun aRecordsPageShowsOnlyItsOwnUrgentTasks() {
        val queen = JSONObject().put("subject_type", "hive").put("subject_id", "h1")
        assertTrue(concerns(null, queen)); assertTrue(concerns(Page.Reminders(), queen)); assertTrue(concerns(Page.Hive("h1"), queen))
        assertFalse(concerns(Page.Batch("b1"), queen)); assertFalse(concerns(Page.Vaccines("chicken", "batch|b1"), queen)); assertFalse(concerns(Page.Vaccines("chicken"), queen))
        assertTrue(concerns(Page.Vaccines(), queen)); assertFalse(concerns(Page.PastTrees("p1"), queen))
        assertTrue("a low feed has no record of its own", concerns(null, JSONObject())); assertFalse(concerns(Page.Animal("a1"), JSONObject()))
    }

    @Test fun vaccinesOpenForTheAnimalTheyWereOpenedFrom() {
        assertTrue(Quick.Vaccines in quickOptions(hens)); assertTrue(Quick.Vaccines in quickOptions(cow))
        assertFalse(Quick.Vaccines in quickOptions(QuickContext("rohu", "batch", "1", status = "growing")))
    }

    @Test fun aBatchOrAnimalHasItsOwnScheduleAndTheOthersKeepTheirs() {
        val plan = JSONObject("""{"vaccines":[{"id":"nd","species":["chicken"],"first_age_days":5},{"id":"fmd","species":["cow"]},{"id":"bruc","species":["cow"],"sex":"female"},{"id":"pox","species":["chicken"]}],
            "subjects":[{"subject_type":"animal","subject_id":"bull","sex":"male"}],"own":{"animal|bull":[{"id":"own_2","species":["cow"],"own":"only"}],"batch|b1":[{"id":"nd","species":["chicken"],"first_age_days":9,"own":"changed"},{"id":"own_1","species":["chicken"],"own":"only"}]}}""")
        assertEquals(listOf("nd", "pox", "own_1"), vaccineList(plan, "chicken", "batch|b1").map { it.getString("id") })
        assertEquals(9, vaccineList(plan, "chicken", "batch|b1").first().getInt("first_age_days"))
        assertEquals(5, vaccineList(plan, "chicken", "batch|b2").first().getInt("first_age_days"))
        assertEquals(listOf("nd", "pox"), vaccineList(plan, "chicken").map { it.getString("id") })
        assertEquals("a bull has no use for a vaccine for cows", listOf("fmd", "own_2"), vaccineList(plan, "cow", "animal|bull").map { it.getString("id") })
        assertEquals(listOf("fmd", "bruc"), vaccineList(plan, "cow", "animal|cow").map { it.getString("id") })
    }
}
