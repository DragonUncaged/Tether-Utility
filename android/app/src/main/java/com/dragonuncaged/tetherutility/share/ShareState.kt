package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.pairing.PairingPayload

/** Optional limits for one sharing session. Null means no limit. */
data class ShareLimits(val devices: Int? = null)

enum class ShareError {
    CONNECTED,
    NETWORK_LOST,
    NETWORK_CHANGED,
    LOGIN,
    PROXY,
}

/** What the screen shows. [ShareService] is the only one that changes it. */
sealed interface ShareState {
    data class Stopped(val error: ShareError? = null) : ShareState

    data object Starting : ShareState

    data class Sharing(
        val pairing: PairingPayload,
        val link: Link,
        /** How many devices use the phone. */
        val devices: Int = 0,
        val limits: ShareLimits = ShareLimits(),
    ) : ShareState
}
