package com.dragonuncaged.tetherutility.share

import android.content.Context
import android.location.LocationManager
import android.net.wifi.WifiManager
import android.net.wifi.WifiManager.LocalOnlyHotspotCallback
import android.net.wifi.WifiManager.LocalOnlyHotspotReservation
import android.os.Build
import android.os.Handler
import android.os.Looper
import androidx.core.location.LocationManagerCompat
import com.dragonuncaged.tetherutility.pairing.PairingPayload

/**
 * A hotspot that belongs to the app. Android picks its name and password and gives
 * it no internet access of its own, so the proxy is the only way out.
 *
 * Use it on the main thread, once. Exactly one of [onStarted] and [onEnded] comes
 * first; [onEnded] never comes after [close].
 */
class Hotspot(
    private val context: Context,
    private val onStarted: (PairingPayload.Wifi) -> Unit,
    private val onEnded: (ShareError) -> Unit,
) {
    private var reservation: LocalOnlyHotspotReservation? = null
    private var closed = false

    fun start() {
        val wifi = context.applicationContext.getSystemService(WifiManager::class.java)
        try {
            wifi.startLocalOnlyHotspot(callback, Handler(Looper.getMainLooper()))
        } catch (_: SecurityException) {
            end(if (locationIsOff()) ShareError.LOCATION_OFF else ShareError.PERMISSION)
        } catch (_: IllegalStateException) { // this app has a request running already
            end(ShareError.HOTSPOT_FAILED)
        }
    }

    fun close() {
        closed = true
        reservation?.close()
        reservation = null
    }

    private val callback = object : LocalOnlyHotspotCallback() {
        override fun onStarted(started: LocalOnlyHotspotReservation) {
            if (closed) { // stopped while Android was still starting it
                started.close()
                return
            }
            reservation = started
            val network = started.network()
            if (network == null) end(ShareError.HOTSPOT_FAILED) else onStarted(network)
        }

        override fun onStopped() = end(ShareError.HOTSPOT_STOPPED)

        override fun onFailed(reason: Int) = end(
            when {
                reason == ERROR_TETHERING_DISALLOWED -> ShareError.HOTSPOT_NOT_ALLOWED
                locationIsOff() -> ShareError.LOCATION_OFF
                else -> ShareError.HOTSPOT_FAILED
            },
        )
    }

    private fun end(error: ShareError) {
        if (closed) return
        close()
        onEnded(error)
    }

    /** Before Android 13 a hotspot needs location to be switched on as well. */
    private fun locationIsOff(): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) return false
        return !LocationManagerCompat.isLocationEnabled(context.getSystemService(LocationManager::class.java))
    }
}

@Suppress("DEPRECATION") // each Android version has its own way to read these
private fun LocalOnlyHotspotReservation.network(): PairingPayload.Wifi? {
    val ssid: String?
    val password: String?
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        ssid = softApConfiguration.ssid
        password = softApConfiguration.passphrase
    } else {
        ssid = wifiConfiguration?.SSID
        password = wifiConfiguration?.preSharedKey
    }
    if (ssid.isNullOrEmpty()) return null
    return PairingPayload.Wifi(ssid, password.orEmpty(), if (password.isNullOrEmpty()) "nopass" else "WPA")
}
