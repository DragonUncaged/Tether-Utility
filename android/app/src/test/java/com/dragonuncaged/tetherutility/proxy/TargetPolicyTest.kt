package com.dragonuncaged.tetherutility.proxy

import java.net.InetAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TargetPolicyTest {
    private val local = listOf("203.0.113.10/24", "2001:db8:1::5/64", "10.0.0.1/0", "2001:db8::1/16").map(Subnet::of)
    private val policy = InternetOnly { local }

    private fun allowed(address: String) = policy.allows(InetAddress.getByName(address))

    @Test
    fun `lets the public internet through`() {
        for (a in listOf("1.1.1.1", "93.184.215.14", "172.32.0.1", "100.128.0.1", "2606:4700::1111",
            "64:ff9b::101:101", "2002:101:101::1")) {
            assertTrue(a, allowed(a))
        }
    }

    @Test
    fun `refuses the phone and everything private`() {
        for (a in listOf(
            "0.0.0.0", "0.1.2.3", "127.0.0.1", "127.9.9.9", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.43.1",
            "169.254.169.254", "100.64.0.1", "192.0.0.4", "198.18.0.1", "224.0.0.1", "255.255.255.255",
            "::", "::1", "fe80::1", "fc00::1", "fd12:3456::1", "ff02::1",
            // IPv4 addresses in IPv6 clothing
            "::ffff:127.0.0.1", "::ffff:192.168.1.1", "::7f00:1", "64:ff9b::7f00:1", "64:ff9b::c0a8:101",
            "64:ff9b:1::1", "2002:7f00:1::1", "2002:c0a8:101::1",
        )) {
            assertFalse(a, allowed(a))
        }
    }

    @Test
    fun `refuses public addresses on the phone's own networks`() {
        assertFalse(allowed("203.0.113.200"))
        assertTrue(allowed("203.0.114.1"))
        assertFalse(allowed("2001:db8:1::99"))
        assertTrue(allowed("2001:db8:2::99")) // the /16 is a VPN, not a local network
    }

    @Test
    fun `subnets compare the right bits`() {
        assertTrue(InetAddress.getByName("10.0.0.127") in Subnet.of("10.0.0.0/25"))
        assertFalse(InetAddress.getByName("10.0.0.128") in Subnet.of("10.0.0.0/25"))
        assertFalse(InetAddress.getByName("::1") in Subnet.of("0.0.0.0/0"))
        assertTrue(InetAddress.getByName("10.0.0.1") in Subnet.of("10.0.0.1/32"))
    }

    @Test
    fun `credentials are new every time and only match themselves`() {
        val a = Credentials.generate()
        val b = Credentials.generate()
        assertNotEquals(a.pass, b.pass)
        assertNotEquals(a.user, b.user)
        assertEquals(16, a.pass.length)
        assertTrue(a.matches(a.user.toByteArray(), a.pass.toByteArray()))
        assertFalse(a.matches(a.user.toByteArray(), b.pass.toByteArray()))
        assertFalse(a.matches(b.user.toByteArray(), a.pass.toByteArray()))
        assertFalse(a.matches(ByteArray(0), ByteArray(0)))
    }
}
