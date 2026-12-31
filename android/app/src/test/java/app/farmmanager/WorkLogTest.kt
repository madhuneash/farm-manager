package app.farmmanager

import java.time.YearMonth
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

class WorkLogTest {
    private fun log(type: String, date: String, data: String = "{}") = JSONObject().put("type", type).put("date", date).put("data", JSONObject(data))
    private fun paid(date: String, amount: Long, from: String? = null) = JSONObject().put("kind", "running").put("category", "labour").put("date", date).put("amount_minor", amount).put("source_event_id", from ?: JSONObject.NULL)
    private val now = YearMonth.of(2026, 6)

    @Test fun eachKindHasItsTabAndTheMainFourAlwaysShow() {
        val parts = workParts(listOf(log("harvest", "2026-05-01"), log("observation", "2026-05-02"), log("labour", "2026-05-03")), listOf(paid("2026-05-04", 90000), paid("2026-05-03", 5000, "a-log")))
        assertEquals(listOf("harvest", "labour", "fertilizer", "watering", "note", "all"), parts.map { it.id })
        assertEquals("a cost that came from an entry isn't counted twice", 2, parts[1].rows.size)
        assertEquals(4, parts.last().rows.size)
    }

    @Test fun eachKindIsAddedUpInItsOwnMeasure() {
        val nuts = workMonths("harvest", listOf(log("harvest", "2026-05-01", """{"qty":100,"unit":"nuts","qty_kg":60}"""), log("harvest", "2026-05-20", """{"qty":40,"unit":"nuts"}"""), log("harvest", "2025-05-20", """{"qty":9,"unit":"nuts"}""")), now)
        assertEquals("nuts", nuts.unit); assertEquals("last year is left out", 140.0, nuts.total, 0.0); assertEquals(6, nuts.months.size); assertEquals(140.0, nuts.months[4].second, 0.0)
        val mixed = workMonths("harvest", listOf(log("harvest", "2026-05-01", """{"qty":100,"unit":"nuts","qty_kg":60}"""), log("harvest", "2026-05-02", """{"qty_kg":5}""")), now)
        assertEquals("kg", mixed.unit); assertEquals(65.0, mixed.total, 0.0)
        val labour = workMonths("labour", listOf(log("labour", "2026-06-01", """{"cost_minor":60000}"""), paid("2026-06-02", 90000)), now)
        assertEquals("money", labour.unit); assertEquals(150000.0, labour.total, 0.0)
        assertEquals("times", workMonths("watering", listOf(log("watering", "2026-06-01")), now).unit)
    }

    @Test fun animalsAndPlantsAreSplitByWhatWasDone() {
        val events = listOf(log("weigh", "2026-05-01"), log("deworming", "2026-05-02"), log("production", "2026-05-03", """{"product":"eggs","qty":30}"""), log("status", "2026-05-04", """{"status":"sick"}"""),
            log("birth", "2026-05-05"), log("move", "2026-05-06"), log("vaccination", "2026-05-07", """{"cost_minor":20000}"""))
        val fed = listOf(log("feed", "2026-05-08", """{"kg":4}"""))
        val parts = animalParts(events, fed, listOf(paid("2026-05-09", 5000)))
        assertEquals(listOf("feed", "vaccination", "illness", "labour", "eggs", "medicine", "weight", "breeding", "changes", "all"), parts.map { it.id })
        assertEquals("nothing is lost", 9, parts.last().rows.size); assertEquals(9, parts.dropLast(1).sumOf { it.rows.size })
        assertEquals("fish have no vaccines", listOf("feed", "illness", "labour", "all"), animalParts(emptyList(), emptyList(), emptyList(), fish = true).map { it.id })
        assertEquals("kg", workMonths("feed", fed, now).unit); assertEquals(30.0, workMonths("eggs", parts[4].rows, now).total, 0.0); assertEquals("money", workMonths("vaccination", parts[1].rows, now).unit)
        assertEquals(listOf("water", "feed", "labour", "harvest", "pest", "all"), plantParts(listOf(log("pest", "2026-05-01")), emptyList()).map { it.id })
    }

    @Test fun animalWorkIsSaidInTamilAndHindi() {
        for (lang in listOf("ta", "hi")) {
            L.lang = lang
            assertEquals("still in English in $lang", emptyList<String>(), workNames.values.map { it.substringAfter(' ') }.filter { t(it) == it })
            val said = workDetail(log("labour", "2026-05-01", """{"work":"Grazing","people":2,"cost_minor":50000}"""), "INR")
            assertEquals(said, false, "Grazing" in said || "people" in said); assertEquals(said, true, "500" in said)
        }
        L.lang = "en"
    }
}
