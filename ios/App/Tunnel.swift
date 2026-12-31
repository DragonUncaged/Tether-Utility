import NetworkExtension
import Observation
import TetherKit

/// The app's side of the extension: starts and stops it and asks how it is doing.
/// There is one VPN configuration, which does one of the two things at a time.
@MainActor @Observable
final class Tunnel {
    private(set) var phase = TunnelPhase.off
    /// What it does, or did last.
    private(set) var mode = TunnelMode.connect
    private(set) var status: TunnelStatus?
    /// Why it is off although somebody wanted it on.
    private(set) var failure: String?
    /// The same, if it is a reason this app knows.
    private(set) var reason: TunnelFailure?

    private var manager: NETunnelProviderManager?
    /// Between "start" and iOS doing it, when the VPN's own status says nothing yet.
    private var preparing = false
    /// Whether the user has ended what was started last.
    private var stopped = false

    /// Runs for as long as the app is open.
    func watch() async {
        manager = try? await NETunnelProviderManager.loadAllFromPreferences().first
        while !Task.isCancelled {
            update()
            if phase == .on { ask() }
            try? await Task.sleep(for: .seconds(1))
        }
    }

    func start(_ request: TunnelRequest) async {
        guard phase == .off else { return }
        phase = .starting
        preparing = true
        stopped = false
        defer { preparing = false }
        mode = request.mode
        dismissFailure()
        status = nil
        do {
            let manager = manager ?? NETunnelProviderManager()
            configure(manager, for: request)
            try await manager.saveToPreferences() // iOS asks for permission the first time
            try await manager.loadFromPreferences() // or starting fails after the first save
            self.manager = manager
            try Task.checkCancellation()
            guard !stopped else { throw CancellationError() }
            LastFailure().value = nil
            let options = [TunnelKeys.request: try JSONEncoder().encode(request) as NSData]
            try manager.connection.startVPNTunnel(options: options)
            for _ in 0..<20 where manager.connection.status == .disconnected {
                try? await Task.sleep(for: .milliseconds(100))
            }
        } catch is CancellationError {
            phase = .off
        } catch {
            phase = .off
            (reason, failure) = (TunnelFailure(error), Self.explain(error))
        }
    }

    func stop() {
        stopped = true
        manager?.connection.stopVPNTunnel()
        update()
    }

    func dismissFailure() { (reason, failure) = (nil, nil) }

    private func configure(_ manager: NETunnelProviderManager, for request: TunnelRequest) {
        let settings = NETunnelProviderProtocol()
        settings.providerBundleIdentifier = Bundle.main.bundleIdentifier.map { $0 + ".tunnel" }
        settings.providerConfiguration = [TunnelKeys.mode: request.mode.rawValue]
        switch request {
        case .share: settings.serverAddress = String(localized: "This iPhone")
        case let .connect(details):
            settings.serverAddress = details.host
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
        let before = phase
        phase = switch manager.connection.status {
        case .connected, .reasserting: .on
        case .connecting: .starting
        case .disconnecting: .stopping
        default: .off
        }
        guard phase == .off else { return }
        status = nil
        if before == .starting, !stopped {
            explainFailure(of: manager)
        } else if before != .off, mode == .connect {
            Task { await Hotspot.leave() }
        }
        stopped = false
    }

    private func explainFailure(of manager: NETunnelProviderManager) {
        if let reason = LastFailure().value {
            (self.reason, failure) = (reason, reason.explanation)
            return
        }
        failure = String(localized: "iOS did not start the VPN.")
        manager.connection.fetchLastDisconnectError { error in
            guard let error else { return }
            let (reason, text) = (TunnelFailure(error), Self.explain(error))
            Task { @MainActor in if self.failure != nil { (self.reason, self.failure) = (reason, text) } }
        }
    }

    private func ask() {
        guard let session = manager?.connection as? NETunnelProviderSession else { return }
        try? session.sendProviderMessage(Data([1])) { answer in
            guard let answer, let status = try? JSONDecoder().decode(TunnelStatus.self, from: answer) else { return }
            Task { @MainActor in if self.phase == .on { self.status = status } }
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
            String(localized: "Connect or share from this app, not from iOS's settings.")
        case .notOnPhonesNetwork:
            String(localized: "This iPhone is not on the sharing phone's Wi-Fi. Join its hotspot and try again.")
        case .phoneUnreachable:
            String(localized: "No sharing phone answers. Check that it is still sharing and that this iPhone has joined its hotspot. If it shares over another Wi-Fi, scan its QR code under Connection details.")
        case .notAProxy:
            String(localized: "Something answered, but it is not Tether Utility. Check that this iPhone has joined the hotspot of the phone that shares, or scan its QR code under Connection details.")
        case .loginRefused:
            String(localized: "The sharing phone refused the username or password. Type what it shows while it is sharing.")
        case .engineFailed:
            String(localized: "The tunnel stopped working. Disconnect and connect again.")
        case .loginWanted:
            String(localized: "The sharing phone now requires a password. Disconnect and connect again.")
        case .loginNotWanted:
            String(localized: "The sharing phone no longer takes a password. Disconnect and connect again.")
        }
    }
}
