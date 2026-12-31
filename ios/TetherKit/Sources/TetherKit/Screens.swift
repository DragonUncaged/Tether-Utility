/// What the tunnel is doing, as iOS tells it.
public enum TunnelPhase: Equatable, Sendable { case off, starting, on, stopping }

/// Whether this iPhone is on a Wi-Fi, and who its router is.
public enum Router: Equatable, Sendable {
    /// For a moment after the app is opened.
    case unknown
    case none
    case at(IPAddress)
}

/// The one thing that the Connect tab shows at a time.
public enum ConnectScreen: Equatable, Sendable {
    public enum Step: Equatable, Sendable { case joining, connecting, disconnecting }

    case looking
    case joinHotspot
    /// What was scanned or typed is an address on another Wi-Fi.
    case elsewhere(String)
    /// What was scanned or typed is not an address that the tunnel can use, but a name.
    case unusableAddress(String)
    /// On a Wi-Fi. iOS does not tell whether it is a phone's hotspot; connecting does.
    case ready(IPAddress)
    /// The phone wants a login, or not the one it got.
    case login(ConnectDetails, refused: Bool)
    case busy(Step)
    case connected(bytes: Int64)
    case offline(TunnelFailure)
    /// This iPhone shares, so it cannot connect.
    case sharing

    /// `target` is what the last attempt went to and `failure` why it did not work.
    /// `waiting` is what was scanned or typed when it could not be connected to.
    public init(
        phase: TunnelPhase, mode: TunnelMode, status: TunnelStatus?, joining: Bool, router: Router,
        waiting: ConnectDetails?, target: ConnectDetails?, failure: TunnelFailure?
    ) {
        guard phase == .off || mode == .connect else { self = .sharing; return }
        switch phase {
        case .starting: self = .busy(.connecting)
        case .stopping: self = .busy(.disconnecting)
        case .on:
            guard case let .connected(status) = status else { self = .connected(bytes: 0); return }
            self = status.problem.map(Self.offline) ?? .connected(bytes: status.traffic.bytesUp + status.traffic.bytesDown)
        case .off:
            if joining {
                self = .busy(.joining)
            } else if let target, failure == .loginWanted || failure == .loginRefused {
                self = .login(target, refused: failure == .loginRefused)
            } else if let waiting, !waiting.hasUsableAddress {
                self = .unusableAddress(waiting.host)
            } else if let waiting, case .at = router {
                self = .elsewhere(waiting.host)
            } else {
                self = switch router {
                case .unknown: .looking
                case .none: .joinHotspot
                case let .at(address): .ready(address)
                }
            }
        }
    }
}

/// The one thing that the Share tab shows at a time.
public enum ShareScreen: Equatable, Sendable {
    /// iOS does not tell whether Personal Hotspot is on, so this asks for both.
    case start
    case starting, stopping
    /// What to do on the computer. `login` is there only when it will be asked for.
    /// While `waiting`, iOS has not started the hotspot: it does when somebody joins.
    case instructions(login: Credentials?, waiting: Bool)
    case connected(devices: Int, bytes: Int64)
    case portTaken(Int)
    /// This iPhone uses another phone, so it cannot share.
    case connecting

    public init(phase: TunnelPhase, mode: TunnelMode, status: TunnelStatus?) {
        guard phase == .off || mode == .share else { self = .connecting; return }
        switch phase {
        case .off: self = .start
        case .starting: self = .starting
        case .stopping: self = .stopping
        case .on:
            guard case let .sharing(status) = status else { self = .starting; return }
            if status.phase == .portTaken {
                self = .portTaken(status.port)
            } else if status.stats.devices > 0 {
                self = .connected(devices: status.stats.devices, bytes: status.stats.bytesUp + status.stats.bytesDown)
            } else {
                self = .instructions(login: status.login, waiting: status.phase == .waitingForHotspot)
            }
        }
    }
}

/// What to type on the computer, letter for letter as in the README.
public enum DesktopCommand {
    public static let macLinux = "./tether.sh connect --mode local"
    public static let windows = #"powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect --mode local"#
}

/// The ports that the Android app tries, in this order. It takes the first free one.
/// This app shares on the first only.
public let usualPorts = 1080...1089
