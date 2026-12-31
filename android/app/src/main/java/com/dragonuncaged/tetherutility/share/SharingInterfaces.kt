package com.dragonuncaged.tetherutility.share

import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import com.dragonuncaged.tetherutility.proxy.Subnet
import java.net.Inet4Address
import java.net.NetworkInterface
import java.net.SocketException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn

/** What a network interface is used for, as far as sharing is concerned. */
enum class Role {
    /** Mobile data or a VPN. Never shared over. */
    UPSTREAM,

    /** The Wi-Fi or Ethernet network this phone has joined. */
    JOINED,

    /** Belongs to no network the phone is a client of, as a hotspot does. */
    UNCLAIMED,
}

data class Interface(
    val name: String,
    val role: Role,
    val subnets: List<Subnet>,
    /** Android's number for a [Role.JOINED] network. Every time the phone joins one, it is a new number. */
    val network: Long? = null,
)

/** What connects the phone and the computer, as far as the user needs to know. */
enum class Link { NONE, HOTSPOT, WIFI }

/** Where the proxy listens: an address, and the network the computers are in. */
data class SharePoint(val interfaceName: String, val role: Role, val subnet: Subnet, val network: Long? = null) {
    val link: Link get() = if (role == Role.JOINED) Link.WIFI else Link.HOTSPOT
}

/**
 * Why sharing over [point] has to end now, or null. Another network can come with the
 * very same address. With a login that does no harm, but without one ([open]) the
 * proxy would be there for people the user never meant to share with.
 */
fun endOf(point: SharePoint, now: List<Interface>, open: Boolean): ShareError? {
    val there = now.find { it.name == point.interfaceName && point.subnet in it.subnets }
    return when {
        there == null -> ShareError.NETWORK_LOST
        open && (there.role != point.role || there.network != point.network) -> ShareError.NETWORK_CHANGED
        else -> null
    }
}

/** The phone's own hotspot when it is on, or else the network it has joined. */
fun findSharePoint(now: List<Interface>): SharePoint? {
    val hotspots = sharePoints(now.filter { it.role == Role.UNCLAIMED })
    return hotspots.firstOrNull { HOTSPOT_NAME.containsMatchIn(it.interfaceName) }
        ?: hotspots.firstOrNull()
        ?: sharePoints(now.filter { it.role == Role.JOINED }).firstOrNull()
}

private fun sharePoints(interfaces: List<Interface>): List<SharePoint> = interfaces
    .filterNot { NEVER.containsMatchIn(it.name) }
    .flatMap { i ->
        // A shared network always has private IPv4 addresses. Insisting on that
        // keeps the proxy off anything that faces the internet.
        i.subnets.filter { it.address is Inet4Address && it.address.isSiteLocalAddress }
            .map { SharePoint(i.name, i.role, it, i.network) }
    }

private val HOTSPOT_NAME = Regex("^(ap|swlan|softap|wlan|wifi|br)")

/**
 * Mobile data and tunnels by name, in case Android does not list them as networks,
 * and what is not a hotspot either: USB and Bluetooth tethering, and Wi-Fi Direct. A
 * computer that joins the phone's Wi-Fi cannot reach those addresses.
 */
private val NEVER = Regex("^(rmnet|r_rmnet|ccmni|pdp|ppp|clat|v4-|tun|ipsec|dummy|lo$|rndis|usb|ncm|bt-pan|p2p)")

/** What the phone could share over, for as long as somebody wants to know. */
fun watchLink(connectivity: ConnectivityManager): Flow<Link> = flow {
    while (true) {
        emit(findSharePoint(currentInterfaces(connectivity))?.link ?: Link.NONE)
        delay(500)
    }
}.settled().flowOn(Dispatchers.IO)

/**
 * Passes on the first value at once, and a change when it has come twice in a row. While
 * the phone joins or leaves a Wi-Fi, its address can be there without the network, and
 * that looks like a hotspot for a moment.
 */
fun <T : Any> Flow<T>.settled(): Flow<T> = flow {
    var last: T? = null
    collect {
        if (last == null || it == last) emit(it)
        last = it
    }
}.distinctUntilChanged()

/** Reads the phone's interfaces as they are now. */
fun currentInterfaces(connectivity: ConnectivityManager): List<Interface> {
    val roles = HashMap<String, Role>()
    val joined = HashMap<String, Long>()
    @Suppress("DEPRECATION") // the replacement needs a callback that runs all the time
    for (network in connectivity.allNetworks) {
        val name = connectivity.getLinkProperties(network)?.interfaceName ?: continue
        val capabilities = connectivity.getNetworkCapabilities(network) ?: continue
        if (capabilities.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) ||
            capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
        ) {
            roles[name] = Role.UPSTREAM
        } else if (capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
            roles.putIfAbsent(name, Role.JOINED)
            joined[name] = network.networkHandle
        }
    }
    val interfaces = try {
        NetworkInterface.getNetworkInterfaces()?.toList().orEmpty()
    } catch (_: SocketException) {
        emptyList()
    }
    return interfaces.mapNotNull { i ->
        try {
            if (!i.isUp || i.isLoopback) return@mapNotNull null
            val subnets = i.interfaceAddresses.map { Subnet(it.address, it.networkPrefixLength.toInt()) }
            Interface(i.name, roles[i.name] ?: Role.UNCLAIMED, subnets, joined[i.name])
        } catch (_: SocketException) {
            null // it disappeared in the meantime
        }
    }
}
