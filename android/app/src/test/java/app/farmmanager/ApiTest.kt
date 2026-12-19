package app.farmmanager

import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Test

class ApiTest {
    @Test
    fun engineErrorsReadPlainly() {
        assertEquals("Wrong pairing code", Api.errorMessage("""{"error":"wrong pairing code"}""", 403))
        assertEquals("Something went wrong (error 500).", Api.errorMessage("not json", 500))
        assertEquals("Something went wrong (error 502).", Api.errorMessage(null, 502))
    }

    @Test
    fun fingerprintIsSplitForReading() {
        val fp = "1A2B 3C4D 5E6F 7081 92A3 B4C5 D6E7 F809 1A2B 3C4D 5E6F 7081 92A3 B4C5 D6E7 F809"
        assertEquals("1A2B 3C4D 5E6F 7081 92A3 B4C5 D6E7 F809\n1A2B 3C4D 5E6F 7081 92A3 B4C5 D6E7 F809", Api.fingerprintLines(fp))
    }

    @Test
    fun syncTimesReadNaturally() {
        val now = Instant.parse("2026-12-19T12:00:00Z")
        assertEquals("never", ago(null, now))
        assertEquals("just now", ago("2026-12-19T11:59:40Z", now))
        assertEquals("5 min ago", ago("2026-12-19T11:55:00Z", now))
        assertEquals("3 h ago", ago("2026-12-19T09:00:00Z", now))
        assertEquals("yesterday", ago("2026-12-18T10:00:00Z", now))
        assertEquals("4 days ago", ago("2026-12-15T12:00:00Z", now))
    }

    @Test
    fun syncResultsReadNaturally() {
        assertEquals("⇅ Up to date with the laptop", syncMessage(0, 0))
        assertEquals("⇅ Synced: 1 change sent, 3 changes received", syncMessage(1, 3))
    }

    @Test
    fun engineStartFailureIsShort() {
        assertEquals("The farm engine stopped at start: SIGSYS: bad system call", Engine.startFailure("\nSIGSYS: bad system call\nPC=0x410e0e m=0\n..."))
        assertEquals("The farm engine stopped at start.", Engine.startFailure(""))
    }

    @Test
    fun quantitiesReadNaturally() {
        assertEquals("12", fmtQty(12.0))
        assertEquals("7.5", fmtQty(7.5))
    }
}
