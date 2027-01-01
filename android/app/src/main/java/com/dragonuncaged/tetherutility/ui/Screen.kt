package com.dragonuncaged.tetherutility.ui

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareLimits
import com.dragonuncaged.tetherutility.share.ShareState

/** The one thing that the app shows at a time. */
sealed interface Screen {
    /** For a moment after the app is opened, until the phone's networks are known. */
    data object Looking : Screen

    data class TurnOnHotspot(val error: ShareError? = null) : Screen

    data class Ready(val error: ShareError? = null) : Screen

    data object Starting : Screen

    /** What to do on the other device. [login] is there only when that will ask for it. */
    data class Instructions(val login: PairingPayload.Auth?) : Screen

    data class Connected(val devices: Int, val limits: ShareLimits = ShareLimits()) : Screen
}

/** [hotspot] says whether the phone's hotspot is on, or null while that is not known yet. */
fun screenFor(state: ShareState, hotspot: Boolean?): Screen = when (state) {
    is ShareState.Stopped -> when (hotspot) {
        null -> Screen.Looking
        false -> Screen.TurnOnHotspot(state.error)
        true -> Screen.Ready(state.error)
    }
    ShareState.Starting -> Screen.Starting
    is ShareState.Sharing ->
        // Android does not tell who has joined a hotspot, only the proxy knows who uses it.
        if (state.devices == 0) {
            Screen.Instructions(state.pairing.socks.auth)
        } else {
            Screen.Connected(state.devices, state.limits)
        }
}

/** What the user wants to connect. The names are in the settings file, so do not change them. */
enum class OtherDevice { MAC_LINUX, WINDOWS, ANDROID, IPHONE }

/** What to type on a computer, letter for letter as in the README. */
const val COMMAND_MAC_LINUX = "./tether.sh connect"
const val COMMAND_WINDOWS = "powershell -ExecutionPolicy Bypass -File .\\tether.ps1 connect"

/** For people who want to try an iPhone: how to build the app for it, and where to say what does not work. */
const val IPHONE_APP_PAGE = "https://github.com/DragonUncaged/Tether-Utility/blob/main/docs/build.md#iphone-app"
const val PROBLEMS_PAGE = "https://github.com/DragonUncaged/Tether-Utility/issues"
