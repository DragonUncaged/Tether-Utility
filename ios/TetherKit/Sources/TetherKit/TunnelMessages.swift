import Foundation

/// The two things the extension can do.
public enum TunnelMode: String, Codable, Sendable { case connect, share }

/// What the app hands to the extension when it starts it. It is never saved, so only
/// the app can start the extension: from iOS's Settings it would not know whether to
/// ask for a password.
public enum TunnelRequest: Codable, Equatable, Sendable {
    case connect(ConnectDetails)
    case share(login: Credentials?)

    public var mode: TunnelMode {
        switch self {
        case .connect: .connect
        case .share: .share
        }
    }
}

/// What the extension is doing. The app asks for it while it is on screen.
public enum TunnelStatus: Equatable, Codable, Sendable {
    case connected(ConnectionStatus)
    case sharing(ShareStatus)
}

public struct ConnectionStatus: Equatable, Codable, Sendable {
    public var host: String
    public var port: Int
    public var traffic: TunnelEngine.Traffic
    /// What is wrong right now, if anything. The tunnel stays up all the same, so that
    /// nothing goes around it.
    public var problem: TunnelFailure?

    public init(host: String, port: Int, traffic: TunnelEngine.Traffic, problem: TunnelFailure?) {
        (self.host, self.port, self.traffic, self.problem) = (host, port, traffic, problem)
    }
}

/// How the app and the extension name things to each other.
public enum TunnelKeys {
    /// In the saved configuration: a `TunnelMode`.
    public static let mode = "mode"
    /// Among the start options: a `TunnelRequest` as JSON.
    public static let request = "request"
    /// In both Info.plists: the App Group.
    public static let appGroup = "AppGroup"
}

/// Where the extension leaves the reason why it did not start. iOS passes errors on
/// too, but does not promise to keep them as they are.
public struct LastFailure {
    private static let key = "lastFailure"
    private let defaults: UserDefaults?

    public init(bundle: Bundle = .main) {
        defaults = (bundle.object(forInfoDictionaryKey: TunnelKeys.appGroup) as? String)
            .flatMap(UserDefaults.init(suiteName:))
    }

    public var value: TunnelFailure? {
        get { defaults.flatMap { TunnelFailure(rawValue: $0.integer(forKey: Self.key)) } }
        nonmutating set { defaults?.set(newValue?.rawValue ?? 0, forKey: Self.key) }
    }
}
