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
    @State private var device = OtherDevice.macLinux
    @AppStorage("devices") private var devices = ""
    @State private var copied = false

    private enum OtherDevice { case macLinux, windows, android }

    private var limit: DeviceLimit { DeviceLimit(devices) }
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
        case .portsTaken: String(localized: "Sharing does not work yet")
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
        case let .connected(devices, limit):
            Section {
                LabeledContent("Devices", value: limit.map { String(localized: "\(devices) of \($0)") } ?? String(devices))
            }
            connectionDetails(showsLogin: true)
        case .portsTaken:
            Problem(text: String(localized: "The app could not open a port to share through. It keeps trying by itself."))
        case .connecting:
            Section { Text("This iPhone is using another phone's internet. Disconnect first, then share.") }
        }
    }

    @ViewBuilder private var action: some View {
        switch screen {
        case .start:
            BigButton(title: "Start sharing") {
                let request = TunnelRequest.share(login: login.credentials, limit: limit.devices)
                Task { await tunnel.start(request) }
            }
            .disabled(!login.isUsable || limit.isWrong)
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
            // While something in here is wrong the start button is off, and only the inside tells why.
            DisclosureGroup(isExpanded: Binding { showsAdvanced || !login.isUsable || limit.isWrong } set: { showsAdvanced = $0 }) {
                advanced
            } label: {
                Text("Advanced")
                if !showsAdvanced {
                    if login.required, login.isUsable { Text("A password is required.") }
                    if limit.devices != nil { Text("There is a limit.") }
                }
            }
        } footer: {
            VStack(alignment: .leading, spacing: 4) {
                Text("iOS shows sharing as a VPN, but this iPhone's own traffic does not go through it. Your carrier's terms still apply to the data you share.")
                Text(verbatim: Self.version)
            }
        }
    }

    private static let version: String = {
        let name = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "?"
        let code = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "?"
        return String(localized: "Version \(name) (\(code))")
    }()

    @ViewBuilder private var advanced: some View {
        Toggle(isOn: Binding { login.required } set: { on in change { $0.require(on) } }) {
            Text("Require a password")
            Text("The other device then has to log in. You can change the username and password.")
        }
        if login.required {
            Field(title: "Username", text: Binding { login.user } set: { text in change { $0.user = text } })
            Field(title: "Password", text: Binding { login.pass } set: { text in change { $0.pass = text } })
            if !login.isUsable {
                Text("Enter a username and a password of at most 63 characters each. Some letters and emoji count as more than one.")
                    .foregroundStyle(.red)
            }
        }
        Field(title: "Devices at the same time", text: $devices, keyboard: .numberPad, prompt: "No limit")
        if limit.isWrong { Text("Enter a number from 1 to 64, or leave it empty.").foregroundStyle(.red) }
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
            Picker("Other device", selection: $device) {
                Text("Mac or Linux").tag(OtherDevice.macLinux)
                Text("Windows").tag(OtherDevice.windows)
                Text("Android phone").tag(OtherDevice.android)
            }
            .pickerStyle(.inline)
            .labelsHidden()
            Text("Join this iPhone's hotspot.")
            if device == .android {
                Text("Then open Tether Utility there and tap “Use another phone's internet”.")
            } else {
                Text("Then open a terminal in the Tether Utility folder on your computer and run:")
                Text(verbatim: device == .windows ? DesktopCommand.windows : DesktopCommand.macLinux)
                    .font(.callout.monospaced())
                    .textSelection(.enabled)
            }
            if let login {
                Text("When it asks for a login, type:")
                details(of: login)
            }
        } header: {
            Text("Now on the other device")
        } footer: {
            if waiting {
                Text("If the other device does not see the hotspot, open Personal Hotspot in the Settings app and stay on that screen.")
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
            let pairing = Pairing(name: "iPhone", host: status.host, port: status.port, login: status.login, devices: status.limit)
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
