package app.farmmanager

import android.content.Context

/** Remembers the farm last opened. Sign-in needs nothing saved: the app asks its own engine for a session. */
class Session(context: Context) {
    private val prefs = context.getSharedPreferences("session", Context.MODE_PRIVATE)

    var farmId: String
        get() = prefs.getString("farm", "") ?: ""
        set(v) = prefs.edit().putString("farm", v).apply()

    /** One of [Look.styles]. A new key, so that everyone starts in navy and silver once and can then change it. */
    var look: String
        get() = prefs.getString("style", null)?.takeIf { it in Look.styles } ?: "silver"
        set(v) = prefs.edit().putString("style", v).apply()

    /** The eye in the top bar: amounts are shown as dots. */
    var hideMoney: Boolean
        get() = prefs.getBoolean("hide_money", false)
        set(v) = prefs.edit().putBoolean("hide_money", v).apply()

    /** "system", "light" or "dark". */
    var theme: String
        get() = prefs.getString("theme", "system") ?: "system"
        set(v) = prefs.edit().putString("theme", v).apply()

    /** The language chosen in Settings, or "" to follow the phone. */
    var lang: String
        get() = prefs.getString("lang", "") ?: ""
        set(v) = prefs.edit().putString("lang", v).apply()
}
