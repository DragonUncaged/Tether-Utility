package com.dragonuncaged.tetherutility.pairing

import kotlinx.serialization.EncodeDefault
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject

/**
 * What the QR code and "Copy pairing text" contain. The format is defined in
 * schemas/qr-payload.v1.json. The desktop's version of this file is
 * desktop/internal/qrpayload, and testdata/qr holds what each of them writes, for
 * the other one's tests to read.
 */
@OptIn(ExperimentalSerializationApi::class)
@Serializable
data class PairingPayload(
    @EncodeDefault @SerialName("v") val version: Int = 0,
    @EncodeDefault @SerialName("t") val type: String = "",
    val name: String? = null,
    val wifi: Wifi? = null,
    val socks: Socks,
    val quota: Quota? = null,
) {
    @Serializable
    data class Wifi(
        @SerialName("s") val ssid: String,
        @EncodeDefault @SerialName("p") val password: String = "",
        @EncodeDefault @SerialName("sec") val security: String = "WPA",
    )

    @Serializable
    data class Socks(
        @SerialName("h") val host: String,
        @SerialName("p") val port: Int,
        /** Null when the proxy needs no login. */
        val auth: Auth? = null,
    )

    @Serializable
    data class Auth(val user: String, val pass: String)

    @Serializable
    data class Quota(val devices: Int)

    /** The problem with this payload, or null. The desktop applies the same rules. */
    private fun problem(): String? = when {
        version != VERSION -> "unknown version"
        type != TYPE -> "not a pairing text"
        name != null && name.codePointCount(0, name.length) > 64 -> "name too long"
        wifi != null && wifi.ssid.toByteArray().size !in 1..32 -> "bad Wi-Fi name"
        wifi != null && wifi.password.toByteArray().size > 63 -> "Wi-Fi password too long"
        wifi != null && wifi.security !in setOf("WPA", "WEP", "nopass") -> "unknown Wi-Fi security"
        socks.port !in 1..65535 -> "bad port"
        !isHost(socks.host) -> "bad host"
        socks.auth != null && socks.auth.user.toByteArray().size !in 1..255 -> "bad username"
        socks.auth != null && socks.auth.pass.toByteArray().size !in 1..255 -> "bad password"
        quota != null && quota.devices !in 1..64 -> "bad device limit"
        else -> null
    }

    fun encode(): String {
        problem()?.let { throw IllegalArgumentException(it) }
        return JSON.encodeToString(serializer(), this)
    }

    companion object {
        const val VERSION = 1
        const val TYPE = "tether-utility"

        /** The desktop refuses anything longer. */
        const val MAX_BYTES = 1024

        // Letters, digits and hyphens between dots, or an IPv6 address.
        private val HOST = Regex("[A-Za-z0-9-]{1,63}(\\.[A-Za-z0-9-]{1,63})*|[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*")

        @OptIn(ExperimentalSerializationApi::class)
        private val JSON = Json { explicitNulls = false }

        fun create(name: String?, wifi: Wifi?, socks: Socks, quota: Quota? = null) =
            PairingPayload(VERSION, TYPE, name, wifi, socks, quota)

        fun isHost(text: String) = HOST.matches(text) && text.length <= 253

        /** Reads a pairing text, or throws [IllegalArgumentException]. */
        fun parse(text: String): PairingPayload {
            require(text.toByteArray().size <= MAX_BYTES) { "too long" }
            val payload = try {
                val json = JSON.parseToJsonElement(text.trim())
                // Only a missing login means "none". A null one is a mistake of the writer.
                val socks = (json as? JsonObject)?.get("socks") as? JsonObject
                require(socks?.get("auth") !is JsonNull) { "bad login" }
                JSON.decodeFromJsonElement(serializer(), json)
            } catch (e: SerializationException) {
                throw IllegalArgumentException("not a pairing text", e)
            }
            payload.problem()?.let { throw IllegalArgumentException(it) }
            return payload
        }
    }
}
