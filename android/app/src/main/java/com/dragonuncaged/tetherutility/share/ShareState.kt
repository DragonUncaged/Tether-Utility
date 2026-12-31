package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.proxy.ProxyStats

/** Optional limits for one sharing session. Null means no limit. */
data class ShareLimits(val devices: Int? = null, val bytes: Long? = null)

enum class ShareError {
    CONNECTED,
    NETWORK_LOST,
    NETWORK_CHANGED,
    LOGIN,
    PROXY,
    DATA_LIMIT,
}

/** What the screen shows. [ShareService] is the only one that changes it. */
sealed interface ShareState {
    data class Stopped(val error: ShareError? = null) : ShareState

    data object Starting : ShareState

    data class Sharing(
        val pairing: PairingPayload,
        val link: Link,
        val stats: ProxyStats = ProxyStats(),
        val limits: ShareLimits = ShareLimits(),
    ) : ShareState
}
