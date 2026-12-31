/// The client's half of a SOCKS5 conversation up to the request (RFC 1928 and RFC
/// 1929), fed with bytes as they arrive.
struct Handshake {
    struct Request: Equatable {
        enum Target: Equatable {
            case address(IPAddress)
            case name(String)
        }

        var command: UInt8
        var target: Target
        var port: UInt16
    }

    enum Step: Equatable {
        /// Send this and go on.
        case reply([UInt8])
        /// The login was right, or none is needed; send this and go on.
        case loggedIn([UInt8])
        case request(Request)
        /// Send this, if anything, and hang up.
        case refuse([UInt8])
    }

    private enum Stage { case greeting, login, request, done }

    /// Nil when no login is needed. Then none is taken either.
    private let credentials: Credentials?
    private var stage = Stage.greeting
    /// Not used yet. After the request this is data for the target.
    private(set) var buffer: [UInt8] = []

    init(credentials: Credentials?) { self.credentials = credentials }

    mutating func feed(_ bytes: some Sequence<UInt8>) { buffer += bytes }

    /// The next thing to do, or nil when more bytes are needed.
    mutating func next() -> Step? {
        switch stage {
        case .greeting: greeting()
        case .login: login()
        case .request: request()
        case .done: nil
        }
    }

    private mutating func greeting() -> Step? {
        guard let version = buffer.first else { return nil }
        guard version == Socks.version else { return end(.refuse([])) }
        guard buffer.count >= 2, buffer.count >= 2 + Int(buffer[1]) else { return nil }
        let methods = take(2 + Int(buffer[1])).dropFirst(2)
        let method = Socks.method(for: credentials)
        guard methods.contains(method) else {
            return end(.refuse([Socks.version, Socks.noAcceptableMethod]))
        }
        stage = credentials == nil ? .request : .login
        let answer = [Socks.version, method]
        return credentials == nil ? .loggedIn(answer) : .reply(answer)
    }

    private mutating func login() -> Step? {
        guard let version = buffer.first else { return nil }
        guard version == Socks.loginVersion else { return end(.refuse([])) }
        guard buffer.count >= 2 else { return nil }
        let userEnd = 2 + Int(buffer[1])
        guard buffer.count > userEnd, buffer.count >= userEnd + 1 + Int(buffer[userEnd]) else { return nil }
        let message = take(userEnd + 1 + Int(buffer[userEnd]))
        guard let credentials,
              credentials.matches(user: Array(message[2..<userEnd]), pass: Array(message[(userEnd + 1)...]))
        else {
            return end(.refuse([Socks.loginVersion, 1]))
        }
        stage = .request
        return .loggedIn([Socks.loginVersion, 0])
    }

    private mutating func request() -> Step? {
        guard let version = buffer.first else { return nil }
        guard version == Socks.version else { return end(.refuse([])) }
        guard buffer.count >= 4 else { return nil }
        switch Socks.target(buffer[3...]) {
        case .incomplete: return nil
        case .unknownType: return end(.refuse(Socks.reply(.addressNotSupported)))
        case let .found(target, port, length):
            let command = take(3 + length)[1]
            stage = .done
            return .request(Request(command: command, target: target, port: port))
        }
    }

    private mutating func take(_ count: Int) -> [UInt8] {
        defer { buffer.removeFirst(count) }
        return Array(buffer[..<count])
    }

    private mutating func end(_ step: Step) -> Step {
        stage = .done
        return step
    }
}

enum Socks {
    static let version: UInt8 = 5
    static let loginVersion: UInt8 = 1
    static let noLoginMethod: UInt8 = 0
    static let passwordMethod: UInt8 = 2
    static let noAcceptableMethod: UInt8 = 0xFF
    static let connect: UInt8 = 1
    static let udpAssociate: UInt8 = 3

    /// The one method that is offered or accepted for `login`.
    static func method(for login: Credentials?) -> UInt8 { login == nil ? noLoginMethod : passwordMethod }

    enum Reply: UInt8 {
        case succeeded = 0, generalFailure, notAllowed, networkUnreachable, hostUnreachable, refused
        case commandNotSupported = 7, addressNotSupported
    }

    static func reply(_ code: Reply, _ bound: Endpoint? = nil) -> [UInt8] {
        [version, code.rawValue, 0] + (bound ?? Endpoint(IPAddress(bytes: [0, 0, 0, 0])!, 0)).socks
    }

    enum Parsed: Equatable {
        case incomplete
        case unknownType
        /// `length` counts the type, address and port.
        case found(Handshake.Request.Target, port: UInt16, length: Int)
    }

    /// Reads ATYP, address and port from the start of `bytes`.
    static func target(_ bytes: ArraySlice<UInt8>) -> Parsed {
        let bytes = bytes[bytes.startIndex...]
        func at(_ i: Int) -> UInt8 { bytes[bytes.startIndex + i] }
        guard bytes.count >= 1 else { return .incomplete }
        let start, size: Int
        switch at(0) {
        case 1: (start, size) = (1, 4)
        case 4: (start, size) = (1, 16)
        case 3:
            guard bytes.count >= 2 else { return .incomplete }
            (start, size) = (2, Int(at(1)))
        default: return .unknownType
        }
        guard bytes.count >= start + size + 2 else { return .incomplete }
        let raw = Array(bytes.dropFirst(start).prefix(size))
        let port = UInt16(at(start + size)) << 8 | UInt16(at(start + size + 1))
        let target: Handshake.Request.Target =
            at(0) == 3 ? .name(String(decoding: raw, as: UTF8.self)) : .address(IPAddress(bytes: raw)!)
        return .found(target, port: port, length: start + size + 2)
    }
}
