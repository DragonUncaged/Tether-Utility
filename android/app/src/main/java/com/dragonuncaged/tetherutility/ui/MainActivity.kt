package com.dragonuncaged.tetherutility.ui

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.os.Build
import android.os.Bundle
import android.os.PersistableBundle
import android.provider.Settings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts.RequestPermission
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.pm.PackageInfoCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.share.Link
import com.dragonuncaged.tetherutility.share.LoginSetting
import com.dragonuncaged.tetherutility.share.ShareService
import com.dragonuncaged.tetherutility.share.watchLink
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private var login by mutableStateOf(LoginSetting())
    private var link by mutableStateOf<Link?>(null)

    // Whatever the answer: without the permission sharing works all the same, only
    // without a notification.
    private val askForNotifications = registerForActivityResult(RequestPermission()) { ShareService.start(this) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        login = ShareService.loginStore(this).load()
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                watchLink(getSystemService(ConnectivityManager::class.java)).collect { link = it }
            }
        }
        val app = packageManager.getPackageInfo(packageName, 0)
        val version = getString(R.string.version, app.versionName, PackageInfoCompat.getLongVersionCode(app))
        enableEdgeToEdge()
        setContent {
            val state = ShareService.state.collectAsStateWithLifecycle()
            AppTheme {
                ShareScreen(
                    state.value,
                    link,
                    login,
                    version,
                    // The service reads the file, so show only what is in there.
                    onLogin = { if (ShareService.loginStore(this).save(it)) login = it },
                    onHotspotSettings = ::openHotspotSettings,
                    onStart = ::start,
                    onStop = { ShareService.stop(this) },
                    onCopy = ::copy,
                )
            }
        }
    }

    private fun start() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            askForNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            ShareService.start(this)
        }
    }

    /** Android has no official way to the hotspot settings, and not every phone has this one. */
    private fun openHotspotSettings() {
        for (action in listOf("android.settings.TETHER_SETTINGS", Settings.ACTION_WIRELESS_SETTINGS, Settings.ACTION_SETTINGS)) {
            try {
                return startActivity(Intent(action))
            } catch (_: ActivityNotFoundException) {
                // try the next one
            } catch (_: SecurityException) {
                // it is there, but closed to other apps
            }
        }
    }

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
}
