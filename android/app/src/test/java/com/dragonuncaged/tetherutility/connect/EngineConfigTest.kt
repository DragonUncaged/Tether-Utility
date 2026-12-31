package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import java.net.InetAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class EngineConfigTest {
    private fun config(user: String, pass: String) =
        engineConfig(InetAddress.getByName("192.168.43.1"), 1080, PairingPayload.Auth(user, pass), 8500)

    @Test
    fun `has everything the engine needs`() {
        assertEquals(
            """
            tunnel:
              mtu: 8500
            socks5:
              address: "192.168.43.1"
              port: 1080
              username: "tu-abcde"
              password: "secret"
              udp: udp
              udp-address: "192.168.43.1"
            misc:
              log-file: 'null'
              max-session-count: 256
            """.trimIndent(),
            config("tu-abcde", "secret"),
        )
    }

    @Test
    fun `has no login if the phone has none`() {
        val text = engineConfig(InetAddress.getByName("192.168.43.1"), 1080, null, 8500)
        assertEquals(config("u", "p").lines().filterNot { "username" in it || "password" in it }, text.lines())
    }

    @Test
    fun `a password cannot break out of its line`() {
        val text = config("u", "a\"\\\n  address: 6.6.6.6 # ß📱")
        assertEquals(12, text.lines().size)
        assertTrue(text, text.contains("""  password: "a\"\\\U0000000A  address: 6.6.6.6 # \U000000DF\U0001F4F1""""))
    }

    @Test
    fun `looks the same whatever language the phone is set to`() {
        val before = java.util.Locale.getDefault()
        try {
            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("ar-EG"))
            assertTrue(config("u", "ß").contains("\\U000000DF"))
        } finally {
            java.util.Locale.setDefault(before)
        }
    }
}
