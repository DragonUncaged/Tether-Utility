import Foundation
import notify

/// The two things the extension can do.
public enum TunnelMode: String, Codable, Sendable { case connect, share }

/// What the app hands to the extension when it starts it. It is never saved, so only
/// the app can start the extension: from iOS's Settings it would not know whether to
/// ask for a password.
public enum TunnelRequest: Codable, Equatable, Sendable {
    case connect(ConnectDetails)
    case share(login: Credentials?, limit: Int?)

    public var mode: TunnelMode {
        switch self {
        case .connect: .connect
        case .share: .share
        }
    }
}

/// What the extension is doing. The app asks for it when there is a `StatusSignal`.
public enum TunnelStatus: Equatable, Codable, Sendable {
    case connected(ConnectionStatus)
    case sharing(ShareStatus)
}

public struct ConnectionStatus: Equatable, Codable, Sendable {
    public var host: String
    public var port: Int
    /// What is wrong right now, if anything. The tunnel stays up all the same, so that
    /// nothing goes around it.
    public var problem: TunnelFailure?

    public init(host: String, port: Int, problem: TunnelFailure?) {
        (self.host, self.port, self.problem) = (host, port, problem)
    }

    /// Asking makes the extension look at the phone, which wakes it. So the app does it
    /// often only while the phone is missing, and only while the app is on the screen.
    public var askAgainAfter: Duration { problem == nil ? .seconds(60) : .seconds(5) }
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

/// How the extension tells the app that there is something new to ask for. iOS passes it
/// on between the two, without any content.
public struct StatusSignal: Sendable {
    private let name: String?

    public init(bundle: Bundle = .main) {
        name = (bundle.object(forInfoDictionaryKey: TunnelKeys.appGroup) as? String).map { $0 + ".status" }
    }

    init(name: String) { self.name = name }

    public func post() { if let name { notify_post(name) } }

    /// Calls `work` on the main queue at every signal, for as long as the result is kept.
    public func listen(_ work: @escaping @Sendable () -> Void) -> Listener? { name.flatMap { Listener($0, work) } }

    public final class Listener: Sendable {
        private let token: Int32

        fileprivate init?(_ name: String, _ work: @escaping @Sendable () -> Void) {
            var token: Int32 = 0
            guard notify_register_dispatch(name, &token, .main, { _ in work() }) == NOTIFY_STATUS_OK else { return nil }
            self.token = token
        }

        deinit { notify_cancel(token) }
    }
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
