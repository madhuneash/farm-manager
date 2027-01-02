package app.farmshop

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class SayTest {
    private val shop = Shop(JSONObject("""{"name":"Green Hollow Farm","country":"IN","currency":"INR","hold_minutes":20,"live_fish_policy":"Fish","live_animal_policy":"Animals",
        "categories":[{"id":"produce","name":"Vegetables & fruit","live":false},{"id":"poultry","name":"Poultry","live":true},{"id":"fish","name":"Fresh fish","live":false},{"id":"ornamental","name":"Ornamental fish","live":true},{"id":"eggs","name":"Eggs","live":false}]}"""))
    private fun o(s: String) = JSONObject(s)

    @Test fun addresses() {
        assertEquals("https://shop.example.com", cleanAddress(" shop.example.com/ "))
        assertEquals("https://example.com/shop", cleanAddress("https://example.com/shop/"))
        assertEquals("http://192.168.1.5:8090", cleanAddress("192.168.1.5:8090"))
        assertEquals("http://100.70.1.2:8090", cleanAddress("http://100.70.1.2:8090"))
        for (bad in listOf("", "http://shop.example.com", "http://100.128.0.1", "http://172.32.0.1", "http://10.0.0.1.evil.example", "ftp://example.com", "https://a:b@example.com", "https://example.com/?x=1", "javascript:alert(1)", "two words"))
            assertThrows("\"$bad\" is refused", Problem::class.java) { cleanAddress(bad) }
    }

    @Test fun cookies() {
        assertEquals("shop_cart" to "abc=", readCookie("shop_cart=abc=; Path=/; HttpOnly; Max-Age=2592000"))
        assertEquals("shop_session" to null, readCookie("shop_session=; Path=/; Max-Age=0"))
        assertEquals("shop_session" to null, readCookie("shop_session=x; Max-Age=-1"))
        assertNull(readCookie("other=1; Path=/"))
    }

    @Test fun refusals() {
        assertEquals("Only 2 left", failure("""{"error":"Only 2 left","code":"stock"}""", 409).message)
        assertEquals("stock", failure("""{"error":"Only 2 left","code":"stock"}""", 409).code)
        assertEquals("Something went wrong. Please try again.", failure("<html>", 502).message)
        assertEquals("The shop has moved. Check its address.", failure(null, 301).message)
    }

    @Test fun prices() {
        assertEquals("₹25,000", money(2500000, "INR")); assertEquals("₹42.50", money(4250, "INR")); assertEquals("₹0", money(0, "INR"))
        val bird = o("""{"category":"poultry","price":67500,"rate":45000,"unit_g":1500,"unit_label":"each","purpose":"meat","stage":"Adults"}""")
        assertEquals("₹450", shop.price(bird)); assertEquals("/ kg live weight", shop.per(bird)); assertEquals("About 1.5 kg, ₹675 each", shop.about(bird))
        assertEquals(listOf("Adults", "For meat"), tags(bird)); assertTrue(shop.isLive(bird)); assertEquals("Animals", shop.policy(bird))
        assertEquals("/ 6 eggs", shop.per(o("""{"category":"eggs","price":4200,"unit_label":"6 eggs"}""")))
        assertEquals("For hatching", useName(o("""{"category":"eggs","purpose":"breeding"}""")))
        assertEquals("950 g", weight(950)); assertEquals("1.25 kg", weight(1250)); assertEquals("10 kg", weight(10000))
        assertEquals("about 3 kg in total, at ₹450 a kg", weighed(shop, o("""{"rate_minor":45000,"unit_g":1500,"qty":2}""")))
        assertEquals("2.9 kg weighed in total, at ₹450 a kg", weighed(shop, o("""{"rate_minor":45000,"unit_g":1500,"qty":2,"weighed_g":2900}""")))
        assertEquals("about 1.5 kg at ₹450 a kg", sized(shop, o("""{"rate_minor":45000,"unit_g":1500,"qty":1,"unit_label":"each"}""")))
        assertEquals("6 eggs", sized(shop, o("""{"qty":2,"unit_label":"6 eggs"}""")))
    }

    @Test fun awaitingPaymentShowsOnlyWhenNoneIsLeft() {
        assertEquals("3 in stock", stock(o("""{"available":3,"awaiting_payment":2}""")))
        assertEquals("Out of stock · 2 awaiting payment", stock(o("""{"available":0,"awaiting_payment":2}""")))
        val two = o("""{"available":0,"awaiting_payment":2}"""); val shop = Shop(o("""{"currency":"INR"}"""))
        assertEquals("Out of stock", stock(two, brief = true)); assertEquals("2 awaiting payment", extra(shop, two)); assertEquals("", extra(shop, o("""{"available":3,"awaiting_payment":2}""")))
        assertTrue(extra(shop, o("""{"available":3,"rate":36000,"unit_g":2500,"price":90000}""")).startsWith("About 2.5 kg, "))
        assertEquals("Out of stock", stock(o("""{"available":0}"""))); assertEquals("Reserved", stock(o("""{"available":0,"reserved":true}""")))
        assertEquals("4 left to pre-order", stock(o("""{"available":4,"preorder_on":"2027-02-01"}""")))
    }

    @Test fun countdown() { assertEquals("20:00", clock(1_200_000)); assertEquals("19:59", clock(1_198_400)); assertEquals("00:01", clock(1)); assertEquals("00:00", clock(-5)) }

    @Test fun searching() {
        val eggs = o("""{"title":"Chicken eggs","category":"eggs","description":"From free hens","price":1}""")
        assertTrue(matches(shop, eggs, "", "", "  EGG hens ")); assertFalse(matches(shop, eggs, "", "", "eggs duck")); assertFalse(matches(shop, eggs, "poultry", "", "")); assertTrue(matches(shop, eggs, "eggs", "", ""))
        assertFalse(matches(shop, eggs, "", "meat", ""))
    }

    @Test fun orderSteps() {
        val sent = steps(o("""{"mode":"delivery","status":"packed","live":true,"events":[{"kind":"status","status":"awaiting_payment","at_ms":1},{"kind":"status","status":"paid","at_ms":2},{"kind":"email","status":"","at_ms":3},{"kind":"status","status":"packed","at_ms":4}]}"""))
        assertEquals(listOf("Order placed", "Payment confirmed", "Preparing and health check", "Packed", "Out for delivery", "Delivered"), sent.map { it.name })
        assertEquals(listOf(true, true, true, true, false, false), sent.map { it.done }); assertEquals("Packed", sent.single { it.now }.name)
        val off = steps(o("""{"mode":"pickup","status":"cancelled","events":[{"kind":"status","status":"paid","at_ms":2},{"kind":"status","status":"cancelled","at_ms":5}]}"""))
        assertEquals(listOf("Order placed", "Payment confirmed", "Cancelled"), off.map { it.name })
        assertEquals("Collected", steps(o("""{"mode":"pickup","status":"paid","events":[]}""")).last().name)
    }

    @Test fun deliveryTimes() {
        val slots = listOf(o("""{"id":"b","mode":"delivery","from":"16:00","to":"18:00","dates":["2027-01-02","2027-01-09"]}"""), o("""{"id":"a","mode":"delivery","from":"08:00","to":"10:00","dates":["2027-01-02"]}"""), o("""{"id":"p","mode":"pickup","from":"09:00","to":"10:00","dates":["2027-01-01"]}"""))
        assertEquals(listOf("a" to "2027-01-02", "b" to "2027-01-02", "b" to "2027-01-09"), times(slots, "delivery", "").map { it.first })
        assertEquals(listOf("b" to "2027-01-09"), times(slots, "delivery", "2027-01-05").map { it.first })
    }

    @Test fun addressesAtCheckout() {
        val ok = mapOf("line1" to "1 Sample Road", "city" to "Exampleville", "postcode" to "600 001")
        assertEquals("", wrongAddress(ok, true)); assertEquals("Enter a 6-digit PIN code", wrongAddress(ok + ("postcode" to "06001"), true)); assertEquals("", wrongAddress(ok + ("postcode" to "SW1A 1AA"), false))
        assertEquals("Enter the town or city", wrongAddress(ok - "city", true))
    }

    @Test fun paymentPageCannotBeBrokenByAName() {
        val page = payPage(shop, o("""{"number":"W1","name":"</script><script>alert(1)</script>","email":"a@b.c","phone":"1"}"""), o("""{"key":"k","order_id":"o","amount":100,"currency":"INR"}"""))
        assertFalse(page.contains("</script><script>alert")); assertEquals(2, Regex("</script>").findAll(page).count())
        assertTrue(isPayApp("upi")); assertTrue(isPayApp("intent")); for (no in listOf("https", "file", "content", "javascript", "data", null)) assertFalse(isPayApp(no))
    }
}
