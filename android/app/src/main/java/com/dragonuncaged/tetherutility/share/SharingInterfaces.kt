package com.dragonuncaged.tetherutility.share

import android.annotation.SuppressLint
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import androidx.core.content.ContextCompat
import com.dragonuncaged.tetherutility.proxy.Subnet
import java.net.Inet4Address
import java.net.NetworkInterface
import java.net.SocketException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge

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

/** What connects the phone and the other device, as far as the user needs to know. */
enum class Link { NONE, HOTSPOT, WIFI }

/** Where the proxy listens: an address, and the network the other devices are in. */
data class SharePoint(val interfaceName: String, val role: Role, val subnet: Subnet, val network: Long? = null) {
    val link: Link get() = if (role == Role.JOINED) Link.WIFI else Link.HOTSPOT
}

/**
 * Why sharing over [point] has to end now, or null. Another network can come with the
 * very same address. With a login that does no harm, but without one ([open]) the
 * proxy would be there for people the user never meant to share with.
 */
fun endOf(point: SharePoint, now: List<Interface>, open: Boolean): ShareError? {
    val there = point.among(now)
    return when {
        there == null -> ShareError.NETWORK_LOST
        open && (there.role != point.role || there.network != point.network) -> ShareError.NETWORK_CHANGED
        else -> null
    }
}

/** What [point] connects now. With a login, sharing goes on when its address moves to another network. */
fun linkOf(point: SharePoint, now: List<Interface>): Link =
    point.copy(role = point.among(now)?.role ?: point.role).link

private fun SharePoint.among(now: List<Interface>): Interface? =
    now.find { it.name == interfaceName && subnet in it.subnets }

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
 * device that joins the phone's Wi-Fi cannot reach those addresses.
 */
private val NEVER = Regex("^(rmnet|r_rmnet|ccmni|pdp|ppp|clat|v4-|tun|ipsec|dummy|lo$|rndis|usb|ncm|bt-pan|p2p)")

/** What the phone could share over, for as long as somebody wants to know. */
fun watchLink(context: Context): Flow<Link> =
    watchInterfaces(context).map { findSharePoint(it)?.link ?: Link.NONE }.distinctUntilChanged()

/** The phone's interfaces, now and whenever they change. [hints] are more occasions to look. */
fun watchInterfaces(context: Context, hints: Flow<Unit> = emptyFlow()): Flow<List<Interface>> {
    val connectivity = context.getSystemService(ConnectivityManager::class.java)
    return looks(merge(networkChanges(context), hints)) { currentInterfaces(connectivity) }.flowOn(Dispatchers.IO)
}

/**
 * Says that the phone's networks may have changed. Android tells apps about the networks
 * the phone joins, and in a broadcast about its own hotspot. Neither runs while nothing
 * happens. Changes of a network's capabilities are left out: the signal strength is one.
 */
private fun networkChanges(context: Context): Flow<Unit> = callbackFlow {
    val connectivity = context.getSystemService(ConnectivityManager::class.java)
    val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            trySend(Unit)
        }

        override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) {
            trySend(Unit)
        }

        override fun onLost(network: Network) {
            trySend(Unit)
        }
    }
    val receiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            trySend(Unit)
        }
    }
    // With or without internet, as in connect/Links.kt.
    val any = NetworkRequest.Builder().removeCapability(NetworkCapabilities.NET_CAPABILITY_TRUSTED).build()
    connectivity.registerNetworkCallback(any, callback)
    // Exported, because Android's network process is not the system itself. Only Android may
    // send this one, and all it does here is to make the app look.
    ContextCompat.registerReceiver(context, receiver, IntentFilter(TETHERING_CHANGED), ContextCompat.RECEIVER_EXPORTED)
    awaitClose {
        connectivity.unregisterNetworkCallback(callback)
        context.unregisterReceiver(receiver)
    }
}

private const val TETHERING_CHANGED = "android.net.conn.TETHER_STATE_CHANGED"

/**
 * What [look] sees: at once, and for a moment after each of [changes], because Android
 * takes a network apart step by step and reports only some of the steps.
 */
fun <T : Any> looks(changes: Flow<Unit>, pause: Long = 500, look: () -> T): Flow<T> = flow {
    emit(look())
    changes.conflate().collect {
        repeat(LOOKS) {
            delay(pause)
            emit(look())
        }
    }
}.settled()

private const val LOOKS = 6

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

/**
 * What the phone uses a network for that Android lists. Newer versions list the phone's
 * own hotspot too, as a local network. Any other one counts as joined, whether or not it
 * has internet and even if Android says nothing about it.
 */
@SuppressLint("InlinedApi") // older versions answer false
fun roleOf(hasTransport: (Int) -> Boolean, hasCapability: (Int) -> Boolean): Role = when {
    hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) || hasTransport(NetworkCapabilities.TRANSPORT_VPN) -> Role.UPSTREAM
    hasCapability(NetworkCapabilities.NET_CAPABILITY_LOCAL_NETWORK) -> Role.UNCLAIMED
    else -> Role.JOINED
}

/** Reads the phone's interfaces as they are now. */
fun currentInterfaces(connectivity: ConnectivityManager): List<Interface> {
    val roles = HashMap<String, Role>()
    val joined = HashMap<String, Long>()
    @Suppress("DEPRECATION") // the replacement needs a callback that runs all the time
    for (network in connectivity.allNetworks) {
        val name = connectivity.getLinkProperties(network)?.interfaceName ?: continue
        val capabilities = connectivity.getNetworkCapabilities(network)
        when (roleOf({ capabilities?.hasTransport(it) == true }, { capabilities?.hasCapability(it) == true })) {
            Role.UPSTREAM -> roles[name] = Role.UPSTREAM
            Role.JOINED -> {
                roles.putIfAbsent(name, Role.JOINED)
                joined[name] = network.networkHandle
            }
            Role.UNCLAIMED -> Unit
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
