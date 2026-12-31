package app.farmmanager

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AlertsTest {
    private fun r(kind: String, group: String, level: String, days: Int) =
        JSONObject().put("kind", kind).put("group", group).put("level", level).put("days_left", days).put("title", kind)

    private val dashboard = JSONObject().put("reminders", JSONArray(listOf(
        r("note", "task", "warn", 0), r("note", "task", "info", 1), r("disease", "disease", "alert", 0),
        r("vaccine_due", "vaccination", "warn", 0), r("benefit", "vaccination", "info", 0), r("benefit", "scheme", "info", 0),
        r("pond", "care", "alert", 0), r("low_stock", "care", "warn", 0))))

    @Test fun tasksAreOnlyWhatPeopleWrote() {
        assertEquals(listOf("note", "note"), ownTasks(dashboard).map { it.s("kind") })
        assertEquals(1, inPart(dashboard, AlertPart.Disease).size)
        assertEquals(2, inPart(dashboard, AlertPart.Vaccination).size)
        assertEquals(1, inPart(dashboard, AlertPart.Schemes).size)
    }

    @Test fun theBellLeavesOutNewsVaccinesAndSchemes() =
        assertEquals(listOf("note", "pond"), urgentTasks(dashboard).map { it.s("kind") })

    @Test fun campsAreVaccinationAndTheRestAreSchemes() {
        assertEquals(AlertPart.Vaccination, partOf(JSONObject().put("kind", "vaccination_camp")))
        for (k in listOf("subsidy", "loan", "scheme", "insurance", "other")) assertEquals(AlertPart.Schemes, partOf(JSONObject().put("kind", k)))
    }

    @Test fun newestPublishedFirst() {
        val list = listOf("" to "2026-12-05T02:00:00Z", "2026-12-12" to "2026-12-20T02:00:00Z", "2026-12-01" to "2026-12-21T02:00:00Z")
            .map { (day, found) -> JSONObject().put("reported_on", day).put("found_at", found) }
        assertEquals(listOf("2026-12-12", "", "2026-12-01"), newestFirst(list).map { it.s("reported_on") })
    }

    @Test fun aTapOpensWhatTheNoticeIsAbout() {
        fun page(k: String, id: String = "") = AlertLink(k, id, "f1").page()
        assertEquals(Page.Alerts(AlertPart.Disease, "news-1"), page("disease", "news-1"))
        assertEquals(Page.Alerts(AlertPart.Vaccination, "c1"), page("camp", "c1"))
        assertEquals(Page.Alerts(AlertPart.Schemes, "s1"), page("scheme", "s1"))
        assertEquals(Page.FeedItem("i1"), page("feed", "i1")); assertEquals(Page.Feed, page("feed"))
        assertEquals(Page.Plot("p1"), page("plot", "p1")); assertEquals(Page.Reminders("r1"), page("reminder", "r1"))
        assertEquals(Page.ShopOrder("o1"), page("order", "o1")); assertEquals("batch|b1", (page("vaccine", "batch|b1") as Page.Vaccines).subject)
        assertEquals(null, page("something else", "x"))
    }

    @Test fun aFindingIsToldOnce() {
        val told = HealthNotice.Told(setOf("f|old"))
        assertFalse(told.first("f|old"))
        assertTrue(told.first("f|new"))
        assertFalse(told.first("f|new"))
    }
}
