package app.farmmanager

import androidx.compose.runtime.LaunchedEffect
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

class MainActivity : ComponentActivity() {
    private val model: AppModel by viewModels()
    private var started = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Look.style = Session(this).look // before the first frame, so the theme starts in the chosen look
        Look.mode = Session(this).theme
        enableEdgeToEdge()
        SyncWorker.schedule(this)
        openTabFrom(intent)
        setContent {
            FarmTheme {
                // Edge to edge: content draws behind see-through system bars, with icons dark on light and light on dark.
                val dark = isAppDark()
                SideEffect {
                    WindowCompat.getInsetsController(window, window.decorView).apply { isAppearanceLightStatusBars = !dark; isAppearanceLightNavigationBars = !dark }
                }
                when {
                    model.showFullApp -> FullAppScreen(model)
                    model.phase == Phase.Main -> MainScreen(model)
                    model.phase == Phase.Setup -> SetupScreen(model)
                    else -> StartScreen(model)
                }
                QuestionBox()
                RefusedBox()
                JoinBox(model)
                // Asked once there is something to be told about, not on the first screen.
                val ready = model.phase == Phase.Main && farmAnimals(model) + (model.plots?.length() ?: 0) > 0
                LaunchedEffect(ready) {
                    if (ready && Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED)
                        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 1)
                }
            }
        }
    }

    override fun onNewIntent(intent: android.content.Intent) {
        super.onNewIntent(intent)
        openTabFrom(intent)
    }

    /** A notification names what it is about. */
    private fun openTabFrom(i: android.content.Intent?) {
        // A tapped notice opens what it is about: at once, or when the farm has loaded. Coming back from the recent apps doesn't.
        AlertLink.of(i?.data)?.let {
            i?.data = null
            if ((i?.flags ?: 0) and android.content.Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) return
            model.alert = it
            model.followAlert()
            return
        }
        val tab = Tab.entries.firstOrNull { it.name == i?.getStringExtra("tab") } ?: return
        i?.removeExtra("tab")
        if (model.phase == Phase.Main) model.openTab(tab) else model.tab = tab
    }

    override fun onStart() {
        super.onStart()
        // Each time the app comes back (like unlocking the phone with it open), catch up with the laptop.
        if (started) model.onForeground()
        started = true
    }

    override fun onStop() {
        super.onStop()
        if (model.link != null) SyncWorker.soon(this)
    }
}
