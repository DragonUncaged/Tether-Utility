package com.dragonuncaged.tetherutility.share

import android.net.NetworkCapabilities
import com.dragonuncaged.tetherutility.proxy.Subnet
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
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
        assertNull(findSharePoint(now))
    }

    @Test
    fun `the hotspot wins over the Wi-Fi the phone has joined`() {
        assertEquals("192.168.43.1", findSharePoint(listOf(mobile, homeWifi, usb, hotspot))?.subnet?.address?.hostAddress)
        assertEquals("wlan0", findSharePoint(listOf(mobile, homeWifi))?.interfaceName)
    }

    @Test
    fun `never shares over USB tethering`() {
        for (name in listOf("rndis0", "usb0", "ncm0")) {
            for (role in listOf(Role.UNCLAIMED, Role.JOINED)) {
                val cable = net(name, role, "192.168.42.129/24")
                assertEquals("wlan0", findSharePoint(listOf(mobile, cable, homeWifi))?.interfaceName)
                assertNull(findSharePoint(listOf(mobile, cable)))
            }
        }
    }

    @Test
    fun `tells a hotspot from a joined Wi-Fi`() {
        assertEquals(Link.HOTSPOT, findSharePoint(listOf(mobile, homeWifi, hotspot))?.link)
        assertEquals(Link.WIFI, findSharePoint(listOf(mobile, homeWifi))?.link)
        // Bluetooth tethering and Wi-Fi Direct are not a hotspot that a computer can join.
        for (name in listOf("bt-pan", "p2p-wlan0-0", "p2p0")) {
            val other = net(name, Role.UNCLAIMED, "192.168.49.1/24")
            assertNull(findSharePoint(listOf(mobile, other)))
            assertEquals(Link.WIFI, findSharePoint(listOf(other, homeWifi))?.link)
        }
    }

    /** Android's answers about a network that is on its list. */
    private fun listed(transport: Int?, vararg capabilities: Int) = roleOf({ it == transport }, { it in capabilities })

    @Test
    fun `a Wi-Fi the phone has joined is never its hotspot`() {
        val wifi = NetworkCapabilities.TRANSPORT_WIFI
        val internet = NetworkCapabilities.NET_CAPABILITY_INTERNET
        val withInternet = listed(wifi, internet)
        val withoutInternet = listed(wifi)
        val unknown = listed(null)
        for (role in listOf(withInternet, withoutInternet, unknown)) {
            val joined = net("wlan0", role, "192.168.1.20/24")
            assertEquals(Link.WIFI, findSharePoint(listOf(mobile, joined))?.link)
            assertEquals("ap0", findSharePoint(listOf(mobile, joined, hotspot))?.interfaceName)
        }

        // Newer Android versions list the phone's own hotspot, older ones do not.
        val own = listed(wifi, NetworkCapabilities.NET_CAPABILITY_LOCAL_NETWORK)
        val point = findSharePoint(listOf(mobile, homeWifi, net("wlan1", own, "192.168.43.1/24")))
        assertEquals("wlan1", point?.interfaceName)
        assertEquals(Link.HOTSPOT, point?.link)

        assertEquals(Role.UPSTREAM, listed(NetworkCapabilities.TRANSPORT_CELLULAR, internet))
        assertEquals(Role.UPSTREAM, listed(NetworkCapabilities.TRANSPORT_VPN, internet))
    }

    @Test
    fun `a network that shows for a moment only is not reported`() = runBlocking {
        val seen = flowOf(
            Link.WIFI, Link.WIFI, Link.HOTSPOT, Link.NONE, Link.NONE, Link.NONE, Link.HOTSPOT, Link.HOTSPOT, Link.WIFI, Link.HOTSPOT,
        )
        assertEquals(listOf(Link.WIFI, Link.NONE, Link.HOTSPOT), seen.settled().toList())
        // The first answer does not wait for a second one.
        assertEquals(listOf(Link.NONE), flowOf(Link.NONE).settled().toList())
    }

    @Test
    fun `looks at the networks only when something has changed, and then until it is over`() = runBlocking {
        val changes = Channel<Unit>(Channel.CONFLATED)
        val count = AtomicInteger()
        var link = Link.HOTSPOT
        val seen = Channel<Link>(Channel.UNLIMITED)
        val watch = launch(Dispatchers.Default) {
            looks(changes.receiveAsFlow(), pause = 20) { count.incrementAndGet(); link }.collect(seen::send)
        }
        assertEquals("at once", Link.HOTSPOT, withTimeout(3_000) { seen.receive() })
        delay(200)
        assertEquals("nothing happens, so it does nothing", 1, count.get())

        changes.send(Unit) // Android says so while the old address is still there
        while (count.get() < 3) delay(1)
        link = Link.NONE
        assertEquals(Link.NONE, withTimeout(3_000) { seen.receive() })
        delay(300)
        val after = count.get()
        delay(200)
        assertEquals("it is over", after, count.get())
        assertTrue("nothing else to say", seen.isEmpty)
        watch.cancel()
    }

    @Test
    fun `notices when the network is gone or another one`() {
        val own = findSharePoint(listOf(mobile, hotspot))!!
        for (open in listOf(true, false)) {
            assertNull(endOf(own, listOf(mobile, hotspot, homeWifi), open))
            assertEquals(ShareError.NETWORK_LOST, endOf(own, listOf(mobile, homeWifi), open))
        }
        // The hotspot goes off, and the phone joins a Wi-Fi where it gets the same address.
        val joined = hotspot.copy(role = Role.JOINED, network = 101)
        assertEquals(ShareError.NETWORK_CHANGED, endOf(own, listOf(mobile, joined), open = true))
        assertNull(endOf(own, listOf(mobile, joined), open = false))
        assertEquals(Link.HOTSPOT, linkOf(own, listOf(mobile, hotspot, homeWifi)))
        assertEquals(Link.WIFI, linkOf(own, listOf(mobile, joined)))
        // The phone moves from one joined Wi-Fi to another.
        val first = findSharePoint(listOf(mobile, homeWifi.copy(network = 102)))!!
        assertNull(endOf(first, listOf(homeWifi.copy(network = 102)), open = true))
        assertEquals(ShareError.NETWORK_CHANGED, endOf(first, listOf(homeWifi.copy(network = 103)), open = true))
        assertNull(endOf(first, listOf(homeWifi.copy(network = 103)), open = false))
    }

    @Test
    fun `needs a private IPv4 address`() {
        assertNull(findSharePoint(listOf(net("ap0", Role.UNCLAIMED, "fe80::1/64", "203.0.113.5/24"))))
    }
}
