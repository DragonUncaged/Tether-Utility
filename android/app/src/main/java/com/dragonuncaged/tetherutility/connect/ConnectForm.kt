package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload

/** What the user has typed, or what a pairing text has filled in. */
data class ConnectForm(
    /** Empty to let the app find the phone. */
    val host: String = "",
    val port: String = "1080",
    val user: String = "",
    val pass: String = "",
    /** From a pairing text only. */
    val name: String? = null,
) {
    enum class Field { HOST, PORT, USER, PASS }

    /** By default phones share without a login. */
    val hasLogin get() = user.isNotBlank() || pass.isNotEmpty()

    /** Asks for a login only if the other phone does. */
    fun showsLogin(error: ConnectError?): Boolean =
        hasLogin || error == ConnectError.LOGIN_WANTED || error == ConnectError.WRONG_PASSWORD

    private val portNumber get() = port.trim().toIntOrNull()?.takeIf { it in 1..65535 }

    /** The fields that cannot be right. */
    fun problems(): Set<Field> = buildSet {
        // One colon is an address with its port. An IPv6 address has more.
        if (host.isNotBlank()) {
            if (!PairingPayload.isHost(host.trim()) || host.count { it == ':' } == 1) add(Field.HOST)
            if (portNumber == null) add(Field.PORT)
        }
        if (hasLogin && user.trim().toByteArray().size !in 1..255) add(Field.USER)
        if (hasLogin && pass.toByteArray().size !in 1..255) add(Field.PASS)
    }

    /** Null while there are [problems]. */
    fun target(): Target? {
        if (problems().isNotEmpty()) return null
        val auth = if (hasLogin) PairingPayload.Auth(user.trim(), pass) else null
        return if (host.isBlank()) Target(auth = auth) else Target(host.trim(), portNumber!!, auth, name)
    }

    companion object {
        fun of(pairing: PairingPayload) = ConnectForm(
            pairing.socks.host,
            pairing.socks.port.toString(),
            pairing.socks.auth?.user.orEmpty(),
            pairing.socks.auth?.pass.orEmpty(),
            pairing.name,
        )
    }
}
