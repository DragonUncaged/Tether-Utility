package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload

/** What the user has typed, or what a pairing text has filled in. */
data class ConnectForm(
    val host: String = "",
    val port: String = "1080",
    val user: String = "",
    val pass: String = "",
    /** From a pairing text only. */
    val name: String? = null,
    val wifi: PairingPayload.Wifi? = null,
) {
    enum class Field { HOST, PORT, USER, PASS }

    /** Some phones share without a login. Then they show no username and no password. */
    private val hasLogin get() = user.isNotBlank() || pass.isNotEmpty()

    private val portNumber get() = port.trim().toIntOrNull()?.takeIf { it in 1..65535 }

    /** The fields that cannot be right. */
    fun problems(): Set<Field> = buildSet {
        // One colon is an address with its port. An IPv6 address has more.
        if (!PairingPayload.isHost(host.trim()) || host.count { it == ':' } == 1) add(Field.HOST)
        if (portNumber == null) add(Field.PORT)
        if (hasLogin && user.trim().toByteArray().size !in 1..255) add(Field.USER)
        if (hasLogin && pass.toByteArray().size !in 1..255) add(Field.PASS)
    }

    /** Null while there are [problems]. */
    fun pairing(): PairingPayload? {
        if (problems().isNotEmpty()) return null
        val auth = if (hasLogin) PairingPayload.Auth(user.trim(), pass) else null
        return PairingPayload.create(name, wifi, PairingPayload.Socks(host.trim(), portNumber!!, auth))
    }

    companion object {
        fun of(pairing: PairingPayload) = ConnectForm(
            pairing.socks.host,
            pairing.socks.port.toString(),
            pairing.socks.auth?.user.orEmpty(),
            pairing.socks.auth?.pass.orEmpty(),
            pairing.name,
            pairing.wifi,
        )
    }
}
