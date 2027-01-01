package com.dragonuncaged.tetherutility.share

import android.content.SharedPreferences
import androidx.core.content.edit

/** The limits as the user has typed them. Empty means no limit. */
data class LimitsForm(val devices: String = "") {
    private val deviceCount = devices.trim().toIntOrNull()?.takeIf { it in 1..64 }

    val devicesAreWrong get() = devices.isNotBlank() && deviceCount == null

    /** Null while something is wrong. */
    fun limits(): ShareLimits? = if (devicesAreWrong) null else ShareLimits(deviceCount)
}

/** Keeps the [LimitsForm] for the next start. It is there once the user has started sharing in the app. */
class LimitsStore(private val settings: SharedPreferences) {
    /** Whether the user has started sharing in the app before. */
    val hasStarted: Boolean get() = settings.contains(DEVICES)

    fun load() = LimitsForm(settings.getString(DEVICES, null).orEmpty())

    /** For a start in the app, which marks that there was one. */
    fun save(limits: LimitsForm) = settings.edit { putString(DEVICES, limits.devices) }

    /** The user has typed these limits. Before the first start, and while something is wrong, they are not kept. */
    fun typed(limits: LimitsForm) {
        if (hasStarted && limits.limits() != null) save(limits)
    }

    private companion object {
        const val DEVICES = "devices"
    }
}
