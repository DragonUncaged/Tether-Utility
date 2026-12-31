import Foundation

/// Shares this iPhone's connection for as long as it lives. It waits for the
/// Personal Hotspot, listens there and nowhere else, and starts again with the same
/// login when the hotspot goes and comes back: iOS takes it down whenever the last
/// device leaves.
public final class ShareSession: @unchecked Sendable {
    /// Nil when devices need none.
    public let login: Credentials?
    private let ports: [Int]
    private let limit: Int?
    private let hotspot: @Sendable () -> Link?
    private let makeServer: @Sendable (Credentials?, Link) -> SocksServer
    private let changed: @Sendable () -> Void
    private let queue = DispatchQueue(label: "share")
    // All below belongs to the queue.
    private var events: NetworkEvents?
    private var retry: DispatchWorkItem?
    private var retryAfter: TimeInterval = 2
    private var link: Link?
    private var server: SocksServer?
    private var portsTaken = false

    /// Shares on the first of `ports` that is free, with at most `limit` devices at the
    /// same time. `changed` is called whenever `status` may be another one.
    public convenience init(ports: [Int], login: Credentials?, limit: Int?, changed: @escaping @Sendable () -> Void) {
        let networks = LocalNetworks { Interface.current().flatMap(\.subnets) }
        var limits = SocksLimits()
        limits.devices = limit ?? .max
        self.init(
            ports: ports, login: login, limit: limit, hotspot: { Link.hotspot(Interface.current()) }, changed: changed
        ) { [limits] login, link in
            SocksServer(
                credentials: login,
                targets: .internetOnly { networks.subnets },
                peers: { $0 != link.subnet.address && link.subnet.contains($0) },
                limits: limits
            )
        }
    }

    init(
        ports: [Int], login: Credentials?, limit: Int? = nil, hotspot: @escaping @Sendable () -> Link?,
        changed: @escaping @Sendable () -> Void = {},
        makeServer: @escaping @Sendable (Credentials?, Link) -> SocksServer
    ) {
        self.login = login
        self.ports = ports
        self.limit = limit
        self.hotspot = hotspot
        self.changed = changed
        self.makeServer = makeServer
    }

    /// Looks for the hotspot now and whenever a network of this iPhone changes. Only
    /// while all ports are taken it also tries again every `retryAfter` seconds.
    public func start(retryAfter: TimeInterval = 2) throws {
        try queue.sync {
            guard events == nil else { return }
            self.retryAfter = retryAfter
            events = try NetworkEvents(on: queue) { [weak self] in self?.look() }
            look()
        }
    }

    public func stop() {
        queue.sync {
            events = nil
            end()
        }
    }

    public var status: ShareStatus {
        queue.sync {
            ShareStatus(
                phase: phase, host: link?.subnet.address.description ?? Link.usualHotspotAddress,
                port: server?.port ?? ports[0], login: login, limit: limit, stats: server?.stats ?? ShareStats()
            )
        }
    }

    private var phase: ShareStatus.Phase { server != nil ? .sharing : portsTaken ? .portsTaken : .waitingForHotspot }

    /// The same as when a network changes.
    func lookNow() { queue.sync { look() } }

    private func look() {
        let now = hotspot()
        if now == link, server != nil || now == nil { return }
        let before = (phase, link)
        defer { if before != (phase, link) { changed() } }
        end()
        link = now
        guard let now else { return }
        for port in ports {
            let server = makeServer(login, now)
            server.devicesChanged = changed
            do {
                try server.start(address: now.subnet.address, port: UInt16(port), interface: now.index)
                self.server = server
                portsTaken = false
                return
            } catch {
                server.stop()
                portsTaken = (error as? SocketError)?.code == EADDRINUSE
                if !portsTaken { break }
            }
        }
        let again = DispatchWorkItem { [weak self] in self?.look() }
        retry = again
        queue.asyncAfter(deadline: .now() + retryAfter, execute: again)
    }

    private func end() {
        retry?.cancel()
        retry = nil
        server?.stop()
        server = nil
        link = nil
        portsTaken = false
    }
}

/// Tells when an interface or an address of this device comes or goes. The kernel says
/// so on a routing socket, which a VPN extension may open too.
final class NetworkEvents {
    /// RTM_NEWADDR, RTM_DELADDR and RTM_IFINFO of <net/route.h>, a header that the SDK of
    /// the iPhone does not have.
    private static let aboutAddresses: Set<UInt8> = [0xc, 0xd, 0xe]
    private let source: any DispatchSourceRead

    convenience init(on queue: DispatchQueue, _ changed: @escaping @Sendable () -> Void) throws {
        try self.init(makeSocket(PF_ROUTE, SOCK_RAW), on: queue, changed)
    }

    /// Takes over `fd`.
    init(_ fd: Int32, on queue: DispatchQueue, _ changed: @escaping @Sendable () -> Void) {
        source = DispatchSource.makeReadSource(fileDescriptor: fd, queue: queue)
        source.setEventHandler { if Self.isAboutAddresses(fd) { changed() } }
        source.setCancelHandler { close(fd) }
        source.activate()
    }

    deinit { source.cancel() }

    /// Reads all there is. Most messages are about single routes, and there are many.
    private static func isAboutAddresses(_ fd: Int32) -> Bool {
        var (found, message) = (false, [UInt8](repeating: 0, count: 2048))
        while true {
            let count = recv(fd, &message, message.count, 0)
            if count < 0, errno == ENOBUFS { found = true; continue } // some were lost
            guard count > 0 else { return found }
            // Every message starts with its length, a version and the type.
            if count > 3, aboutAddresses.contains(message[3]) { found = true }
        }
    }
}

public struct ShareStatus: Equatable, Codable, Sendable {
    public enum Phase: String, Codable, Sendable { case waitingForHotspot, sharing, portsTaken }

    public var phase: Phase
    public var host: String
    public var port: Int
    public var login: Credentials?
    /// How many devices may use it at the same time, if there is a limit.
    public var limit: Int?
    public var stats: ShareStats
}
