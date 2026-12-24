package app.farmmanager

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PlacesTest {
    private val way = JSONObject("""{"id":"loose","species":"cow","covered_m2":3.5,"open_m2":7}""")

    @Test fun roomIsCountedInWholeAnimals() {
        assertEquals(10 to 5, roomFor(way, 35.0, 41.9))
        assertEquals(9 to null, roomFor(way, 34.9, 0.0)) // no yard size given: nothing said about it
        assertEquals(null to null, roomFor(null, 35.0, 0.0))
    }

    @Test fun ownNameComesBeforeTheCode() {
        assertEquals("Hen house · SHD-01", placeLabel(JSONObject("""{"code":"SHD-01","name":"Hen house"}""")))
        assertEquals("SHD-02", placeLabel(JSONObject("""{"code":"SHD-02","name":"SHD-02"}""")))
    }

    @Test fun waysAreOnlyThisAnimals() {
        val guide = JSONObject().put("ways", JSONArray().put(way).put(JSONObject("""{"id":"litter","species":"chicken","covered_m2":0.1}""")))
        assertEquals(listOf("loose"), waysFor(guide, "cow").map { it.s("id") })
        assertTrue(waysFor(guide, "goat").isEmpty())
    }

    @Test fun aPlanGoesOutInMetresAndComesBackAsTyped() {
        val f = PlanForm().apply { clear("cent"); pieces[0].shape = "area"; pieces[0].area = "50"; counts["chicken"] = "300"; counts["cow"] = ""; rate = "400"; feed = "30"; road = "west"; wet = true }
        assertTrue(f.ready)
        val j = f.json("INR")
        assertEquals(2023.43, j.getJSONArray("pieces").getJSONObject(0).getDouble("area_m2"), 0.01)
        assertEquals(430556, j.getLong("build_rate")) // 400 rupees a square foot, in paise a square metre
        assertEquals(0, j.getJSONArray("animals").getJSONObject(1).getInt("count")) // empty: as many as fit
        val back = PlanForm().apply { fill(j, "cent", 100.0) }
        assertEquals(listOf("50", "400", "30", "west", "300", ""), listOf(back.pieces[0].area, back.rate, back.feed, back.road, back.counts["chicken"], back.counts["cow"]))
        assertTrue(back.wet && !back.coastal)
    }

    @Test fun landOfAnyShapeComesBackAsTyped() {
        val f = PlanForm().apply { clear("cent"); counts["goat"] = "" }
        val p = f.pieces[0].apply { shape = "l"; ew = "160"; ns = "140"; cutEw = "80" }
        assertFalse("the corner isn't measured yet", f.ready)
        p.cutNs = "60"; p.corner = "sw"; p.things.add(ThingForm("well", "6", "6", "0", "10"))
        f.pieces.add(PieceForm().apply { shape = "quad"; listOf("100", "80", "110", "75").forEachIndexed { i, v -> sides[i] = v }; diagonal = "130" })
        f.pieces.add(PieceForm().apply { shape = "walk"; steps[0].m = "50"; steps[1].m = "40.5" }) // the last side is left to the engine
        assertTrue(f.ready)
        val j = f.json("INR").getJSONArray("pieces")
        assertEquals(listOf(48.768, 42.672, 24.384, 18.288), listOf("east_west_m", "north_south_m", "cut_ew_m", "cut_ns_m").map { Math.round(j.getJSONObject(0).getDouble(it) * 1000) / 1000.0 })
        assertEquals(2, j.getJSONObject(2).getJSONArray("steps").length())
        val back = PlanForm().apply { fill(JSONObject().put("pieces", j), "cent", 100.0) }.pieces
        assertEquals(listOf("l", "quad", "walk"), back.map { it.shape })
        assertEquals(listOf("160", "140", "80", "60", "sw"), back[0].run { listOf(ew, ns, cutEw, cutNs, corner) })
        assertEquals(listOf("well", "6", "0", "10"), back[0].things[0].run { listOf(kind, ew, west, north) })
        assertEquals(listOf("100", "80", "110", "75", "130"), back[1].sides + back[1].diagonal)
        assertEquals(listOf("50", "40.5"), back[2].steps.map { it.m })
    }

    @Test fun theShedPageOffersOnlyWhatAShedCanHave() {
        val offered = quickOptions(QuickContext(species = "chicken", subjectType = "location", subjectId = "x"))
        assertFalse(Quick.Reminder in offered || Quick.Help in offered)
        assertTrue(offered.isNotEmpty())
    }
}
