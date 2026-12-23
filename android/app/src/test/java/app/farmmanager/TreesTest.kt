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
