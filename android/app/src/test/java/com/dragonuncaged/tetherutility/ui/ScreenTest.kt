package com.dragonuncaged.tetherutility.ui

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.proxy.ProxyStats
import com.dragonuncaged.tetherutility.share.Link
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareLimits
import com.dragonuncaged.tetherutility.share.ShareState
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ScreenTest {
    private val login = PairingPayload.Auth("user", "pass")

    private fun sharing(link: Link, auth: PairingPayload.Auth? = null, stats: ProxyStats = ProxyStats()) = ShareState.Sharing(
        PairingPayload.create("Phone", null, PairingPayload.Socks("192.168.43.1", 1080, auth)), link, stats,
    )

    @Test
    fun `the start screen asks for the hotspot only when there is nothing to share over`() {
        val stopped = ShareState.Stopped()
        assertEquals(Screen.Looking, screenFor(stopped, null))
        assertEquals(Screen.TurnOnHotspot(), screenFor(stopped, Link.NONE))
        assertEquals(Screen.Ready(Link.HOTSPOT), screenFor(stopped, Link.HOTSPOT))
        assertEquals(Screen.Ready(Link.WIFI), screenFor(stopped, Link.WIFI))
    }

    @Test
    fun `the start screen says why sharing has stopped`() {
        for (error in ShareError.entries) {
            assertEquals(Screen.TurnOnHotspot(error), screenFor(ShareState.Stopped(error), Link.NONE))
            assertEquals(Screen.Ready(Link.WIFI, error), screenFor(ShareState.Stopped(error), Link.WIFI))
        }
    }

    @Test
    fun `the instructions name the network that is shared over, whatever else is on`() {
        for (now in listOf(null) + Link.entries) {
            assertEquals(Screen.Starting, screenFor(ShareState.Starting, now))
            assertEquals(Screen.Instructions(Link.HOTSPOT, null), screenFor(sharing(Link.HOTSPOT), now))
            assertEquals(Screen.Instructions(Link.WIFI, null), screenFor(sharing(Link.WIFI), now))
        }
    }

    @Test
    fun `the login is in the instructions only when one is needed`() {
        assertEquals(Screen.Instructions(Link.HOTSPOT, login), screenFor(sharing(Link.HOTSPOT, login), Link.HOTSPOT))
        assertEquals(Screen.Instructions(Link.WIFI, login), screenFor(sharing(Link.WIFI, login), Link.WIFI))
    }

    @Test
    fun `a computer that uses the phone replaces the instructions until it is gone`() {
        val used = ProxyStats(devices = 2, connections = 0, bytesUp = 30, bytesDown = 12)
        assertEquals(Screen.Connected(2, 42), screenFor(sharing(Link.HOTSPOT, login, used), Link.HOTSPOT))
        val limits = ShareLimits(devices = 3)
        assertEquals(Screen.Connected(2, 42, limits), screenFor(sharing(Link.HOTSPOT, login, used).copy(limits = limits), Link.HOTSPOT))
        val gone = used.copy(devices = 0)
        assertEquals(Screen.Instructions(Link.HOTSPOT, login), screenFor(sharing(Link.HOTSPOT, login, gone), Link.HOTSPOT))
    }

    @Test
    fun `warns of strangers only on a Wi-Fi without a password`() {
        assertTrue(strangersCanUse(sharing(Link.WIFI)))
        assertFalse(strangersCanUse(sharing(Link.WIFI, login)))
        assertFalse(strangersCanUse(sharing(Link.HOTSPOT)))
        assertFalse(strangersCanUse(ShareState.Stopped()))
    }

    @Test
    fun `shows the commands of the README`() {
        val lines = File(System.getProperty("fixtures")!!, "../../README.md").readLines().map(String::trim)
        assertTrue(COMMAND_MAC_LINUX in lines)
        assertTrue(COMMAND_WINDOWS in lines)
    }
}
