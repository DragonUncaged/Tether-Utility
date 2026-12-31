package com.dragonuncaged.tetherutility.connect

enum class ConnectError {
    SHARING,
    VPN_PERMISSION,
    VPN_FAILED,
    VPN_REVOKED,
    NO_NETWORK,
    JOIN_BY_HAND,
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

/** What the screen shows. [ConnectService] is the only one that changes it. */
sealed interface ConnectState {
    data class Stopped(val error: ConnectError? = null) : ConnectState

    data class Starting(val joining: Boolean) : ConnectState

    /** All of this phone's traffic goes through the other phone. [phone] is its name or address, if known. */
    data class Connected(val phone: String?, val sent: Long = 0, val received: Long = 0) : ConnectState

    /** The VPN is still up, but the other phone is not there, so nothing gets out. */
    data class Blocked(val phone: String?, val reason: ConnectError, val canRejoin: Boolean) : ConnectState
}
