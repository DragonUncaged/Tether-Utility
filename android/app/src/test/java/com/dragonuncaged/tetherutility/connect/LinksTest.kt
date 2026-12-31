package com.dragonuncaged.tetherutility.connect

import com.dragonuncaged.tetherutility.proxy.Subnet
import java.net.InetAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LinksTest {
    private fun link(name: String, type: Link.Type, vararg subnets: String) = Link(name, type, subnets.map(Subnet::of))

    private val phone = InetAddress.getByName("192.168.43.1")
    private val mobile = link("mobile", Link.Type.OTHER, "10.1.2.3/8")
    private val vpn = link("vpn", Link.Type.OTHER, "192.168.43.9/24")
    private val home = link("home", Link.Type.WIFI, "192.168.1.20/24")
    private val hotspot = link("hotspot", Link.Type.WIFI, "fe80::2/64", "192.168.43.77/24")
    private val cable = link("cable", Link.Type.WIRED, "192.168.42.5/24")

    @Test
    fun `never uses mobile data or a VPN`() {
        assertNull(pickLink(listOf(mobile, vpn), phone))
        assertNull(pickLink(listOf(mobile), InetAddress.getByName("10.1.2.4")))
        assertNull(pickLink(emptyList<Link<String>>(), phone))
    }

    @Test
    fun `prefers the network the phone is in`() {
        assertEquals("hotspot", pickLink(listOf(mobile, vpn, cable, home, hotspot), phone)?.network)
        assertEquals("cable", pickLink(listOf(home, cable), InetAddress.getByName("192.168.42.1"))?.network)
    }

    @Test
    fun `falls back to Wi-Fi, which may lead there through a router`() {
        assertEquals("home", pickLink(listOf(mobile, cable, home), phone)?.network)
        assertEquals("home", pickLink(listOf(cable, home), null)?.network)
        assertEquals("cable", pickLink(listOf(cable), null)?.network)
    }

    @Test
    fun `looks for a hotspot at the gateway of the Wi-Fi`() {
        fun Link<String>.at(gateway: String) = copy(gateway = InetAddress.getByName(gateway))
        val links = listOf(mobile.at("10.1.2.1"), vpn, cable.at("192.168.42.1"), hotspot.at("192.168.43.1"))
        assertEquals("hotspot", pickHotspot(links)?.network)
        assertEquals("cable", pickHotspot(links.dropLast(1))?.network)
        assertEquals("a Wi-Fi without a gateway leads nowhere", "cable", pickHotspot(listOf(home, links[2]))?.network)
        assertEquals("home", pickHotspot(listOf(home))?.network)
        assertNull(pickHotspot(listOf(links[0], vpn)))
    }

    @Test
    fun `tells addresses from names`() {
        for (address in listOf("192.168.43.1", "fe80::1", "::1")) assertTrue(address, isAddress(address))
        for (name in listOf("phone.local", "phone", "3com.example")) assertFalse(name, isAddress(name))
    }
}
