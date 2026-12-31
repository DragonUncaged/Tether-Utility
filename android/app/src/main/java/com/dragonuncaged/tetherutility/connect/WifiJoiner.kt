package com.dragonuncaged.tetherutility.connect

import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.wifi.WifiNetworkSpecifier
import android.os.Build
import android.os.Handler
import android.os.Looper
import androidx.annotation.RequiresApi
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine

/**
 * Joins the sharing phone's Wi-Fi with Android's own dialog. The connection is for
 * this app alone and lasts until [close]. Use it on the main thread.
 */
class WifiJoiner(private val connectivity: ConnectivityManager) {
    private var callback: ConnectivityManager.NetworkCallback? = null

    /** Returns the network, or null when the user or Android refused, or it was not found. */
    suspend fun join(wifi: PairingPayload.Wifi): Network? {
        close()
        if (!canJoin(wifi) || Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return null
        val request = request(wifi) ?: return null
        return suspendCancellableCoroutine { waiting ->
            val callback = object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    if (waiting.isActive) waiting.resume(network)
                }

                override fun onUnavailable() {
                    this@WifiJoiner.callback = null // Android has unregistered it already
                    if (waiting.isActive) waiting.resume(null)
                }
            }
            this.callback = callback
            try {
                connectivity.requestNetwork(request, callback, Handler(Looper.getMainLooper()), TIMEOUT)
            } catch (_: RuntimeException) { // too many requests, or a phone maker's own restriction
                this.callback = null
                waiting.resume(null)
            }
        }
    }

    fun close() {
        callback?.let(connectivity::unregisterNetworkCallback)
        callback = null
    }

    companion object {
        private const val TIMEOUT = 90_000 // the user has to read and answer a dialog

        /** Android 10 brought the dialog. It does not know WEP. */
        fun canJoin(wifi: PairingPayload.Wifi) =
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && wifi.security != "WEP"

        @RequiresApi(Build.VERSION_CODES.Q)
        private fun request(wifi: PairingPayload.Wifi): NetworkRequest? {
            val specifier = try {
                WifiNetworkSpecifier.Builder()
                    .setSsid(wifi.ssid)
                    .apply { if (wifi.security == "WPA") setWpa2Passphrase(wifi.password) }
                    .build()
            } catch (_: IllegalArgumentException) { // not a possible Wi-Fi password
                return null
            }
            return NetworkRequest.Builder()
                .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
                .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .setNetworkSpecifier(specifier)
                .build()
        }
    }
}
