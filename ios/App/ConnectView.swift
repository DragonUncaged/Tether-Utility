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
        case .ready: String(localized: "Use the other phone's internet")
        case .login: String(localized: "Username and password")
        case .busy(.joining): String(localized: "Joining the Wi-Fi…")
        case .busy(.connecting): String(localized: "Connecting…")
        case .busy(.disconnecting): String(localized: "Disconnecting…")
        case .connected: String(localized: "Connected")
        case .offline: String(localized: "No internet from the other phone")
        case .sharing: String(localized: "This iPhone is sharing")
        }
    }

    @ViewBuilder private var content: some View {
        switch screen {
        case .looking: EmptyView()
        case .joinHotspot:
            error
            Section {
                Text("Start sharing on the other phone. Then join its hotspot in the Settings app of this iPhone, under Wi-Fi, and come back here.")
            }
            otherWays
            notes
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
                Text("Is this iPhone on the other phone's hotspot? Then tap “Connect”. The app finds the other phone by itself.")
            }
            otherWays
            notes
        case .login:
            login
            otherWays
        case .busy: Waiting()
        case .connected:
            Section { Text("All apps on this iPhone use the other phone's internet. If it disappears, they are offline until it is back or you disconnect.") } footer: {
                Text("Disconnect before you update this app, or this iPhone may stay offline until it restarts.")
            }
            connectionDetails
        case let .offline(failure):
            Section {
                Text(explanation(of: failure))
                Text(failure.needsNewStart
                    ? "Nothing goes over this iPhone's own connection meanwhile. Tap “Disconnect”, then connect again."
                    : "Nothing goes over this iPhone's own connection meanwhile. It continues by itself when the other phone is back. To use this iPhone's own internet again, tap “Disconnect”.")
            }
            connectionDetails
        case .sharing:
            Section { Text("This iPhone is sharing its own internet. Stop sharing first, then connect.") }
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

    @ViewBuilder private var login: some View {
        error
        Section {
            Field(title: "Username", text: $typed.user, keyboard: .asciiCapable)
            Field(title: "Password", text: $typed.pass, keyboard: .asciiCapable)
        }
        Section { Button("Back") { tunnel.dismissFailure() } }
    }

    private var notes: some View {
        Section {
            NavigationLink("Licences") { LicencesView() }
        } footer: {
            Text("iOS asks once whether to allow a VPN. That is how the app reaches the traffic of your other apps. The app sends it to the other phone and nowhere else.")
        }
    }

    /// For a phone that does not answer at the router's address.
    private var otherWays: some View {
        Section {
            DisclosureGroup("Connection details", isExpanded: $showsDetails) {
                Text("Only needed if the app does not find the other phone by itself.")
                Button { scanning = true } label: { Label("Scan QR code", systemImage: "qrcode.viewfinder") }
                PasteButton(payloadType: String.self) { texts in
                    Task { @MainActor in if let text = texts.first { use(text, pasted: true) } }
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
        switch failure {
        case .phoneUnreachable:
            String(localized: "The other phone does not answer. Is sharing on there, and is this iPhone on its hotspot?")
        case .notOnPhonesNetwork: String(localized: "This iPhone is no longer on the other phone's Wi-Fi.")
        default: failure.explanation
        }
    }

    // MARK: Doing it

    private func use(_ text: String, pasted: Bool = false) {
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
            problem = pasted
                ? String(localized: "The clipboard holds no pairing text. On the sharing phone, tap “Copy pairing text” and send it to this iPhone.")
                : String(localized: "This is not the code of a sharing phone.")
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
