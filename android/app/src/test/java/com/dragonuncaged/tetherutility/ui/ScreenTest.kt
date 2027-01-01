package com.dragonuncaged.tetherutility.ui

import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareLimits
import com.dragonuncaged.tetherutility.share.ShareState
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ScreenTest {
    private val login = PairingPayload.Auth("user", "pass")

    private fun sharing(auth: PairingPayload.Auth? = null, devices: Int = 0) = ShareState.Sharing(
        PairingPayload.create("Phone", null, PairingPayload.Socks("192.168.43.1", 1080, auth)), devices,
    )

    @Test
    fun `the start screen asks for the hotspot until it is on`() {
        val stopped = ShareState.Stopped()
        assertEquals(Screen.Looking, screenFor(stopped, null))
        assertEquals(Screen.TurnOnHotspot(), screenFor(stopped, false))
        assertEquals(Screen.Ready(), screenFor(stopped, true))
    }

    @Test
    fun `the start screen says why sharing has stopped`() {
        for (error in ShareError.entries) {
            assertEquals(Screen.TurnOnHotspot(error), screenFor(ShareState.Stopped(error), false))
            assertEquals(Screen.Ready(error), screenFor(ShareState.Stopped(error), true))
        }
    }

    @Test
    fun `the instructions stay while sharing, whatever the hotspot seems to do`() {
        for (now in listOf(null, false, true)) {
            assertEquals(Screen.Starting, screenFor(ShareState.Starting, now))
            assertEquals(Screen.Instructions(null), screenFor(sharing(), now))
        }
    }

    @Test
    fun `the login is in the instructions only when one is needed`() {
        assertEquals(Screen.Instructions(login), screenFor(sharing(login), true))
    }

    @Test
    fun `a device that uses the phone replaces the instructions until it is gone`() {
        val used = sharing(login, devices = 2)
        assertEquals(Screen.Connected(2), screenFor(used, true))
        val limits = ShareLimits(devices = 3)
        assertEquals(Screen.Connected(2, limits), screenFor(used.copy(limits = limits), true))
        assertEquals(Screen.Instructions(login), screenFor(used.copy(devices = 0), true))
    }

    @Test
    fun `the texts about battery saving fit the Android version`() {
        for (sdk in 26..30) assertEquals("$sdk", R.string.battery_question_11, batteryQuestion(sdk))
        for (sdk in 31..34) assertEquals("$sdk", R.string.battery_question, batteryQuestion(sdk))
        for (sdk in 35..36) assertEquals("$sdk", R.string.battery_question_15, batteryQuestion(sdk))
        for (sdk in 26..30) assertEquals("$sdk", R.string.battery_question_11, batteryNote(false, sdk))
        for (sdk in 31..36) assertEquals("$sdk", R.string.battery_saved, batteryNote(false, sdk))
        for (sdk in 26..36) assertEquals("$sdk", R.string.battery_free, batteryNote(true, sdk))
    }

    @Test
    fun `shows the commands of the README`() {
        val lines = linesOf("README.md")
        assertTrue(COMMAND_MAC_LINUX in lines)
        assertTrue(COMMAND_WINDOWS in lines)
    }

    @Test
    fun `the page about the iPhone app is there`() {
        val (file, heading) = IPHONE_APP_PAGE.substringAfter("/blob/main/").split('#')
        val headings = linesOf(file).filter { it.startsWith("#") }.map { it.trimStart('#', ' ').lowercase().replace(' ', '-') }
        assertTrue(heading in headings)
    }

    private fun linesOf(file: String) = File(System.getProperty("fixtures")!!, "../../$file").readLines().map(String::trim)
}
