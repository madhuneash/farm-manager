package app.farmmanager

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShopTest {
    @Test fun neverMoreThanLogged() {
        assertEquals(7L, mostUnits(42, 6)) // 42 eggs make 7 packs of 6
        assertEquals(7L, mostUnits(47, 6))
        assertEquals(0L, mostUnits(5, 6))
        assertEquals(0L, mostUnits(42, 0)) // no pack size yet
        assertEquals(3L, mostUnits(1500, 500))
    }

    @Test fun onlyFullGrownForMeat() {
        fun w(stage: String, purpose: String, id: String) = JSONObject().put("stage", stage).put("purpose", purpose).put("id", id)
        val all = listOf(w("baby", "", "a"), w("young", "", "b"), w("adult", "meat", "c"), w("adult", "breeding", "d"), w("adult", "breeding", "e"))
        assertEquals(listOf(""), purposesAt(all, "baby")); assertEquals(listOf("meat", "breeding"), purposesAt(all, "adult"))
        assertEquals(listOf("d", "e"), waysFor(all, "adult", "breeding").map { it.getString("id") })
        assertEquals(listOf(""), purposesAt(emptyList(), "young")); assertTrue("meat" in purposesAt(emptyList(), "adult"))
        assertEquals(2, waysFor(listOf(w("", "", "x"), w("", "breeding", "y")), "", "").size) // eggs: every way
    }

    @Test fun weightOnAnOrder() {
        val i = JSONObject().put("qty", 2).put("title", "Hens").put("unit_label", "each").put("rate_minor", 45000).put("unit_g", 1500)
        assertTrue(itemLine(i, "INR").contains("about 3 kg at")); assertTrue(itemLine(i.put("weighed_g", 3200), "INR").contains("3.2 kg weighed at"))
        assertEquals("2 × Hens (each)", itemLine(i.put("rate_minor", 0), "INR"))
    }

    @Test fun amountsRead() {
        assertEquals("42", poolAmount(42, "piece"))
        assertEquals("1.5 kg", poolAmount(1500, "g"))
        assertEquals("250 ml", poolAmount(250, "ml"))
        assertEquals("ml", unitOf("milk")); assertEquals("g", unitOf("crop")); assertEquals("piece", unitOf("batch"))
    }

    @Test fun savingKeepsWhatWasNotChanged() {
        val l = JSONObject().put("title", "Eggs").put("price_minor", JSONObject.NULL).put("care", "Keep cool").put("status", "live").put("available", 7).put("photos", JSONArray())
        val b = listingBody(l, "status" to "paused")
        assertEquals("paused", b.getString("status")); assertEquals("Keep cool", b.getString("care")); assertTrue(b.isNull("price_minor"))
        assertFalse("only what the laptop takes", b.has("available") || b.has("photos"))
        assertTrue(listingBody(l, "price_minor" to null).isNull("price_minor"))
    }

    @Test fun eachOrderAndWarningIsToldOnce() {
        val d = JSONObject().put("new_orders", JSONArray().put(JSONObject().put("id", "o1").put("number", "FS-1").put("name", "Asha").put("total_minor", 12000).put("currency", "INR")))
            .put("alerts", JSONArray().put(JSONObject().put("key", "expired-p1").put("level", "warn").put("title", "Eggs expired and is off the website")))
        val n = ShopNotice.news(d)
        assertEquals(listOf("order-o1", "expired-p1"), n.map { it.first })
        assertFalse("a notification doesn't name the customer", n.any { "Asha" in it.second })
        assertTrue(ShopNotice.news(JSONObject()).isEmpty())
    }

    @Test fun timesAndDelivery() {
        assertTrue(isTime("07:00") && isTime("23:59")); assertFalse(isTime("7:00") || isTime("24:00"))
        val b = deliveryBody(listOf(JSONObject().put("category", "").put("prefixes", "600").put("fee_minor", 5000)), listOf(JSONObject().put("mode", "pickup").put("weekday", 6).put("from", "07:00").put("to", "09:00").put("capacity", 20).put("dates", JSONArray())))
        assertEquals("600", b.getJSONArray("zones").getJSONObject(0).getString("prefixes"))
        assertFalse(b.getJSONArray("slots").getJSONObject(0).has("dates"))
    }
}
