package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.connect.ConnectForm.Field
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ConnectFormTest {
    private val good = ConnectForm("192.168.43.1", "1080", "tu-abcde", "secret")

    @Test
    fun `an empty form means the phone whose hotspot this is`() {
        assertEquals(Target(), ConnectForm().target())
        assertEquals("the port is not asked for either", Target(), ConnectForm(port = "x").target())
        val login = PairingPayload.Auth("u", "p")
        assertEquals(Target(auth = login), ConnectForm(user = "u", pass = "p").target())
    }

    @Test
    fun `names the field that is wrong`() {
        assertEquals(emptySet<Field>(), good.problems())
        for (host in listOf("192.168.43.1:1080", "http://x", "a b")) {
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
        assertNull(good.copy(user = " ", pass = "").target()!!.auth)
        assertNull(good.copy(user = "").target())
    }

    @Test
    fun `asks for a login only if the other phone wants one`() {
        assertFalse(ConnectForm().showsLogin(null))
        assertFalse(ConnectForm().showsLogin(ConnectError.NOT_FOUND))
        assertTrue(ConnectForm().showsLogin(ConnectError.LOGIN_WANTED))
        assertTrue("a scanned code can bring one", good.showsLogin(null))
    }

    @Test
    fun `the login stays while a wrong one is typed again`() {
        assertTrue(good.showsLogin(ConnectError.WRONG_PASSWORD))
        assertTrue(good.copy(user = "", pass = "").showsLogin(ConnectError.WRONG_PASSWORD))
    }

    @Test
    fun `forgives spaces around everything but the password`() {
        val target = good.copy(host = " 192.168.43.1 ", port = " 1080", user = "tu-abcde ", pass = " x ").target()!!
        assertEquals("192.168.43.1", target.host)
        assertEquals(1080, target.port)
        assertEquals(PairingPayload.Auth("tu-abcde", " x "), target.auth)
    }

    @Test
    fun `a scanned code says everything`() {
        for (auth in listOf(PairingPayload.Auth("u", "p"), null)) {
            for (name in listOf("Pixel", null)) {
                val code = PairingPayload.create(name, null, PairingPayload.Socks("192.168.49.1", 1081, auth))
                assertEquals(Target("192.168.49.1", 1081, auth, name), ConnectForm.of(code).target())
            }
        }
    }

    @Test
    fun `a code with a Wi-Fi in it still leads to the phone`() {
        for (security in listOf("WPA", "WEP", "nopass")) {
            val text = """{"v":1,"t":"tether-utility","name":"Pixel",
                "wifi":{"s":"AndroidShare_1","p":"password","sec":"$security"},"socks":{"h":"192.168.49.1","p":1081}}"""
            assertEquals(security, Target("192.168.49.1", 1081, name = "Pixel"), ConnectForm.of(PairingPayload.parse(text)).target())
        }
    }
}
