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
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancel
import kotlinx.coroutines.coroutineScope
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
    private var target: Target? = null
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
        val target = wanted ?: return finish(null)
        wanted = null
        if (ShareService.state.value !is ShareState.Stopped) return finish(ConnectError.SHARING)
        mutableState.value = ConnectState.Starting(joining = false)
        this.target = target
        links = Links(connectivity).also(Links::open)
        joiner = WifiJoiner(connectivity)
        work = scope.launch { connect(target) }
    }

    /** A way to the other phone: the network, and where the phone's proxy is in it. */
    private data class Way(val network: Network, val address: InetAddress, val port: Int)

    private class Check(val way: Way?, val error: ConnectError?)

    /**
     * Looks for the other phone on the networks this one is part of right now, first
     * where it was [last].
     */
    private suspend fun look(target: Target, last: Way? = null): Check = withContext(Dispatchers.IO) {
        val known = links?.all().orEmpty()
        val literal = try {
            target.host?.takeIf(::isAddress)?.let(InetAddress::getByName)
        } catch (_: IOException) { // four numbers, but not an address
            return@withContext Check(null, ConnectError.NO_ANSWER)
        }
        // A Wi-Fi joined for this app is the right one, whatever else there is.
        val link = known.find { it.network == joined }
            ?: (if (target.host == null) pickHotspot(known) else pickLink(known, literal))
            ?: return@withContext Check(null, ConnectError.NO_NETWORK)
        val network = link.network
        // While this app is bound to a network that is gone, Android refuses it every
        // socket, even one for another network. So move on to the one found, which is
        // never mobile data.
        val bound = connectivity.boundNetworkForProcess
        if (bound != null && known.none { it.network == bound } && !connectivity.bindProcessToNetwork(network)) {
            return@withContext Check(null, ConnectError.NO_NETWORK)
        }
        if (target.host == null) return@withContext lookAtGateway(link, target.auth, last)
        val address = try {
            literal ?: network.getByName(target.host)
        } catch (_: IOException) {
            return@withContext Check(null, ConnectError.NO_ANSWER)
        }
        val way = Way(network, address, target.port)
        Check(way, check(way, target.auth))
    }

    private suspend fun lookAtGateway(link: Link<Network>, auth: PairingPayload.Auth?, last: Way?): Check {
        val gateway = link.gateway ?: return Check(null, ConnectError.NOT_FOUND)
        if (last != null && last.network == link.network && last.address == gateway && check(last, auth) == null) {
            return Check(last, null)
        }
        val ways = Target.PORTS.map { Way(link.network, gateway, it) }
        val answers = coroutineScope { ways.map { async { it.port to check(it, auth) } }.awaitAll() }
        val (port, error) = findPhone(answers.toMap()) ?: return Check(null, ConnectError.NOT_FOUND)
        return Check(Way(link.network, gateway, port), error)
    }

    private fun check(way: Way, auth: PairingPayload.Auth?): ConnectError? {
        val socket = try {
            way.network.socketFactory.createSocket()
        } catch (_: IOException) { // the network has just gone
            return ConnectError.NO_ANSWER
        }
        return checkProxy(socket, InetSocketAddress(way.address, way.port), auth, CHECK_TIMEOUT)
    }

    private suspend fun connect(target: Target) {
        delay(LINKS_DELAY) // Android reports the networks one by one
        var check = look(target)
        val wifi = target.wifi
        if (wifi != null && check.error in ELSEWHERE) {
            mutableState.value = ConnectState.Starting(joining = true)
            joined = joiner?.join(wifi) ?: return finish(ConnectError.JOIN_BY_HAND)
            mutableState.value = ConnectState.Starting(joining = false)
            for (attempt in 1..3) {
                delay(LINKS_DELAY)
                check = look(target)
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
        watch(target, way, vpn)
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
    private suspend fun watch(target: Target, first: Way, vpn: ParcelFileDescriptor) {
        val phone = target.name ?: target.host
        var way = first
        var problem: ConnectError? = null
        var nextCheck = CHECK_INTERVAL
        var time = 0L
        var engine = runEngine(target, way, vpn)
        showNotification(R.string.connected)
        while (true) {
            val before = problem
            if (!engine.isRunning) {
                // The VPN is still there, so its packets wait or get lost. Start again.
                problem = ConnectError.ENGINE
                engine = runEngine(target, way, vpn)
                nextCheck = time + 1_000
            } else if (problem == null && links?.all().orEmpty().none { it.network == way.network }) {
                problem = ConnectError.NETWORK_LOST
                nextCheck = time
            } else if (time >= nextCheck) {
                var check = look(target, way)
                // One lost packet is no reason to alarm anyone.
                if (problem == null && check.error in SILENCE) check = look(target, way)
                problem = if (check.error == ConnectError.NO_NETWORK) ConnectError.NETWORK_LOST else check.error
                val found = check.way
                if (problem == null && found != null && found != way) {
                    if (connectivity.bindProcessToNetwork(found.network)) {
                        setUnderlyingNetworks(arrayOf(found.network))
                        val moved = found.address != way.address || found.port != way.port
                        way = found
                        if (moved) {
                            val old = engine
                            withContext(Dispatchers.IO) { old.close() }
                            engine = runEngine(target, way, vpn)
                        }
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
                val canRejoin = now in ELSEWHERE && target.wifi?.let(WifiJoiner::canJoin) == true &&
                    links?.all().orEmpty().none { it.network == joined }
                ConnectState.Blocked(phone, now, canRejoin)
            }
            if ((before == null) != (now == null)) showNotification(if (now == null) R.string.connected else R.string.blocked)
            delay(TICK)
            time += TICK
        }
    }

    private fun runEngine(target: Target, way: Way, vpn: ParcelFileDescriptor) =
        EngineRun(engineConfig(way.address, way.port, target.auth, MTU), vpn.fd).also { engine = it }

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

        private val SILENCE = setOf(ConnectError.NO_ANSWER, ConnectError.NOT_FOUND)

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
        private var wanted: Target? = null

        /** Call it on the main thread, and only with the VPN permission, see [VpnService.prepare]. */
        fun start(context: Context, target: Target) {
            wanted = target
            ContextCompat.startForegroundService(
                context, Intent(context, ConnectService::class.java).setAction(ACTION_START),
            )
        }

        fun stop(context: Context) = send(context, ACTION_STOP)

        fun rejoin(context: Context) = send(context, ACTION_REJOIN)

        private fun send(context: Context, action: String) {
            context.startService(Intent(context, ConnectService::class.java).setAction(action))
        }

        /** Takes back what was wrong with the other phone, once the user turns to another one. */
        fun forgetPhone() {
            if ((state.value as? ConnectState.Stopped)?.error?.isAboutPhone == true) mutableState.value = ConnectState.Stopped()
        }

        /** For problems found before the service runs, such as a refused permission. */
        fun report(error: ConnectError) {
            if (state.value is ConnectState.Stopped) mutableState.value = ConnectState.Stopped(error)
        }
    }
}
