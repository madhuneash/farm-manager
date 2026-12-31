package app.farmmanager

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TreesTest {
    private val plot = JSONObject("""{"crop_id":"custom","crop_name":"Mango","tree_crop":true,"trees":95,"trees_lost":5,"trees_replaced":2,"status":"growing",
        "crops":[{"id":"a","crop_id":"custom","crop_name":"Teak","tree_crop":true,"trees":null,"status":"growing"},{"id":"b","crop_id":"maize_grain","crop_name":"Maize","tree_crop":false,"trees":null,"status":"growing"}]}""")

    @Test fun onlyTreeCropsAreCounted() {
        assertEquals(listOf("" to 95, "a" to null), treeCrops(plot).map { it.id to it.have })
        assertEquals(95, treesIn(plot))
        assertNull("not counted yet is not zero", treesIn(JSONObject("""{"crop_id":"x","crop_name":"Teak","tree_crop":true,"trees":null}""")))
        assertEquals(emptyList<TreeCrop>(), treeCrops(JSONObject("""{"crop_id":"rice","crop_name":"Rice"}""")))
    }

    @Test fun treesOfTwoAgesStayApart() {
        L.lang = "en"
        val p = JSONObject("""{"crop_id":"custom","crop_name":"Coconut","tree_crop":true,"trees":20,"status":"growing","planted_on":"2023-04-01","age_days":1370,"age_stage":"growing",
            "crops":[{"id":"o","crop_id":"custom","crop_name":"Coconut","tree_crop":true,"trees":14,"status":"growing","planted_on":"2000-12-01","age_days":9526,"age_stage":"yielding","tree_stage":""}]}""")
        assertEquals(listOf(20 to "growing", 14 to "yielding"), treeCrops(p).map { it.have to it.stage })
        assertEquals("one crop, not Coconut + Coconut", "Coconut", cropNames(p))
        assertEquals("Coconut (2000)", cropOfLog(p, JSONObject("""{"data":{"plot_crop_id":"o"}}""")))
        assertEquals(listOf("26 years", "3 years", "3 months", "12 days", ""), listOf(9526, 1370, 100, 12, null).map(::treeAgeText))
        assertEquals("🪓 Ready to cut", stageWord("yielding", timber = true))
        assertEquals("🪴 Full grown", stageWord("yielding", plant = true))
    }

    @Test fun entriesReadAsWords() {
        L.lang = "en"
        fun log(d: String) = JSONObject().put("data", JSONObject(d))
        val died = log("""{"change":"died","count":5,"crop_name":"Mango","replanted":2,"replanted_name":"Teak"}""")
        assertEquals("🥀 Mango: 5 died", treeLine(died))
        assertEquals("♻️ Replaced: 2 · Teak", treeSwap(died))
        assertEquals("Not replaced", treeSwap(log("""{"change":"removed","count":1,"crop_name":"Mango"}""")))
        assertEquals("", treeSwap(log("""{"change":"count","count":100,"crop_name":"Mango"}""")))
    }

    @Test fun aLossCanBeCorrectedButNotTurnedIntoSomethingElse() {
        val d = JSONObject("""{"change":"died","count":5,"crop_name":"Mango","tree_key":"|custom|mango"}""")
        val fields = entryFields("plot", "trees", d)
        assertEquals(listOf("count", "cause", "replanted"), fields.map { it.key })
        assertEquals("""{"replanted":3}""", entryChanges(fields, d, mapOf("count" to "5", "cause" to "", "replanted" to "3"), "INR").toString())
        assertEquals(listOf("count"), entryFields("plot", "trees", JSONObject("""{"change":"count","count":5,"crop_name":"Mango"}""")).map { it.key })
    }
}
