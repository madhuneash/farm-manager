package app.farmmanager

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShopTest {
    @Test fun soldAndNotHandedOver() {
        val w = waitingMap(JSONArray("""[{"kind":"batch","id":"b1","qty":300,"orders":["W1003","W1004"]},{"kind":"store","id":"s1","qty":2500,"orders":["W1005"]}]"""))
        assertEquals(300L to listOf("W1003", "W1004"), w["batch|b1"])
        assertEquals("🛒 300 sold on the website, waiting for handover", waitingText("batch", 300))
        assertEquals("🛒 2.5 kg sold on the website, waiting for handover", waitingText("store", 2500))
        assertEquals("🛒 Sold on the website, waiting for handover", waitingText("animal", 1))
    }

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

    @Test fun grownAnimalsAreForMeatUnlessTheyAreBreeders() {
        val can = listOf("meat", "breeding", "")
        assertEquals("meat", purposeFor(can, "", "")); assertEquals("breeding", purposeFor(can, "", "breeding"))
        assertEquals("breeding", purposeFor(can, "breeding", "")); assertEquals("", purposeFor(listOf(""), "meat", "breeding"))
    }

    @Test fun dropDownsFindTheAnswer() {
        L.lang = "en"
        val kgs = listOf("0.5", "1", "2.5")
        assertEquals("1", pickOf(kgs, "1.0")); assertEquals("2.5", pickOf(kgs, "2,5")); assertEquals(null, pickOf(kgs, "3")); assertEquals(null, pickOf(kgs, ""))
        L.lang = "ta"; assertEquals("Old age", pickOf(listOf("Heat", "Old age"), t("Old age"))); L.lang = "en"
        val type = androidx.compose.ui.text.input.KeyboardType.Number
        assertEquals(listOf("13", "1"), offered(listOf("13"), listOf("0.5", "1", "13", "x"), type))
        assertEquals(listOf("Gir", "Jersey"), offered(listOf("Gir"), listOf("gir", "Jersey"), androidx.compose.ui.text.input.KeyboardType.Text))
    }

    @Test fun aCropIsSoldAsWhatWasChosen() {
        fun u(l: String, unit: String, n: Int) = JSONObject().put("label", l).put("unit", unit).put("qty", n)
        val crop = JSONObject("""{"title":"Coconut","listing_id":"x","on_farm":9000,"why":"w","market_minor":3000,"ways":[],"source":{"kind":"crop","id":"p1","product":"","qty":1000}}""")
        val nuts = listOf(u("1 kg", "g", 1000), u("each", "g", 600))
        val a = produceCandidate(crop, JSONObject("""{"title":"Coconut","category":"produce","by_hand":false}"""), nuts[1], nuts, "")
        assertEquals("crop", a.getJSONObject("source").s("kind")); assertEquals(600, a.getJSONObject("source").optInt("qty")); assertEquals("each", a.getJSONArray("ways").getJSONObject(0).s("unit_label"))
        assertEquals(2, a.getJSONArray("ways").length()); assertEquals(9000, a.optInt("on_farm")); assertEquals("", a.s("listing_id"))
        val b = produceCandidate(crop, JSONObject("""{"title":"Coir pith","category":"compost","by_hand":true}"""), u("5 kg", "g", 5000), emptyList(), "")
        assertEquals("manual", b.getJSONObject("source").s("kind")); assertEquals("g", b.getJSONObject("source").s("unit")); assertEquals(5000, b.getJSONObject("source").optInt("qty"))
        assertEquals("a guessed weight isn't offered", 1, produceCandidate(crop, JSONObject("""{"title":"Coconut","by_hand":false}"""), nuts[0], listOf(nuts[0], u("each", "g", 1800).put("guess", true)), "").getJSONArray("ways").length())
        assertEquals("p1", b.s("subject_id")); assertEquals(0, b.optInt("on_farm")); assertTrue(!b.has("market_minor") && !b.has("ways"))
        assertEquals("Broom sticks", produceCandidate(crop, null, u("bundle", "piece", 1), emptyList(), "Broom sticks").s("title"))
    }

    @Test fun weightOnAnOrder() {
        val i = JSONObject().put("qty", 2).put("title", "Hens").put("unit_label", "each").put("rate_minor", 45000).put("unit_g", 1500)
        assertEquals("2 × Hens (about 3 kg in total, at ₹450 a kg)", itemLine(i, "INR"))
        assertEquals("1 × Hens (about 1.5 kg at ₹450 a kg)", itemLine(JSONObject(i.toString()).put("qty", 1), "INR"))
        assertEquals("2 × Hens (about 1 kg (2 fish), about 3 kg in total, at ₹450 a kg)", itemLine(JSONObject(i.toString()).put("unit_label", "about 1 kg (2 fish)"), "INR"))
        assertEquals("2 × Hens (3.2 kg weighed in total, at ₹450 a kg)", itemLine(i.put("weighed_g", 3200), "INR"))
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
        assertEquals(listOf("order-o1", "expired-p1"), n.map { it.key })
        assertFalse("a notification doesn't name the customer", n.any { "Asha" in it.title || "Asha" in it.text })
        assertEquals("a tap opens that order", Page.ShopOrder("o1"), n[0].link.page())
        assertTrue(ShopNotice.news(JSONObject()).isEmpty())
    }

    @Test fun timesAndDelivery() {
        assertTrue(isTime("07:00") && isTime("23:59")); assertFalse(isTime("7:00") || isTime("24:00"))
        val b = deliveryBody(listOf(JSONObject().put("category", "").put("prefixes", "600").put("fee_minor", 5000)), listOf(JSONObject().put("mode", "pickup").put("weekday", 6).put("from", "07:00").put("to", "09:00").put("capacity", 20).put("dates", JSONArray())))
        assertEquals("600", b.getJSONArray("zones").getJSONObject(0).getString("prefixes"))
        assertFalse(b.getJSONArray("slots").getJSONObject(0).has("dates"))
    }

    @Test fun whatIsPastedIntoAMarket() {
        assertEquals("Coconut oil\n\nPressed from copra.\nBrand: Generic\nPhoto: A Person, CC BY 4.0", marketText(" Coconut oil ", "Pressed from copra.\n", listOf("Brand" to "Generic", "Barcode number, if it has one" to ""), listOf("", "Photo: A Person, CC BY 4.0", "Photo: A Person, CC BY 4.0")))
    }

    @Test fun thePageAsksAgainOnlyWhileTheAgentWorks() {
        fun page(photo: String, ask: Boolean) = org.json.JSONObject("""{"can_ask":$ask,"ideas":[],"products":[{"status":"done","posts":[],"photos":[{"status":"$photo"}]}]}""")
        assertTrue(marketsBusy(page("looking", true)) && marketsBusy(page("", true)))
        assertFalse(marketsBusy(page("done", true)) || marketsBusy(page("failed", true)) || marketsBusy(page("", false)))
    }
}
