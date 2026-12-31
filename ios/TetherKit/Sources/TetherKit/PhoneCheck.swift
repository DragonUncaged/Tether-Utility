import Darwin
import Foundation

/// Why connecting did not work. Travels from the extension to the app as an NSError.
public enum TunnelFailure: Int, Error, CaseIterable, Codable, CustomNSError, Sendable {
    /// Started from iOS's Settings, which do not know what to connect to or how to share.
    case missingDetails = 1
    case notOnPhonesNetwork
    case phoneUnreachable
    case notAProxy
    case loginRefused
    case engineFailed
    /// The phone wants a login and there is none.
    case loginWanted
    /// There is a login and the phone takes none.
    case loginNotWanted
    /// The phone serves as many devices already as its owner allows.
    case deviceLimit

    /// Waiting does not help while connected: only a new start asks for the login or drops it.
    public var needsNewStart: Bool { [.loginRefused, .loginWanted, .loginNotWanted].contains(self) }

    public static let errorDomain = "TetherUtility.TunnelFailure"
    public var errorCode: Int { rawValue }

    public init?(_ error: any Error) {
        let error = error as NSError
        guard error.domain == Self.errorDomain else { return nil }
        self.init(rawValue: error.code)
    }
}

/// What the app hands to the extension to connect. It is passed along when the
/// tunnel starts and never saved.
public struct ConnectDetails: Codable, Equatable, Sendable {
    public var host: String
    public var port: Int
    /// Nil when the phone wants none.
    public var login: Credentials?
    /// Nobody said which port it is, so it is one of `usualPorts`.
    private var isPortUnknown = false

    public init(host: String, port: Int, login: Credentials? = nil) {
        self.host = host
        self.port = port
        self.login = login
    }

    /// A phone that shares on one of `usualPorts`.
    public init(host: String, login: Credentials? = nil) {
        self.init(host: host, port: usualPorts.lowerBound, login: login)
        isPortUnknown = true
    }

    /// Whether `host` is an address the tunnel can use, and not a name.
    public var hasUsableAddress: Bool { IPAddress(host)?.isIPv4 == true }

    /// Finds the phone's port if need be. What comes back works. Blocks for as long as
    /// `check` does.
    public func reach(over interface: UInt32, timeout: TimeInterval = 5) -> Result<ConnectDetails, TunnelFailure> {
        reach(over: interface, timeout: timeout, ports: Array(usualPorts))
    }

    func reach(over interface: UInt32, timeout: TimeInterval, ports: [Int]) -> Result<ConnectDetails, TunnelFailure> {
        guard isPortUnknown else { return known(over: interface, timeout: timeout) }
        let tries = ports.map { ConnectDetails(host: host, port: $0, login: login) }
        let answers = Answers()
        DispatchQueue.concurrentPerform(iterations: tries.count) { i in
            answers[i] = tries[i].known(over: interface, timeout: timeout)
        }
        let all = tries.indices.compactMap { answers[$0] }
        // A phone that does not let us in is a phone. Anything else is worth less.
        let phone: [TunnelFailure?] = [nil, .loginWanted, .loginRefused, .loginNotWanted, .deviceLimit]
        for rank in [phone, [.notAProxy]] {
            if let found = all.first(where: { rank.contains($0.failure) }) { return found }
        }
        return all[0]
    }

    private func known(over interface: UInt32, timeout: TimeInterval) -> Result<ConnectDetails, TunnelFailure> {
        var details = self
        details.isPortUnknown = false
        return check(over: interface, timeout: timeout).map(Result.failure) ?? .success(details)
    }

    private final class Answers: @unchecked Sendable {
        private let lock = NSLock()
        private var all: [Int: Result<ConnectDetails, TunnelFailure>] = [:]

        subscript(i: Int) -> Result<ConnectDetails, TunnelFailure>? {
            get { lock.withLock { all[i] } }
            set { lock.withLock { all[i] = newValue } }
        }
    }

    /// Connects to the phone's proxy once, logs in if there is a login, and asks for a UDP
    /// association, which it gives back at once. That shows all that the tunnel needs without
    /// reaching for any website. Uses the interface with the index `interface` only and
    /// blocks for `timeout` seconds at most. Nil means all is well.
    public func check(over interface: UInt32, timeout: TimeInterval = 5) -> TunnelFailure? {
        guard let address = IPAddress(host), address.isIPv4, let port = UInt16(exactly: port),
              let fd = try? makeSocket(AF_INET, SOCK_STREAM)
        else { return .phoneUnreachable }
        defer { close(fd) }
        guard setOption(fd, IPPROTO_IP, IP_BOUND_IF, Int32(interface)) else { return .notOnPhonesNetwork }
        let deadline = monotonicTime() + timeout

        func wait(for events: Int32) -> Bool {
            var item = pollfd(fd: fd, events: Int16(events), revents: 0)
            let left = deadline - monotonicTime()
            return left > 0 && poll(&item, 1, Int32(left * 1000)) == 1
        }
        func ask(_ bytes: [UInt8]) -> [UInt8]? {
            guard send(fd, bytes, bytes.count, 0) == bytes.count else { return nil }
            var answer: [UInt8] = []
            while answer.count < 2 {
                var part = [UInt8](repeating: 0, count: 2 - answer.count)
                guard wait(for: POLLIN) else { return nil }
                let count = recv(fd, &part, part.count, 0)
                guard count > 0 else { return nil }
                answer += part[..<count]
            }
            return answer
        }

        if Endpoint(address, port).withSockaddr({ connect(fd, $0, $1) }) != 0 {
            guard errno == EINPROGRESS, wait(for: POLLOUT) else { return .phoneUnreachable }
            var code: Int32 = 0
            var length = socklen_t(MemoryLayout<Int32>.size)
            getsockopt(fd, SOL_SOCKET, SO_ERROR, &code, &length)
            guard code == 0 else { return .phoneUnreachable }
        }
        // Offers just the one method that the engine will offer.
        let method = Socks.method(for: login)
        switch ask([Socks.version, 1, method]) {
        case [Socks.version, method]: break
        case [Socks.version, Socks.noAcceptableMethod]: return login == nil ? .loginWanted : .loginNotWanted
        default: return .notAProxy
        }
        if let login {
            let (user, pass) = (Array(login.user.utf8), Array(login.pass.utf8))
            guard (1...255).contains(user.count), (1...255).contains(pass.count) else { return .loginRefused }
            let answer = ask([Socks.loginVersion, UInt8(user.count)] + user + [UInt8(pass.count)] + pass)
            guard answer == [Socks.loginVersion, 0] else { return .loginRefused }
        }
        return switch ask([Socks.version, Socks.udpAssociate, 0, 1, 0, 0, 0, 0, 0, 0]) {
        case [Socks.version, Socks.Reply.succeeded.rawValue]: nil
        case [Socks.version, Socks.Reply.notAllowed.rawValue]: .deviceLimit
        case let answer?: answer[0] == Socks.version ? .phoneUnreachable : .notAProxy
        case nil: .phoneUnreachable
        }
    }
}

private extension Result {
    var failure: Failure? { if case let .failure(failure) = self { failure } else { nil } }
}
