package app.farmmanager

import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The pure rules behind the look: one decimal point, even button rows and what the bell keeps. */
class LookTest {
    @After fun reset() { Notices.clear() }

    @Test fun aNewDecimalPointReplacesTheOldOne() {
        assertEquals("12.5", oneDecimal("12.", "12.5"))
        assertEquals("125.", oneDecimal("12.5", "12.5."))
        assertEquals("1.25", oneDecimal("12.5", "1.2.5"))
        assertEquals("", oneDecimal("1", ""))
        assertEquals("1234", oneDecimal("123", "1234"))
    }

    @Test fun amountsAreAlwaysShown() = assertTrue(money(4555000, "INR").endsWith("45,550"))

    @Test fun buttonsShareTheirRowsEvenly() {
        assertEquals("four where three fit: 2 and 2", 2, evenColumns(4, 100, 330, 8))
        assertEquals("five: 3 and 2", 3, evenColumns(5, 100, 330, 8))
        assertEquals("all in one row where they fit", 3, evenColumns(3, 100, 330, 8))
        assertEquals("too wide to share", 1, evenColumns(3, 200, 330, 8))
        assertEquals(1, evenColumns(1, 100, 330, 8))
    }

    @Test fun aRecordIsCalledByItsOwnName() {
        val flock = JSONObject().put("tag", "CHK-26-B001").put("name", "")
        assertEquals("CHK-26-B001", callName(flock)); assertEquals("CHK-26-B001", batchLabel(flock))
        flock.put("name", "Brown layers")
        val plot = JSONObject().put("code", "PLT-01").put("name", "PLT-01").put("crop_name", "Coconut") // no name of its own yet
        assertEquals("Coconut · PLT-01", plotLabel(plot)); assertEquals("", plotOwn(plot))
        plot.put("name", "North field"); assertEquals("North field · PLT-01", plotLabel(plot))
        assertEquals("Brown layers", callName(flock)); assertEquals("Brown layers · CHK-26-B001", batchLabel(flock))
    }

    private fun task(title: String) = JSONObject().put("kind", "vaccine").put("level", "alert").put("title", title).put("detail", "")

    @Test fun theBellFollowsUrgentTasks() {
        Notices.syncUrgent(listOf(task("A"), task("B")))
        assertEquals(listOf("A", "B"), Notices.all.map { it.title })
        Notices.syncUrgent(listOf(task("A"), task("B"))) // the same tasks are not said twice
        assertEquals(2, Notices.unread)
        Notices.markAllRead()
        assertEquals(0, Notices.unread)
        Notices.dismiss(Notices.all.first { it.title == "A" }.id)
        Notices.syncUrgent(listOf(task("A"), task("B"))) // dismissed stays dismissed
        assertEquals(listOf("B"), Notices.all.map { it.title })
        Notices.syncUrgent(emptyList()) // dealt with: gone by itself
        assertTrue(Notices.all.isEmpty())
        Notices.syncUrgent(listOf(task("A"))) // and new again when it comes back
        assertEquals(1, Notices.unread)
    }

    @Test fun theBellKeepsTheNewestFifty() {
        repeat(60) { Notices.post("✅", "n$it") }
        assertEquals(50, Notices.all.size)
        assertEquals("n59", Notices.all.first().title)
    }
}
