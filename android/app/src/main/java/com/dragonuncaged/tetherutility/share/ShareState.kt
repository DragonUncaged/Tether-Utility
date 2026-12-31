package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.proxy.ProxyStats

enum class Method { HOTSPOT, EXISTING }

/** Optional limits for one sharing session. Null means no limit. */
data class ShareLimits(val devices: Int? = null, val bytes: Long? = null)

enum class ShareError {
    CONNECTED,
    PERMISSION,
    LOCATION_OFF,
    HOTSPOT_FAILED,
    HOTSPOT_NOT_ALLOWED,
    HOTSPOT_STOPPED,
    NO_NETWORK,
    NETWORK_LOST,
    PROXY,
    DATA_LIMIT,
}

/** What the screen shows. [ShareService] is the only one that changes it. */
sealed interface ShareState {
    data class Stopped(val error: ShareError? = null) : ShareState

    data class Starting(val method: Method) : ShareState

    data class Sharing(
        val pairing: PairingPayload,
        val limits: ShareLimits,
        val stats: ProxyStats = ProxyStats(),
    ) : ShareState
}
