package app.farmmanager

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** Some phones draw the wrong letter for a plain arrow or tick, so every such sign in the app must be in its own font (stickers/signs.py). */
class SignsTest {
    @Test fun everySignIsInTheAppsOwnFont() {
        val drawn = signsIn(File("src/main/res/font/stickers.ttf"))
        val pictures = "⏰⏳⚪⚫⛔✅✨❌❔➕➖➗⭐" // always drawn as pictures, by the phone's own picture font
        val wrong = sortedSetOf<String>(); var seen = 0
        File("src/main/java").walk().filter { it.extension == "kt" }.forEach { f ->
            f.readLines().forEachIndexed { n, line ->
                if (line.trimStart().let { it.startsWith("//") || it.startsWith("*") || it.startsWith("/*") }) return@forEachIndexed
                line.forEachIndexed { i, c ->
                    if (c.code !in 0x2190..0x2BFF && c != '＋' || c == '−' || c in pictures || line.getOrNull(i + 1) == '\uFE0F') return@forEachIndexed
                    seen++
                    if (c.code !in drawn) wrong += "$c in ${f.name}:${n + 1}"
                }
            }
        }
        assertTrue("no signs found: is the path right?", seen > 50)
        assertEquals("these need a drawing in stickers/signs.py, or U+FE0F after them", emptySet<String>(), wrong)
    }

    /** The letters a font has, from its own table of them (cmap, the plain format for the first 65,536). */
    private fun signsIn(file: File): Set<Int> {
        val b = java.nio.ByteBuffer.wrap(file.readBytes()) // fonts count from the big end, as this does
        fun u16(at: Int) = b.getShort(at).toInt() and 0xFFFF
        val cmap = (0 until u16(4)).map { 12 + it * 16 }.first { i -> String(ByteArray(4) { b.get(i + it) }) == "cmap" }.let { b.getInt(it + 8) }
        val at = (0 until u16(cmap + 2)).map { cmap + b.getInt(cmap + 4 + it * 8 + 4) }.first { u16(it) == 4 }
        val n = u16(at + 6) / 2
        return (0 until n).flatMap { i -> (u16(at + 16 + 2 * n + 2 * i)..u16(at + 14 + 2 * i)).toList() }.filter { it != 0xFFFF }.toSet()
    }

    @Test fun aSpeechProblemSaysWhatToDo() {
        assertTrue(speechProblem(2, true).contains("internet"))
        assertTrue(speechProblem(9, true).contains("not allowed"))
        assertTrue(speechProblem(12, true).contains("language"))
        assertTrue(speechProblem(8, true).contains("busy"))
        assertTrue(speechProblem(7, true).contains("not clear"))
        assertTrue(speechProblem(7, false).contains("Nothing was heard"))
    }
}
