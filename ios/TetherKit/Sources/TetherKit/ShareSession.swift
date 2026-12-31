import Foundation

/// Shares this iPhone's connection for as long as it lives. It waits for the
/// Personal Hotspot, listens there and nowhere else, and starts again with the same
/// login when the hotspot goes and comes back: iOS takes it down whenever the last
/// device leaves.
public final class ShareSession: @unchecked Sendable {
    public let login: Credentials
    private let port: Int
    private let hotspot: @Sendable () -> Link?
    private let makeServer: @Sendable (Credentials, Link) -> SocksServer
    private let queue = DispatchQueue(label: "share")
    private var timer: (any DispatchSourceTimer)?
    private var link: Link?
    private var server: SocksServer?
    private var portTaken = false
    private var earlier = ShareStats() // what former servers of this session carried

    public convenience init(port: Int) {
        self.init(port: port, hotspot: { Link.hotspot(Interface.current()) }) { login, link in
            SocksServer(
                credentials: login,
                targets: .internetOnly { Interface.current().flatMap(\.subnets) },
                peers: { $0 != link.subnet.address && link.subnet.contains($0) }
            )
        }
    }

    init(
        port: Int, hotspot: @escaping @Sendable () -> Link?,
        makeServer: @escaping @Sendable (Credentials, Link) -> SocksServer
    ) {
        login = .generate()
        self.port = port
        self.hotspot = hotspot
        self.makeServer = makeServer
    }

    public func start(every interval: TimeInterval = 2) {
        queue.sync {
            guard timer == nil else { return }
            let timer = DispatchSource.makeTimerSource(queue: queue)
            timer.schedule(deadline: .now(), repeating: interval, leeway: .milliseconds(200))
            timer.setEventHandler { [weak self] in self?.look() }
            timer.activate()
            self.timer = timer
        }
    }

    public func stop() {
        queue.sync {
            timer?.cancel()
            timer = nil
            end()
        }
    }

    public var status: ShareStatus {
        queue.sync {
            var stats = server?.stats ?? ShareStats()
            stats.bytesUp += earlier.bytesUp
            stats.bytesDown += earlier.bytesDown
            return ShareStatus(
                phase: server != nil ? .sharing : portTaken ? .portTaken : .waitingForHotspot,
                host: link?.subnet.address.description ?? Link.usualHotspotAddress,
                port: port, login: login, stats: stats
            )
        }
    }

    private func look() {
        let now = hotspot()
        if now == link, server?.isRunning == true || now == nil { return }
        end()
        link = now
        guard let now else { return }
        let server = makeServer(login, now)
        do {
            try server.start(address: now.subnet.address, port: UInt16(port), interface: now.index)
            self.server = server
        } catch { // tried again at the next look
            portTaken = (error as? SocketError)?.code == EADDRINUSE
            server.stop()
        }
    }

    private func end() {
        if let server {
            server.stop()
            earlier.bytesUp += server.stats.bytesUp
            earlier.bytesDown += server.stats.bytesDown
        }
        server = nil
        link = nil
        portTaken = false
    }
}

public struct ShareStatus: Equatable, Codable, Sendable {
    public enum Phase: String, Codable, Sendable { case waitingForHotspot, sharing, portTaken }

    public var phase: Phase
    public var host: String
    public var port: Int
    public var login: Credentials
    public var stats: ShareStats
}

/// What the extension is doing. The app asks for it while it is on screen.
public enum TunnelStatus: Equatable, Codable, Sendable {
    /// `problem` is what is wrong with the phone right now, if anything.
    case connected(traffic: TunnelEngine.Traffic, problem: Int?)
    case sharing(ShareStatus)
}

/// How the app and the extension name things to each other.
public enum TunnelKeys {
    public static let mode = "mode"
    public static let share = "share"
    public static let connect = "connect"
    public static let port = "port"
    public static let details = "details"
}
