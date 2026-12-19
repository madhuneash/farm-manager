package app.farmmanager

import android.content.Context

/** Remembers the farm last opened. Sign-in needs nothing saved: the app asks its own engine for a session. */
class Session(context: Context) {
    private val prefs = context.getSharedPreferences("session", Context.MODE_PRIVATE)

    var farmId: String
        get() = prefs.getString("farm", "") ?: ""
        set(v) = prefs.edit().putString("farm", v).apply()
}
