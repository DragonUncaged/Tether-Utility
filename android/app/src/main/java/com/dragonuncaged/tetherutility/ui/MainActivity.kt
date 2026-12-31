package com.dragonuncaged.tetherutility.ui

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.PersistableBundle
import android.provider.Settings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts.RequestMultiplePermissions
import androidx.activity.result.contract.ActivityResultContracts.RequestPermission
import androidx.activity.result.contract.ActivityResultContracts.StartActivityForResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.connect.ConnectError
import com.dragonuncaged.tetherutility.connect.ConnectForm
import com.dragonuncaged.tetherutility.connect.ConnectService
import com.dragonuncaged.tetherutility.connect.ConnectState
import com.dragonuncaged.tetherutility.connect.Target
import com.dragonuncaged.tetherutility.connect.isNearOthers
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.share.LimitsForm
import com.dragonuncaged.tetherutility.share.LoginSetting
import com.dragonuncaged.tetherutility.share.Method
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareLimits
import com.dragonuncaged.tetherutility.share.ShareService
import com.dragonuncaged.tetherutility.share.ShareState
import kotlinx.serialization.json.Json

class MainActivity : ComponentActivity() {
    /** What to go on with once the user has answered Android's questions. */
    private var pendingMethod = Method.HOTSPOT
    private var pendingTarget: Target? = null
    private var login by mutableStateOf(LoginSetting())

    private var showScanner: () -> Unit = {}

    // Without the notification permission everything works all the same, only
    // without a notification. So that answer does not matter below.

    private val askToShare = registerForActivityResult(RequestMultiplePermissions()) {
        if (pendingMethod == Method.HOTSPOT && !granted(HOTSPOT_PERMISSION)) {
            ShareService.report(ShareError.PERMISSION)
        } else {
            startSharing()
        }
    }

    private val askToNotify = registerForActivityResult(RequestPermission()) { askForVpn() }

    private val askForVpn = registerForActivityResult(StartActivityForResult()) {
        if (it.resultCode == RESULT_OK) startConnecting() else ConnectService.report(ConnectError.VPN_PERMISSION)
    }

    private val askForCamera = registerForActivityResult(RequestPermission()) { granted ->
        if (granted) showScanner() else Toast.makeText(this, R.string.camera_refused, Toast.LENGTH_LONG).show()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        pendingMethod = Method.entries[savedInstanceState?.getInt(PENDING_METHOD) ?: 0]
        pendingTarget = savedInstanceState?.getString(PENDING_TARGET)?.let(Json::decodeFromString)
        login = ShareService.loginStore(this).load()
        enableEdgeToEdge()
        setContent { AppTheme { App() } }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putInt(PENDING_METHOD, pendingMethod.ordinal)
        outState.putString(PENDING_TARGET, pendingTarget?.let(Json::encodeToString))
    }

    @Composable
    private fun App() {
        val share by ShareService.state.collectAsStateWithLifecycle()
        val connect by ConnectService.state.collectAsStateWithLifecycle()
        var screen by rememberSaveable {
            mutableStateOf(if (ConnectService.state.value is ConnectState.Stopped) Screen.SHARE else Screen.CONNECT)
        }
        var form by rememberSaveable(stateSaver = ConnectFormSaver) { mutableStateOf(ConnectForm()) }
        showScanner = { screen = Screen.SCAN }
        when (screen) {
            Screen.SHARE -> ShareTab(share) { screen = it }
            Screen.CONNECT -> ConnectTab(connect, form, { form = it }) { screen = it }
            Screen.SCAN -> ScanPage(
                onFound = {
                    form = ConnectForm.of(it)
                    ConnectService.forgetPhone()
                    screen = Screen.CONNECT
                },
                onBack = { screen = Screen.CONNECT },
            )
            Screen.LICENCES -> LicencesPage { screen = Screen.SHARE }
        }
    }

    @Composable
    private fun ShareTab(state: ShareState, onScreen: (Screen) -> Unit) {
        var method by rememberSaveable { mutableStateOf(Method.HOTSPOT) }
        var devices by rememberSaveable { mutableStateOf(settings.getString(DEVICES, null).orEmpty()) }
        var gigabytes by rememberSaveable { mutableStateOf(settings.getString(GIGABYTES, null).orEmpty()) }
        val limits = LimitsForm(devices, gigabytes)
        val action = if (state is ShareState.Stopped) {
            Action(R.string.start, enabled = login.isUsable && limits.limits() != null) {
                settings.edit { putString(DEVICES, devices).putString(GIGABYTES, gigabytes) }
                share(method)
            }
        } else {
            Action(R.string.stop, ends = true) { ShareService.stop(this) }
        }
        TabsFrame(Screen.SHARE, onScreen, action) {
            ShareContent(
                state, method, { method = it },
                login,
                // The service reads the file, so show only what is in there.
                { if (ShareService.loginStore(this).save(it)) login = it },
                limits, { devices = it.devices; gigabytes = it.gigabytes },
                ::copy, ::openSettings,
            )
        }
    }

    @Composable
    private fun ConnectTab(
        state: ConnectState,
        form: ConnectForm,
        onForm: (ConnectForm) -> Unit,
        onScreen: (Screen) -> Unit,
    ) {
        var showProblems by rememberSaveable { mutableStateOf(false) }
        var pasteFailed by rememberSaveable { mutableStateOf(false) }
        val isNear by remember { getSystemService(ConnectivityManager::class.java).isNearOthers() }
            .collectAsStateWithLifecycle(true)
        val needsWifi = !isNear && form.wifi == null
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
                if (granted(Manifest.permission.CAMERA)) onScreen(Screen.SCAN) else askForCamera.launch(Manifest.permission.CAMERA)
            },
            paste = {
                val pasted = pairingFromClipboard()
                pasteFailed = pasted == null
                if (pasted != null) {
                    onForm(ConnectForm.of(pasted))
                    ConnectService.forgetPhone()
                }
            },
            copy = ::copy,
            openWifiSettings = { open(Settings.ACTION_WIFI_SETTINGS) },
            openVpnSettings = { open(Settings.ACTION_VPN_SETTINGS) },
            rejoin = { ConnectService.rejoin(this) },
        )
        TabsFrame(Screen.CONNECT, onScreen, action) {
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

    private fun share(method: Method) {
        if (ConnectService.state.value !is ConnectState.Stopped) return ShareService.report(ShareError.CONNECTED)
        pendingMethod = method
        val wanted = buildList {
            if (method == Method.HOTSPOT) {
                add(HOTSPOT_PERMISSION)
                // Android 12 only grants the precise location together with this one.
                if (HOTSPOT_PERMISSION == Manifest.permission.ACCESS_FINE_LOCATION) {
                    add(Manifest.permission.ACCESS_COARSE_LOCATION)
                }
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) add(Manifest.permission.POST_NOTIFICATIONS)
        }.filterNot(::granted)
        if (wanted.isEmpty()) startSharing() else askToShare.launch(wanted.toTypedArray())
    }

    private fun startSharing() {
        val limits = LimitsForm(settings.getString(DEVICES, null).orEmpty(), settings.getString(GIGABYTES, null).orEmpty())
        ShareService.start(this, pendingMethod, limits.limits() ?: ShareLimits())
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

    private val settings by lazy { getSharedPreferences("settings", MODE_PRIVATE) }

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

    private fun openSettings(error: ShareError) = when (error) {
        ShareError.PERMISSION ->
            open(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))
        ShareError.LOCATION_OFF -> open(Settings.ACTION_LOCATION_SOURCE_SETTINGS)
        else -> open(Settings.ACTION_WIRELESS_SETTINGS)
    }

    private fun open(settings: String, data: Uri? = null) = try {
        startActivity(Intent(settings, data))
    } catch (_: ActivityNotFoundException) { // not every device has every settings screen
        startActivity(Intent(Settings.ACTION_SETTINGS))
    }

    private companion object {
        const val PENDING_METHOD = "method"
        const val PENDING_TARGET = "target"
        const val DEVICES = "devices"
        const val GIGABYTES = "gigabytes"

        val HOTSPOT_PERMISSION = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            Manifest.permission.NEARBY_WIFI_DEVICES
        } else {
            Manifest.permission.ACCESS_FINE_LOCATION
        }
    }
}
