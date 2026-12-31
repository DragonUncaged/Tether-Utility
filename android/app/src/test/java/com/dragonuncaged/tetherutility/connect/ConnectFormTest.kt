package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.connect.ConnectForm.Field
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ConnectFormTest {
    private val good = ConnectForm("192.168.43.1", "1080", "tu-abcde", "secret")

    @Test
    fun `an empty form lacks everything but the port`() {
        assertEquals(setOf(Field.HOST), ConnectForm().problems())
        assertNull(ConnectForm().pairing())
    }

    @Test
    fun `names the field that is wrong`() {
        assertEquals(emptySet<Field>(), good.problems())
        for (host in listOf("", "192.168.43.1:1080", "http://x", "a b")) {
            assertEquals(host, setOf(Field.HOST), good.copy(host = host).problems())
        }
        for (port in listOf("", "0", "65536", "-1", "x", "99999999999")) {
            assertEquals(port, setOf(Field.PORT), good.copy(port = port).problems())
        }
        assertEquals(setOf(Field.USER), good.copy(user = " ").problems())
        assertEquals("counts bytes, not letters", setOf(Field.PASS), good.copy(pass = "ß".repeat(128)).problems())
    }

    @Test
    fun `a login has both parts or none`() {
        assertEquals(setOf(Field.USER), good.copy(user = "").problems())
        assertEquals(setOf(Field.PASS), good.copy(pass = "").problems())
        assertNull(good.copy(user = " ", pass = "").pairing()!!.socks.auth)
    }

    @Test
    fun `forgives spaces around everything but the password`() {
        val pairing = good.copy(host = " 192.168.43.1 ", port = " 1080", user = "tu-abcde ", pass = " x ").pairing()!!
        assertEquals("192.168.43.1", pairing.socks.host)
        assertEquals(1080, pairing.socks.port)
        assertEquals(PairingPayload.Auth("tu-abcde", " x "), pairing.socks.auth)
    }

    @Test
    fun `a scanned code comes out as it went in`() {
        for (auth in listOf(PairingPayload.Auth("u", "p"), null)) {
            val scanned = PairingPayload.create(
                "Pixel",
                PairingPayload.Wifi("AndroidShare_1", "password"),
                PairingPayload.Socks("192.168.49.1", 1081, auth),
            )
            assertEquals(scanned, ConnectForm.of(scanned).pairing())
        }
    }
}
