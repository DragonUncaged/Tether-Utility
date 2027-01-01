package com.dragonuncaged.tetherutility.ui

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.os.PersistableBundle
import android.provider.Settings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts.RequestPermission
import androidx.activity.result.contract.ActivityResultContracts.StartActivityForResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import androidx.core.content.pm.PackageInfoCompat
import androidx.core.net.toUri
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.connect.ConnectError
import com.dragonuncaged.tetherutility.connect.ConnectForm
import com.dragonuncaged.tetherutility.connect.ConnectService
import com.dragonuncaged.tetherutility.connect.ConnectState
import com.dragonuncaged.tetherutility.connect.Target
import com.dragonuncaged.tetherutility.connect.isNearOthers
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.share.LimitsForm
import com.dragonuncaged.tetherutility.share.LimitsStore
import com.dragonuncaged.tetherutility.share.LoginSetting
import com.dragonuncaged.tetherutility.share.ShareService
import com.dragonuncaged.tetherutility.share.ShareState
import com.dragonuncaged.tetherutility.share.settings
import com.dragonuncaged.tetherutility.share.watchHotspot
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json

class MainActivity : ComponentActivity() {
    /** What to go on with once the user has answered Android's questions. */
    private var pendingTarget: Target? = null
    private var login by mutableStateOf(LoginSetting())
    private var hotspot by mutableStateOf<Boolean?>(null)
    private var version = ""

    /** Whether Android leaves the app out of battery saving, and whether the user was asked about that. */
    private var unrestricted by mutableStateOf(true)
    private var batteryAsked by mutableStateOf(true)

    /** How often the quick settings button has sent the user here. */
    private var sentHere by mutableIntStateOf(0)

    private var showScanner: () -> Unit = {}

    // Without the notification permission everything works all the same, only
    // without a notification. So that answer does not matter below.

    private val askToNotifyAndShare = registerForActivityResult(RequestPermission()) { startSharing() }

    private val askToNotify = registerForActivityResult(RequestPermission()) { askForVpn() }

    private val askForVpn = registerForActivityResult(StartActivityForResult()) {
        if (it.resultCode == RESULT_OK) startConnecting() else ConnectService.report(ConnectError.VPN_PERMISSION)
    }

    private val askForCamera = registerForActivityResult(RequestPermission()) { granted ->
        if (granted) showScanner() else Toast.makeText(this, R.string.camera_refused, Toast.LENGTH_LONG).show()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        pendingTarget = savedInstanceState?.getString(PENDING_TARGET)?.let(Json::decodeFromString)
        login = ShareService.loginStore(this).load()
        batteryAsked = settings.getBoolean(BATTERY_ASKED, false)
        if (savedInstanceState == null) noticeTile(intent)
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                ConnectService.look()
                unrestricted = getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName)
                watchHotspot(this@MainActivity).collect { hotspot = it }
            }
        }
        val app = packageManager.getPackageInfo(packageName, 0)
        version = getString(R.string.version, app.versionName, PackageInfoCompat.getLongVersionCode(app))
        enableEdgeToEdge()
        setContent { AppTheme { App() } }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putString(PENDING_TARGET, pendingTarget?.let(Json::encodeToString))
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        noticeTile(intent)
    }

    private fun noticeTile(intent: Intent) {
        if (intent.action == ACTION_SHARE) sentHere++
    }

    @Composable
    private fun App() {
        val share by ShareService.state.collectAsStateWithLifecycle()
        val connect by ConnectService.state.collectAsStateWithLifecycle()
        var place by rememberSaveable {
            mutableStateOf(if (ConnectService.state.value == ConnectState.Stopped()) Place.START else Place.CONNECT)
        }
        var form by rememberSaveable(stateSaver = ConnectFormSaver) { mutableStateOf(ConnectForm()) }
        showScanner = { place = Place.SCAN }
        // The phone does one job at a time, so while it does one there is no way to the other.
        val connecting = connect !is ConnectState.Stopped
        LaunchedEffect(connecting) { if (connecting) place = Place.CONNECT }
        LaunchedEffect(sentHere) { if (sentHere > 0) place = Place.START }
        val shown = when {
            connecting -> Place.CONNECT
            share !is ShareState.Stopped -> Place.START
            else -> place
        }
        when (shown) {
            Place.START -> Share(share) { place = Place.CONNECT }
            Place.CONNECT -> Connect(connect, form, { form = it }, { place = it })
            Place.SCAN -> ScanPage(
                onFound = {
                    form = ConnectForm.of(it)
                    ConnectService.forgetPhone()
                    place = Place.CONNECT
                },
                onBack = { place = Place.CONNECT },
            )
            Place.LICENCES -> LicencesPage { place = Place.CONNECT }
        }
    }

    @Composable
    private fun Share(state: ShareState, onOtherPhone: () -> Unit) {
        var devices by rememberSaveable { mutableStateOf(limitsStore.load().devices) }
        var device by rememberSaveable {
            val last = settings.getString(OTHER_DEVICE, null)
            mutableStateOf(OtherDevice.entries.find { it.name == last } ?: OtherDevice.MAC_LINUX)
        }
        ShareScreen(
            state, hotspot, login, LimitsForm(devices), device, version, unrestricted, askBattery = !unrestricted && !batteryAsked,
            // The service reads the file, so show only what is in there.
            onLogin = { if (ShareService.loginStore(this).save(it)) login = it },
            onLimits = {
                devices = it.devices
                limitsStore.typed(it)
            },
            onDevice = {
                device = it
                settings.edit { putString(OTHER_DEVICE, it.name) }
            },
            onHotspotSettings = ::openHotspotSettings,
            onStart = {
                limitsStore.save(LimitsForm(devices))
                share()
            },
            onStop = { ShareService.stop(this) },
            onCopy = ::copy,
            onPage = ::openPage,
            onOtherPhone = onOtherPhone,
            onBattery = { yes ->
                batteryAsked = true
                settings.edit { putBoolean(BATTERY_ASKED, true) }
                if (yes) openBatterySettings()
            },
        )
    }

    @Composable
    private fun Connect(
        state: ConnectState,
        form: ConnectForm,
        onForm: (ConnectForm) -> Unit,
        onPlace: (Place) -> Unit,
    ) {
        var showProblems by rememberSaveable { mutableStateOf(false) }
        var pasteFailed by rememberSaveable { mutableStateOf(false) }
        val isNear by remember { getSystemService(ConnectivityManager::class.java).isNearOthers() }
            .collectAsStateWithLifecycle(true)
        val needsWifi = !isNear
        LaunchedEffect(needsWifi) { if (needsWifi) ConnectService.forgetPhone() }
        val action = when {
            state !is ConnectState.Stopped -> Action(R.string.disconnect, ends = true) { ConnectService.stop(this) }
            needsWifi -> Action(R.string.open_wifi_list) { open(Settings.ACTION_WIFI_SETTINGS) }
            else -> Action(R.string.connect) {
                val target = form.target()
                showProblems = target == null
                if (target != null) connect(target)
            }
        }
        val actions = ConnectActions(
            scan = {
                if (granted(Manifest.permission.CAMERA)) onPlace(Place.SCAN) else askForCamera.launch(Manifest.permission.CAMERA)
            },
            paste = {
                val pasted = pairingFromClipboard()
                pasteFailed = pasted == null
                if (pasted != null) {
                    onForm(ConnectForm.of(pasted))
                    ConnectService.forgetPhone()
                }
            },
            openWifiSettings = { open(Settings.ACTION_WIFI_SETTINGS) },
            openVpnSettings = { open(Settings.ACTION_VPN_SETTINGS) },
            showLicences = { onPlace(Place.LICENCES) },
        )
        val back = {
            ConnectService.forgetPhone()
            onPlace(Place.START)
        }
        Frame(action, back.takeIf { state is ConnectState.Stopped }) {
            ConnectContent(
                state, needsWifi, form,
                {
                    pasteFailed = false
                    onForm(it)
                },
                showProblems, pasteFailed, actions,
            )
        }
    }

    // ---- sharing

    private fun share() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !granted(Manifest.permission.POST_NOTIFICATIONS)) {
            askToNotifyAndShare.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            startSharing()
        }
    }

    private fun startSharing() = ShareService.start(this)

    /** Android has no official way to the hotspot settings, and not every phone has this one. */
    private fun openHotspotSettings() =
        openFirst(Intent("android.settings.TETHER_SETTINGS"), Intent(Settings.ACTION_WIRELESS_SETTINGS), Intent(Settings.ACTION_SETTINGS))

    /**
     * This app's page about battery use, or else its page with everything. Up to Android 11 the
     * choice is in a list of all apps. Android could also ask with a yes and a no, but for that
     * the app would need one more permission.
     */
    private fun openBatterySettings() {
        val app = "package:$packageName".toUri()
        val list = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
        openFirst(
            *if (Build.VERSION.SDK_INT <= Build.VERSION_CODES.R) arrayOf(list) else emptyArray(),
            Intent("android.settings.VIEW_ADVANCED_POWER_USAGE_DETAIL", app),
            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, app),
            Intent(Settings.ACTION_SETTINGS),
        )
    }

    private fun openFirst(vararg pages: Intent) {
        for (page in pages) {
            try {
                return startActivity(page)
            } catch (_: ActivityNotFoundException) {
                // try the next one
            } catch (_: SecurityException) {
                // it is there, but closed to other apps
            }
        }
    }

    // ---- connecting

    private fun connect(target: Target) {
        if (ShareService.state.value !is ShareState.Stopped) return ConnectService.report(ConnectError.SHARING)
        pendingTarget = target
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !granted(Manifest.permission.POST_NOTIFICATIONS)) {
            askToNotify.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            askForVpn()
        }
    }

    private fun askForVpn() = try {
        val question = VpnService.prepare(this)
        if (question == null) startConnecting() else askForVpn.launch(question)
    } catch (_: RuntimeException) { // no VPN support, or another one is locked in
        ConnectService.report(ConnectError.VPN_PERMISSION)
    }

    private fun startConnecting() {
        val target = pendingTarget ?: return
        pendingTarget = null
        ConnectService.start(this, target)
    }

    private fun pairingFromClipboard(): PairingPayload? {
        val clip = getSystemService(ClipboardManager::class.java).primaryClip ?: return null
        if (clip.itemCount == 0) return null
        return try {
            PairingPayload.parse(clip.getItemAt(0).coerceToText(this).toString())
        } catch (_: IllegalArgumentException) {
            null
        }
    }

    // ---- both

    private val settings by lazy { settings(this) }
    private val limitsStore by lazy { LimitsStore(settings) }

    private fun granted(permission: String) = checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    private fun copy(text: String) {
        val clip = ClipData.newPlainText(getString(R.string.app_name), text)
        // Keeps the password out of the preview Android shows after copying.
        val sensitive = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            ClipDescription.EXTRA_IS_SENSITIVE
        } else {
            "android.content.extra.IS_SENSITIVE"
        }
        clip.description.extras = PersistableBundle().apply { putBoolean(sensitive, true) }
        getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
        // From Android 13 on the system shows a message of its own.
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) {
            Toast.makeText(this, R.string.copied, Toast.LENGTH_SHORT).show()
        }
    }

    private fun openPage(address: String) = try {
        startActivity(Intent(Intent.ACTION_VIEW, address.toUri()))
    } catch (_: ActivityNotFoundException) { // no browser, or one that is switched off
        Toast.makeText(this, R.string.no_browser, Toast.LENGTH_LONG).show()
    }

    private fun open(settings: String) = try {
        startActivity(Intent(settings))
    } catch (_: ActivityNotFoundException) { // not every device has every settings screen
        startActivity(Intent(Settings.ACTION_SETTINGS))
    }

    companion object {
        /** From the quick settings button, when sharing cannot start there. */
        const val ACTION_SHARE = "share"

        private const val PENDING_TARGET = "target"
        private const val OTHER_DEVICE = "other_device"
        private const val BATTERY_ASKED = "battery_asked"
    }
}
