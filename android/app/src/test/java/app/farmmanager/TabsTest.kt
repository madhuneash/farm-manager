package app.farmmanager

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** How lists are split into tabs, and which section each page belongs to. */
class TabsTest {
    private fun row(vararg p: Pair<String, Any>) = JSONObject().apply { p.forEach { (k, v) -> put(k, v) } }
    private fun <T> List<Part<T>>.counts() = associate { it.name to it.count }

    @Test fun everyWebsiteOrderIsInExactlyOneTab() {
        val states = listOf("paid", "preparing", "packed", "out_for_delivery", "delivered", "awaiting_payment", "cancelled", "refunded")
        val all = states.mapIndexed { i, s -> row("id" to s, "status" to s, "created_ms" to 100L - i) }
        val parts = shopOrderParts(all)
        assertEquals(states.sorted(), parts.flatMap { it.rows }.map { it.getString("id") }.sorted())
        assertEquals("the oldest to pack comes first", listOf("preparing", "paid"), parts.first().rows.map { it.getString("id") })
        assertFalse("no tab for unpaid orders when there are none", shopOrderParts(all.filter { it.getString("status") != "awaiting_payment" }).any { it.id == "unpaid" })
    }

    @Test fun ordersMoveFromDeliverToPaidToFinished() = assertEquals(mapOf("To deliver" to 1, "To be paid" to 1, "Finished" to 1, "Cancelled" to 1),
        orderParts(listOf(row("status" to "open", "owed" to 5), row("status" to "delivered", "owed" to 5), row("status" to "delivered", "owed" to 0), row("status" to "cancelled"))).counts())

    @Test fun remindersAreSplitByDay() = assertEquals(mapOf("Late" to 1, "Today" to 1, "Coming up" to 1, "Done" to 1),
        reminderParts(listOf("2026-01-09" to "open", "2026-01-10" to "open", "2026-01-11" to "open", "2026-01-01" to "done").map { (d, s) -> row("due_on" to d, "status" to s) }, "2026-01-10").counts())

    @Test fun animalsAreSplitByAgeAndFlocksCountTheirBirds() {
        val cows = listOf(row("status" to "active", "age_group" to "baby", "age_name" to "Calves"), row("status" to "lactating", "age_group" to "adult", "age_name" to "Adults"))
        val flock = row("status" to "active", "age_group" to "young", "live_count" to 40)
        assertEquals(mapOf("All" to 42, "Little ones" to 1, "Young ones" to 40, "Adults" to 1, "In milk" to 1), animalParts(false, cows, listOf(flock), false).counts())
        assertEquals("one kind uses its own words", listOf("All", "Calves", "Adults", "In milk"), animalParts(false, cows, emptyList(), true).map { it.name })
        assertEquals("one age needs no age tabs", listOf("All"), animalParts(false, emptyList(), listOf(flock), true).map { it.name })
        assertEquals(mapOf("All" to 2, "Sold" to 1, "Dead" to 1), animalParts(true, listOf(row("status" to "sold"), row("status" to "died")), emptyList(), false).counts())
    }

    @Test fun everyTabNameIsTranslated() {
        val names = (shopOrderParts(listOf(row("status" to "awaiting_payment"))) + orderParts(emptyList()) + reminderParts(emptyList()) + plotParts(emptyList()) + productParts(emptyList())).map { it.name }.toMutableSet()
        names += animalParts(false, listOf("lactating" to "baby", "pregnant" to "young", "sick" to "adult", "active" to "").map { (s, a) -> row("status" to s, "age_group" to a) }, emptyList(), false).map { it.name }
        names += listOf("Sold", "Dead", "Given or removed")
        try { for (lang in listOf("ta", "hi")) { L.lang = lang; assertEquals(lang, emptyList<String>(), names.filter { t(it) == it }) } } finally { L.lang = "en" }
    }

    @Test fun aRecordsOwnPagesAreInNoSection() {
        assertEquals(Section.Animals, sectionOf(null, Tab.Animals))
        assertEquals(Section.Animals, sectionOf(Page.Places("cow"), Tab.Today))
        assertEquals(Section.Planning, sectionOf(Page.Reminders(), Tab.Today))
        assertEquals(Section.Money, sectionOf(Page.Improve(Improve.Earners), Tab.Today))
        assertEquals("opened for one kind", Section.Animals, sectionOf(Page.Improve(Improve.Earners, "cow", "Cow"), Tab.Today))
        assertNull(sectionOf(null, Tab.Today))
        assertTrue(listOf(Part("all", "All", listOf(1, 2)), Part("a", "A", listOf(1, 2))).useful().not())
    }
}
