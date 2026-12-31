package com.dragonuncaged.tetherutility.ui

import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.share.Link
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareLimits
import com.dragonuncaged.tetherutility.share.ShareState

/** The one thing that the app shows at a time. */
sealed interface Screen {
    /** For a moment after the app is opened, until the phone's networks are known. */
    data object Looking : Screen

    data class TurnOnHotspot(val error: ShareError? = null) : Screen

    data class Ready(val link: Link, val error: ShareError? = null) : Screen

    data object Starting : Screen

    /** What to do on the other device. [login] is there only when that will ask for it. */
    data class Instructions(val link: Link, val login: PairingPayload.Auth?) : Screen

    data class Connected(val devices: Int, val bytes: Long, val limits: ShareLimits = ShareLimits()) : Screen
}

/** [link] is what the phone could share over now, or null while that is not known yet. */
fun screenFor(state: ShareState, link: Link?): Screen = when (state) {
    is ShareState.Stopped -> when (link) {
        null -> Screen.Looking
        Link.NONE -> Screen.TurnOnHotspot(state.error)
        else -> Screen.Ready(link, state.error)
    }
    ShareState.Starting -> Screen.Starting
    is ShareState.Sharing ->
        // Android does not tell who has joined a hotspot, only the proxy knows who uses it.
        if (state.stats.devices == 0) {
            Screen.Instructions(state.link, state.pairing.socks.auth)
        } else {
            Screen.Connected(state.stats.devices, state.stats.bytesUp + state.stats.bytesDown, state.limits)
        }
}

/** On a Wi-Fi without a password the app is open to people the user may not know. */
fun strangersCanUse(state: ShareState): Boolean =
    state is ShareState.Sharing && state.link == Link.WIFI && state.pairing.socks.auth == null

/** What the user wants to connect. The names are in the settings file, so do not change them. */
enum class OtherDevice { MAC_LINUX, WINDOWS, ANDROID }

/** What to type on a computer, letter for letter as in the README. */
const val COMMAND_MAC_LINUX = "./tether.sh connect --mode local"
const val COMMAND_WINDOWS = "powershell -ExecutionPolicy Bypass -File .\\tether.ps1 connect --mode local"
