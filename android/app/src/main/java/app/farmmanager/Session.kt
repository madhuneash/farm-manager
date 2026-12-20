package app.farmmanager

import android.content.Context

/** Remembers the farm last opened. Sign-in needs nothing saved: the app asks its own engine for a session. */
class Session(context: Context) {
    private val prefs = context.getSharedPreferences("session", Context.MODE_PRIVATE)

    var farmId: String
        get() = prefs.getString("farm", "") ?: ""
        set(v) = prefs.edit().putString("farm", v).apply()

    /** "pro" for the plain professional look, "" for the animated farm look. */
    var look: String
        get() = prefs.getString("look", "") ?: ""
        set(v) = prefs.edit().putString("look", v).apply()

    /** "system", "light" or "dark". */
    var theme: String
        get() = prefs.getString("theme", "system") ?: "system"
        set(v) = prefs.edit().putString("theme", v).apply()

    /** The language chosen in Settings, or "" to follow the phone. */
    var lang: String
        get() = prefs.getString("lang", "") ?: ""
        set(v) = prefs.edit().putString("lang", v).apply()
}
