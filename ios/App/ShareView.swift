import PairingImage
import SwiftUI
import TetherKit
import UniformTypeIdentifiers

struct ShareView: View {
    @Environment(Tunnel.self) private var tunnel
    @State private var hotspot = SavedHotspot.load()
    @State private var login = LoginSetting { try Keychain.read("login") }
    @State private var showsAdvanced = false
    @State private var copied = false

    var body: some View {
        NavigationStack {
            Form {
                if tunnel.isBusy(with: .share) { sharing } else { start }
            }
            .scrollDismissesKeyboard(.immediately)
            .navigationTitle("Share")
            .onAppear { if login.required { showsAdvanced = true } }
        }
    }

    // MARK: Before

    @ViewBuilder private var start: some View {
        Section {
            Label("Experimental", systemImage: "flask")
            Text("Apple does not support what this needs, and it may not work on your iPhone or stop working with an iOS update. An Android phone shares more reliably.")
        }
        Section {
            Text("Turn on Personal Hotspot in the Settings app and choose Allow Others to Join. Apps cannot do this for you.")
            LabeledContent("Hotspot name") { TextField("Hotspot name", text: $hotspot.ssid, prompt: Text(verbatim: "")).plainInput() }
            LabeledContent("Wi-Fi password") { TextField("Wi-Fi password", text: $hotspot.password, prompt: Text(verbatim: "")).plainInput() }
        } header: {
            Text("1. Personal Hotspot")
        } footer: {
            Text("The hotspot has your iPhone's name, which is in Settings under General, About. With both filled in, the QR code holds them too and the other device can join by itself. They are kept in this iPhone's keychain.")
        }
        Section { DisclosureGroup("Advanced", isExpanded: $showsAdvanced) { advanced } }
        Section {
            Button("Start sharing") {
                hotspot.save()
                let request = TunnelRequest.share(login: login.credentials)
                Task { await tunnel.start(request) }
            }
            .disabled(tunnel.state != .off || !login.isUsable)
            if tunnel.isBusy(with: .connect) { Text("Disconnect first. An iPhone can either share or connect.") }
            if let failure = tunnel.failure {
                Label(failure, systemImage: "exclamationmark.triangle").foregroundStyle(.red)
            }
        } header: {
            Text("2. Share")
        } footer: {
            Text("iOS shows this as a VPN, because only a VPN may keep running in the background. This iPhone's own traffic does not go through it. Your phone plan's terms still apply to the data you share.")
        }
    }

    @ViewBuilder private var advanced: some View {
        Toggle(isOn: Binding { login.required } set: { on in change { $0.require(on) } }) {
            Text("Require a password")
            Text("The computer then has to log in. You can change the username and password.")
        }
        if login.required {
            // Shown as typed, as on the sharing screen: somebody has to copy it.
            LabeledContent("Username") {
                TextField("Username", text: Binding { login.user } set: { text in change { $0.user = text } }, prompt: Text(verbatim: ""))
                    .plainInput()
            }
            LabeledContent("Password") {
                TextField("Password", text: Binding { login.pass } set: { text in change { $0.pass = text } }, prompt: Text(verbatim: ""))
                    .plainInput()
            }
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

    @ViewBuilder private var sharing: some View {
        if tunnel.state == .on, case let .sharing(status) = tunnel.status {
            Section { state(status) }
            Section {
                code(pairing(status))
            } footer: {
                if status.login != nil || hotspot.wifi != nil {
                    Text("The code holds all of the details below, passwords included. Show it only to people you share with.")
                } else {
                    Text("The code holds the address and port.")
                }
            }
            Section {
                if let wifi = pairing(status).wifi {
                    LabeledContent("Wi-Fi name", value: wifi.ssid)
                    LabeledContent("Wi-Fi password", value: wifi.password)
                }
                LabeledContent("Address", value: status.host)
                LabeledContent("Port", value: String(status.port))
                if let login = status.login {
                    LabeledContent("Username", value: login.user)
                    LabeledContent("Password", value: login.pass)
                }
                Button(copied ? "Pairing text copied" : "Copy pairing text") { copy(pairing(status)) }
            } footer: {
                Text("Run the desktop command on the computer. It finds this iPhone by itself. If it asks, compare the address.")
            }
            .textSelection(.enabled)
            Section {
                LabeledContent("Devices", value: String(status.stats.devices))
                LabeledContent("Data used", value: dataUsed(up: status.stats.bytesUp, down: status.stats.bytesDown))
            }
        } else {
            Section {
                HStack(spacing: 12) {
                    ProgressView()
                    Text(tunnel.state == .stopping ? "Stopping…" : "Starting…")
                }
            }
        }
        Section {
            Button("Stop sharing", role: .destructive) { tunnel.stop() }.disabled(tunnel.state == .stopping)
        }
    }

    @ViewBuilder private func state(_ status: ShareStatus) -> some View {
        switch status.phase {
        case .sharing:
            Label("Sharing is on", systemImage: "checkmark.circle.fill").foregroundStyle(.green)
        case .waitingForHotspot:
            Label("Waiting for the first device", systemImage: "hourglass")
            Text("Join this iPhone's hotspot on the other device. iOS only starts it then. If nothing happens, open Personal Hotspot in the Settings app and stay on that screen.")
        case .portTaken:
            Label("Another app uses port \(String(status.port)). Close it to go on.", systemImage: "exclamationmark.triangle")
                .foregroundStyle(.red)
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

    private func pairing(_ status: ShareStatus) -> Pairing {
        Pairing(name: "iPhone", wifi: hotspot.wifi, host: status.host, port: status.port, login: status.login)
    }

    private func copy(_ pairing: Pairing) {
        guard let text = try? pairing.encoded() else { return }
        // It can hold passwords: not to other devices, and not for long.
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

private extension View {
    func plainInput() -> some View {
        multilineTextAlignment(.trailing).textInputAutocapitalization(.never).autocorrectionDisabled()
    }
}

/// The hotspot's name and password as the owner typed them. No app can read them.
struct SavedHotspot: Codable {
    var ssid = ""
    var password = ""

    var wifi: Pairing.Wifi? { ssid.isEmpty || password.isEmpty ? nil : .init(ssid: ssid, password: password) }

    static func load() -> SavedHotspot {
        (try? Keychain.read("hotspot")).flatMap { try? JSONDecoder().decode(SavedHotspot.self, from: $0) } ?? SavedHotspot()
    }

    func save() { _ = Keychain.save(self, as: "hotspot") }
}
