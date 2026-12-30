// ShareService.kt — share mode foreground service (plan §5.3).
//
// Responsibilities:
//   1. start a LocalOnlyHotspot (no internet by design) and read its SSID +
//      passphrase from the reservation callback;
//   2. run the SOCKS5 server on 0.0.0.0:<port> (default 1080, user-changeable);
//   3. show an ongoing notification with the hotspot name, port and a device
//      counter, and stay alive with the "connectedDevice" FGS type;
//   4. publish state for the UI (StateFlow) — SSID, passphrase, port, clients,
//      bytes up/down.
//
// TODO(agent):
//   - the vendor also lets the user "use the system hotspot" instead: then the
//     app only runs the SOCKS5 server and the user types the SSID/password
//     into the QR screen (WifiManager.getConnectionInfo is restricted on 12+).
//   - handle the LocalOnlyHotspot restart callback and OEM slowness (10-30 s).
//   - enforce the plan's device limit in the SOCKS5 server, not here.

package com.example.tlu.share

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.util.Log
import com.example.tlu.socks.Socks5Server
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

data class ShareState(
    val running: Boolean = false,
    val ssid: String? = null,
    val passphrase: String? = null,
    val port: Int = Socks5Server.DEFAULT_PORT,
    val clients: Int = 0,
    val bytesUp: Long = 0,
    val bytesDown: Long = 0,
    val error: String? = null,
)

class ShareService : Service() {

    companion object {
        private const val TAG = "TLU/ShareService"
        private const val CHANNEL_ID = "tlu-share"
        private const val NOTIF_ID = 1
        const val ACTION_START = "com.example.tlu.action.START_SHARE"
        const val ACTION_STOP = "com.example.tlu.action.STOP_SHARE"
        const val EXTRA_PORT = "port"

        // Single process-wide state the UI observes.
        private val _state = MutableStateFlow(ShareState())
        val state: StateFlow<ShareState> get() = _state
    }

    private var reservation: WifiManager.LocalOnlyHotspotReservation? = null
    private var server: Socks5Server? = null
    private val scope = CoroutineScope(Dispatchers.IO + Job())
    private var port: Int = Socks5Server.DEFAULT_PORT

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopSelf()
                return START_NOT_STICKY
            }
            else -> {
                port = intent?.getIntExtra(EXTRA_PORT, Socks5Server.DEFAULT_PORT)
                    ?: Socks5Server.DEFAULT_PORT
                startForegroundCompat()
                start()
            }
        }
        return START_STICKY // system may restart us; we re-start the hotspot
    }

    override fun onDestroy() {
        stop()
        super.onDestroy()
    }

    // ------------------------------------------------------------ start-up

    private fun startForegroundCompat() {
        val n = buildNotification("Starting hotspot…")
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            // Android 14: type must be declared in the manifest AND passed here.
            startForeground(NOTIF_ID, n, android.content.pm.ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE)
        } else {
            startForeground(NOTIF_ID, n)
        }
    }

    private fun start() {
        val wm = applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
        try {
            // API 26+. One active request at a time; the old one must be closed first.
            reservation?.close()
            reservation = null

            wm.startLocalOnlyHotspot(object : WifiManager.LocalOnlyHotspotCallback() {
                override fun onStarted(res: WifiManager.LocalOnlyHotspotReservation) {
                    reservation = res
                    val cfg = res.wifiConfiguration
                    val ssid = cfg?.SSID
                    val pass = cfg?.preSharedKey
                    Log.i(TAG, "hotspot started ssid=$ssid")
                    startSocks(ssid, pass)
                    updateNotification("Sharing on $ssid · port $port")
                }

                override fun onStopped() {
                    Log.w(TAG, "hotspot stopped")
                    _state.value = _state.value.copy(running = false, error = "hotspot_stopped")
                }

                override fun onFailed(reason: Int) {
                    Log.e(TAG, "hotspot failed reason=$reason")
                    // Common reasons: ERROR_NO_CHANNEL, ERROR_INCOMPATIBLE_MODE,
                    // ERROR_GENERIC. Offer the "use system hotspot" path (TODO).
                    _state.value = _state.value.copy(running = false, error = "hotspot_failed_$reason")
                }
            }, android.os.Handler(android.os.Looper.getMainLooper()))
        } catch (se: SecurityException) {
            // Missing NEARBY_WIFI_DEVICES (33+) or location (<=32).
            _state.value = _state.value.copy(running = false, error = "permission_denied")
            Log.e(TAG, "hotspot permission", se)
            stopSelf()
        }
    }

    private fun startSocks(ssid: String?, pass: String?) {
        val srv = Socks5Server(port, onTraffic = { up, down ->
            _state.value = _state.value.copy(bytesUp = up, bytesDown = down)
        }, onClients = { n ->
            _state.value = _state.value.copy(clients = n)
            updateNotification("Sharing · $n device(s) · port $port")
        })
        server = srv
        _state.value = ShareState(running = true, ssid = ssid, passphrase = pass, port = port)
        scope.launch {
            try {
                srv.start() // blocks until stop()
            } catch (e: Exception) {
                Log.e(TAG, "socks server died", e)
                _state.value = _state.value.copy(running = false, error = "socks_failed")
            }
        }
    }

    private fun stop() {
        server?.stop()
        server = null
        reservation?.close()
        reservation = null
        _state.value = ShareState()
        stopForeground(STOP_FOREGROUND_REMOVE)
    }

    // --------------------------------------------------------- notification

    private fun createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val ch = NotificationChannel(CHANNEL_ID, "Sharing", NotificationManager.IMPORTANCE_LOW)
            ch.description = "Hotspot and proxy status"
            (getSystemService(NotificationManager::class.java)).createNotificationChannel(ch)
        }
    }

    private fun buildNotification(text: String): Notification {
        val stop = PendingIntent.getService(
            this, 2,
            Intent(this, ShareService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val b = Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_wifi_signal_off) // TODO: own icon
            .setContentTitle("Tether Link Utility — sharing")
            .setContentText(text)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, "Stop", stop).build())
        return b.build()
    }

    private fun updateNotification(text: String) {
        val nm = getSystemService(NotificationManager::class.java)
        nm.notify(NOTIF_ID, buildNotification(text))
    }
}
