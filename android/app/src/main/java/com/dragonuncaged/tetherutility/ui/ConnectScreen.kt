package com.dragonuncaged.tetherutility.ui

import android.text.format.Formatter
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.connect.ConnectError
import com.dragonuncaged.tetherutility.connect.ConnectForm
import com.dragonuncaged.tetherutility.connect.ConnectForm.Field
import com.dragonuncaged.tetherutility.connect.ConnectState
import com.dragonuncaged.tetherutility.pairing.PairingPayload

/** What the user can do on the "Connect" tab, apart from the button at the bottom. */
class ConnectActions(
    val scan: () -> Unit,
    val paste: () -> Unit,
    val copy: (String) -> Unit,
    val openWifiSettings: () -> Unit,
    val openVpnSettings: () -> Unit,
    val rejoin: () -> Unit,
)

/** What the "Connect" tab shows, without the button at the bottom. */
@Composable
fun ConnectContent(
    state: ConnectState,
    /** It is on no network where another phone could be. */
    needsWifi: Boolean,
    form: ConnectForm,
    onForm: (ConnectForm) -> Unit,
    showProblems: Boolean,
    pasteFailed: Boolean,
    actions: ConnectActions,
) = when (state) {
    is ConnectState.Stopped -> Stopped(state, needsWifi, form, onForm, showProblems, pasteFailed, actions)
    is ConnectState.Starting -> {
        LinearProgressIndicator(Modifier.fillMaxWidth())
        Text(stringResource(if (state.joining) R.string.joining_wifi else R.string.connecting))
    }
    is ConnectState.Connected -> Connected(state)
    is ConnectState.Blocked -> Blocked(state, actions)
}

@Composable
private fun Stopped(
    state: ConnectState.Stopped,
    needsWifi: Boolean,
    form: ConnectForm,
    onForm: (ConnectForm) -> Unit,
    showProblems: Boolean,
    pasteFailed: Boolean,
    actions: ConnectActions,
) {
    if (state.error == ConnectError.JOIN_BY_HAND && form.wifi != null) {
        JoinByHand(form.wifi, actions)
    } else {
        state.error?.let { error ->
            Problem(stringResource(message(error))) {
                when (error) {
                    ConnectError.NOT_FOUND -> Row {
                        TextButton(actions.scan) { Text(stringResource(R.string.scan)) }
                        TextButton(actions.openWifiSettings) { Text(stringResource(R.string.open_wifi_list)) }
                    }
                    ConnectError.NO_NETWORK, ConnectError.NO_ANSWER ->
                        TextButton(actions.openWifiSettings) { Text(stringResource(R.string.open_wifi_list)) }
                    ConnectError.VPN_PERMISSION, ConnectError.VPN_FAILED ->
                        TextButton(actions.openVpnSettings) { Text(stringResource(R.string.open_vpn_settings)) }
                    ConnectError.LOGIN_NOT_WANTED ->
                        TextButton({ onForm(form.copy(user = "", pass = "")) }) { Text(stringResource(R.string.remove_login)) }
                    else -> {}
                }
            }
        }
    }
    val problems = if (showProblems) form.problems() else emptySet()
    // Asks for a login only if the other phone does.
    if (!needsWifi && (form.hasLogin || state.error == ConnectError.LOGIN_WANTED)) {
        Section(stringResource(R.string.login_title)) {
            Input(R.string.username, form.user, Field.USER in problems, R.string.missing) { onForm(form.copy(user = it)) }
            Input(R.string.password, form.pass, Field.PASS in problems, R.string.missing) { onForm(form.copy(pass = it)) }
        }
    }
    val (title, detail) = when {
        needsWifi -> R.string.join_title to R.string.join_detail
        form.wifi != null -> R.string.ready_title to R.string.will_join
        form.host.isNotBlank() -> R.string.ready_title to R.string.ready_address
        else -> R.string.ready_title to R.string.ready_detail
    }
    // A problem already says what to do next.
    if (needsWifi || state.error == null) {
        Text(stringResource(title), Modifier.fillMaxWidth(), style = MaterialTheme.typography.headlineSmall)
        Text(stringResource(detail), Modifier.fillMaxWidth())
    }
    if (form.wifi != null) Detail(R.string.wifi_name, form.wifi.ssid)
    Foldable(R.string.connection_details, startsOpen = form.host.isNotBlank(), staysOpen = Field.HOST in problems || Field.PORT in problems) {
        Note(stringResource(R.string.details_note))
        Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp)) {
            FilledTonalButton(actions.scan, Modifier.weight(1f)) { Text(stringResource(R.string.scan)) }
            OutlinedButton(actions.paste, Modifier.weight(1f)) { Text(stringResource(R.string.paste)) }
        }
        if (pasteFailed) Problem(stringResource(R.string.paste_failed))
        Input(R.string.address, form.host, Field.HOST in problems, R.string.wrong_address) { onForm(form.copy(host = it)) }
        Input(R.string.port, form.port, Field.PORT in problems, R.string.wrong_port, KeyboardType.Number) {
            onForm(form.copy(port = it))
        }
        if (form != ConnectForm()) {
            TextButton({ onForm(ConnectForm()) }) { Text(stringResource(R.string.clear)) }
        }
    }
    Note(stringResource(R.string.connect_note))
}

/** Passwords show as they are typed: they are long, random and gone after the session. */
@Composable
private fun Input(
    label: Int,
    value: String,
    isWrong: Boolean,
    problem: Int,
    type: KeyboardType = KeyboardType.Password, // no suggestions, no capital letters, not remembered
    onChange: (String) -> Unit,
) = OutlinedTextField(
    value,
    onChange,
    Modifier.fillMaxWidth(),
    label = { Text(stringResource(label)) },
    supportingText = if (isWrong) ({ Text(stringResource(problem)) }) else null,
    isError = isWrong,
    keyboardOptions = KeyboardOptions(keyboardType = type, autoCorrectEnabled = false),
    singleLine = true,
)

@Composable
private fun JoinByHand(wifi: PairingPayload.Wifi, actions: ConnectActions) {
    Problem(stringResource(R.string.error_join_by_hand)) {
        Detail(R.string.wifi_name, wifi.ssid)
        Detail(R.string.wifi_password, wifi.password.ifEmpty { stringResource(R.string.wifi_open) })
        Row {
            if (wifi.password.isNotEmpty()) {
                TextButton({ actions.copy(wifi.password) }) { Text(stringResource(R.string.copy_wifi_password)) }
            }
            TextButton(actions.openWifiSettings) { Text(stringResource(R.string.open_wifi_list)) }
        }
    }
}

@Composable
private fun Connected(state: ConnectState.Connected) {
    val context = LocalContext.current
    Section(stringResource(R.string.connected)) {
        state.phone?.let { Detail(R.string.other_phone, it) }
        Detail(R.string.sent, Formatter.formatShortFileSize(context, state.sent))
        Detail(R.string.received, Formatter.formatShortFileSize(context, state.received))
    }
    Text(stringResource(R.string.connected_detail))
}

@Composable
private fun Blocked(state: ConnectState.Blocked, actions: ConnectActions) {
    Problem(stringResource(R.string.blocked)) {
        val reason = if (state.reason == ConnectError.NOT_FOUND) R.string.blocked_not_found else message(state.reason)
        Text(stringResource(reason), Modifier.fillMaxWidth())
        if (state.canRejoin) TextButton(actions.rejoin) { Text(stringResource(R.string.rejoin)) }
    }
    state.phone?.let { Detail(R.string.other_phone, it) }
    val needsNewCode =
        state.reason in setOf(ConnectError.WRONG_PASSWORD, ConnectError.LOGIN_WANTED, ConnectError.LOGIN_NOT_WANTED)
    Text(stringResource(if (needsNewCode) R.string.blocked_new_code else R.string.blocked_detail))
}

private fun message(error: ConnectError): Int = when (error) {
    ConnectError.SHARING -> R.string.error_sharing
    ConnectError.VPN_PERMISSION -> R.string.error_vpn_permission
    ConnectError.VPN_FAILED -> R.string.error_vpn_failed
    ConnectError.VPN_REVOKED -> R.string.error_vpn_revoked
    ConnectError.NO_NETWORK -> R.string.error_not_on_wifi
    ConnectError.JOIN_BY_HAND -> R.string.error_join_by_hand
    ConnectError.NOT_FOUND -> R.string.error_not_found
    ConnectError.NO_ANSWER -> R.string.error_no_answer
    ConnectError.NOT_A_PHONE -> R.string.error_not_a_phone
    ConnectError.WRONG_PASSWORD -> R.string.error_wrong_password
    ConnectError.LOGIN_WANTED -> R.string.error_login_wanted
    ConnectError.LOGIN_NOT_WANTED -> R.string.error_login_not_wanted
    ConnectError.DEVICE_LIMIT -> R.string.error_device_limit
    ConnectError.NETWORK_LOST -> R.string.error_wifi_lost
    ConnectError.ENGINE -> R.string.error_engine
}

val ConnectFormSaver = listSaver<ConnectForm, String?>(
    save = { listOf(it.host, it.port, it.user, it.pass, it.name, it.wifi?.ssid, it.wifi?.password, it.wifi?.security) },
    restore = { saved ->
        ConnectForm(
            saved[0].orEmpty(), saved[1].orEmpty(), saved[2].orEmpty(), saved[3].orEmpty(), saved[4],
            saved[5]?.let { PairingPayload.Wifi(it, saved[6].orEmpty(), saved[7].orEmpty()) },
        )
    },
)
