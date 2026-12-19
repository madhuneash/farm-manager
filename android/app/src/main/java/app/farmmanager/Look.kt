package app.farmmanager

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color

/**
 * The app's two looks: the animated farm scene, or a plain professional one with no animation.
 * Chosen in Settings → Look and kept on the phone.
 */
internal object Look {
    var pro by mutableStateOf(false)

    val ink: Color get() = if (pro) Color(0xFF1D2939) else Color(0xFF234D12)
    val primary: Color get() = if (pro) Color(0xFF1F5F8B) else Color(0xFF3E7B27)
    val soft: Color get() = if (pro) Color(0xFFDCE8F2) else Color(0xFFD7EBC8)
    val card: Color get() = if (pro) Color.White else Color(0xF2FFFFFF)
    val rail: Color get() = if (pro) Color(0xFFEEF1F5) else Color(0xCCFFFFFF)
    val page: Color get() = Color(0xFFF5F7FA)
    val line: Color get() = Color(0xFFE3E7ED)
}
