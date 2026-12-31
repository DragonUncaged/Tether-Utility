package com.dragonuncaged.tetherutility.share

import com.dragonuncaged.tetherutility.proxy.Subnet
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SharingInterfacesTest {
    private fun net(name: String, role: Role, vararg subnets: String) = Interface(name, role, subnets.map(Subnet::of))

    private val mobile = net("rmnet_data0", Role.UPSTREAM, "10.50.60.70/30", "2001:db8::1/64")
    private val hiddenMobile = net("rmnet_data1", Role.UNCLAIMED, "10.1.2.3/30")
    private val clat = net("v4-rmnet_data0", Role.UNCLAIMED, "192.168.255.1/32")
    private val vpn = net("tun0", Role.UPSTREAM, "10.8.0.2/24")
    private val homeWifi = net("wlan0", Role.JOINED, "192.168.1.20/24")
    private val hotspot = net("ap0", Role.UNCLAIMED, "fe80::1/64", "192.168.43.1/24")
    private val usb = net("rndis0", Role.UNCLAIMED, "192.168.42.129/24")

    @Test
    fun `never shares over mobile data or a VPN`() {
        val now = listOf(mobile, hiddenMobile, clat, vpn)
        assertNull(findExisting(now))
        assertNull(findOwnHotspot(now, emptyList()))
    }

    @Test
    fun `the hotspot wins over the Wi-Fi the phone has joined`() {
        assertEquals("192.168.43.1", findExisting(listOf(mobile, homeWifi, usb, hotspot))?.subnet?.address?.hostAddress)
        assertEquals("wlan0", findExisting(listOf(mobile, homeWifi))?.interfaceName)
    }

    @Test
    fun `never shares over USB tethering`() {
        for (name in listOf("rndis0", "usb0", "ncm0")) {
            for (role in listOf(Role.UNCLAIMED, Role.JOINED)) {
                val cable = net(name, role, "192.168.42.129/24")
                assertEquals("wlan0", findExisting(listOf(mobile, cable, homeWifi))?.interfaceName)
                assertNull(findExisting(listOf(mobile, cable)))
                assertNull(findOwnHotspot(listOf(cable), emptyList()))
                assertNull(findOwnHotspot(listOf(cable), listOf(cable), acceptOld = true))
            }
        }
    }

    @Test
    fun `finds the hotspot that has just appeared`() {
        val cable = net("eth5", Role.UNCLAIMED, "10.0.0.1/24")
        val before = listOf(mobile, homeWifi, usb, cable)
        // This was there already. It must not be taken for the hotspot while that has
        // no address yet.
        assertNull(findOwnHotspot(before, before))
        assertEquals("eth5", findOwnHotspot(before, before, acceptOld = true)?.interfaceName)
        assertEquals("ap0", findOwnHotspot(before + hotspot, before + hotspot, acceptOld = true)?.interfaceName)
        assertEquals("ap0", findOwnHotspot(before + hotspot, before)?.interfaceName)
        // Under a name nobody has thought of, being new is enough.
        val odd = net("xyz7", Role.UNCLAIMED, "192.168.99.1/24")
        assertEquals("xyz7", findOwnHotspot(before + odd, before)?.interfaceName)
        // The same interface with a new address counts as new.
        val moved = net("xyz7", Role.UNCLAIMED, "192.168.77.1/24")
        assertEquals("192.168.77.1", findOwnHotspot(listOf(cable, moved), listOf(cable, odd))?.subnet?.address?.hostAddress)
    }

    @Test
    fun `notices when the network is gone or another one`() {
        val own = findExisting(listOf(mobile, hotspot))!!
        for (open in listOf(true, false)) {
            assertNull(endOf(own, listOf(mobile, hotspot, homeWifi), open))
            assertEquals(ShareError.NETWORK_LOST, endOf(own, listOf(mobile, homeWifi), open))
        }
        // The hotspot goes off, and the phone joins a Wi-Fi where it gets the same address.
        val joined = hotspot.copy(role = Role.JOINED, network = 101)
        assertEquals(ShareError.NETWORK_CHANGED, endOf(own, listOf(mobile, joined), open = true))
        assertNull(endOf(own, listOf(mobile, joined), open = false))
        // The phone moves from one joined Wi-Fi to another.
        val first = findExisting(listOf(mobile, homeWifi.copy(network = 102)))!!
        assertNull(endOf(first, listOf(homeWifi.copy(network = 102)), open = true))
        assertEquals(ShareError.NETWORK_CHANGED, endOf(first, listOf(homeWifi.copy(network = 103)), open = true))
        assertNull(endOf(first, listOf(homeWifi.copy(network = 103)), open = false))
    }

    @Test
    fun `needs a private IPv4 address`() {
        assertNull(findExisting(listOf(net("ap0", Role.UNCLAIMED, "fe80::1/64", "203.0.113.5/24"))))
    }
}
