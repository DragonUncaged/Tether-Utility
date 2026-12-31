package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import kotlinx.serialization.Serializable

/** The phone to connect to. */
@Serializable
data class Target(
    /** Null for the phone whose hotspot this phone is on. It is the gateway there. */
    val host: String? = null,
    /** Of no use without a [host]: then the app looks for the port. */
    val port: Int = PORTS.first,
    val auth: PairingPayload.Auth? = null,
    val name: String? = null,
    val wifi: PairingPayload.Wifi? = null,
) {
    companion object {
        /** The ones a sharing phone tries. It takes the first that is free. */
        val PORTS = 1080..1089
    }
}

/** Which of the [answers], by port, is a phone that shares. The second half is what is wrong with it, or null. */
fun findPhone(answers: Map<Int, ConnectError?>): Pair<Int, ConnectError?>? {
    val phones = answers.toSortedMap().filterValues { it != ConnectError.NO_ANSWER && it != ConnectError.NOT_A_PHONE }
    return (phones.entries.find { it.value == null } ?: phones.entries.firstOrNull())?.toPair()
}
