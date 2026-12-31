import PairingImage
import SwiftUI
import TetherKit
import UniformTypeIdentifiers

/// Shares this iPhone's connection. The texts are the Android app's where the
/// situation is the same.
struct ShareView: View {
    @Environment(Tunnel.self) private var tunnel
    @State private var login = LoginSetting { try Keychain.read("login") }
    @State private var showsAdvanced = false
    @State private var showsDetails = false
    @State private var windows = false
    @State private var copied = false

    private var screen: ShareScreen { ShareScreen(phase: tunnel.phase, mode: tunnel.mode, status: tunnel.status) }

    var body: some View {
        Page(headline: headline) { content } action: { action }
    }

    private var headline: String {
        switch screen {
        case .start: String(localized: "Turn on Personal Hotspot")
        case .starting: String(localized: "Starting…")
        case .stopping: String(localized: "Stopping…")
        case .instructions: String(localized: "Sharing is on")
        case .connected: String(localized: "Connected")
        case .portTaken: String(localized: "Sharing does not work yet")
        case .connecting: String(localized: "This iPhone uses another phone")
        }
    }

    @ViewBuilder private var content: some View {
        switch screen {
        case .start: start
        case .starting, .stopping: Waiting()
        case let .instructions(login, waiting):
            instructions(login, waiting)
            connectionDetails(showsLogin: false)
        case let .connected(devices, bytes):
            Section {
                LabeledContent("Devices", value: String(devices))
                LabeledContent("Data used", value: dataUsed(bytes))
            }
            connectionDetails(showsLogin: true)
        case let .portTaken(port):
            Problem(text: String(localized: "Another app uses port \(String(port)). Close it, and this goes on by itself."))
        case .connecting:
            Section { Text("An iPhone can either share or connect. Disconnect first, on the Connect tab.") }
        }
    }

    @ViewBuilder private var action: some View {
        switch screen {
        case .start:
            BigButton(title: "Start sharing") {
                let request = TunnelRequest.share(login: login.credentials)
                Task { await tunnel.start(request) }
            }
            .disabled(!login.isUsable)
        case .stopping, .connecting: EmptyView()
        default: BigButton(title: "Stop sharing", ends: true) { tunnel.stop() }
        }
    }

    // MARK: Before

    @ViewBuilder private var start: some View {
        if let failure = tunnel.failure { Problem(text: failure) }
        Section {
            Text("In the Settings app, open Personal Hotspot and turn on Allow Others to Join. Then come back here and start sharing.")
        } footer: {
            Text("Sharing from an iPhone is an experiment. Apple does not support it, and it may not work on yours. An Android phone shares more reliably.")
        }
        Section {
            // With an unusable login the start button is off, and only the inside tells why.
            DisclosureGroup(isExpanded: Binding { showsAdvanced || !login.isUsable } set: { showsAdvanced = $0 }) {
                advanced
            } label: {
                Text("Advanced")
                if login.required, login.isUsable, !showsAdvanced { Text("A password is required.") }
            }
        } footer: {
            Text("iOS shows sharing as a VPN, but this iPhone's own traffic does not go through it. Your carrier's terms still apply to the data you share.")
        }
    }

    @ViewBuilder private var advanced: some View {
        Toggle(isOn: Binding { login.required } set: { on in change { $0.require(on) } }) {
            Text("Require a password")
            Text("The computer then has to log in. You can change the username and password.")
        }
        if login.required {
            Field(title: "Username", text: Binding { login.user } set: { text in change { $0.user = text } })
            Field(title: "Password", text: Binding { login.pass } set: { text in change { $0.pass = text } })
            if !login.isUsable {
                Text("Enter a username and a password of at most 63 characters each. Some letters and emoji count as more than one.")
                    .foregroundStyle(.red)
            }
        }
    }

    /// Shows and uses only what could be saved, so that it is the same next time.
    private func change(_ edit: (inout LoginSetting) -> Void) {
        var new = login
        edit(&new)
        if Keychain.save(new, as: "login") { login = new }
    }

    // MARK: Sharing

    /// One path from top to bottom: join, type, and only if needed log in.
    private func instructions(_ login: Credentials?, _ waiting: Bool) -> some View {
        Section {
            Text("Join this iPhone's hotspot.")
            Text("Then open a terminal in the “desktop” folder of Tether Utility and run:")
            Picker("Computer", selection: $windows) {
                Text("Mac or Linux").tag(false)
                Text("Windows").tag(true)
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            Text(verbatim: windows ? DesktopCommand.windows : DesktopCommand.macLinux)
                .font(.callout.monospaced())
                .textSelection(.enabled)
            if let login {
                Text("When it asks for a login, type:")
                details(of: login)
            }
        } header: {
            Text("Now on your computer")
        } footer: {
            if waiting {
                Text("If the computer does not see the hotspot, open Personal Hotspot in the Settings app and stay on that screen.")
            }
        }
    }

    @ViewBuilder private func details(of login: Credentials) -> some View {
        LabeledContent("Username", value: login.user).textSelection(.enabled)
        LabeledContent("Password", value: login.pass).textSelection(.enabled)
    }

    /// While the instructions are there, they show the login.
    @ViewBuilder private func connectionDetails(showsLogin: Bool) -> some View {
        if case let .sharing(status) = tunnel.status {
            let pairing = Pairing(name: "iPhone", host: status.host, port: status.port, login: status.login)
            Section {
                DisclosureGroup("Connection details", isExpanded: $showsDetails) {
                    LabeledContent("Address", value: status.host).textSelection(.enabled)
                    LabeledContent("Port", value: String(status.port)).textSelection(.enabled)
                    if showsLogin, let login = status.login { details(of: login) }
                    Button(copied ? "Pairing text copied" : "Copy pairing text") { copy(pairing) }
                    code(pairing)
                    Text(status.login == nil
                        ? "The code holds the address and port."
                        : "The code holds the username and password too. Show it only to people you share with.")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
            }
        }
    }

    @ViewBuilder private func code(_ pairing: Pairing) -> some View {
        if let image = pairing.qrCode() {
            Image(decorative: image, scale: 1)
                .interpolation(.none)
                .resizable()
                .scaledToFit()
                .padding(20)
                .background(.white) // also in dark mode, or cameras cannot read it
                .frame(maxWidth: 320)
                .frame(maxWidth: .infinity)
                .accessibilityElement()
                .accessibilityLabel("QR code with the connection details")
        }
    }

    private func copy(_ pairing: Pairing) {
        guard let text = try? pairing.encoded() else { return }
        // It can hold a password: not to other devices, and not for long.
        UIPasteboard.general.setItems(
            [[UTType.utf8PlainText.identifier: text]],
            options: [.localOnly: true, .expirationDate: Date(timeIntervalSinceNow: 600)]
        )
        copied = true
        Task {
            try? await Task.sleep(for: .seconds(2))
            copied = false
        }
    }
}
