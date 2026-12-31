package app.farmmanager

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

class HarvestTest {
    @Test fun saysWhatWasCounted() {
        assertEquals("100 nuts (about 60 kg)", harvestText(JSONObject("""{"qty":100,"unit":"nuts","unit_g":600,"qty_kg":60}""")))
        assertEquals("2.25 tonnes", harvestText(JSONObject("""{"qty":2.25,"unit":"tonnes","unit_g":1000000,"qty_kg":2250}""")))
        assertEquals("12 logs", harvestText(JSONObject("""{"qty":12,"unit":"logs"}""")))
        assertEquals("14 kg", harvestText(JSONObject("""{"qty_kg":14}""")))
        assertEquals("", harvestText(JSONObject()))
    }

    @Test fun unitsComeFromTheEngine() {
        val d = JSONObject("""{"harvest_units":{"":[{"label":"bunches","grams":15000,"guess":true},{"label":"kg","grams":1000,"weight":true}]}}""")
        assertEquals(HarvestUnit("bunches", 15000.0, guess = true), harvestUnits(d, "")[0])
        assertEquals("kg", harvestUnits(d, "another").single().label)
        assertEquals("kg", harvestUnits(null, "").single().label)
    }

    @Test fun correctingShowsTheCountAndTheWeightOnce() {
        fun keys(json: String) = entryFields("plot", "harvest", JSONObject(json)).map { it.key }
        assertEquals(listOf("qty", "qty_kg", "price_minor"), keys("""{"qty":100,"unit":"nuts","unit_g":600,"qty_kg":60}"""))
        assertEquals(listOf("qty", "price_minor"), keys("""{"qty":2,"unit":"tonnes","unit_g":1000000,"qty_kg":2000}"""))
        assertEquals(listOf("qty_kg", "price_minor"), keys("""{"qty_kg":14}"""))
    }
}
