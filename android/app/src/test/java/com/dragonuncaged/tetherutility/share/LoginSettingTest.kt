package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class LoginSettingTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val file by lazy { File(folder.root, "login.json") }

    /** A new store each time, as after a restart of the app. */
    private fun store() = LoginStore(file)

    @Test
    fun `is off by default`() {
        val setting = store().load()
        assertFalse(setting.required)
        assertNull(setting.credentials())
    }

    @Test
    fun `fills in a login the first time only`() {
        val on = LoginSetting().require(true)
        assertTrue(on.isUsable)
        assertTrue(on.pass.length >= 16)
        assertNotEquals(on, LoginSetting().require(true))
        assertEquals(on, on.require(false).require(true))
        val own = LoginSetting(true, "me", "my password")
        assertEquals(own, own.require(false).require(true))
    }

    @Test
    fun `is kept after a restart, on and off`() {
        val on = LoginSetting(true, "me", "pass \"ö\" 📱")
        assertTrue(store().save(on))
        assertEquals(on, store().load())
        assertTrue(store().save(on.require(false)))
        assertEquals(on.require(false), store().load())
        assertNull(store().load().credentials())
    }

    @Test
    fun `does not switch itself off`() {
        file.writeText("{\"required\":tr")
        assertTrue(store().load().required)
        assertTrue(store().load().isUsable)
        // Storage that cannot be written to keeps what is there.
        val nowhere = LoginStore(File(folder.root, "missing/login.json"))
        assertFalse(nowhere.save(LoginSetting(true, "me", "p")))
    }

    @Test
    fun `accepts only what the desktop can take`() {
        for (bad in listOf("", "  ", "x".repeat(64), "ö".repeat(32), "a\nb", "a\u0000")) {
            assertFalse(LoginSetting(true, bad, "p").isUsable)
            assertFalse(LoginSetting(true, "u", bad).isUsable)
            assertTrue(LoginSetting(false, bad, bad).isUsable)
        }
        val trimmed = LoginSetting(true, " me ", " my pass ").credentials()!!
        assertEquals("me/my pass", trimmed.user + "/" + trimmed.pass)
        // The longest login still gives a pairing text that can be read.
        val long = "\"".repeat(LoginSetting.MAX_BYTES)
        val login = LoginSetting(true, long, long).credentials()!!
        val pairing = PairingPayload.create(
            "\"".repeat(64),
            PairingPayload.Wifi("\"".repeat(32), long),
            PairingPayload.Socks("192.168.143.111", 1089, PairingPayload.Auth(login.user, login.pass)),
        )
        assertEquals(pairing, PairingPayload.parse(pairing.encode()))
    }
}
