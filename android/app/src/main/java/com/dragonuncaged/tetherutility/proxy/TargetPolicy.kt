package com.dragonuncaged.tetherutility.proxy

import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress

/** An address together with the size of the network it is in. */
data class Subnet(val address: InetAddress, val prefix: Int) {
    operator fun contains(other: InetAddress): Boolean {
        val a = address.address
        val b = other.address
        if (a.size != b.size) return false
        for (i in a.indices) {
            val bits = (prefix - i * 8).coerceIn(0, 8)
            val mask = (0xFF shl (8 - bits)) and 0xFF
            if ((a[i].toInt() xor b[i].toInt()) and mask != 0) return false
        }
        return true
    }

    companion object {
        /** Parses "10.0.0.0/8". Only for literals: a host name would cause a lookup. */
        fun of(text: String): Subnet {
            val (address, prefix) = text.split("/")
            return Subnet(InetAddress.getByName(address), prefix.toInt())
        }
    }
}

/** Decides which addresses a connected computer may reach through the phone. */
fun interface TargetPolicy {
    fun allows(target: InetAddress): Boolean
}

/**
 * Allows the public internet only. The phone itself, everything on its local
 * networks and every private range are refused, so the proxy is no way into the
 * phone's own services, a home network or a company VPN.
 *
 * [localNetworks] is asked every time, because networks come and go.
 */
class InternetOnly(private val localNetworks: () -> List<Subnet>) : TargetPolicy {

    override fun allows(target: InetAddress): Boolean {
        if (target.isAnyLocalAddress || target.isLoopbackAddress || target.isLinkLocalAddress ||
            target.isSiteLocalAddress || target.isMulticastAddress
        ) {
            return false
        }
        val blocked = if (target is Inet4Address) BLOCKED_V4 else BLOCKED_V6
        if (blocked.any { target in it }) return false
        if (target is Inet6Address) {
            // These carry an IPv4 address inside. What counts is where that leads.
            val bytes = target.address
            if (target in NAT64) return allows(InetAddress.getByAddress(bytes.copyOfRange(12, 16)))
            if (target in SIX_TO_FOUR) return allows(InetAddress.getByAddress(bytes.copyOfRange(2, 6)))
        }
        // A VPN may claim the whole internet as one network. That is not "local".
        return localNetworks().none { it.prefix >= (if (target is Inet4Address) 8 else 48) && target in it }
    }

    private companion object {
        val BLOCKED_V4 = listOf(
            "0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
        ).map(Subnet::of)
        val BLOCKED_V6 = listOf("::/96", "fc00::/7", "64:ff9b:1::/48").map(Subnet::of)
        val NAT64 = Subnet.of("64:ff9b::/96")
        val SIX_TO_FOUR = Subnet.of("2002::/16")
    }
}
