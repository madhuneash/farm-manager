package app.farmmanager

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color

/**
 * The app's two looks: the animated farm scene, or a plain professional one (Material You colours) with no
 * animation; and light, dark or the phone's setting. Chosen in Settings › Look and kept on the phone.
 * The colours come from the Material 3 theme (Theme.kt), so they adapt to light and dark.
 */
internal object Look {
    var pro by mutableStateOf(false)
    var mode by mutableStateOf("system") // system | light | dark

    val ink: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onSurface
    val primary: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.primary
    val soft: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.secondaryContainer
    val card: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surfaceContainerLow.copy(alpha = if (pro) 1f else 0.94f)
    val rail: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surfaceContainer.copy(alpha = if (pro) 1f else 0.85f)
    val page: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surface
    val line: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.outlineVariant
}
