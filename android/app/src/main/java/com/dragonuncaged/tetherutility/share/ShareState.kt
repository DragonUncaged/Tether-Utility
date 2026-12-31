package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.proxy.ProxyStats

enum class ShareError {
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
        val stats: ProxyStats = ProxyStats(),
    ) : ShareState
}
