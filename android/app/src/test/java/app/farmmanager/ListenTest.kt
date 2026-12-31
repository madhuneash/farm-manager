package app.farmmanager

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Listening goes on through pauses until the button is pressed, or nothing new is heard for ten seconds. */
class ListenTest {
    private var now = 1_000L
    private val waiting = mutableListOf<Pair<Long, () -> Unit>>()
    private var opened = 0; private var ends = 0; private var onPhone = false
    private var heard: String? = null
    private var failed: Pair<String, String>? = null
    private val ears = Listener({ heard = it }, { why, said -> failed = why to said }, { now }, { ms, what -> waiting += now + ms to what }, { true }) {
        object : Mic {
            override fun open(language: String, onPhone: Boolean) { opened++; this@ListenTest.onPhone = onPhone }
            override fun end() { ends++ }
            override fun close() {}
        }
    }
    private fun pass(ms: Long) {
        val until = now + ms
        while (true) { val next = waiting.filter { it.first <= until }.minByOrNull { it.first } ?: break; waiting.remove(next); now = next.first; next.second() }
        now = until
    }

    @Test fun aPauseDoesNotEndIt() {
        ears.start("en-IN")
        ears.partial("picked"); ears.result("picked 40 coconuts"); pass(6_000)
        assertTrue(ears.on); assertEquals(null, heard); assertEquals("listens again after the pause", 2, opened)
        ears.problem(7); pass(1_000); assertTrue("hearing nothing for a moment is only a pause", ears.on)
        ears.partial("from the north field"); assertEquals("picked 40 coconuts from the north field", ears.words)
        ears.finish(); assertEquals(1, ends); assertEquals("the last words are waited for", null, heard)
        ears.result("from the north field today")
        assertEquals("picked 40 coconuts from the north field today", heard); assertFalse(ears.on)
    }

    @Test fun tenQuietSecondsGoOnWithWhatWasSaid() {
        ears.start("en-IN"); ears.partial("12 eggs"); pass(9_000)
        assertTrue(ears.on); assertTrue("the last seconds are counted down", ears.left in 1..2)
        ears.partial("12 eggs today"); pass(9_000); assertTrue("a new word starts the ten seconds again", ears.on)
        pass(2_000); ears.result("12 eggs today"); assertEquals("12 eggs today", heard)
    }

    @Test fun tenSecondsOfNothingStops() {
        ears.start("en-IN")
        repeat(3) { pass(2_500); ears.problem(6) }
        pass(3_000); if (ears.on) ears.problem(7)
        assertFalse(ears.on); assertEquals(null, heard); assertTrue(failed!!.first.contains("Nothing was heard"))
    }

    @Test fun pressingTheButtonBetweenTurnsOrWithNoAnswerStillWorks() {
        ears.start("en-IN"); ears.result("5 kg feed"); ears.finish(); assertEquals("5 kg feed", heard)
        heard = null; ears.start("en-IN"); ears.partial("6 kg feed"); ears.finish(); pass(3_500); assertEquals("a service that never answers", "6 kg feed", heard)
    }

    @Test fun aProblemKeepsTheWords() {
        ears.start("en-IN"); ears.partial("sold 3 goats"); ears.problem(2); pass(200)
        assertTrue("without the internet the phone listens by itself", ears.on && onPhone)
        ears.problem(2); assertEquals("sold 3 goats", failed!!.second); assertEquals("nothing is sent on by itself", null, heard)
        ears.start("en-IN", "sold 3 goats"); ears.partial("for 9000"); assertEquals("sold 3 goats for 9000", ears.words)
    }
}
