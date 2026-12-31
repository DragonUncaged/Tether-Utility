package com.dragonuncaged.tetherutility.share

/** The limits as the user has typed them. Empty means no limit. */
data class LimitsForm(val devices: String = "") {
    private val deviceCount = devices.trim().toIntOrNull()?.takeIf { it in 1..64 }

    val devicesAreWrong get() = devices.isNotBlank() && deviceCount == null

    /** Null while something is wrong. */
    fun limits(): ShareLimits? = if (devicesAreWrong) null else ShareLimits(deviceCount)
}
