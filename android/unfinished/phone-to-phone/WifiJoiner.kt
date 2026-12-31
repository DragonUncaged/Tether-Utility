// WifiJoiner.kt — join the sharing phone's hotspot from another phone.
//
// Not part of the app: see README.md in this folder.
//
// Three strategies, in order:
//   1. WifiNetworkSuggestion (API 29+) — the system may show a one-time
//      "allow this app to connect" notification; the app cannot force it.
//   2. WifiNetworkSpecifier via ConnectivityManager.requestNetwork() — an
//      app-scoped Wi-Fi connection that is forced, but the system may then
//      drop it when the app is backgrounded unless the VPN holds it as the
//      underlying network.
//   3. The Wi-Fi settings screen — always works; the user picks the network.
//
// TODO(agent): call (1) first; if the device does not auto-join within ~10 s,
// surface a button for (2); always keep (3) as the last resort.
package com.dragonuncaged.tetherutility.wifi

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkRequest
import android.net.wifi.WifiNetworkSpecifier
import android.net.wifi.WifiNetworkSuggestion
import android.net.wifi.WifiManager
import android.os.Build
import android.util.Log

object WifiJoiner {
    private const val TAG = "Tether/WifiJoiner"

    /** Strategy 1: suggest the network; returns true if the suggestion was accepted. */
    fun suggest(ctx: Context, ssid: String, passphrase: String?): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return false
        val b = WifiNetworkSuggestion.Builder().setSsid(ssid)
        if (!passphrase.isNullOrEmpty()) b.setWpa2Passphrase(passphrase)
        val suggestion = b.build()
        val wm = ctx.getSystemService(Context.WIFI_SERVICE) as WifiManager
        return try {
            wm.addNetworkSuggestions(listOf(suggestion)) == WifiManager.STATUS_NETWORK_SUGGESTIONS_SUCCESS
        } catch (e: SecurityException) {
            Log.e(TAG, "suggest: missing NEARBY_WIFI_DEVICES?", e)
            false
        }
    }

    /** Remove previously suggested networks (called when the user disconnects). */
    fun clearSuggestions(ctx: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return
        val wm = ctx.getSystemService(Context.WIFI_SERVICE) as WifiManager
        try {
            wm.removeNetworkSuggestions(emptyList())
        } catch (_: SecurityException) {
        }
    }

    /**
     * Strategy 2: a forced, app-scoped connection. The callback's Network must
     * be passed to VpnService.Builder.setUnderlyingNetworks() or the VPN will
     * not use Wi-Fi as its data path.
     *
     * TODO(agent): wrap in a suspend function / callback and connect it to
     * ConnectVpnService.startTunnel(); also release() when the tunnel stops.
     */
    fun requestNetwork(ctx: Context, ssid: String, passphrase: String?, onNetwork: (android.net.Network) -> Unit) {
        val spec = WifiNetworkSpecifier.Builder().setSsid(ssid).apply {
            if (!passphrase.isNullOrEmpty()) setWpa2Passphrase(passphrase)
        }.build()
        val req = NetworkRequest.Builder()
            .addTransportType(android.net.NetworkCapabilities.TRANSPORT_WIFI)
            .setNetworkSpecifier(spec)
            .build()
        val cm = ctx.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        cm.requestNetwork(req, object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: android.net.Network) {
                Log.i(TAG, "specifier network available")
                onNetwork(network)
            }

            override fun onUnavailable() {
                Log.w(TAG, "specifier unavailable — fall back to settings screen")
            }
        })
    }
}
