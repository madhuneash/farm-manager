package app.farmmanager

import androidx.compose.runtime.SideEffect
import androidx.core.view.WindowCompat
import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color

class MainActivity : ComponentActivity() {
    private val model: AppModel by viewModels()
    private var started = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Look.pro = Session(this).look == "pro" // before the first frame, so the theme starts in the chosen look
        enableEdgeToEdge()
        SyncWorker.schedule(this)
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1) // for the morning irrigation notice
        }
        setContent {
            val pro = Look.pro
            SideEffect { WindowCompat.getInsetsController(window, window.decorView).isAppearanceLightStatusBars = pro }
            MaterialTheme(colorScheme = lightColorScheme(primary = Look.primary, secondaryContainer = Look.soft)) {
                when {
                    model.showFullApp -> FullAppScreen(model)
                    model.phase == Phase.Main -> MainScreen(model)
                    model.phase == Phase.Setup -> SetupScreen(model)
                    else -> StartScreen(model)
                }
            }
        }
    }

    override fun onStart() {
        super.onStart()
        // Each time the app comes back (like unlocking the phone with it open), catch up with the laptop.
        if (started) model.onForeground()
        started = true
    }
}
