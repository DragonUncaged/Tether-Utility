package com.dragonuncaged.tetherutility.ui

import android.Manifest
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PersistableBundle
import android.provider.Settings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts.RequestMultiplePermissions
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.share.LoginSetting
import com.dragonuncaged.tetherutility.share.Method
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareService

class MainActivity : ComponentActivity() {
    private var pending = Method.HOTSPOT
    private var login by mutableStateOf(LoginSetting())

    private val askPermissions = registerForActivityResult(RequestMultiplePermissions()) {
        // Without the notification permission sharing works all the same, only
        // without a notification. So only the hotspot's own permission counts.
        if (pending == Method.HOTSPOT && !granted(HOTSPOT_PERMISSION)) {
            ShareService.report(ShareError.PERMISSION)
        } else {
            ShareService.start(this, pending)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        pending = Method.entries[savedInstanceState?.getInt(PENDING) ?: 0]
        login = ShareService.loginStore(this).load()
        enableEdgeToEdge()
        setContent {
            val state = ShareService.state.collectAsStateWithLifecycle()
            AppTheme {
                ShareScreen(
                    state.value,
                    login,
                    // The service reads the file, so show only what is in there.
                    onLogin = { if (ShareService.loginStore(this).save(it)) login = it },
                    onStart = ::start,
                    onStop = { ShareService.stop(this) },
                    onCopy = ::copy,
                    onSettings = ::openSettings,
                )
            }
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putInt(PENDING, pending.ordinal)
    }

    private fun start(method: Method) {
        pending = method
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
        if (wanted.isEmpty()) ShareService.start(this, method) else askPermissions.launch(wanted.toTypedArray())
    }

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

    private fun openSettings(error: ShareError) = startActivity(
        when (error) {
            ShareError.PERMISSION ->
                Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))
            ShareError.LOCATION_OFF -> Intent(Settings.ACTION_LOCATION_SOURCE_SETTINGS)
            else -> Intent(Settings.ACTION_WIRELESS_SETTINGS)
        },
    )

    private companion object {
        const val PENDING = "pending"

        val HOTSPOT_PERMISSION = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            Manifest.permission.NEARBY_WIFI_DEVICES
        } else {
            Manifest.permission.ACCESS_FINE_LOCATION
        }
    }
}
