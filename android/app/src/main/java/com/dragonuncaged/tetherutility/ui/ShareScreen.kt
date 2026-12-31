package com.dragonuncaged.tetherutility.ui

import android.text.format.Formatter
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.qrModules
import com.dragonuncaged.tetherutility.share.LimitsForm
import com.dragonuncaged.tetherutility.share.Method
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareState

/** What the "Share" tab shows, without the button at the bottom. */
@Composable
fun ShareContent(
    state: ShareState,
    method: Method,
    onMethod: (Method) -> Unit,
    limits: LimitsForm,
    onLimits: (LimitsForm) -> Unit,
    onCopy: (String) -> Unit,
    onSettings: (ShareError) -> Unit,
) = when (state) {
    is ShareState.Stopped -> Stopped(state, method, onMethod, limits, onLimits, onSettings)
    is ShareState.Starting -> Starting(state)
    is ShareState.Sharing -> Sharing(state, onCopy)
}

@Composable
private fun Stopped(
    state: ShareState.Stopped,
    method: Method,
    onMethod: (Method) -> Unit,
    limits: LimitsForm,
    onLimits: (LimitsForm) -> Unit,
    onSettings: (ShareError) -> Unit,
) {
    state.error?.let { ErrorCard(it, onSettings) }
    Text(stringResource(R.string.intro))
    Section(stringResource(R.string.method_title)) {
        Column(Modifier.selectableGroup(), Arrangement.spacedBy(8.dp)) {
            Choice(method == Method.HOTSPOT, R.string.method_hotspot, R.string.method_hotspot_detail) {
                onMethod(Method.HOTSPOT)
            }
            Choice(method == Method.EXISTING, R.string.method_existing, R.string.method_existing_detail) {
                onMethod(Method.EXISTING)
            }
        }
    }
    Section(stringResource(R.string.limits_title)) {
        Limit(R.string.limit_devices, R.string.limit_devices_wrong, limits.devices, limits.devicesAreWrong) {
            onLimits(limits.copy(devices = it))
        }
        Limit(R.string.limit_data, R.string.limit_data_wrong, limits.gigabytes, limits.gigabytesAreWrong) {
            onLimits(limits.copy(gigabytes = it))
        }
    }
    Note(stringResource(R.string.carrier_note))
}

@Composable
private fun Limit(label: Int, problem: Int, value: String, isWrong: Boolean, onChange: (String) -> Unit) {
    OutlinedTextField(
        value,
        onChange,
        Modifier.fillMaxWidth(),
        label = { Text(stringResource(label)) },
        placeholder = { Text(stringResource(R.string.no_limit)) },
        supportingText = if (isWrong) ({ Text(stringResource(problem)) }) else null,
        isError = isWrong,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
        singleLine = true,
    )
}

@Composable
private fun Choice(selected: Boolean, title: Int, detail: Int, onSelect: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().selectable(selected, role = Role.RadioButton, onClick = onSelect).padding(vertical = 4.dp),
        Arrangement.spacedBy(12.dp),
        Alignment.CenterVertically,
    ) {
        RadioButton(selected, onClick = null)
        Column {
            Text(stringResource(title))
            Note(stringResource(detail))
        }
    }
}

@Composable
private fun ErrorCard(error: ShareError, onSettings: (ShareError) -> Unit) {
    val message = when (error) {
        ShareError.CONNECTED -> R.string.error_connected
        ShareError.PERMISSION -> R.string.error_permission
        ShareError.LOCATION_OFF -> R.string.error_location_off
        ShareError.HOTSPOT_FAILED -> R.string.error_hotspot_failed
        ShareError.HOTSPOT_NOT_ALLOWED -> R.string.error_hotspot_not_allowed
        ShareError.HOTSPOT_STOPPED -> R.string.error_hotspot_stopped
        ShareError.NO_NETWORK -> R.string.error_no_network
        ShareError.NETWORK_LOST -> R.string.error_network_lost
        ShareError.PROXY -> R.string.error_proxy
        ShareError.DATA_LIMIT -> R.string.error_data_limit
    }
    val settings = when (error) {
        ShareError.PERMISSION -> R.string.open_app_settings
        ShareError.LOCATION_OFF -> R.string.open_location_settings
        ShareError.CONNECTED, ShareError.PROXY, ShareError.DATA_LIMIT -> null
        else -> R.string.open_wifi_settings
    }
    Problem(stringResource(message)) {
        if (settings != null) TextButton({ onSettings(error) }) { Text(stringResource(settings)) }
    }
}

@Composable
private fun Starting(state: ShareState.Starting) {
    LinearProgressIndicator(Modifier.fillMaxWidth())
    Text(stringResource(if (state.method == Method.HOTSPOT) R.string.starting_hotspot else R.string.starting))
}

@Composable
private fun Sharing(state: ShareState.Sharing, onCopy: (String) -> Unit) {
    val pairing = state.pairing
    val context = LocalContext.current
    fun size(bytes: Long) = Formatter.formatShortFileSize(context, bytes)

    Section(stringResource(R.string.sharing_on)) {
        @Composable
        fun of(value: String, limit: String?) =
            if (limit == null) value else stringResource(R.string.used_of_limit, value, limit)
        Detail(R.string.devices, of(state.stats.devices.toString(), state.limits.devices?.toString()))
        Detail(R.string.data_used, of(size(state.stats.bytesUp + state.stats.bytesDown), state.limits.bytes?.let(::size)))
        Note(stringResource(R.string.data_detail, size(state.stats.bytesUp), size(state.stats.bytesDown)))
    }
    val wifi = pairing.wifi
    if (wifi != null) {
        Section(stringResource(R.string.step_wifi)) {
            Detail(R.string.wifi_name, wifi.ssid)
            Detail(R.string.wifi_password, wifi.password.ifEmpty { stringResource(R.string.wifi_open) })
        }
    } else {
        Section(stringResource(R.string.step_wifi_existing)) {
            Text(stringResource(R.string.step_wifi_existing_detail))
        }
    }
    val text = remember(pairing) { pairing.encode() }
    Section(stringResource(R.string.step_connect)) {
        Note(stringResource(R.string.step_connect_detail))
        Detail(R.string.address, pairing.socks.host)
        Detail(R.string.port, pairing.socks.port.toString())
        pairing.socks.auth?.let {
            Detail(R.string.username, it.user)
            Detail(R.string.password, it.pass)
        }
        OutlinedButton({ onCopy(text) }, Modifier.fillMaxWidth()) { Text(stringResource(R.string.copy_pairing)) }
    }
    QrCode(text)
    Note(stringResource(R.string.qr_note))
}

/** Black on white in the dark theme too, because many scanners need that. */
@Composable
private fun QrCode(text: String) {
    val modules = remember(text) { qrModules(text) }
    val description = stringResource(R.string.qr_description)
    Canvas(
        Modifier
            .widthIn(max = 320.dp)
            .fillMaxWidth()
            .aspectRatio(1f)
            .background(Color.White, RoundedCornerShape(12.dp))
            .padding(20.dp)
            .semantics { contentDescription = description },
    ) {
        val module = size.width / modules.width
        for (y in 0 until modules.height) {
            for (x in 0 until modules.width) {
                // A little overlap, or thin white lines show between the modules.
                if (modules[x, y]) drawRect(Color.Black, Offset(x * module, y * module), Size(module + 0.5f, module + 0.5f))
            }
        }
    }
}
