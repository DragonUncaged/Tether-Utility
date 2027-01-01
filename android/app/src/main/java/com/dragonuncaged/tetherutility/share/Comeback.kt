package com.dragonuncaged.tetherutility.share

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit

/** What the app remembers, apart from the login. */
fun settings(context: Context): SharedPreferences = context.getSharedPreferences("settings", Context.MODE_PRIVATE)

/** The device limit as it was typed. It is there once the user has started sharing in the app. */
const val DEVICES = "devices"

/** What sharing needs to go on by itself after Android has ended the app in the background. */
class Comeback(private val settings: SharedPreferences) {
    /** Where the devices know the phone from: its address and port. Null before the first one could know. */
    val place: Pair<String, Int>?
        get() = settings.getString(ADDRESS, null)?.let { it to settings.getInt(PORT, 0) }

    /** The user starts sharing, so nothing from before counts. */
    fun forget() = settings.edit {
        remove(ADDRESS)
        remove(PORT)
        remove(TIMES)
    }

    fun remember(address: String, port: Int) = settings.edit {
        putString(ADDRESS, address)
        putInt(PORT, port)
    }

    /** Whether to come back once more. Written at once, because the app may crash next. */
    fun isAllowed(now: Long): Boolean {
        val times = nextComeback(settings.getString(TIMES, null).orEmpty(), now) ?: return false
        settings.edit(commit = true) { putString(TIMES, times) }
        return true
    }

    private companion object {
        const val ADDRESS = "address"
        const val PORT = "port"
        const val TIMES = "comebacks"
    }
}

/**
 * Adds [now] to the times of [earlier] comebacks, or returns null if there were too many: an
 * app that crashes again and again must not go on with that for ever.
 */
fun nextComeback(earlier: String, now: Long): String? {
    val recent = earlier.split(' ').mapNotNull(String::toLongOrNull).filter { it in now - HOUR..now }
    return if (recent.size < COMEBACKS_PER_HOUR) (recent + now).joinToString(" ") else null
}

private const val HOUR = 3_600_000L
private const val COMEBACKS_PER_HOUR = 3
