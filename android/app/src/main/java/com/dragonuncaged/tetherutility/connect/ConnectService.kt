package com.dragonuncaged.tetherutility.connect

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.share.ShareService
import com.dragonuncaged.tetherutility.share.ShareState
import com.dragonuncaged.tetherutility.ui.MainActivity
import java.io.IOException
import java.net.InetAddress
import java.net.InetSocketAddress
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Sends the whole phone through another phone that shares: a VPN whose packets the
 * engine turns into connections to that phone's proxy. It runs on the main thread,
 * except where it says otherwise.
 *
 * Nothing may go around the VPN while it is up. When the other phone disappears,
 * the VPN therefore stays, and nothing gets out until the phone is back or the
 * user disconnects.
 */
class ConnectService : VpnService() {
    private val scope = MainScope()
    private val connectivity by lazy { getSystemService(ConnectivityManager::class.java) }
    private var links: Links? = null
    private var joiner: WifiJoiner? = null
    private var joined: Network? = null
    private var tunnel: ParcelFileDescriptor? = null
    private var engine: EngineRun? = null
    private var work: Job? = null
    private var rejoining: Job? = null
    private var target: PairingPayload? = null
    private var shown = R.string.connecting
    private var lastStartId = 0

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        lastStartId = startId
        when (intent?.action) {
            ACTION_START -> {
                // Android insists on the notification even if there is nothing to do.
                showNotification(if (state.value is ConnectState.Stopped) R.string.connecting else shown)
                if (state.value is ConnectState.Stopped) start()
            }
            ACTION_REJOIN -> rejoin()
            // "Always-on VPN": Android starts it, but only the user knows the password.
            SERVICE_INTERFACE -> if (state.value is ConnectState.Stopped) stopSelf(startId)
            else -> finish(null)
        }
        // The password does not survive a crash, so do not come back on our own.
        return START_NOT_STICKY
    }

    /** The user turned the VPN off in Android's settings, or another VPN app took over. */
    override fun onRevoke() {
        scope.launch { finish(ConnectError.VPN_REVOKED) }
    }

    override fun onDestroy() {
        release()
        scope.cancel()
        if (state.value !is ConnectState.Stopped) mutableState.value = ConnectState.Stopped()
        super.onDestroy()
    }

    private fun start() {
        val pairing = wanted ?: return finish(null)
        wanted = null
        if (ShareService.state.value !is ShareState.Stopped) return finish(ConnectError.SHARING)
        mutableState.value = ConnectState.Starting(joining = false)
        target = pairing
        links = Links(connectivity).also(Links::open)
        joiner = WifiJoiner(connectivity)
        work = scope.launch { connect(pairing) }
    }

    /** A way to the other phone: the network, and the phone's address in it. */
    private class Way(val network: Network, val address: InetAddress)

    private class Check(val way: Way?, val error: ConnectError?)

    /** Looks for the other phone on the networks this one is part of right now. */
    private suspend fun look(pairing: PairingPayload): Check = withContext(Dispatchers.IO) {
        val known = links?.all().orEmpty()
        val literal = try {
            pairing.socks.host.takeIf(::isAddress)?.let(InetAddress::getByName)
        } catch (_: IOException) { // four numbers, but not an address
            return@withContext Check(null, ConnectError.NO_ANSWER)
        }
        // A Wi-Fi joined for this app is the right one, whatever else there is.
        val network = joined?.takeIf { j -> known.any { it.network == j } }
            ?: pickLink(known, literal)?.network
            ?: return@withContext Check(null, ConnectError.NO_NETWORK)
        // While this app is bound to a network that is gone, Android refuses it every
        // socket, even one for another network. So move on to the one found, which is
        // never mobile data.
        val bound = connectivity.boundNetworkForProcess
        if (bound != null && known.none { it.network == bound } && !connectivity.bindProcessToNetwork(network)) {
            return@withContext Check(null, ConnectError.NO_NETWORK)
        }
        val address = try {
            literal ?: network.getByName(pairing.socks.host)
        } catch (_: IOException) {
            return@withContext Check(null, ConnectError.NO_ANSWER)
        }
        val socket = try {
            network.socketFactory.createSocket()
        } catch (_: IOException) { // the network has just gone
            return@withContext Check(null, ConnectError.NO_NETWORK)
        }
        val error = checkProxy(socket, InetSocketAddress(address, pairing.socks.port), pairing.socks.auth, CHECK_TIMEOUT)
        Check(Way(network, address), error)
    }

    private suspend fun connect(pairing: PairingPayload) {
        delay(LINKS_DELAY) // Android reports the networks one by one
        var check = look(pairing)
        val wifi = pairing.wifi
        if (wifi != null && check.error in ELSEWHERE) {
            mutableState.value = ConnectState.Starting(joining = true)
            joined = joiner?.join(wifi) ?: return finish(ConnectError.JOIN_BY_HAND)
            mutableState.value = ConnectState.Starting(joining = false)
            for (attempt in 1..3) {
                delay(LINKS_DELAY)
                check = look(pairing)
                if (check.error == null) break
            }
        }
        val way = check.way
        if (check.error != null || way == null) return finish(check.error ?: ConnectError.NO_ANSWER)

        // From here on this app's own connections, which are the engine's, can only
        // use the network of the other phone, even when that network is gone.
        if (!connectivity.bindProcessToNetwork(way.network)) return finish(ConnectError.NETWORK_LOST)
        val vpn = establish(way.network) ?: return finish(ConnectError.VPN_FAILED)
        tunnel = vpn
        watch(pairing, way, vpn)
    }

    private fun establish(network: Network): ParcelFileDescriptor? = try {
        Builder()
            .setSession(getString(R.string.app_name))
            .setMtu(MTU)
            .addAddress(ADDRESS, 32)
            .addRoute("0.0.0.0", 0)
            // There is no IPv6 address or route on purpose: Android then refuses all
            // IPv6 while the VPN is up, and apps use IPv4 without waiting.
            .apply { DNS.forEach(::addDnsServer) }
            // The engine's connections to the other phone must not go into the VPN
            // again. Every other app is in it, with no way to opt out.
            .addDisallowedApplication(packageName)
            .setUnderlyingNetworks(arrayOf(network))
            .setConfigureIntent(openApp())
            .establish()
    } catch (_: RuntimeException) { // the permission is gone, or Android cannot set it up
        null
    }

    /** Runs the engine and keeps an eye on it and the other phone, until the end. */
    private suspend fun watch(pairing: PairingPayload, first: Way, vpn: ParcelFileDescriptor) {
        val phone = pairing.name ?: pairing.socks.host
        var way = first
        var problem: ConnectError? = null
        var nextCheck = CHECK_INTERVAL
        var time = 0L
        var engine = runEngine(pairing, way, vpn)
        showNotification(R.string.connected)
        while (true) {
            val before = problem
            if (!engine.isRunning) {
                // The VPN is still there, so its packets wait or get lost. Start again.
                problem = ConnectError.ENGINE
                engine = runEngine(pairing, way, vpn)
                nextCheck = time + 1_000
            } else if (problem == null && links?.all().orEmpty().none { it.network == way.network }) {
                problem = ConnectError.NETWORK_LOST
                nextCheck = time
            } else if (time >= nextCheck) {
                var check = look(pairing)
                // One lost packet is no reason to alarm anyone.
                if (problem == null && check.error == ConnectError.NO_ANSWER) check = look(pairing)
                problem = if (check.error == ConnectError.NO_NETWORK) ConnectError.NETWORK_LOST else check.error
                val found = check.way
                if (problem == null && found != null && found.network != way.network) {
                    if (connectivity.bindProcessToNetwork(found.network)) {
                        setUnderlyingNetworks(arrayOf(found.network))
                        way = found
                    } else {
                        problem = ConnectError.NETWORK_LOST
                    }
                }
                nextCheck = time + if (problem == null) CHECK_INTERVAL else RETRY_INTERVAL
            }
            val now = problem
            mutableState.value = if (now == null) {
                val (sent, received) = engine.traffic()
                ConnectState.Connected(phone, sent, received)
            } else {
                // Often this phone has gone back to a Wi-Fi it knows.
                val canRejoin = now in ELSEWHERE && pairing.wifi?.let(WifiJoiner::canJoin) == true &&
                    links?.all().orEmpty().none { it.network == joined }
                ConnectState.Blocked(phone, now, canRejoin)
            }
            if ((before == null) != (now == null)) showNotification(if (now == null) R.string.connected else R.string.blocked)
            delay(TICK)
            time += TICK
        }
    }

    private fun runEngine(pairing: PairingPayload, way: Way, vpn: ParcelFileDescriptor) =
        EngineRun(engineConfig(way.address, pairing.socks.port, pairing.socks.auth, MTU), vpn.fd).also { engine = it }

    /** Shows Android's Wi-Fi dialog again. The checks in [watch] notice when it has worked. */
    private fun rejoin() {
        val wifi = target?.wifi
        if (state.value !is ConnectState.Blocked || wifi == null || rejoining?.isActive == true) return
        rejoining = scope.launch { joined = joiner?.join(wifi) }
    }

    /** Ends the connection, for the user (no error) or because something went wrong. */
    private fun finish(error: ConnectError?) {
        release()
        mutableState.value = ConnectState.Stopped(error)
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        // Not stopSelf(): see ShareService.
        stopSelf(lastStartId)
    }

    private fun release() {
        work?.cancel()
        work = null
        rejoining?.cancel()
        rejoining = null
        joiner?.close()
        joiner = null
        joined = null
        links?.close()
        links = null
        target = null
        val engine = engine
        val tunnel = tunnel
        this.engine = null
        this.tunnel = null
        // The engine uses the tunnel and this app's network until it has ended, which
        // takes a moment. Without its network it would try the default one.
        val connectivity = connectivity
        Thread({
            engine?.close()
            tunnel?.close()
            Handler(Looper.getMainLooper()).post {
                if (state.value is ConnectState.Stopped) connectivity.bindProcessToNetwork(null)
            }
        }, "engine-stop").start()
    }

    private fun showNotification(text: Int) {
        shown = text
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification(getString(text)), type)
    }

    private fun openApp() =
        PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)

    private fun notification(text: String): Notification {
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.connect_channel_name), NotificationManager.IMPORTANCE_LOW)
                .apply { description = getString(R.string.connect_channel_description) },
        )
        val stop = PendingIntent.getService(
            this, 0, Intent(this, ConnectService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(getString(R.string.connect_notification))
            .setContentText(text)
            .setContentIntent(openApp())
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .addAction(0, getString(R.string.disconnect), stop)
            .build()
    }

    companion object {
        private const val ACTION_START = "start"
        private const val ACTION_STOP = "stop"
        private const val ACTION_REJOIN = "rejoin"
        private const val CHANNEL = "connection"
        private const val NOTIFICATION_ID = 2

        /** What happens when this phone is not on the other phone's Wi-Fi. */
        private val ELSEWHERE =
            setOf(ConnectError.NO_NETWORK, ConnectError.NETWORK_LOST, ConnectError.NO_ANSWER, ConnectError.NOT_A_PHONE)

        /** From a range for tests between networks (RFC 2544), which no Wi-Fi uses. */
        private const val ADDRESS = "198.18.0.1"

        /** Asked through the other phone, like everything else. */
        private val DNS = listOf("8.8.8.8", "1.1.1.1")

        /** The engine's own default. Packets end in this phone, so they need not fit the Wi-Fi. */
        private const val MTU = 8500
        private const val TICK = 1_000L
        private const val LINKS_DELAY = 500L
        private const val CHECK_TIMEOUT = 4_000
        private const val CHECK_INTERVAL = 10_000L
        private const val RETRY_INTERVAL = 3_000L

        private val mutableState = MutableStateFlow<ConnectState>(ConnectState.Stopped())
        val state: StateFlow<ConnectState> = mutableState.asStateFlow()

        /** Not in the intent, because that passes through other processes and has a password in it. */
        private var wanted: PairingPayload? = null

        /** Call it on the main thread, and only with the VPN permission, see [VpnService.prepare]. */
        fun start(context: Context, pairing: PairingPayload) {
            wanted = pairing
            ContextCompat.startForegroundService(
                context, Intent(context, ConnectService::class.java).setAction(ACTION_START),
            )
        }

        fun stop(context: Context) = send(context, ACTION_STOP)

        fun rejoin(context: Context) = send(context, ACTION_REJOIN)

        private fun send(context: Context, action: String) {
            context.startService(Intent(context, ConnectService::class.java).setAction(action))
        }

        /** For problems found before the service runs, such as a refused permission. */
        fun report(error: ConnectError) {
            if (state.value is ConnectState.Stopped) mutableState.value = ConnectState.Stopped(error)
        }
    }
}
