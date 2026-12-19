package app.farmmanager

import androidx.compose.ui.geometry.Rect
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SlidesTest {
    private val aspect = 0.5f // a tall phone screen

    @Test fun framedHeadIsCentredWithRoomAround() {
        // An 800×600 photo with the cow's head on the right.
        val head = Rect(0.6f, 0.1f, 0.8f, 0.4f)
        val crop = slideCrop(800f, 600f, aspect, head)
        assertEquals(aspect, crop.width / crop.height, 0.01f)
        assertTrue("head inside the crop", crop.left <= 480f && crop.right >= 640f && crop.top <= 60f && crop.bottom >= 240f)
        assertTrue("crop inside the photo", crop.left >= 0f && crop.right <= 800f && crop.top >= 0f && crop.bottom <= 600f)
        assertEquals("centred on the head across", 560f, crop.center.x, 1f)
    }

    @Test fun noFrameShowsTheMiddle() {
        val crop = slideCrop(800f, 600f, aspect, null)
        assertEquals(600f, crop.height, 0.5f)
        assertEquals(400f, crop.center.x, 0.5f)
    }

    @Test fun zoomClosesInButStaysInside() {
        val head = Rect(0.0f, 0.0f, 0.2f, 0.2f) // in the corner
        val a = slideCrop(800f, 600f, aspect, head, 1f)
        val b = slideCrop(800f, 600f, aspect, head, 1.15f)
        assertTrue(b.width < a.width)
        assertEquals(0f, b.left, 0.01f)
        assertEquals(0f, b.top, 0.01f)
    }
}
