package com.dragonuncaged.tetherutility.connect

import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import com.dragonuncaged.tetherutility.proxy.Subnet
import java.net.InetAddress

/** A network this phone is part of. */
data class Link<N>(val network: N, val type: Type, val subnets: List<Subnet>) {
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

/** True for an IP address, false for a name. */
fun isAddress(host: String) = ':' in host || host.all { it.isDigit() || it == '.' }

/** Follows the networks of this phone from [open] to [close]. */
class Links(private val connectivity: ConnectivityManager) {
    private val types = HashMap<Network, Link.Type>()
    private val subnets = HashMap<Network, List<Subnet>>()

    @Synchronized
    fun all(): List<Link<Network>> = types.map { (network, type) -> Link(network, type, subnets[network].orEmpty()) }

    private val watcher = object : ConnectivityManager.NetworkCallback() {
        override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) =
            synchronized(this@Links) { types[network] = capabilities.type() }

        override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) =
            synchronized(this@Links) {
                subnets[network] = properties.linkAddresses.map { Subnet(it.address, it.prefixLength) }
            }

        override fun onLost(network: Network): Unit = synchronized(this@Links) {
            types.remove(network)
            subnets.remove(network)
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
