import SwiftUI
import TetherKit

/// Connects this iPhone to a phone that shares. The app saves nothing that is typed or
/// scanned here. iOS keeps the phone's address with the VPN's settings, and a scanned
/// Wi-Fi until `Hotspot.leave`.
struct ConnectView: View {
    @Environment(Tunnel.self) private var tunnel
    @Environment(Nearby.self) private var nearby
    /// Where the last attempt went.
    @State private var target: ConnectDetails?
    /// What was scanned or typed, while it is not on this iPhone's Wi-Fi.
    @State private var waiting: ConnectDetails?
    @State private var joining: Task<Void, Never>?
    @State private var problem: String?
    @State private var scanning = false
    @State private var showsDetails = false
    @State private var typed = Typed()

    private struct Typed {
        var host = ""
        var port = String(usualPorts.lowerBound)
        var user = ""
        var pass = ""

        var address: ConnectDetails? {
            let host = host.trimmingCharacters(in: .whitespacesAndNewlines)
            guard case let .address(host, port)? = try? PairingText("\(host):\(port)") else { return nil }
            return ConnectDetails(host: host, port: port)
        }

        var login: Credentials? { Credentials(typedUser: user, pass: pass) }
    }

    private var screen: ConnectScreen {
        ConnectScreen(
            phase: tunnel.phase, mode: tunnel.mode, status: tunnel.status, joining: joining != nil,
            router: nearby.router, waiting: waiting, target: target, failure: tunnel.reason
        )
    }

    var body: some View {
        Page(headline: headline) { content } action: { action }
            .onChange(of: nearby.router) { networkChanged() }
            .sheet(isPresented: $scanning) {
                ScannerView { text in
                    scanning = false
                    use(text)
                }
            }
    }

    private var headline: String {
        switch screen {
        case .looking: ""
        case .joinHotspot: String(localized: "Join the other phone's hotspot")
        case .elsewhere: String(localized: "That phone is not on this Wi-Fi")
        case .unusableAddress: String(localized: "That address does not work here")
        case .ready: String(localized: "This iPhone is on Wi-Fi")
        case .login: String(localized: "The other phone wants a password")
        case .busy(.joining): String(localized: "Joining the Wi-Fi…")
        case .busy(.connecting): String(localized: "Connecting…")
        case .busy(.disconnecting): String(localized: "Disconnecting…")
        case .connected: String(localized: "Connected")
        case .offline: String(localized: "This iPhone is offline")
        case .sharing: String(localized: "This iPhone is sharing")
        }
    }

    @ViewBuilder private var content: some View {
        switch screen {
        case .looking: EmptyView()
        case .joinHotspot:
            error
            Section {
                Text("Start sharing in Tether Utility on the other phone.")
                Text("Then open the Settings app on this iPhone, tap Wi-Fi and join that phone's hotspot.")
                Text("Come back here when it has joined.")
            }
            otherWays
        case let .elsewhere(host):
            Section {
                Text("The address \(host) is not on the Wi-Fi that this iPhone has joined.")
                Text("If the address is right, open the Settings app on this iPhone, tap Wi-Fi and join that phone's hotspot. This then goes on by itself.")
                Text("If it is wrong, go back.")
            }
            back
        case let .unusableAddress(host):
            Section {
                Text("“\(host)” is not an address in numbers, such as 192.168.43.1, and this app needs one.")
                Text("The other phone shows its address under Connection details.")
            }
            back
        case .ready:
            error
            Section {
                Text("If it is the hotspot of the phone that shares, connect now. All of this iPhone's internet then goes through that phone.")
            }
            otherWays
        case let .login(_, refused): login(refused)
        case .busy: Waiting()
        case .connected:
            Section { Text("All of this iPhone's internet goes through the other phone.") } footer: {
                Text("Disconnect before you update this app, or this iPhone may stay offline until it restarts.")
            }
            connectionDetails
        case let .offline(failure):
            Section {
                Text(explanation(of: failure))
                Text("Nothing goes around the other phone. To use this iPhone's own internet, disconnect.")
            }
            connectionDetails
        case .sharing:
            Section { Text("An iPhone can either share or connect. Stop sharing first, on the Share tab.") }
        }
    }

    @ViewBuilder private var action: some View {
        switch screen {
        case .looking, .joinHotspot, .elsewhere, .unusableAddress, .sharing, .busy(.disconnecting): EmptyView()
        case let .ready(router):
            BigButton(title: "Connect") { connect(to: ConnectDetails(host: router.description)) }
        case let .login(details, _):
            BigButton(title: "Connect") {
                var details = details
                details.login = typed.login
                connect(to: details)
            }
            .disabled(typed.login == nil)
        case .busy: BigButton(title: "Cancel", ends: true, action: stop)
        case .connected, .offline: BigButton(title: "Disconnect", ends: true, action: stop)
        }
    }

    // MARK: Parts

    @ViewBuilder private var error: some View {
        if let text = problem ?? tunnel.failure { Problem(text: text) }
    }

    private var back: some View { Section { Button("Back") { waiting = nil } } }

    @ViewBuilder private func login(_ refused: Bool) -> some View {
        if refused { error }
        Section {
            Text("Type what the other phone shows while it is sharing.")
            Field(title: "Username", text: $typed.user, keyboard: .asciiCapable)
            Field(title: "Password", text: $typed.pass, keyboard: .asciiCapable)
        }
        Section { Button("Back") { tunnel.dismissFailure() } }
    }

    /// For a phone that shares over a Wi-Fi it has joined, where it is not the router.
    private var otherWays: some View {
        Section {
            DisclosureGroup("Connection details", isExpanded: $showsDetails) {
                Text("If the phone is not found, open Connection details on it too. Scan its code, or type what it shows.")
                Button { scanning = true } label: { Label("Scan QR code", systemImage: "qrcode.viewfinder") }
                PasteButton(payloadType: String.self) { texts in
                    Task { @MainActor in if let text = texts.first { use(text) } }
                }
                Field(title: "Address", text: $typed.host, keyboard: .numbersAndPunctuation)
                Field(title: "Port", text: $typed.port, keyboard: .numberPad)
                Button("Connect to this address") { if let details = typed.address { connect(to: details) } }
                    .disabled(typed.address == nil)
            }
        }
    }

    @ViewBuilder private var connectionDetails: some View {
        if case let .connected(status) = tunnel.status {
            Section {
                DisclosureGroup("Connection details", isExpanded: $showsDetails) {
                    LabeledContent("Address", value: status.host)
                    LabeledContent("Port", value: String(status.port))
                }
            }
        }
    }

    private func explanation(of failure: TunnelFailure) -> String {
        failure == .phoneUnreachable
            ? String(localized: "The other phone does not answer. Check that it is near and still sharing. This goes on by itself when it answers again.")
            : failure.explanation
    }

    // MARK: Doing it

    private func use(_ text: String) {
        problem = nil
        tunnel.dismissFailure()
        do {
            switch try PairingText(text) {
            case let .pairing(pairing):
                connect(to: ConnectDetails(host: pairing.host, port: pairing.port, login: pairing.login), over: pairing.wifi)
            case let .address(host, port): connect(to: ConnectDetails(host: host, port: port))
            case let .wifi(wifi): join(wifi) // from the phone's own settings: its hotspot, and no more
            }
        } catch PairingError.unknownVersion {
            problem = String(localized: "This code is from a newer version of Tether Utility. Update this app.")
        } catch {
            problem = String(localized: "That is not a Tether Utility code.")
        }
    }

    private func connect(to details: ConnectDetails, over wifi: Pairing.Wifi? = nil) {
        guard tunnel.phase == .off, joining == nil else { return }
        problem = nil
        waiting = nil
        tunnel.dismissFailure()
        guard details.hasUsableAddress, wifi != nil || Hotspot.isOnNetwork(of: details.host) else {
            waiting = details // goes on in networkChanged
            return
        }
        (target, typed.user, typed.pass) = (details, details.login?.user ?? "", details.login?.pass ?? "")
        run {
            if let wifi { try await Hotspot.join(wifi, phone: details.host) }
            try Task.checkCancellation()
            await tunnel.start(.connect(details))
        }
    }

    private func join(_ wifi: Pairing.Wifi) { run { try await Hotspot.join(wifi) } }

    private func run(_ work: @escaping @MainActor () async throws -> Void) {
        guard joining == nil else { return }
        joining = Task {
            defer { joining = nil }
            do {
                try await work()
                try Task.checkCancellation()
            } catch is CancellationError {
                await Hotspot.leave()
            } catch {
                problem = error.localizedDescription
            }
        }
    }

    /// Joined another Wi-Fi: maybe the one of the phone that was scanned or typed.
    private func networkChanged() {
        guard case .at = nearby.router, let details = waiting, Hotspot.isOnNetwork(of: details.host) else { return }
        waiting = nil
        connect(to: details)
    }

    private func stop() {
        joining?.cancel()
        tunnel.stop()
    }
}
