import NetworkExtension
import Observation
import TetherKit

/// The app's side of the extension: starts and stops it and asks how it is doing.
/// There is one VPN configuration, which does one of the two things at a time.
@MainActor @Observable
final class Tunnel {
    var phase: TunnelPhase { course.phase }
    /// What it does, or did last.
    private(set) var mode = TunnelMode.connect
    private(set) var status: TunnelStatus?
    /// Why it is off although somebody wanted it on.
    private(set) var failure: String?
    /// The same, if it is a reason this app knows.
    private(set) var reason: TunnelFailure?

    private var course = TunnelCourse()
    private var manager: NETunnelProviderManager?
    /// Between "start" and iOS doing it, when the VPN's own status says nothing yet.
    private var preparing = false
    private var signal: StatusSignal.Listener?
    private var again: Task<Void, Never>?

    /// From now on `look` runs whenever iOS or the extension says that something is new.
    func watch() async {
        manager = try? await NETunnelProviderManager.loadAllFromPreferences().first
        let look: @Sendable () -> Void = { [weak self] in Task { @MainActor in self?.look() } }
        NotificationCenter.default.addObserver(forName: .NEVPNStatusDidChange, object: nil, queue: nil) { _ in look() }
        signal = StatusSignal().listen(look)
        look()
    }

    /// Finds out how things are.
    func look() {
        again?.cancel()
        update()
        if phase == .on { ask() }
    }

    private func look(after time: Duration) {
        again?.cancel()
        again = Task {
            try? await Task.sleep(for: time)
            if !Task.isCancelled { look() }
        }
    }

    func start(_ request: TunnelRequest) async {
        guard phase == .off else { return }
        course.begin()
        preparing = true
        defer {
            preparing = false
            look()
        }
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
            guard !course.isStopped else { throw CancellationError() }
            LastFailure().value = nil
            let options = [TunnelKeys.request: try JSONEncoder().encode(request) as NSData]
            try manager.connection.startVPNTunnel(options: options)
            for _ in 0..<20 where manager.connection.status == .disconnected {
                try? await Task.sleep(for: .milliseconds(100))
            }
        } catch is CancellationError {
            course.giveUp()
        } catch {
            course.giveUp()
            (reason, failure) = (TunnelFailure(error), Self.explain(error))
        }
    }

    func stop() {
        course.stop()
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
        let now: TunnelPhase = switch manager.connection.status {
        case .connected, .reasserting: .on
        case .connecting: .starting
        case .disconnecting: .stopping
        default: .off
        }
        let end = course.follow(now)
        if phase == .off { status = nil }
        if end == .failed {
            explainFailure(of: manager)
        } else if end == .over, mode == .connect {
            Task { await Hotspot.leave() }
        }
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
        do {
            try session.sendProviderMessage(Data([1])) { answer in
                let status = answer.flatMap { try? JSONDecoder().decode(TunnelStatus.self, from: $0) }
                Task { @MainActor in self.heard(status) }
            }
        } catch {
            heard(nil)
        }
    }

    private func heard(_ new: TunnelStatus?) {
        guard phase == .on else { return }
        guard let new else { return look(after: .seconds(1)) }
        status = new
        if case let .connected(connection) = new { look(after: connection.askAgainAfter) }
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
    /// The Android app's texts, where the situation is the same.
    var explanation: String {
        switch self {
        case .missingDetails:
            String(localized: "Connect or share from this app, not from iOS's settings.")
        case .notOnPhonesNetwork:
            String(localized: "This iPhone is not on the other phone's Wi-Fi. Join it, then tap “Connect”.")
        case .phoneUnreachable:
            String(localized: "No sharing phone found. Is sharing on there, and is this iPhone on its hotspot? If that does not help, scan the code on the other phone.")
        case .notAProxy:
            String(localized: "Something answers at this address, but it is not a phone that shares with this app. Check the address and port.")
        case .loginRefused:
            String(localized: "The other phone refused the username or password. Enter them as it shows them, or scan its code.")
        case .engineFailed:
            String(localized: "The part that carries the traffic stopped. It is starting again.")
        case .loginWanted:
            String(localized: "The other phone wants a username and password. Enter what it shows, or scan its code.")
        case .loginNotWanted:
            String(localized: "The other phone does not ask for a username and password any more. If that is right, connect again without them.")
        case .deviceLimit:
            String(localized: "The other phone already serves as many devices as its owner allows.")
        }
    }
}
