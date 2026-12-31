package com.dragonuncaged.tetherutility.share

import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.os.Build
import android.os.PowerManager
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import androidx.lifecycle.LifecycleService
import androidx.lifecycle.lifecycleScope
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.connect.ConnectService
import com.dragonuncaged.tetherutility.connect.ConnectState
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.proxy.InternetOnly
import com.dragonuncaged.tetherutility.proxy.Limits
import com.dragonuncaged.tetherutility.proxy.Reserved
import com.dragonuncaged.tetherutility.proxy.Socks5Server
import com.dragonuncaged.tetherutility.proxy.Subnet
import com.dragonuncaged.tetherutility.ui.MainActivity
import java.io.File
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Owns everything that exists while the phone shares: the hotspot, the proxy, the
 * notification and the wake lock. All of it runs on the main thread except the
 * proxy's own threads.
 */
class ShareService : LifecycleService() {
    private var hotspot: Hotspot? = null
    private var closeServer: Reserved? = null
    private var work: Job? = null
    private var wakeLock: PowerManager.WakeLock? = null
    private var limits = ShareLimits()
    private var lastStartId = 0

    private val connectivity by lazy { getSystemService(ConnectivityManager::class.java) }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        super.onStartCommand(intent, flags, startId)
        lastStartId = startId
        when (intent?.action) {
            ACTION_START -> {
                // Android insists on the notification even if there is nothing to do.
                showNotification(getString(R.string.starting))
                if (state.value is ShareState.Stopped) {
                    limits = ShareLimits(
                        intent.getIntExtra(EXTRA_DEVICES, 0).takeIf { it > 0 },
                        intent.getLongExtra(EXTRA_BYTES, 0).takeIf { it > 0 },
                    )
                    start(if (intent.getBooleanExtra(EXTRA_HOTSPOT, true)) Method.HOTSPOT else Method.EXISTING)
                }
            }
            else -> finish(null)
        }
        // After a crash, leave it to the user to share again.
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        release()
        if (state.value !is ShareState.Stopped) mutableState.value = ShareState.Stopped()
        super.onDestroy()
    }

    private fun start(method: Method) {
        if (ConnectService.state.value !is ConnectState.Stopped) return finish(ShareError.CONNECTED)
        mutableState.value = ShareState.Starting(method)
        when (method) {
            Method.EXISTING -> work = lifecycleScope.launch {
                share(null, ShareError.NO_NETWORK) { now, _ -> findExisting(now) }
            }
            Method.HOTSPOT -> {
                val before = currentInterfaces(connectivity)
                val started = Hotspot(
                    this,
                    onStarted = { wifi ->
                        work?.cancel()
                        work = lifecycleScope.launch {
                            share(wifi, ShareError.HOTSPOT_FAILED) { now, late ->
                                findOwnHotspot(now, before, acceptOld = late)
                            }
                        }
                    },
                    onEnded = ::finish,
                )
                hotspot = started
                work = lifecycleScope.launch {
                    delay(HOTSPOT_TIMEOUT)
                    finish(ShareError.HOTSPOT_FAILED)
                }
                started.start()
            }
        }
    }

    /** Opens the proxy on the interface [find] picks, and watches both until the end. */
    private suspend fun share(
        wifi: PairingPayload.Wifi?,
        notFound: ShareError,
        find: (now: List<Interface>, late: Boolean) -> SharePoint?,
    ) {
        // The hotspot is announced a little before its address is set.
        var point: SharePoint? = null
        for (attempt in 1..ADDRESS_ATTEMPTS) {
            point = withContext(Dispatchers.IO) { find(currentInterfaces(connectivity), attempt > ADDRESS_ATTEMPTS / 2) }
            if (point != null || wifi == null) break
            delay(500)
        }
        if (point == null) return finish(notFound)

        val login = loginStore(this).load()
        if (!login.isUsable) return finish(ShareError.LOGIN)
        val credentials = login.credentials()
        val proxy = Socks5Server(
            point.subnet.address,
            credentials,
            InternetOnly(::localNetworks),
            peers = { it in point.subnet },
            limits = Limits(devices = limits.devices ?: Int.MAX_VALUE, bytes = limits.bytes ?: Long.MAX_VALUE),
        )
        // Closing sockets counts as network use, which the main thread must not do. The
        // proxy may use up all threads, so the one that closes it has to exist first.
        closeServer = try {
            Reserved("proxy-stop") { proxy.stop() }
        } catch (_: OutOfMemoryError) {
            return finish(ShareError.PROXY)
        }
        val open = withContext(Dispatchers.IO) {
            PORTS.any { port ->
                try {
                    proxy.start(port)
                    true
                } catch (_: IOException) {
                    false // taken by another app
                }
            }
        }
        if (!open) return finish(ShareError.PROXY)
        keepAwake()

        val pairing = PairingPayload.create(
            name = Build.MODEL.take(64),
            wifi = wifi,
            socks = PairingPayload.Socks(
                point.subnet.address.hostAddress.orEmpty(),
                proxy.port,
                credentials?.let { PairingPayload.Auth(it.user, it.pass) },
            ),
            quota = limits.devices?.let(PairingPayload::Quota),
        )
        var shownDevices = -1
        while (true) {
            val stats = proxy.stats()
            mutableState.value = ShareState.Sharing(pairing, point.role == Role.JOINED, limits, stats)
            if (stats.devices != shownDevices) {
                shownDevices = stats.devices
                showNotification(resources.getQuantityString(R.plurals.notification_devices, shownDevices, shownDevices))
            }
            delay(1000)
            val now = withContext(Dispatchers.IO) { currentInterfaces(connectivity) }
            when (val end = endOf(point, now, open = credentials == null)) {
                null -> {}
                ShareError.NETWORK_LOST -> return finish(if (wifi != null) ShareError.HOTSPOT_STOPPED else end)
                else -> return finish(end)
            }
            if (proxy.isUsedUp) return finish(ShareError.DATA_LIMIT)
            if (!proxy.isRunning) return finish(ShareError.PROXY)
        }
    }

    @Volatile
    private var localNetworks: Pair<Long, List<Subnet>> = 0L to emptyList()

    /** The networks the phone is part of, for [InternetOnly]. Remembered for 2 seconds. */
    private fun localNetworks(): List<Subnet> {
        val now = System.nanoTime()
        val (time, known) = localNetworks
        if (known.isNotEmpty() && now - time < 2_000_000_000) return known
        return currentInterfaces(connectivity).flatMap { it.subnets }.also { localNetworks = now to it }
    }

    /** Ends sharing, for the user (no error) or because something went wrong. */
    private fun finish(error: ShareError?) {
        release()
        mutableState.value = ShareState.Stopped(error)
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        // Not stopSelf(): someone may have tapped "Start" again already, and Android
        // ends the whole app when a service stops with a start still on its way.
        stopSelf(lastStartId)
    }

    private fun release() {
        hotspot?.close()
        hotspot = null
        closeServer?.run()
        closeServer = null
        wakeLock?.let { if (it.isHeld) it.release() }
        wakeLock = null
        work?.cancel()
        work = null
    }

    @SuppressLint("WakelockTimeout") // held while sharing, however long the user wants that
    private fun keepAwake() {
        wakeLock = getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "$packageName:sharing")
            .apply { acquire() }
    }

    private fun showNotification(text: String) {
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification(text), type)
    }

    private fun notification(text: String): Notification {
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.channel_name), NotificationManager.IMPORTANCE_LOW)
                .apply { description = getString(R.string.channel_description) },
        )
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
        val stop = PendingIntent.getService(
            this, 0, Intent(this, ShareService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(getString(R.string.sharing_on))
            .setContentText(text)
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .addAction(0, getString(R.string.stop), stop)
            .build()
    }

    companion object {
        private const val ACTION_START = "start"
        private const val ACTION_STOP = "stop"
        private const val EXTRA_HOTSPOT = "hotspot"
        private const val EXTRA_DEVICES = "devices"
        private const val EXTRA_BYTES = "bytes"
        private const val CHANNEL = "sharing"
        private const val NOTIFICATION_ID = 1
        private const val HOTSPOT_TIMEOUT = 45_000L
        private const val ADDRESS_ATTEMPTS = 20
        private val PORTS = 1080..1089

        private val mutableState = MutableStateFlow<ShareState>(ShareState.Stopped())
        val state: StateFlow<ShareState> = mutableState.asStateFlow()

        fun loginStore(context: Context) = LoginStore(File(context.noBackupFilesDir, "login.json"))

        fun start(context: Context, method: Method, limits: ShareLimits) = ContextCompat.startForegroundService(
            context,
            Intent(context, ShareService::class.java)
                .setAction(ACTION_START)
                .putExtra(EXTRA_HOTSPOT, method == Method.HOTSPOT)
                .putExtra(EXTRA_DEVICES, limits.devices ?: 0)
                .putExtra(EXTRA_BYTES, limits.bytes ?: 0L),
        )

        fun stop(context: Context) {
            context.startService(Intent(context, ShareService::class.java).setAction(ACTION_STOP))
        }

        /** For problems found before the service runs, such as a refused permission. */
        fun report(error: ShareError) {
            if (state.value is ShareState.Stopped) mutableState.value = ShareState.Stopped(error)
        }
    }
}
