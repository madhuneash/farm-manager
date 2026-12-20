package app.farmmanager

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/*
 * The app's Material 3 theme. Two looks (Settings › Look):
 *  - Farm: the brand's leaf-green scheme over the animated farm scene.
 *  - Professional: Material You colours taken from the phone's wallpaper (Android 12+), else a calm blue.
 * Both have a light and a dark scheme that follows the phone, or the choice in Settings › Look.
 */

private val FarmLight = lightColorScheme(
    primary = Color(0xFF3B6B23), onPrimary = Color.White, primaryContainer = Color(0xFFBCF29A), onPrimaryContainer = Color(0xFF0A2100),
    secondary = Color(0xFF55624C), onSecondary = Color.White, secondaryContainer = Color(0xFFD9E7CB), onSecondaryContainer = Color(0xFF131F0D),
    tertiary = Color(0xFF8A5100), onTertiary = Color.White, tertiaryContainer = Color(0xFFFFDCBD), onTertiaryContainer = Color(0xFF2C1600),
    error = Color(0xFFBA1A1A), errorContainer = Color(0xFFFFDAD6), onErrorContainer = Color(0xFF410002),
    background = Color(0xFFF8FAF0), onBackground = Color(0xFF1A1C17), surface = Color(0xFFF8FAF0), onSurface = Color(0xFF1A1C17),
    surfaceVariant = Color(0xFFDFE4D7), onSurfaceVariant = Color(0xFF43483E), outline = Color(0xFF73796D), outlineVariant = Color(0xFFC3C8BB),
    surfaceContainerLowest = Color.White, surfaceContainerLow = Color(0xFFF2F5EA), surfaceContainer = Color(0xFFECEFE4),
    surfaceContainerHigh = Color(0xFFE7E9DF), surfaceContainerHighest = Color(0xFFE1E4D9), inverseSurface = Color(0xFF2F312B),
    inverseOnSurface = Color(0xFFF1F2E8), inversePrimary = Color(0xFFA1D681),
)

private val FarmDark = darkColorScheme(
    primary = Color(0xFFA1D681), onPrimary = Color(0xFF173800), primaryContainer = Color(0xFF23520C), onPrimaryContainer = Color(0xFFBCF29A),
    secondary = Color(0xFFBDCBB0), onSecondary = Color(0xFF283421), secondaryContainer = Color(0xFF3E4A36), onSecondaryContainer = Color(0xFFD9E7CB),
    tertiary = Color(0xFFFFB86E), onTertiary = Color(0xFF4A2800), tertiaryContainer = Color(0xFF693C00), onTertiaryContainer = Color(0xFFFFDCBD),
    error = Color(0xFFFFB4AB), errorContainer = Color(0xFF93000A), onErrorContainer = Color(0xFFFFDAD6),
    background = Color(0xFF11140F), onBackground = Color(0xFFE1E4D9), surface = Color(0xFF11140F), onSurface = Color(0xFFE1E4D9),
    surfaceVariant = Color(0xFF43483E), onSurfaceVariant = Color(0xFFC3C8BB), outline = Color(0xFF8D9286), outlineVariant = Color(0xFF43483E),
    surfaceContainerLowest = Color(0xFF0C0F0A), surfaceContainerLow = Color(0xFF1A1C17), surfaceContainer = Color(0xFF1E201B),
    surfaceContainerHigh = Color(0xFF282B25), surfaceContainerHighest = Color(0xFF33362F), inverseSurface = Color(0xFFE1E4D9),
    inverseOnSurface = Color(0xFF2F312B), inversePrimary = Color(0xFF3B6B23),
)

private val ProLight = lightColorScheme(
    primary = Color(0xFF2B6385), onPrimary = Color.White, primaryContainer = Color(0xFFC9E6FF), onPrimaryContainer = Color(0xFF001E2F),
    secondary = Color(0xFF50606E), secondaryContainer = Color(0xFFD3E4F5), onSecondaryContainer = Color(0xFF0C1D29),
    tertiary = Color(0xFF65587B), tertiaryContainer = Color(0xFFEBDCFF), onTertiaryContainer = Color(0xFF201634),
    background = Color(0xFFF7F9FF), surface = Color(0xFFF7F9FF), onSurface = Color(0xFF181C20), surfaceVariant = Color(0xFFDDE3EA),
    onSurfaceVariant = Color(0xFF41474D), outline = Color(0xFF71787E), outlineVariant = Color(0xFFC1C7CE),
    surfaceContainerLowest = Color.White, surfaceContainerLow = Color(0xFFF1F4F9), surfaceContainer = Color(0xFFEBEEF3),
    surfaceContainerHigh = Color(0xFFE5E8EE), surfaceContainerHighest = Color(0xFFE0E3E8),
)

private val ProDark = darkColorScheme(
    primary = Color(0xFF97CCF3), onPrimary = Color(0xFF00344E), primaryContainer = Color(0xFF064B6C), onPrimaryContainer = Color(0xFFC9E6FF),
    secondary = Color(0xFFB7C8D9), secondaryContainer = Color(0xFF384956), onSecondaryContainer = Color(0xFFD3E4F5),
    tertiary = Color(0xFFCFC0E8), tertiaryContainer = Color(0xFF4D4162), onTertiaryContainer = Color(0xFFEBDCFF),
    background = Color(0xFF101418), surface = Color(0xFF101418), onSurface = Color(0xFFE0E3E8), surfaceVariant = Color(0xFF41474D),
    onSurfaceVariant = Color(0xFFC1C7CE), outline = Color(0xFF8B9198), outlineVariant = Color(0xFF41474D),
    surfaceContainerLowest = Color(0xFF0B0F12), surfaceContainerLow = Color(0xFF181C20), surfaceContainer = Color(0xFF1C2024),
    surfaceContainerHigh = Color(0xFF272A2F), surfaceContainerHighest = Color(0xFF31353A),
)

/** Generous, soft corners: chips 12, fields and small cards 16, cards 20, sheets and dialogs 28. */
val FarmShapes = Shapes(
    extraSmall = RoundedCornerShape(8.dp),
    small = RoundedCornerShape(12.dp),
    medium = RoundedCornerShape(16.dp),
    large = RoundedCornerShape(20.dp),
    extraLarge = RoundedCornerShape(28.dp),
)

/** A clear type scale: big bold headings, calm body text, small muted labels. */
private val FarmType = Typography().run {
    copy(
        headlineMedium = headlineMedium.copy(fontWeight = FontWeight.Bold, letterSpacing = (-0.5).sp),
        headlineSmall = headlineSmall.copy(fontWeight = FontWeight.Bold, letterSpacing = (-0.25).sp),
        titleLarge = titleLarge.copy(fontWeight = FontWeight.SemiBold),
        titleMedium = titleMedium.copy(fontWeight = FontWeight.SemiBold),
        titleSmall = titleSmall.copy(fontWeight = FontWeight.SemiBold),
        labelLarge = labelLarge.copy(fontWeight = FontWeight.SemiBold),
        bodyLarge = bodyLarge.copy(lineHeight = 24.sp),
    )
}

/** Whether the app is dark now: the choice in Settings › Look, or the phone's setting. */
@Composable
fun isAppDark(): Boolean = when (Look.mode) {
    "dark" -> true
    "light" -> false
    else -> isSystemInDarkTheme()
}

@Composable
fun FarmTheme(content: @Composable () -> Unit) {
    val dark = isAppDark()
    val ctx = LocalContext.current
    val scheme: ColorScheme = when {
        Look.pro && Build.VERSION.SDK_INT >= 31 -> if (dark) dynamicDarkColorScheme(ctx) else dynamicLightColorScheme(ctx)
        Look.pro -> if (dark) ProDark else ProLight
        else -> if (dark) FarmDark else FarmLight
    }
    MaterialTheme(colorScheme = scheme, shapes = FarmShapes, typography = FarmType) {
        // Text with no colour of its own follows the theme, light or dark.
        androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides scheme.onSurface, content = content)
    }
}

/** Secondary text: adapts to light and dark, unlike a fixed grey. */
val Muted: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onSurfaceVariant

/** Shorthands for the theme's text styles. */
val TitleStyle: TextStyle @Composable @ReadOnlyComposable get() = MaterialTheme.typography.titleMedium

/** Whether the current scheme is dark (read from the theme, so it works inside any composable). */
val SchemeIsDark: Boolean @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surface.luminance() < 0.5f

/** Status colours that stay readable in light and dark: good news, needs attention, a problem. */
val Good: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0xFF8BD48E) else Color(0xFF2E7D32)
val Warn: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0xFFFFB95C) else Color(0xFF8F5300)
val Bad: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.error
