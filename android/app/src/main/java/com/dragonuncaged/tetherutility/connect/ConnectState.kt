package com.dragonuncaged.tetherutility.connect

enum class ConnectError {
    SHARING,
    VPN_PERMISSION,
    VPN_FAILED,
    VPN_REVOKED,
    NO_NETWORK,
    NOT_FOUND,
    NO_ANSWER,
    NOT_A_PHONE,
    WRONG_PASSWORD,
    LOGIN_WANTED,
    LOGIN_NOT_WANTED,
    DEVICE_LIMIT,
    NETWORK_LOST,
    ENGINE,
    ;

    /** It is about the other phone, so it is out of date with another Wi-Fi or another code. */
    val isAboutPhone get() = this !in setOf(SHARING, VPN_PERMISSION, VPN_FAILED, VPN_REVOKED)
}

/**
 * How long to wait, in ms, before looking at the other phone again if nothing happens:
 * rarely while all is well, because every look wakes both phones, and rarely without a
 * network, because Android reports a new one.
 */
fun pauseAfter(problem: ConnectError?): Long = when (problem) {
    null, ConnectError.NETWORK_LOST -> 60_000
    ConnectError.ENGINE -> 1_000
    else -> 5_000
}

/** What the screen shows. [ConnectService] is the only one that changes it. */
sealed interface ConnectState {
    data class Stopped(val error: ConnectError? = null) : ConnectState

    data object Starting : ConnectState

    /** All of this phone's traffic goes through the other phone. [phone] is its name or address, if known. */
    data class Connected(val phone: String?) : ConnectState

    /** The VPN is still up, but the other phone is not there, so nothing gets out. */
    data class Blocked(val phone: String?, val reason: ConnectError) : ConnectState
}
