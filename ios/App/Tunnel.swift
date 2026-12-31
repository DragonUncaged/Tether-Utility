import NetworkExtension
import Observation
import TetherKit

/// The app's side of the extension: starts and stops it and asks how it is doing.
/// There is one VPN configuration, which does one of the two things at a time.
@MainActor @Observable
final class Tunnel {
    enum State { case off, starting, on, stopping }

    private(set) var state = State.off
    /// What it does, or did last.
    private(set) var mode = TunnelMode.connect
    private(set) var status: TunnelStatus?
    /// Why it is off although somebody wanted it on.
    private(set) var failure: String?

    private var manager: NETunnelProviderManager?
    /// Between "start" and iOS doing it, when the VPN's own status says nothing yet.
    private var preparing = false

    /// Runs for as long as the app is open.
    func watch() async {
        manager = try? await NETunnelProviderManager.loadAllFromPreferences().first
        while !Task.isCancelled {
            update()
            if state == .on { ask() }
            try? await Task.sleep(for: .seconds(1))
        }
    }

    func isBusy(with mode: TunnelMode) -> Bool { state != .off && self.mode == mode }

    func start(_ mode: TunnelMode, details: ConnectDetails? = nil) async {
        guard state == .off else { return }
        state = .starting
        preparing = true
        defer { preparing = false }
        self.mode = mode
        failure = nil
        status = nil
        do {
            let manager = manager ?? NETunnelProviderManager()
            configure(manager, mode, server: details?.host)
            try await manager.saveToPreferences() // iOS asks for permission the first time
            try await manager.loadFromPreferences() // or starting fails after the first save
            self.manager = manager
            try Task.checkCancellation()
            LastFailure().value = nil
            let options = try details.map { [TunnelKeys.details: try JSONEncoder().encode($0) as NSData] }
            try manager.connection.startVPNTunnel(options: options)
            for _ in 0..<20 where manager.connection.status == .disconnected {
                try? await Task.sleep(for: .milliseconds(100))
            }
        } catch is CancellationError {
            state = .off
        } catch {
            state = .off
            failure = Self.explain(error)
        }
    }

    func stop() {
        manager?.connection.stopVPNTunnel()
        update()
    }

    func dismissFailure() { failure = nil }

    private func configure(_ manager: NETunnelProviderManager, _ mode: TunnelMode, server: String?) {
        let settings = NETunnelProviderProtocol()
        settings.providerBundleIdentifier = Bundle.main.bundleIdentifier.map { $0 + ".tunnel" }
        settings.serverAddress = server ?? String(localized: "This iPhone")
        settings.providerConfiguration = [TunnelKeys.mode: mode.rawValue]
        if mode == .connect {
            // Nothing may go around the tunnel, also not while it is starting or when
            // the phone is gone. Traffic between this iPhone and its accessories
            // (excludeDeviceCommunication) stays as iOS has it: it is not internet
            // traffic, and the sharing phone could not deliver it.
            settings.includeAllNetworks = true
            settings.excludeLocalNetworks = false
            settings.excludeCellularServices = false
            settings.excludeAPNs = false
        }
        manager.protocolConfiguration = settings
        manager.localizedDescription = "Tether Utility"
        manager.isEnabled = true
    }

    private func update() {
        guard let manager, !preparing else { return }
        if let settings = manager.protocolConfiguration as? NETunnelProviderProtocol,
           let saved = settings.providerConfiguration?[TunnelKeys.mode] as? String {
            mode = TunnelMode(rawValue: saved) ?? mode
        }
        let before = state
        state = switch manager.connection.status {
        case .connected, .reasserting: .on
        case .connecting: .starting
        case .disconnecting: .stopping
        default: .off
        }
        guard state == .off else { return }
        status = nil
        if before == .starting { explainFailure(of: manager) }
        if before == .on || before == .stopping, mode == .connect { Task { await Hotspot.leave() } }
    }

    private func explainFailure(of manager: NETunnelProviderManager) {
        if let reason = LastFailure().value {
            failure = reason.explanation
            return
        }
        failure = String(localized: "iOS did not start the VPN.")
        manager.connection.fetchLastDisconnectError { error in
            guard let text = error.map(Self.explain) else { return }
            Task { @MainActor in if self.failure != nil { self.failure = text } }
        }
    }

    private func ask() {
        guard let session = manager?.connection as? NETunnelProviderSession else { return }
        try? session.sendProviderMessage(Data([1])) { answer in
            guard let answer, let status = try? JSONDecoder().decode(TunnelStatus.self, from: answer) else { return }
            Task { @MainActor in if self.state == .on { self.status = status } }
        }
    }

    nonisolated private static func explain(_ error: any Error) -> String {
        if let reason = TunnelFailure(error) { return reason.explanation }
        if (error as? NEVPNError)?.code == .configurationReadWriteFailed {
            return String(localized: "Tether Utility needs your permission to add a VPN configuration. Try again and choose Allow.")
        }
        return error.localizedDescription
    }
}

extension TunnelFailure {
    var explanation: String {
        switch self {
        case .missingDetails:
            String(localized: "Connect from this app, not from iOS's settings. The sharing phone's username and password are never saved.")
        case .notOnPhonesNetwork:
            String(localized: "This iPhone is not on the sharing phone's Wi-Fi. Join its hotspot and try again.")
        case .phoneUnreachable:
            String(localized: "The sharing phone does not answer. Check that it is still sharing and that this iPhone is on its Wi-Fi.")
        case .notAProxy:
            String(localized: "Something answered, but it is not Tether Utility. Check the address and the port.")
        case .loginRefused:
            String(localized: "The sharing phone refused the username or password. They change each time it starts sharing, so scan the code again.")
        case .engineFailed:
            String(localized: "The tunnel stopped working. Disconnect and connect again.")
        }
    }
}
