package com.dragonuncaged.tetherutility.share

import java.math.BigDecimal

/** The limits as the user has typed them. Empty means no limit. */
data class LimitsForm(val devices: String = "", val gigabytes: String = "") {
    private val deviceCount = devices.trim().toIntOrNull()?.takeIf { it in 1..64 }

    // Many keyboards only offer a comma, so take both.
    private val byteCount = gigabytes.trim().replace(',', '.').toBigDecimalOrNull()
        ?.takeIf { it >= SMALLEST && it <= LARGEST }?.multiply(GIGABYTE)?.toLong()

    val devicesAreWrong get() = devices.isNotBlank() && deviceCount == null
    val gigabytesAreWrong get() = gigabytes.isNotBlank() && byteCount == null

    /** Null while something is wrong. */
    fun limits(): ShareLimits? =
        if (devicesAreWrong || gigabytesAreWrong) null else ShareLimits(deviceCount, byteCount)

    private companion object {
        val GIGABYTE = BigDecimal(1_000_000_000) // as Android's own settings count
        val SMALLEST = BigDecimal("0.001")
        val LARGEST = BigDecimal(100_000)
    }
}
