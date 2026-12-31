package com.dragonuncaged.tetherutility.connect

import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import com.dragonuncaged.tetherutility.proxy.Subnet
import java.net.Inet4Address
import java.net.InetAddress
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.launch

/** A network this phone is part of. */
data class Link<N>(val network: N, val type: Type, val subnets: List<Subnet>, val gateway: InetAddress? = null) {
    enum class Type { WIFI, WIRED, OTHER }
}

/**
 * The network to reach [phone] over: the one it is in, or else any Wi-Fi. Never
 * mobile data or another VPN, where the password has no business.
 */
fun <N> pickLink(links: Collection<Link<N>>, phone: InetAddress?): Link<N>? {
    val usable = links.filter { it.type != Link.Type.OTHER }
    return usable.firstOrNull { link -> phone != null && link.subnets.any { phone in it } }
        ?: usable.minByOrNull { it.type }
}

/** The network whose gateway may be the sharing phone, as it is on a hotspot. */
fun <N> pickHotspot(links: Collection<Link<N>>): Link<N>? =
    links.filter { it.type != Link.Type.OTHER }.minWithOrNull(compareBy({ it.gateway == null }, { it.type }))

/** True for an IP address, false for a name. */
fun isAddress(host: String) = ':' in host || host.all { it.isDigit() || it == '.' }

/** Follows the networks of this phone from [open] to [close]. [changed] is called on another thread. */
class Links(private val connectivity: ConnectivityManager, private val changed: () -> Unit) {
    private val types = HashMap<Network, Link.Type>()
    private val properties = HashMap<Network, LinkProperties>()

    @Synchronized
    fun all(): List<Link<Network>> = types.map { (network, type) ->
        val known = properties[network]
        Link(
            network,
            type,
            known?.linkAddresses.orEmpty().map { Subnet(it.address, it.prefixLength) },
            known?.routes.orEmpty().filter { it.isDefaultRoute }.map { it.gateway }
                .firstOrNull { it is Inet4Address && !it.isAnyLocalAddress },
        )
    }

    private val watcher = object : ConnectivityManager.NetworkCallback() {
        // The capabilities change with the signal strength, but the type never does.
        override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
            val type = capabilities.type()
            if (synchronized(this@Links) { types.put(network, type) } != type) changed()
        }

        override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) {
            synchronized(this@Links) { this@Links.properties[network] = properties }
            changed()
        }

        override fun onLost(network: Network) {
            synchronized(this@Links) {
                types.remove(network)
                properties.remove(network)
            }
            changed()
        }
    }

    /** Only has to exist: Android drops a Wi-Fi without internet that nobody asks for. */
    private val holder = ConnectivityManager.NetworkCallback()

    fun open() {
        // Every network but VPNs, with or without internet.
        val any = NetworkRequest.Builder().removeCapability(NetworkCapabilities.NET_CAPABILITY_TRUSTED).build()
        connectivity.registerNetworkCallback(any, watcher)
        connectivity.requestNetwork(
            NetworkRequest.Builder()
                .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
                .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .build(),
            holder,
        )
    }

    fun close() {
        connectivity.unregisterNetworkCallback(watcher)
        connectivity.unregisterNetworkCallback(holder)
    }

    private fun NetworkCapabilities.type() = when {
        hasTransport(NetworkCapabilities.TRANSPORT_VPN) || hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) ->
            Link.Type.OTHER
        hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> Link.Type.WIFI
        hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) ||
            hasTransport(NetworkCapabilities.TRANSPORT_BLUETOOTH) -> Link.Type.WIRED
        else -> Link.Type.OTHER
    }
}

/** Whether this phone is on any network that another phone could share, as far as the screen cares. */
fun ConnectivityManager.isNearOthers(): Flow<Boolean> = callbackFlow {
    val near = ConcurrentHashMap.newKeySet<Network>()
    val callback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            near += network
            trySend(true)
        }

        override fun onLost(network: Network) {
            near -= network
            trySend(near.isNotEmpty())
        }
    }
    registerNetworkCallback(
        NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .addTransportType(NetworkCapabilities.TRANSPORT_ETHERNET)
            .addTransportType(NetworkCapabilities.TRANSPORT_BLUETOOTH)
            .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .build(),
        callback,
    )
    // Android reports the networks there are, but not that there is none.
    launch {
        delay(500)
        trySend(near.isNotEmpty())
    }
    awaitClose { unregisterNetworkCallback(callback) }
}
