package app.farmmanager

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color

/**
 * How the app looks: navy and silver (the default), the animated farm scene, or the farm's own photos with the
 * phone's wallpaper colours; and light, dark or the phone's setting. Chosen in Settings and kept on the phone.
 * The colours come from the theme (Theme.kt), so they adapt to light and dark.
 */
internal object Look {
    val styles = listOf("silver", "farm", "photos")
    var style by mutableStateOf("silver")
    var mode by mutableStateOf("system") // system | light | dark

    /** The photo look, and the moving farm scene. */
    val pro: Boolean get() = style == "photos"
    val scene: Boolean get() = style == "farm"

    val ink: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onSurface
    val primary: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.primary
    val soft: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.secondaryContainer
    val card: Color @Composable @ReadOnlyComposable get() = when {
        scene -> MaterialTheme.colorScheme.surfaceContainerLow.copy(alpha = 0.94f)
        pro -> MaterialTheme.colorScheme.surfaceContainerLow
        else -> MaterialTheme.colorScheme.surfaceContainerHigh
    }
    val rail: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surfaceContainer.copy(alpha = if (scene) 0.85f else 1f)
    val page: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surface
    val line: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.outlineVariant
}
