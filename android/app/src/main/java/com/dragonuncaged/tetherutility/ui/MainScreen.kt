package com.dragonuncaged.tetherutility.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.dragonuncaged.tetherutility.R
import com.dragonuncaged.tetherutility.pairing.PairingPayload

enum class Screen { SHARE, CONNECT, SCAN, LICENCES }

/** The big button at the bottom: its text, whether it ends something, and what it does. */
class Action(val text: Int, val ends: Boolean = false, val enabled: Boolean = true, val onClick: () -> Unit)

/** The frame around the two tabs, with the one big button at the bottom. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TabsFrame(
    screen: Screen,
    onScreen: (Screen) -> Unit,
    action: Action,
    content: @Composable () -> Unit,
) = Scaffold(
    Modifier.imePadding(),
    topBar = {
        Column {
            TopAppBar(
                title = { Text(stringResource(R.string.app_name)) },
                actions = { TextButton({ onScreen(Screen.LICENCES) }) { Text(stringResource(R.string.licences)) } },
            )
            PrimaryTabRow(screen.ordinal) {
                Tab(screen == Screen.SHARE, { onScreen(Screen.SHARE) }, text = { Text(stringResource(R.string.tab_share)) })
                Tab(screen == Screen.CONNECT, { onScreen(Screen.CONNECT) }, text = { Text(stringResource(R.string.tab_connect)) })
            }
        }
    },
    bottomBar = {
        Surface(tonalElevation = 2.dp) {
            val colors = if (action.ends) {
                ButtonDefaults.buttonColors(MaterialTheme.colorScheme.error, MaterialTheme.colorScheme.onError)
            } else {
                ButtonDefaults.buttonColors()
            }
            val button = Modifier.fillMaxWidth().navigationBarsPadding().padding(16.dp)
            Button(action.onClick, button, action.enabled, colors = colors) {
                Text(stringResource(action.text))
            }
        }
    },
) { padding ->
    Column(
        Modifier.fillMaxWidth().padding(padding).verticalScroll(rememberScrollState()).padding(16.dp),
        Arrangement.spacedBy(16.dp),
        Alignment.CenterHorizontally,
    ) { content() }
}

/** A screen of its own with a way back. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Page(title: Int, onBack: () -> Unit, content: @Composable (Modifier) -> Unit) {
    BackHandler(onBack = onBack)
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(title)) },
                actions = { TextButton(onBack) { Text(stringResource(R.string.close)) } },
            )
        },
    ) { content(Modifier.padding(it)) }
}

@Composable
fun ScanPage(onFound: (PairingPayload) -> Unit, onBack: () -> Unit) =
    Page(R.string.scan, onBack) { Scanner(onFound, it) }

@Composable
fun LicencesPage(onBack: () -> Unit) = Page(R.string.licences, onBack) { modifier ->
    val context = LocalContext.current
    val paragraphs = remember {
        context.assets.open("licences.txt").bufferedReader().use { it.readText() }.split(Regex("\n{2,}"))
    }
    LazyColumn(modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items(paragraphs) { Text(it, style = MaterialTheme.typography.bodySmall) }
    }
}
