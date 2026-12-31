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

    public init(host: String, port: Int, login: Credentials? = nil) {
        self.host = host
        self.port = port
        self.login = login
    }

    /// Connects to the phone's proxy once and logs in if there is a login, over the interface with the index
    /// `interface` only. Blocks for `timeout` seconds at most. Nil means all is well.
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
        guard let login else { return nil }
        let (user, pass) = (Array(login.user.utf8), Array(login.pass.utf8))
        guard (1...255).contains(user.count), (1...255).contains(pass.count) else { return .loginRefused }
        let answer = ask([Socks.loginVersion, UInt8(user.count)] + user + [UInt8(pass.count)] + pass)
        return answer == [Socks.loginVersion, 0] ? nil : .loginRefused
    }
}
