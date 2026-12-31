package com.dragonuncaged.tetherutility.ui

import android.os.Build
import android.text.format.Formatter
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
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
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.qrModules
import com.dragonuncaged.tetherutility.share.Method
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareState

@Composable
fun AppTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    val colors = when {
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> {
            val context = LocalContext.current
            if (dark) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        }
        dark -> darkColorScheme()
        else -> lightColorScheme()
    }
    MaterialTheme(colors, content = content)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ShareScreen(
    state: ShareState,
    onStart: (Method) -> Unit,
    onStop: () -> Unit,
    onCopy: (String) -> Unit,
    onSettings: (ShareError) -> Unit,
) {
    var method by rememberSaveable { mutableStateOf(Method.HOTSPOT) }
    Scaffold(
        topBar = { TopAppBar(title = { Text(stringResource(R.string.app_name)) }) },
        bottomBar = {
            Surface(tonalElevation = 2.dp) {
                val button = Modifier.fillMaxWidth().navigationBarsPadding().padding(16.dp)
                if (state is ShareState.Stopped) {
                    Button(onClick = { onStart(method) }, button) { Text(stringResource(R.string.start)) }
                } else {
                    val red = ButtonDefaults.buttonColors(MaterialTheme.colorScheme.error, MaterialTheme.colorScheme.onError)
                    Button(onStop, button, colors = red) { Text(stringResource(R.string.stop)) }
                }
            }
        },
    ) { padding ->
        Column(
            Modifier.fillMaxWidth().padding(padding).verticalScroll(rememberScrollState()).padding(16.dp),
            Arrangement.spacedBy(16.dp),
            Alignment.CenterHorizontally,
        ) {
            when (state) {
                is ShareState.Stopped -> Stopped(state, method, { method = it }, onSettings)
                is ShareState.Starting -> Starting(state)
                is ShareState.Sharing -> Sharing(state, onCopy)
            }
        }
    }
}

@Composable
private fun Stopped(
    state: ShareState.Stopped,
    method: Method,
    onMethod: (Method) -> Unit,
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
    Text(
        stringResource(R.string.carrier_note),
        Modifier.fillMaxWidth(),
        MaterialTheme.colorScheme.onSurfaceVariant,
        style = MaterialTheme.typography.bodySmall,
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
            Text(
                stringResource(detail),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                style = MaterialTheme.typography.bodySmall,
            )
        }
    }
}

@Composable
private fun ErrorCard(error: ShareError, onSettings: (ShareError) -> Unit) {
    val message = when (error) {
        ShareError.PERMISSION -> R.string.error_permission
        ShareError.LOCATION_OFF -> R.string.error_location_off
        ShareError.HOTSPOT_FAILED -> R.string.error_hotspot_failed
        ShareError.HOTSPOT_NOT_ALLOWED -> R.string.error_hotspot_not_allowed
        ShareError.HOTSPOT_STOPPED -> R.string.error_hotspot_stopped
        ShareError.NO_NETWORK -> R.string.error_no_network
        ShareError.NETWORK_LOST -> R.string.error_network_lost
        ShareError.PROXY -> R.string.error_proxy
    }
    val settings = when (error) {
        ShareError.PERMISSION -> R.string.open_app_settings
        ShareError.LOCATION_OFF -> R.string.open_location_settings
        ShareError.PROXY -> null
        else -> R.string.open_wifi_settings
    }
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(MaterialTheme.colorScheme.errorContainer)) {
        Column(Modifier.padding(start = 16.dp, top = 16.dp, end = 16.dp, bottom = 8.dp)) {
            Text(stringResource(message))
            if (settings != null) {
                TextButton({ onSettings(error) }, Modifier.align(Alignment.End)) { Text(stringResource(settings)) }
            }
        }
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
        Detail(R.string.devices, state.stats.devices.toString())
        Detail(R.string.data_used, size(state.stats.bytesUp + state.stats.bytesDown))
        Text(
            stringResource(R.string.data_detail, size(state.stats.bytesUp), size(state.stats.bytesDown)),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            style = MaterialTheme.typography.bodySmall,
        )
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
        Detail(R.string.address, pairing.socks.host)
        Detail(R.string.port, pairing.socks.port.toString())
        pairing.socks.auth?.let {
            Detail(R.string.username, it.user)
            Detail(R.string.password, it.pass)
        }
        OutlinedButton({ onCopy(text) }, Modifier.fillMaxWidth()) { Text(stringResource(R.string.copy_pairing)) }
    }
    QrCode(text)
    Text(
        stringResource(R.string.qr_note),
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        style = MaterialTheme.typography.bodySmall,
    )
}

@Composable
private fun Section(title: String, content: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), Arrangement.spacedBy(8.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            content()
        }
    }
}

@Composable
private fun Detail(label: Int, value: String) {
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(16.dp)) {
        Text(stringResource(label), Modifier.weight(2f), MaterialTheme.colorScheme.onSurfaceVariant)
        SelectionContainer(Modifier.weight(3f)) { Text(value, fontFamily = FontFamily.Monospace) }
    }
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
