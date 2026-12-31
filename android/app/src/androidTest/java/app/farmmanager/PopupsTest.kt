package app.farmmanager

import android.app.NotificationChannel
import android.app.NotificationManager
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Each thing told has a notice and a target of its own. */
class PopupsTest {
    @Test fun eachNoticeOpensItsOwnPage() {
        val c = InstrumentationRegistry.getInstrumentation().targetContext
        InstrumentationRegistry.getInstrumentation().uiAutomation.grantRuntimePermission(c.packageName, "android.permission.POST_NOTIFICATIONS")
        val links = listOf(AlertLink("order", "o 1/2", "f1"), AlertLink("vaccine", "batch|b1", "f1"), AlertLink("shop", "", "f2"))
        assertEquals(links, links.map { AlertLink.of(it.uri()) })
        assertNull(AlertLink.of(android.net.Uri.parse("https://open/order/1"))); assertNull(AlertLink.of(null))
        assertEquals("each has its own intent", 3, links.map { Popups.open(c, it) }.toSet().size)
        val nm = c.getSystemService(NotificationManager::class.java)
        nm.cancelAll(); nm.createNotificationChannel(NotificationChannel("popups-test", "Test", NotificationManager.IMPORTANCE_LOW))
        Popups.show(c, "popups-test", 77, "Several", AlertLink("shop", "orders", "f1"), links.map { News(it.kind, it.kind, "Made up", it) })
        Thread.sleep(800)
        val shown = nm.activeNotifications.filter { it.id == 77 }
        assertEquals(4, shown.size) // three and the head of the bundle
        assertEquals(4, shown.map { it.notification.contentIntent }.toSet().size)
        nm.cancelAll(); nm.deleteNotificationChannel("popups-test")
    }
}
