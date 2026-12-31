import SwiftUI
import TetherKit

/// What has been scanned, pasted or typed. Kept in memory only.
private struct Entry {
    var ssid = ""
    var wifiPassword = ""
    var security = "WPA"
    var host = ""
    var port = "1080"
    /// Most phones that share want no login. Those that do say so in their code.
    var hasLogin = false
    var user = ""
    var pass = ""

    var wifi: Pairing.Wifi? {
        ssid.isEmpty ? nil : .init(ssid: ssid, password: wifiPassword, security: wifiPassword.isEmpty ? "nopass" : security)
    }

    var details: ConnectDetails? {
        let host = host.trimmingCharacters(in: .whitespaces)
        guard IPAddress(host)?.isIPv4 == true, let port = Int(port), (1...65535).contains(port),
              !hasLogin || !(user.isEmpty || pass.isEmpty) else { return nil }
        return ConnectDetails(host: host, port: port, login: hasLogin ? Credentials(user: user, pass: pass) : nil)
    }

    /// Fills in what `text` contains. True when that is everything.
    mutating func fill(from text: String) throws -> Bool {
        switch try PairingText(text) {
        case let .pairing(pairing):
            (host, port) = (pairing.host, String(pairing.port))
            hasLogin = pairing.login != nil
            (user, pass) = (pairing.login?.user ?? "", pairing.login?.pass ?? "")
            fill(pairing.wifi ?? .init(ssid: ""))
            return true
        case let .address(host, port): (self.host, self.port, hasLogin) = (host, String(port), false)
        case let .wifi(wifi): fill(wifi)
        }
        return false
    }

    private mutating func fill(_ wifi: Pairing.Wifi) {
        (ssid, wifiPassword, security) = (wifi.ssid, wifi.password, wifi.security)
    }
}

struct ConnectView: View {
    @Environment(Tunnel.self) private var tunnel
    @State private var form = Entry()
    @State private var joining: Task<Void, Never>?
    @State private var problem: String?
    @State private var scanning = false

    var body: some View {
        NavigationStack {
            Form {
                if tunnel.isBusy(with: .connect) || joining != nil { progress } else { entry }
            }
            .scrollDismissesKeyboard(.immediately)
            .navigationTitle("Connect")
            .onChange(of: tunnel.reason) { if tunnel.reason == .loginWanted { form.hasLogin = true } }
            .sheet(isPresented: $scanning) {
                ScannerView { text in
                    scanning = false
                    use(text)
                }
            }
        }
    }

    // MARK: Before

    @ViewBuilder private var entry: some View {
        Section {
            Button { scanning = true } label: { Label("Scan QR code", systemImage: "qrcode.viewfinder") }
            PasteButton(payloadType: String.self) { texts in
                Task { @MainActor in if let text = texts.first { use(text) } }
            }
        } header: {
            Text("From the phone that shares")
        } footer: {
            Text("Start sharing in Tether Utility on the other phone. All of this iPhone's internet traffic then goes through that phone.")
        }
        if let message = problem ?? tunnel.failure {
            Section { Label(message, systemImage: "exclamationmark.triangle").foregroundStyle(.red) }
        }
        if tunnel.isBusy(with: .share) {
            Section { Text("Stop sharing first. An iPhone can either share or connect.") }
        }
        Section {
            field("Wi-Fi name", $form.ssid)
            field("Wi-Fi password", $form.wifiPassword)
        } header: {
            Text("Or type it in")
        } footer: {
            Text("Leave both empty if this iPhone is on the phone's Wi-Fi already.")
        }
        Section {
            field("Address", $form.host, keyboard: .numbersAndPunctuation)
            field("Port", $form.port, keyboard: .numberPad)
            Toggle("The phone requires a password", isOn: $form.hasLogin)
            if form.hasLogin {
                field("Username", $form.user)
                field("Password", $form.pass)
            }
        }
        Section {
            Button("Connect", action: connect).disabled(form.details == nil || tunnel.state != .off)
        }
    }

    private func field(_ title: LocalizedStringKey, _ text: Binding<String>, keyboard: UIKeyboardType = .asciiCapable) -> some View {
        LabeledContent(title) {
            TextField(title, text: text, prompt: Text(verbatim: ""))
                .multilineTextAlignment(.trailing)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .keyboardType(keyboard)
        }
    }

    private func use(_ text: String) {
        problem = nil
        tunnel.dismissFailure()
        do {
            if try form.fill(from: text) { connect() }
        } catch PairingError.unknownVersion {
            problem = String(localized: "This code is from a newer version of Tether Utility. Update this app.")
        } catch {
            problem = String(localized: "That is not a Tether Utility code.")
        }
    }

    private func connect() {
        guard let details = form.details, tunnel.state == .off, joining == nil else { return }
        problem = nil
        joining = Task {
            defer { joining = nil }
            do {
                if let wifi = form.wifi { try await Hotspot.join(wifi, phone: details.host) }
                try Task.checkCancellation()
                await tunnel.start(.connect(details))
                try Task.checkCancellation()
            } catch is CancellationError {
                await Hotspot.leave()
            } catch {
                problem = error.localizedDescription
            }
        }
    }

    // MARK: Connecting and connected

    @ViewBuilder private var progress: some View {
        Section {
            if tunnel.state == .on {
                Label("Connected", systemImage: "checkmark.circle.fill").foregroundStyle(.green)
                if case let .connected(traffic, problem) = tunnel.status {
                    LabeledContent("Data used", value: dataUsed(up: traffic.bytesUp, down: traffic.bytesDown))
                    if let problem {
                        Label(problem.explanation, systemImage: "exclamationmark.triangle").foregroundStyle(.red)
                        Text("Until the phone answers again, this iPhone is offline. Nothing goes around the tunnel.")
                    }
                }
            } else {
                HStack(spacing: 12) {
                    ProgressView()
                    Text(tunnel.state == .off ? "Joining the Wi-Fi…" : tunnel.state == .stopping ? "Disconnecting…" : "Connecting…")
                }
            }
        } footer: {
            Text("Your phone plan's terms still apply. Disconnect before you update this app, or iOS may stay offline until it restarts.")
        }
        Section {
            Button("Disconnect", role: .destructive) {
                joining?.cancel()
                tunnel.stop()
            }
            .disabled(tunnel.state == .stopping)
        }
    }
}

func dataUsed(up: Int64, down: Int64) -> String {
    String(localized: "\(up.formatted(.byteCount(style: .file))) up, \(down.formatted(.byteCount(style: .file))) down")
}
