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
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Owns everything that exists while the phone shares: the proxy, the notification and
 * the wake lock. All of it runs on the main thread except the proxy's own threads.
 */
class ShareService : LifecycleService() {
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
                    if (ConnectService.state.value !is ConnectState.Stopped) {
                        finish(ShareError.CONNECTED)
                    } else {
                        limits = ShareLimits(intent.getIntExtra(EXTRA_DEVICES, 0).takeIf { it > 0 })
                        mutableState.value = ShareState.Starting
                        work = lifecycleScope.launch { share() }
                    }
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

    /** Opens the proxy on the phone's hotspot or Wi-Fi, and watches both until the end. */
    private suspend fun share() {
        val point = withContext(Dispatchers.IO) { findSharePoint(currentInterfaces(connectivity)) }
            ?: return finish(ShareError.NETWORK_LOST)

        val login = loginStore(this).load()
        if (!login.isUsable) return finish(ShareError.LOGIN)
        val credentials = login.credentials()
        val proxyChanges = MutableStateFlow(0)
        val proxy = Socks5Server(
            point.subnet.address,
            credentials,
            InternetOnly(::localNetworks),
            peers = { it in point.subnet },
            limits = Limits(devices = limits.devices ?: Int.MAX_VALUE),
            changed = { proxyChanges.update { it + 1 } },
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
            wifi = null, // an app cannot read the name and password of either network
            socks = PairingPayload.Socks(
                point.subnet.address.hostAddress.orEmpty(),
                proxy.port,
                credentials?.let { PairingPayload.Auth(it.user, it.pass) },
            ),
            quota = limits.devices?.let(PairingPayload::Quota),
        )
        var shownDevices = -1
        // Everything here waits for something to happen. A device that comes or goes is also an
        // occasion to look at the networks, in case Android did not report a change.
        val networks = watchInterfaces(this, hints = proxyChanges.drop(1).map {})
        val error = combine(networks, proxyChanges) { now, _ ->
            endOf(point, now, open = credentials == null)?.let { return@combine it }
            if (!proxy.isRunning) return@combine ShareError.PROXY
            val devices = proxy.stats().devices
            mutableState.value = ShareState.Sharing(pairing, linkOf(point, now), devices, limits)
            if (devices != shownDevices) {
                shownDevices = devices
                showNotification(
                    if (devices == 0) {
                        getString(R.string.notification_waiting)
                    } else {
                        resources.getQuantityString(R.plurals.notification_devices, devices, devices)
                    },
                )
            }
            null
        }.filterNotNull().first()
        finish(error)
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
        private const val EXTRA_DEVICES = "devices"
        private const val CHANNEL = "sharing"
        private const val NOTIFICATION_ID = 1
        private val PORTS = 1080..1089

        private val mutableState = MutableStateFlow<ShareState>(ShareState.Stopped())
        val state: StateFlow<ShareState> = mutableState.asStateFlow()

        fun loginStore(context: Context) = LoginStore(File(context.noBackupFilesDir, "login.json"))

        fun start(context: Context, limits: ShareLimits) = ContextCompat.startForegroundService(
            context,
            Intent(context, ShareService::class.java)
                .setAction(ACTION_START)
                .putExtra(EXTRA_DEVICES, limits.devices ?: 0)
        )

        fun stop(context: Context) {
            context.startService(Intent(context, ShareService::class.java).setAction(ACTION_STOP))
        }
    }
}
