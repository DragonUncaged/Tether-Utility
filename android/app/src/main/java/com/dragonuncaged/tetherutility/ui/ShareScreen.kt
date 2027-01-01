package com.dragonuncaged.tetherutility.ui

import android.os.Build
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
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
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.text
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.PairingPayload
import com.dragonuncaged.tetherutility.pairing.qrModules
import com.dragonuncaged.tetherutility.share.LimitsForm
import com.dragonuncaged.tetherutility.share.LoginSetting
import com.dragonuncaged.tetherutility.share.ShareError
import com.dragonuncaged.tetherutility.share.ShareLimits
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
    hotspot: Boolean?,
    login: LoginSetting,
    limits: LimitsForm,
    device: OtherDevice,
    version: String,
    unrestricted: Boolean,
    askBattery: Boolean,
    onLogin: (LoginSetting) -> Unit,
    onLimits: (LimitsForm) -> Unit,
    onDevice: (OtherDevice) -> Unit,
    onHotspotSettings: () -> Unit,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onCopy: (String) -> Unit,
    onPage: (String) -> Unit,
    onOtherPhone: () -> Unit,
    onBattery: (Boolean) -> Unit,
) {
    val screen = screenFor(state, hotspot)
    Scaffold(
        topBar = { TopAppBar(title = { Text(stringResource(R.string.app_name)) }) },
        bottomBar = { if (screen != Screen.Looking) MainAction(screen, login.isUsable && limits.limits() != null, onHotspotSettings, onStart, onStop) },
    ) { padding ->
        Column(
            Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding).imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
            Arrangement.SpaceBetween,
        ) {
            Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(16.dp)) {
                if (screen != Screen.Looking) Headline(screen)
                if (askBattery && state is ShareState.Sharing) BatteryQuestion(onBattery)
                when (screen) {
                    Screen.Looking -> {}
                    is Screen.TurnOnHotspot -> {
                        screen.error?.let { ErrorCard(it) }
                        Text(stringResource(R.string.turn_on_hotspot_detail))
                    }
                    is Screen.Ready -> {
                        screen.error?.let { ErrorCard(it) }
                        Advanced(login, onLogin, limits, onLimits, unrestricted) { onBattery(true) }
                    }
                    Screen.Starting -> LinearProgressIndicator(Modifier.fillMaxWidth())
                    is Screen.Instructions -> Instructions(screen, device, onDevice, onPage)
                    is Screen.Connected -> Usage(screen)
                }
                if (state is ShareState.Stopped && screen != Screen.Looking) OtherPhone(onOtherPhone)
                if (state is ShareState.Sharing) {
                    // While the instructions are there, they show the login.
                    ConnectionDetails(state.pairing, showLogin = screen is Screen.Connected, onCopy)
                }
            }
            if (state is ShareState.Stopped) {
                Column(Modifier.padding(top = 16.dp), Arrangement.spacedBy(4.dp)) {
                    SmallText(stringResource(R.string.carrier_note))
                    SmallText(version)
                }
            }
        }
    }
}

/** The one big button: what to do next, or how to end it. */
@Composable
private fun MainAction(
    screen: Screen,
    canStart: Boolean,
    onHotspotSettings: () -> Unit,
    onStart: () -> Unit,
    onStop: () -> Unit,
) {
    Surface(tonalElevation = 2.dp) {
        val button = Modifier.fillMaxWidth().navigationBarsPadding().padding(16.dp)
        when (screen) {
            is Screen.TurnOnHotspot -> Button(onHotspotSettings, button) { Text(stringResource(R.string.open_hotspot_settings)) }
            is Screen.Ready -> Button(onStart, button, enabled = canStart) { Text(stringResource(R.string.start)) }
            else -> {
                val red = ButtonDefaults.buttonColors(MaterialTheme.colorScheme.error, MaterialTheme.colorScheme.onError)
                Button(onStop, button, colors = red) { Text(stringResource(R.string.stop)) }
            }
        }
    }
}

/** Says where things stand. TalkBack reads it out whenever that changes. */
@Composable
private fun Headline(screen: Screen) {
    val text = when (screen) {
        Screen.Looking, Screen.Starting -> R.string.starting
        is Screen.TurnOnHotspot -> R.string.turn_on_hotspot
        is Screen.Ready -> R.string.ready_hotspot
        is Screen.Instructions -> R.string.sharing_on
        is Screen.Connected -> R.string.connected
    }
    Headline(text)
}

@Composable
fun Headline(text: Int) {
    Text(
        stringResource(text),
        Modifier.fillMaxWidth().semantics {
            heading()
            liveRegion = LiveRegionMode.Polite
        },
        style = MaterialTheme.typography.headlineMedium,
    )
}

@Composable
fun SmallText(text: String) {
    Text(text, Modifier.fillMaxWidth(), MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
}

@Composable
private fun Advanced(
    login: LoginSetting,
    onLogin: (LoginSetting) -> Unit,
    limits: LimitsForm,
    onLimits: (LimitsForm) -> Unit,
    unrestricted: Boolean,
    onBattery: () -> Unit,
) {
    var opened by rememberSaveable { mutableStateOf(false) }
    // While something in here is wrong the start button is off, and only the inside tells why.
    val open = opened || !login.isUsable || limits.limits() == null
    val notes = listOfNotNull(R.string.password_on.takeIf { login.required }, R.string.limits_on.takeIf { limits.limits() != ShareLimits() })
    Expandable(
        R.string.advanced,
        open,
        { opened = !open },
        closedNote = notes.map { stringResource(it) }.joinToString(" "),
    ) {
        Row(
            Modifier.fillMaxWidth().toggleable(login.required, role = Role.Switch) { onLogin(login.require(it)) },
            Arrangement.spacedBy(12.dp),
            Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.require_password))
                SmallText(stringResource(R.string.require_password_detail))
            }
            Switch(login.required, onCheckedChange = null)
        }
        if (login.required) {
            LoginField(R.string.username, login.user, KeyboardType.Text) { onLogin(login.copy(user = it)) }
            LoginField(R.string.password, login.pass, KeyboardType.Password) { onLogin(login.copy(pass = it)) }
            if (!login.isUsable) Text(stringResource(R.string.login_invalid), color = MaterialTheme.colorScheme.error)
        }
        OutlinedTextField(
            limits.devices,
            { onLimits(limits.copy(devices = it)) },
            Modifier.fillMaxWidth(),
            label = { Text(stringResource(R.string.limit_devices)) },
            placeholder = { Text(stringResource(R.string.no_limit)) },
            supportingText = if (limits.devicesAreWrong) ({ Text(stringResource(R.string.limit_devices_wrong)) }) else null,
            isError = limits.devicesAreWrong,
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        )
        Column(Modifier.fillMaxWidth().clickable(onClick = onBattery).padding(vertical = 8.dp)) {
            Text(stringResource(R.string.battery))
            SmallText(stringResource(if (unrestricted) R.string.battery_free else R.string.battery_saved))
        }
    }
}

/** Comes once, when sharing works and it is clear what it is about. */
@Composable
private fun BatteryQuestion(onAnswer: (Boolean) -> Unit) {
    OutlinedCard(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(start = 16.dp, top = 16.dp, end = 16.dp, bottom = 4.dp)) {
            val has15 = Build.VERSION.SDK_INT >= Build.VERSION_CODES.VANILLA_ICE_CREAM
            Text(stringResource(if (has15) R.string.battery_question_15 else R.string.battery_question))
            Row(Modifier.align(Alignment.End)) {
                TextButton({ onAnswer(false) }) { Text(stringResource(R.string.battery_no)) }
                TextButton({ onAnswer(true) }) { Text(stringResource(R.string.battery_open)) }
            }
        }
    }
}

/** The way to the app's other job. */
@Composable
private fun OtherPhone(onClick: () -> Unit) {
    OutlinedCard(onClick, Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth().padding(16.dp), Arrangement.spacedBy(16.dp), Alignment.CenterVertically) {
            Column(Modifier.weight(1f), Arrangement.spacedBy(4.dp)) {
                Text(stringResource(R.string.use_other_phone), style = MaterialTheme.typography.titleMedium)
                SmallText(stringResource(R.string.use_other_phone_detail))
            }
            Text("›", Modifier.clearAndSetSemantics {}, style = MaterialTheme.typography.titleMedium)
        }
    }
}

/** Shows what is typed, as the sharing screen does: somebody has to copy it. */
@Composable
private fun LoginField(label: Int, value: String, type: KeyboardType, onChange: (String) -> Unit) {
    OutlinedTextField(
        value,
        onChange,
        Modifier.fillMaxWidth(),
        label = { Text(stringResource(label)) },
        singleLine = true,
        keyboardOptions = KeyboardOptions(KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = type),
    )
}

@Composable
private fun ErrorCard(error: ShareError) {
    val message = when (error) {
        ShareError.NETWORK_LOST -> R.string.error_network_lost
        ShareError.LOGIN -> R.string.login_invalid
        ShareError.PROXY -> R.string.error_proxy
        ShareError.CONNECTED -> R.string.error_connected
    }
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(MaterialTheme.colorScheme.errorContainer)) {
        Text(stringResource(message), Modifier.padding(16.dp))
    }
}

/** One path from top to bottom: join, type or tap, and only if needed log in. */
@Composable
private fun Instructions(
    screen: Screen.Instructions,
    device: OtherDevice,
    onDevice: (OtherDevice) -> Unit,
    onPage: (String) -> Unit,
) {
    Section(stringResource(R.string.on_other_device)) {
        DeviceChoice(device, onDevice)
        Text(stringResource(R.string.join_hotspot))
        when (device) {
            OtherDevice.MAC_LINUX -> RunCommand(COMMAND_MAC_LINUX)
            OtherDevice.WINDOWS -> RunCommand(COMMAND_WINDOWS)
            OtherDevice.ANDROID -> OpenAppThere(R.string.use_other_phone)
            OtherDevice.IPHONE -> {
                OpenAppThere(R.string.connect)
                Column {
                    PageLink(R.string.get_iphone_app) { onPage(IPHONE_APP_PAGE) }
                    PageLink(R.string.report_problem) { onPage(PROBLEMS_PAGE) }
                }
            }
        }
        if (screen.login != null) {
            Text(stringResource(R.string.login_when_asked))
            Detail(R.string.username, screen.login.user)
            Detail(R.string.password, screen.login.pass)
        }
    }
}

@Composable
private fun RunCommand(command: String) {
    Text(stringResource(R.string.run_command, stringResource(R.string.app_name)))
    Command(command)
}

@Composable
private fun OpenAppThere(button: Int) {
    Text(stringResource(R.string.open_app_there, stringResource(R.string.app_name), stringResource(button)))
}

/** Opens a page in the browser. In line with the text above it, unlike other buttons of this kind. */
@Composable
private fun PageLink(label: Int, onClick: () -> Unit) {
    TextButton(onClick, contentPadding = PaddingValues(vertical = 8.dp)) { Text(stringResource(label)) }
}

/** Below each other: side by side, they do not fit on a small screen. */
@Composable
private fun DeviceChoice(device: OtherDevice, onChange: (OtherDevice) -> Unit) {
    val choices = listOf(
        OtherDevice.MAC_LINUX to R.string.mac_linux,
        OtherDevice.WINDOWS to R.string.windows,
        OtherDevice.ANDROID to R.string.android_phone,
        OtherDevice.IPHONE to R.string.iphone,
    )
    Column(Modifier.selectableGroup()) {
        for ((value, label) in choices) {
            Row(
                Modifier.fillMaxWidth().selectable(device == value, role = Role.RadioButton) { onChange(value) }.padding(vertical = 8.dp),
                Arrangement.spacedBy(12.dp),
                Alignment.CenterVertically,
            ) {
                RadioButton(device == value, onClick = null)
                Text(stringResource(label))
            }
        }
    }
}

/** Whether things that sit side by side have to go below each other. */
@Composable
private fun largeText() = LocalDensity.current.fontScale > 1.3f

/** Breaks lines at spaces only. A plain text also breaks after hyphens, which reads like a space. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Command(command: String) {
    // Small enough for "-ExecutionPolicy" to stay in one piece on a small screen.
    val style = with(MaterialTheme.typography) { if (largeText()) bodySmall else bodyMedium }.copy(letterSpacing = 0.sp)
    Surface(Modifier.fillMaxWidth(), RoundedCornerShape(8.dp), MaterialTheme.colorScheme.surface) {
        FlowRow(
            Modifier.padding(if (largeText()) 8.dp else 12.dp).clearAndSetSemantics { text = AnnotatedString(command) },
            Arrangement.spacedBy(8.dp),
        ) {
            for (word in command.split(' ')) {
                Text(word, fontFamily = FontFamily.Monospace, style = style)
            }
        }
    }
}

@Composable
private fun Usage(screen: Screen.Connected) {
    val limit = screen.limits.devices
    val devices = if (limit == null) "${screen.devices}" else stringResource(R.string.used_of_limit, screen.devices, limit)
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp)) { Detail(R.string.devices, devices) }
    }
}

@Composable
private fun ConnectionDetails(pairing: PairingPayload, showLogin: Boolean, onCopy: (String) -> Unit) {
    var open by rememberSaveable { mutableStateOf(false) }
    Expandable(R.string.connection_details, open, { open = !open }) {
        val text = remember(pairing) { pairing.encode() }
        val auth = pairing.socks.auth
        Detail(R.string.address, pairing.socks.host)
        Detail(R.string.port, pairing.socks.port.toString())
        if (auth != null && showLogin) {
            Detail(R.string.username, auth.user)
            Detail(R.string.password, auth.pass)
        }
        OutlinedButton({ onCopy(text) }, Modifier.fillMaxWidth()) { Text(stringResource(R.string.copy_pairing)) }
        QrCode(text, Modifier.align(Alignment.CenterHorizontally))
        SmallText(stringResource(if (auth != null) R.string.qr_note else R.string.qr_note_no_password))
    }
}

@Composable
fun Section(title: String, content: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), Arrangement.spacedBy(12.dp)) {
            Text(title, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleMedium)
            content()
        }
    }
}

/** A card that opens and closes when its title is tapped. */
@Composable
fun Expandable(
    title: Int,
    open: Boolean,
    onToggle: () -> Unit,
    closedNote: String = "",
    content: @Composable ColumnScope.() -> Unit,
) {
    Card(Modifier.fillMaxWidth()) {
        val label = stringResource(if (open) R.string.collapse else R.string.expand)
        Row(
            Modifier.fillMaxWidth().clickable(onClickLabel = label, onClick = onToggle).padding(16.dp),
            Arrangement.spacedBy(16.dp),
        ) {
            Column(Modifier.weight(1f)) {
                Text(stringResource(title), style = MaterialTheme.typography.titleMedium)
                if (!open && closedNote.isNotEmpty()) SmallText(closedNote)
            }
            Text(if (open) "−" else "+", Modifier.clearAndSetSemantics {}, style = MaterialTheme.typography.titleMedium)
        }
        if (open) {
            Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 16.dp), Arrangement.spacedBy(8.dp), content = content)
        }
    }
}

/** A name and its value: side by side, or with large text below each other. */
@Composable
fun Detail(label: Int, value: String) {
    val name = @Composable { modifier: Modifier ->
        Text(stringResource(label), modifier, MaterialTheme.colorScheme.onSurfaceVariant)
    }
    val content = @Composable { modifier: Modifier ->
        // An address has to fit on one line of a small screen, also with the largest text.
        val style = if (largeText()) MaterialTheme.typography.bodyMedium else LocalTextStyle.current
        SelectionContainer(modifier) { Text(value, fontFamily = FontFamily.Monospace, style = style) }
    }
    if (largeText()) {
        Column(Modifier.fillMaxWidth()) {
            name(Modifier)
            content(Modifier)
        }
    } else {
        Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(16.dp)) {
            name(Modifier.weight(2f))
            content(Modifier.weight(3f))
        }
    }
}

/** Black on white in the dark theme too, because many scanners need that. */
@Composable
private fun QrCode(text: String, modifier: Modifier = Modifier) {
    val modules = remember(text) { qrModules(text) }
    val description = stringResource(R.string.qr_description)
    Canvas(
        modifier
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
