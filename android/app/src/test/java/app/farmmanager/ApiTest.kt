package app.farmmanager

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class ApiTest {
    @Test
    fun httpsIsAllowedAnywhere() {
        assertNull(Api.addressProblem("https://farm.example.com"))
    }

    @Test
    fun plainHttpOnlyOnOwnNetwork() {
        for (ok in listOf("http://192.168.1.20:8080", "http://10.0.2.2:8080", "http://172.20.1.5", "http://127.0.0.1:8080",
            "http://100.101.102.103:8080", "http://farm-pc.local:8080", "http://localhost:8080")) {
            assertNull(ok, Api.addressProblem(ok))
        }
        for (bad in listOf("http://farm.example.com", "http://8.8.8.8", "http://172.32.0.1", "http://192.169.1.1", "http://100.128.0.1")) {
            assertNotNull(bad, Api.addressProblem(bad))
        }
    }

    @Test
    fun oddAddressesAreRefused() {
        for (bad in listOf("", "192.168.1.20:8080", "ftp://192.168.1.20", "http://", "javascript:alert(1)")) {
            assertNotNull(bad, Api.addressProblem(bad))
        }
    }

    @Test
    fun sessionCookieIsRead() {
        assertEquals("abc123", Api.sessionFrom("fm_session=abc123; Path=/; HttpOnly; SameSite=Lax"))
        assertNull(Api.sessionFrom("other=1; Path=/"))
        assertNull(Api.sessionFrom("fm_session=; Max-Age=0"))
    }

    @Test
    fun quantitiesReadNaturally() {
        assertEquals("12", fmtQty(12.0))
        assertEquals("7.5", fmtQty(7.5))
    }
}
