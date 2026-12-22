package app.farmmanager

import androidx.core.view.WindowCompat
import androidx.compose.ui.platform.LocalView
import androidx.compose.runtime.SideEffect
import android.content.ContextWrapper
import android.app.Activity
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/*
 * The app's theme. Three looks (Settings, Look):
 *  - Navy and silver, the default: navy surfaces, thin silver edges and platinum buttons.
 *  - Farm: the brand's leaf-green scheme over the animated farm scene.
 *  - Photos: colours from the phone's wallpaper (Android 12+, else a calm blue) over the farm's own animal photos.
 * Each has a light and a dark scheme that follows the phone, or the choice in Settings.
 */

// Deep navy and brushed silver: navy surfaces, a thin silver edge on cards, platinum for the main actions.
private val NavyDark = darkColorScheme(
    primary = Color(0xFFE2E8F0), onPrimary = Color(0xFF0A1128), primaryContainer = Color(0xFF1B2B56), onPrimaryContainer = Color(0xFFF8FAFC),
    secondary = Color(0xFFCBD5E1), onSecondary = Color(0xFF0A1128), secondaryContainer = Color(0xFF1B2B56), onSecondaryContainer = Color(0xFFF8FAFC),
    tertiary = Color(0xFF7DA2D6), onTertiary = Color(0xFF0A1128), tertiaryContainer = Color(0xFF203565), onTertiaryContainer = Color(0xFFDCE7F7),
    error = Color(0xFFF43F5E), onError = Color.White, errorContainer = Color(0xFF4C1426), onErrorContainer = Color(0xFFFFD9DF),
    background = Color(0xFF0A1128), onBackground = Color(0xFFF8FAFC),
    surface = Color(0xFF0A1128), onSurface = Color(0xFFF8FAFC), surfaceVariant = Color(0xFF1B2B56), onSurfaceVariant = Color(0xFF94A3B8),
    outline = Color(0xFF64748B), outlineVariant = Color(0x4D94A3B8),
    inverseSurface = Color(0xFFE2E8F0), inverseOnSurface = Color(0xFF0A1128), inversePrimary = Color(0xFF132043),
    surfaceContainerLowest = Color(0xFF070D1F), surfaceContainerLow = Color(0xFF0D1630), surfaceContainer = Color(0xFF0F1938),
    surfaceContainerHigh = Color(0xFF132043), surfaceContainerHighest = Color(0xFF1B2B56),
    surfaceBright = Color(0xFF223463), surfaceDim = Color(0xFF070D1F),
)

private val NavyDaylight = lightColorScheme(
    primary = Color(0xFF132043), onPrimary = Color(0xFFF8FAFC), primaryContainer = Color(0xFFDCE3EE), onPrimaryContainer = Color(0xFF0A1128),
    secondary = Color(0xFF334155), onSecondary = Color.White, secondaryContainer = Color(0xFFE2E8F0), onSecondaryContainer = Color(0xFF0A1128),
    tertiary = Color(0xFF3B5B94), onTertiary = Color.White, tertiaryContainer = Color(0xFFDCE7F7), onTertiaryContainer = Color(0xFF0A1128),
    error = Color(0xFFBE123C), onError = Color.White, errorContainer = Color(0xFFFFE4E8), onErrorContainer = Color(0xFF4C0519),
    background = Color(0xFFF3F5F9), onBackground = Color(0xFF0A1128),
    surface = Color(0xFFF3F5F9), onSurface = Color(0xFF0A1128), surfaceVariant = Color(0xFFEEF2F8), onSurfaceVariant = Color(0xFF5B6B85),
    outline = Color(0xFF94A3B8), outlineVariant = Color(0x1F0A1128),
    inverseSurface = Color(0xFF132043), inverseOnSurface = Color(0xFFF8FAFC), inversePrimary = Color(0xFFE2E8F0),
    surfaceContainerLowest = Color.White, surfaceContainerLow = Color.White, surfaceContainer = Color(0xFFF8FAFC),
    surfaceContainerHigh = Color.White, surfaceContainerHighest = Color(0xFFEEF2F8),
    surfaceBright = Color.White, surfaceDim = Color(0xFFE7EBF2),
)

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

// Tabular figures everywhere, so amounts and weights line up down a column.
private const val TNUM = "tnum"

/**
 * The app's own animal and crop stickers, drawn like the tab icons (see android/stickers). They are a font holding
 * only those pictures, so every label with a 🐄 or a 🌾 in it shows them in its own colour; letters still come from
 * the phone's font. One entry a weight, or bold text would lose its weight.
 */
private val Stickers = FontFamily(listOf(FontWeight.Normal, FontWeight.Medium, FontWeight.SemiBold, FontWeight.Bold).map { Font(R.font.stickers, it) })

private val FarmType = Typography(
    displayLarge = TextStyle(fontFamily = Stickers, fontSize = 44.sp, fontWeight = FontWeight.Bold, letterSpacing = (-1).sp, fontFeatureSettings = TNUM),
    displayMedium = TextStyle(fontFamily = Stickers, fontSize = 40.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.8).sp, fontFeatureSettings = TNUM),
    displaySmall = TextStyle(fontFamily = Stickers, fontSize = 34.sp, lineHeight = 42.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.5).sp, fontFeatureSettings = TNUM),
    headlineLarge = TextStyle(fontFamily = Stickers, fontSize = 30.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.4).sp, lineHeight = 36.sp, fontFeatureSettings = TNUM),
    headlineMedium = TextStyle(fontFamily = Stickers, fontSize = 26.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.3).sp, lineHeight = 32.sp, fontFeatureSettings = TNUM),
    headlineSmall = TextStyle(fontFamily = Stickers, fontSize = 22.sp, fontWeight = FontWeight.Bold, letterSpacing = (-0.2).sp, lineHeight = 28.sp, fontFeatureSettings = TNUM),
    titleLarge = TextStyle(fontFamily = Stickers, fontSize = 20.sp, fontWeight = FontWeight.SemiBold, lineHeight = 26.sp, fontFeatureSettings = TNUM),
    titleMedium = TextStyle(fontFamily = Stickers, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, lineHeight = 22.sp, fontFeatureSettings = TNUM),
    titleSmall = TextStyle(fontFamily = Stickers, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, lineHeight = 20.sp, fontFeatureSettings = TNUM),
    bodyLarge = TextStyle(fontFamily = Stickers, fontSize = 15.sp, lineHeight = 24.sp, fontFeatureSettings = TNUM),
    bodyMedium = TextStyle(fontFamily = Stickers, fontSize = 14.sp, lineHeight = 20.sp, fontFeatureSettings = TNUM),
    bodySmall = TextStyle(fontFamily = Stickers, fontSize = 12.sp, lineHeight = 16.sp, fontFeatureSettings = TNUM),
    labelLarge = TextStyle(fontFamily = Stickers, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, lineHeight = 20.sp, fontFeatureSettings = TNUM),
    labelMedium = TextStyle(fontFamily = Stickers, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, lineHeight = 16.sp, fontFeatureSettings = TNUM),
    // Section labels: small capitals, widely spaced.
    labelSmall = TextStyle(fontFamily = Stickers, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, lineHeight = 16.sp, letterSpacing = 1.2.sp),
)

/** Whether the app is dark now: the choice in Settings, under Look, or the phone's setting. */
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
        Look.scene -> if (dark) FarmDark else FarmLight
        else -> if (dark) NavyDark else NavyDaylight
    }
    // The clock and battery icons follow the app's own light or dark choice, not only the phone's.
    val view = LocalView.current
    if (!view.isInEditMode) SideEffect {
        generateSequence(ctx) { (it as? ContextWrapper)?.baseContext }.filterIsInstance<Activity>().firstOrNull()?.window?.let { w ->
            WindowCompat.getInsetsController(w, view).run { isAppearanceLightStatusBars = !dark; isAppearanceLightNavigationBars = !dark }
        }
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

/** The navy and silver tokens, by their job. They come from the theme, so they suit all three looks. */
object Palette {
    /** Behind sheets and the bottom bar, a step deeper than the page. */
    val Deep: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surfaceContainerLowest.let { if (SchemeIsDark) it else Color(0xFFE7EBF2) }
    val CardHigh: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.surfaceContainerHighest
    /** The 1dp specular border on cards, and the bright one on picked or focused cards. */
    val Edge: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.outlineVariant
    val EdgeBright: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0xFFCBD5E1) else Color(0xFF334155)
    /** The platinum face of the main buttons, and the navy text on it. */
    val Platinum: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.primary
    val OnPlatinum: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onPrimary
    val Text: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onSurface
    val Muted: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.onSurfaceVariant
    val Green: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0xFF10B981) else Color(0xFF047857)
    val Red: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.error
    val Amber: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0xFFF59E0B) else Color(0xFFB45309)
    /** Neutral progress and information: a cool silver-blue. */
    val Steel: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0xFF7DA2D6) else Color(0xFF3B5B94)
    /** The reveal behind a row swiped right. */
    val Teal: Color @Composable @ReadOnlyComposable get() = if (SchemeIsDark) Color(0x405EEAD4) else Color(0x4014B8A6)

    /** Brushed silver, for button faces and the top edge of money cards. */
    val Silver: Brush @Composable @ReadOnlyComposable get() =
        if (SchemeIsDark) Brush.linearGradient(listOf(Color(0xFFB8C4D4), Color(0xFFE2E8F0), Color(0xFF94A3B8)))
        else Brush.linearGradient(listOf(Color(0xFF1B2B56), Color(0xFF132043), Color(0xFF0A1128)))
}

/** Status colours that stay readable in light and dark: good news, needs attention, a problem. */
val Good: Color @Composable @ReadOnlyComposable get() = Palette.Green
val Warn: Color @Composable @ReadOnlyComposable get() = Palette.Amber
val Bad: Color @Composable @ReadOnlyComposable get() = MaterialTheme.colorScheme.error
