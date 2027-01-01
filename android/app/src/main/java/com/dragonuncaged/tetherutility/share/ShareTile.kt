package com.dragonuncaged.tetherutility.share

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.Intent
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import com.dragonuncaged.tetherutility.ui.MainActivity
import kotlinx.coroutines.Job
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch

/**
 * The button in Android's quick settings. Android creates it while it can be seen or is
 * tapped, and ends it afterwards.
 */
class ShareTile : TileService() {
    private val scope = MainScope()
    private var showing: Job? = null

    override fun onStartListening() {
        showing?.cancel()
        showing = scope.launch {
            ShareService.state.collect {
                val tile = qsTile ?: return@collect
                tile.state = if (it is ShareState.Stopped) Tile.STATE_INACTIVE else Tile.STATE_ACTIVE
                tile.updateTile()
            }
        }
    }

    override fun onStopListening() {
        showing?.cancel()
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    override fun onClick() {
        when {
            ShareService.state.value !is ShareState.Stopped -> ShareService.stop(this)
            // Whoever finds the phone must not share its internet.
            isLocked -> unlockAndRun(::start)
            else -> start()
        }
    }

    private fun start() {
        scope.launch { if (!startSharing()) openApp() }
    }

    private suspend fun startSharing(): Boolean {
        // The first time belongs in the app, which asks for the notification.
        if (!LimitsStore(settings(this)).hasStarted || !ShareService.isReady(this)) return false
        return try {
            ShareService.start(this)
            true
        } catch (_: IllegalStateException) { // Android does not allow it from here
            false
        }
    }

    @SuppressLint("StartActivityAndCollapseDeprecated") // only where there is no other
    private fun openApp() {
        val app = Intent(this, MainActivity::class.java).setAction(MainActivity.ACTION_SHARE).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 0, app, PendingIntent.FLAG_IMMUTABLE))
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(app)
        }
    }
}
