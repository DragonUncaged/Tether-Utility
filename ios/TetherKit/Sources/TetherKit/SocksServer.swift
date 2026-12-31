import Darwin
import Foundation

/// Limits of one `SocksServer`, the same as the Android app's. Times are in seconds.
public struct SocksLimits: Sendable {
    public var connections = 512
    /// Connections that have not finished the greeting and login, so that these cannot
    /// use up `connections`.
    public var handshakes = 128
    public var handshakeTimeout: TimeInterval = 10
    public var connectTimeout: TimeInterval = 10
    public var idleTimeout: TimeInterval = 300
    public var udpIdleTimeout: TimeInterval = 120
    /// More than the minute between two looks that a connected device takes at the phone,
    /// so that one with nothing to load does not come and go.
    public var deviceLinger: TimeInterval = 90
    /// How many devices may use it at the same time.
    public var devices = Int.max

    public init() {}

    /// A UDP association takes three, everything else less.
    var openFiles: Int { connections * 3 + 256 }
}

public struct ShareStats: Equatable, Codable, Sendable {
    public var devices = 0
    public var connections = 0

    public init() {}
}

/// Looks up a name, or an IPv4 address on a network that only has IPv6. Throws
/// when there is no such name. May block.
public typealias Resolver = @Sendable (String) throws -> [IPAddress]

/// A SOCKS5 server (RFC 1928) with CONNECT and UDP ASSOCIATE. It asks for a username
/// and password (RFC 1929) if it has `credentials`, and for nothing if they are nil.
///
/// It listens on one address only, never on all interfaces. What clients ask for is
/// neither logged nor kept.
public final class SocksServer: @unchecked Sendable {
    let credentials: Credentials?
    let targets: TargetPolicy
    let limits: SocksLimits
    /// Called on the server's thread when a device comes or goes. Set it before `start`.
    var devicesChanged: (@Sendable () -> Void)?
    private let peers: @Sendable (IPAddress) -> Bool
    private let resolver: Resolver
    private let lookups = OperationQueue()

    private let lock = NSLock()
    private var loop: EventLoop? // guarded by lock, as are the next four
    private var stopped = false
    private var counters = ShareStats()
    private var devices = Devices()
    private var boundPort: UInt16 = 0

    // Used on the loop's thread only.
    private var listener: EventLoop.Watch?
    private var listenAgainAt = TimeInterval.infinity
    private var checkAt = TimeInterval.infinity
    private var connections: [ObjectIdentifier: SocksConnection] = [:]
    var address = IPAddress(bytes: [0, 0, 0, 0])!
    /// Shared by all connections, so that an idle one costs next to nothing.
    var scratch = [UInt8](repeating: 0, count: 65_535)

    public init(
        credentials: Credentials?,
        targets: TargetPolicy,
        peers: @escaping @Sendable (IPAddress) -> Bool = { _ in true },
        resolver: @escaping Resolver = systemResolver,
        limits: SocksLimits = SocksLimits()
    ) {
        self.credentials = credentials
        self.targets = targets
        self.peers = peers
        self.resolver = resolver
        self.limits = limits
        lookups.maxConcurrentOperationCount = 16
    }

    /// The port the server listens on, once `start` has returned.
    public var port: Int { lock.withLock { Int(boundPort) } }

    public var isRunning: Bool { lock.withLock { loop != nil && !stopped } }

    public var stats: ShareStats {
        lock.withLock {
            var stats = counters
            stats.devices = devices.count(now: monotonicTime(), linger: limits.deviceLinger)
            return stats
        }
    }

    /// Listens on `address`, and with `interface` only for what arrives there.
    /// Port 0 takes a free one. A server can be started once.
    public func start(address: IPAddress, port: UInt16, interface: UInt32? = nil) throws {
        allowOpenFiles(limits.openFiles)
        let fd = try makeSocket(address.isIPv4 ? AF_INET : AF_INET6, SOCK_STREAM)
        do {
            setOption(fd, SOL_SOCKET, SO_REUSEADDR, 1)
            if let interface {
                let ok = address.isIPv4
                    ? setOption(fd, IPPROTO_IP, IP_BOUND_IF, Int32(interface))
                    : setOption(fd, IPPROTO_IPV6, IPV6_BOUND_IF, Int32(interface))
                guard ok else { throw SocketError(errno) }
            }
            guard Endpoint(address, port).withSockaddr({ bind(fd, $0, $1) }) == 0, listen(fd, 128) == 0 else {
                throw SocketError(errno)
            }
            let loop = try lock.withLock {
                guard !stopped, self.loop == nil else { throw SocketError(ECANCELED) }
                let loop = try EventLoop()
                self.loop = loop
                boundPort = localEndpoint(fd)?.port ?? 0
                return loop
            }
            self.address = address
            let watch = loop.watch(fd) { [unowned self] in accept() }
            loop.update(watch, read: true, write: false)
            listener = watch
            loop.run { [self] in tick() }
        } catch {
            close(fd)
            throw error
        }
    }

    /// Closes the port and every connection. The server cannot be started again.
    public func stop() {
        let loop = lock.withLock { () -> EventLoop? in
            defer { stopped = true }
            return stopped ? nil : self.loop
        }
        lookups.cancelAllOperations()
        guard let loop else { return }
        loop.post { [self] in
            loop.stop()
            connections = [:]
            lock.withLock { counters.connections = 0 }
        }
        loop.waitUntilEnded(timeout: 2)
    }

    // MARK: On the loop's thread

    var events: EventLoop { loop! }

    /// A connection wants to be checked at `time`.
    func check(at time: TimeInterval) { checkAt = min(checkAt, time) }

    func deviceOpened(_ address: IPAddress) { lock.withLock { devices.opened(address, now: monotonicTime()) } }

    /// False for a device too many.
    func deviceRequested(_ address: IPAddress) -> Bool {
        lock.withLock {
            devices.requested(address, now: monotonicTime(), linger: limits.deviceLinger, limit: limits.devices)
        }
    }

    func ended(_ connection: SocksConnection, loggedIn: Bool) {
        guard connections.removeValue(forKey: ObjectIdentifier(connection)) != nil else { return }
        if connections.isEmpty { checkAt = .infinity }
        lock.withLock {
            counters.connections = connections.count
            if loggedIn { devices.closed(connection.peer, now: monotonicTime()) }
        }
    }

    /// Looks up `name` elsewhere and comes back with the addresses that are allowed,
    /// or nil when there is no such name.
    func addresses(of name: String, then: @escaping @Sendable ([IPAddress]?) -> Void) {
        let (loop, targets, resolver) = (events, targets, resolver)
        lookups.addOperation {
            // Connections use the very addresses that were checked here. Looking the
            // name up a second time could give a different, forbidden answer.
            let allowed = (try? resolver(name))?.filter { targets.allows($0) }
            let missing = allowed == nil
            loop.post { then(missing ? nil : allowed) }
        }
    }

    private func accept() {
        for _ in 0..<64 {
            var storage = sockaddr_storage()
            var length = socklen_t(MemoryLayout<sockaddr_storage>.size)
            let fd = withUnsafeMutablePointer(to: &storage) {
                $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.accept(listener!.fd, $0, &length) }
            }
            guard fd >= 0 else {
                if errno == EINTR || errno == ECONNABORTED { continue }
                if errno != EWOULDBLOCK { // for example out of file descriptors; let some go
                    events.update(listener!, read: false, write: false)
                    listenAgainAt = monotonicTime() + 0.05
                }
                return
            }
            guard let peer = Endpoint(storage)?.address, peers(peer), connections.count < limits.connections,
                  connections.values.lazy.filter(\.isHandshaking).count < limits.handshakes
            else {
                close(fd)
                continue
            }
            prepare(fd)
            setOption(fd, IPPROTO_TCP, TCP_NODELAY, 1)
            let connection = SocksConnection(server: self, client: fd, peer: peer)
            connections[ObjectIdentifier(connection)] = connection
            check(at: connection.due)
            lock.withLock { counters.connections = connections.count }
        }
    }

    /// Does what is due. Returns the seconds until something is again, or nil when only
    /// a socket can bring something new. So the phone can sleep while nobody loads anything.
    func tick() -> TimeInterval? {
        let now = monotonicTime()
        if now >= listenAgainAt, let listener {
            listenAgainAt = .infinity
            events.update(listener, read: true, write: false)
        }
        if now >= checkAt {
            for connection in Array(connections.values) { connection.check(now) }
            checkAt = connections.values.map(\.due).min() ?? .infinity
        }
        let (changed, until) = lock.withLock { (devices.changed(now: now, linger: limits.deviceLinger), devices.until) }
        if changed { devicesChanged?() }
        let next = min(listenAgainAt, checkAt, until)
        return next == .infinity ? nil : max(next - now, 0)
    }
}

/// Counts the distinct devices that use the proxy. A device counts from its first
/// request on: a computer that is only looking for the phone connects too, but asks for
/// nothing. It stays in the count for a while after its last connection of any kind,
/// because browsers open and close them all the time.
struct Devices {
    private struct Entry {
        var open = 0
        var seen: TimeInterval = 0
        var used = false
    }

    private var entries: [IPAddress: Entry] = [:]
    private var touched = false
    private var last = 0
    /// When the next device is forgotten, if nothing else happens.
    private(set) var until = TimeInterval.infinity

    mutating func opened(_ address: IPAddress, now: TimeInterval) {
        entries[address, default: Entry()].open += 1
        entries[address]?.seen = now
        touched = true
    }

    /// Comes between `opened` and `closed`. Returns false for a device too many.
    mutating func requested(_ address: IPAddress, now: TimeInterval, linger: TimeInterval, limit: Int = .max) -> Bool {
        guard let entry = entries[address] else { return false }
        guard entry.used || count(now: now, linger: linger) < limit else { return false }
        entries[address]?.used = true
        touched = true
        return true
    }

    mutating func closed(_ address: IPAddress, now: TimeInterval) {
        entries[address]?.open -= 1
        entries[address]?.seen = now
        touched = true
    }

    mutating func count(now: TimeInterval, linger: TimeInterval) -> Int {
        entries = entries.filter { $0.value.open > 0 || now - $0.value.seen < linger }
        return entries.values.filter(\.used).count
    }

    /// Whether the count is another one than at the last call.
    mutating func changed(now: TimeInterval, linger: TimeInterval) -> Bool {
        guard touched || now >= until else { return false }
        touched = false
        let before = last
        last = count(now: now, linger: linger)
        until = entries.values.filter { $0.open == 0 }.map { $0.seen + linger }.min() ?? .infinity
        return last != before
    }
}

/// Asks the system. On a mobile network that only has IPv6 this also turns an IPv4
/// address into one that works there.
public let systemResolver: Resolver = { name in
    var hints = addrinfo()
    hints.ai_socktype = SOCK_STREAM
    hints.ai_flags = AI_DEFAULT
    var list: UnsafeMutablePointer<addrinfo>?
    guard getaddrinfo(name, nil, &hints, &list) == 0 else { throw SocketError(ENOENT) }
    defer { freeaddrinfo(list) }
    var found: [IPAddress] = []
    for entry in sequence(first: list, next: { $0?.pointee.ai_next }) {
        guard let info = entry?.pointee, let address = info.ai_addr else { continue }
        var storage = sockaddr_storage()
        memcpy(&storage, address, Int(info.ai_addrlen))
        if let ip = Endpoint(storage)?.address, !found.contains(ip) { found.append(ip) }
    }
    return found
}
