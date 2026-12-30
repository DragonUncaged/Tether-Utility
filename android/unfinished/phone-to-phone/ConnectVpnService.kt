// ConnectVpnService.kt — using another phone's internet on this phone.
//
// Not part of the app: see README.md in this folder.
//
// This is a VpnService with NO packet processing of its own yet: it creates a
// TUN that captures the device's traffic, and an engine (hev-socks5-
// tunnel via JNI, or tun2socks) is what turns those packets into a SOCKS5
// stream to the sharing phone.
//
// Why a VpnService at all, when Wi-Fi already routes to the phone? Because
// without a VPN, Android's "Wi-Fi has no internet" logic moves traffic to
// mobile data and the tunnel collapses. The VpnService (a) makes the OS treat
// the hotspot as the data path, (b) lets us set the underlying network to the
// Wi-Fi network that has no internet.
//
// TODO(agent):
//   - JNI bridge to hev-socks5-tunnel: write the tunnel YAML (tunnel.ipv4=
//     10.0.0.1, socks5.address=<phone>, port, mapdns=1.1.1.1, udp=udp) to
//     filesDir and call hev_socks5_tunnel_main_from_file(tunFd, cfgPath).
//   - setUnderlyingNetworks(listOf(wifiNetwork)) on API 31+ (else traffic
//     prefers mobile data).
//   - try/catch on establish(); onRevoke -> stopSelf + notify UI.
package com.dragonuncaged.tetherutility.vpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import java.io.File

class ConnectVpnService : VpnService() {

    companion object {
        private const val TAG = "Tether/ConnectVpn"
        private const val CHANNEL_ID = "vpn"
        private const val NOTIF_ID = 2

        const val ACTION_START = "com.dragonuncaged.tetherutility.action.VPN_START"
        const val ACTION_STOP = "com.dragonuncaged.tetherutility.action.VPN_STOP"
        const val EXTRA_HOST = "host"
        const val EXTRA_PORT = "port"

        // Tunnel virtual addresses (hev-socks5-tunnel defaults).
        const val TUN_ADDR = "10.0.0.1"
        const val TUN_PREFIX = 32
        const val TUN_MTU = 1500
        const val DNS = "1.1.1.1"
    }

    private var tun: ParcelFileDescriptor? = null
    private var socksHost: String = ""
    private var socksPort: Int = 1080
    private var running = false

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopTunnel()
                stopSelf()
            }
            else -> {
                socksHost = intent?.getStringExtra(EXTRA_HOST) ?: ""
                socksPort = intent?.getIntExtra(EXTRA_PORT, 1080) ?: 1080
                startForegroundCompat()
                if (!startTunnel()) stopSelf()
            }
        }
        return START_STICKY
    }

    // -------------------------------------------------------------- start-up

    private fun startTunnel(): Boolean {
        val builder = Builder()
            .setSession("Tether Utility")
            .setMtu(TUN_MTU)
            .addAddress(TUN_ADDR, TUN_PREFIX)
            .addRoute("0.0.0.0", 0)
            .addDnsServer(DNS)
            // Do not capture our own SOCKS5 traffic (the phone is on Wi-Fi, not
            // behind the tun) — otherwise the engine would loop into itself.
            .addDisallowedApplication(packageName)
            .setBlocking(true)

        // TODO(agent): the Wi-Fi network the user joined is the underlying one:
        //   builder.setUnderlyingNetworks(listOf(wifiNetwork))   (API 31+)

        val fd = try {
            builder.establish()
        } catch (e: Exception) {
            Log.e(TAG, "establish failed", e)
            null
        }
        if (fd == null) {
            Log.e(TAG, "VPN permission missing or establish() refused")
            return false
        }
        tun = fd
        running = true

        // TODO(agent): start the engine with fd.fd (JNI hev-socks5-tunnel) and
        // stop it in stopTunnel(). Without that, packets enter the TUN and
        // nothing answers — connections just hang (expected in this template).
        Log.i(TAG, "TUN up: $TUN_ADDR/$TUN_PREFIX -> socks5://$socksHost:$socksPort")
        return true
    }

    private fun stopTunnel() {
        running = false
        // TODO(agent): stop the native engine before closing the fd.
        try { tun?.close() } catch (_: Exception) {}
        tun = null
        stopForeground(STOP_FOREGROUND_REMOVE)
    }

    override fun onRevoke() {
        // Another VPN app took over, or the user revoked permission in settings.
        stopTunnel()
        stopSelf()
        super.onRevoke()
    }

    override fun onDestroy() {
        stopTunnel()
        super.onDestroy()
    }

    // --------------------------------------------------------- notification

    private fun startForegroundCompat() {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL_ID, "Connection", NotificationManager.IMPORTANCE_LOW)
            )
        }
        val stop = PendingIntent.getService(
            this, 3,
            Intent(this, ConnectVpnService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val n = Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_vpn_ic)
            .setContentTitle("Tether Utility — connected")
            .setContentText("Through $socksHost:$socksPort")
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, "Stop", stop).build())
            .build()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIF_ID, n, android.content.pm.ServiceInfo.FOREGROUND_SERVICE_TYPE_VPN)
        } else {
            startForeground(NOTIF_ID, n)
        }
    }
}

/** Helper kept separate so the UI can call VpnService.prepare() before starting. */
object VpnPermission {
    fun intent(ctx: Context): Intent? = VpnService.prepare(ctx)
}

/** Write the hev-socks5-tunnel YAML (TODO used by the JNI start). */
fun writeTunnelConfig(dir: File, host: String, port: Int): File {
    val f = File(dir, "hev-tunnel.yaml")
    f.writeText(
        """
        tunnel:
          name: tun0
          mtu: ${ConnectVpnService.TUN_MTU}
          ipv4: ${ConnectVpnService.TUN_ADDR}
          dns-hijack: ['${ConnectVpnService.DNS}:53']
        socks5:
          port: $port
          address: $host
          udp: 'udp'
        misc:
          log-level: info
          task-stack-size: 20480
        """.trimIndent()
    )
    return f
}
