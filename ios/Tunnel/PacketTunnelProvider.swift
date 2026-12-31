import HevSocks5Tunnel
import NetworkExtension
import TetherKit

/// Runs in the background for as long as iOS shows "VPN": as the tunnel to a sharing
/// phone, or to share this iPhone's own connection.
final class PacketTunnelProvider: NEPacketTunnelProvider, @unchecked Sendable {
    private static let library = TunnelEngine.Library(
        run: { hev_socks5_tunnel_main_from_str($0, UInt32($0.count), $1) },
        quit: { hev_socks5_tunnel_quit() }
    )

    private let queue = DispatchQueue(label: "provider")
    private let signal = StatusSignal()
    // All below belongs to the queue.
    private var connection: (details: ConnectDetails, link: Link)?
    private var engine: TunnelEngine? {
        didSet { if (engine == nil) != (oldValue == nil) { signal.post() } }
    }
    private var session: ShareSession?
    /// Which start this is. A stop counts too, so what an earlier start still waits for
    /// comes to nothing.
    private var attempt = 0

    override func startTunnel(
        options: [String: NSObject]?, completionHandler: @escaping @Sendable ((any Error)?) -> Void
    ) {
        let request = (options?[TunnelKeys.request] as? Data).flatMap {
            try? JSONDecoder().decode(TunnelRequest.self, from: $0)
        }
        let done: @Sendable ((any Error)?) -> Void = { error in
            LastFailure().value = error.flatMap(TunnelFailure.init)
            completionHandler(error)
        }
        queue.async { [self] in
            attempt += 1
            switch request {
            case let .connect(details): connect(details, attempt, done)
            case let .share(login, limit): share(login, limit, attempt, done)
            case nil: done(TunnelFailure.missingDetails)
            }
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping @Sendable () -> Void) {
        queue.async { [self] in
            attempt += 1
            connection = nil
            engine?.stop()
            engine = nil
            session?.stop()
            session = nil
            completionHandler()
        }
    }

    /// The app asks how things are. What it sends does not matter.
    override func handleAppMessage(_ messageData: Data, completionHandler: (@Sendable (Data?) -> Void)?) {
        queue.async { [self] in
            if let session {
                completionHandler?(try? JSONEncoder().encode(TunnelStatus.sharing(session.status)))
            } else if let connection {
                let failure = engine == nil ? TunnelFailure.engineFailed : nil
                // Waits for the phone, so not on the queue.
                DispatchQueue.global().async {
                    let details = connection.details
                    let problem = failure ?? details.check(over: connection.link.index, timeout: 3)
                    let status = ConnectionStatus(host: details.host, port: details.port, problem: problem)
                    completionHandler?(try? JSONEncoder().encode(TunnelStatus.connected(status)))
                }
            } else {
                completionHandler?(nil)
            }
        }
    }

    // MARK: Connecting to a sharing phone

    private func connect(_ wanted: ConnectDetails, _ attempt: Int, _ done: @escaping @Sendable ((any Error)?) -> Void) {
        guard let phone = IPAddress(wanted.host), let link = Link.toPhone(phone, Interface.current()) else {
            return done(TunnelFailure.notOnPhonesNetwork)
        }
        // Before anything changes, so that a typing mistake does not cost the connection.
        DispatchQueue.global().async { [self] in
            let found = wanted.reach(over: link.index)
            queue.async { [self] in
                guard attempt == self.attempt else { return done(CancellationError()) }
                switch found {
                case let .success(details): bringUp(details, link, attempt, done)
                case let .failure(failure): done(failure)
                }
            }
        }
    }

    private func bringUp(
        _ details: ConnectDetails, _ link: Link, _ attempt: Int, _ done: @escaping @Sendable ((any Error)?) -> Void
    ) {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: details.host)
        settings.mtu = TunnelEngine.mtu as NSNumber
        let ipv4 = NEIPv4Settings(addresses: [TunnelEngine.address], subnetMasks: ["255.255.255.0"])
        ipv4.includedRoutes = [.default()]
        settings.ipv4Settings = ipv4
        let ipv6 = NEIPv6Settings(addresses: [TunnelEngine.ipv6Address], networkPrefixLengths: [64])
        ipv6.includedRoutes = [.default()]
        settings.ipv6Settings = ipv6
        let dns = NEDNSSettings(servers: [TunnelEngine.dnsServer])
        dns.matchDomains = [""] // every name, not only some
        settings.dnsSettings = dns

        setTunnelNetworkSettings(settings) { [self] error in
            queue.async { [self] in
                guard attempt == self.attempt else { return done(CancellationError()) }
                if let error { return done(error) }
                connection = (details, link)
                startEngine()
                guard engine != nil else {
                    connection = nil
                    return done(TunnelFailure.engineFailed)
                }
                readPackets()
                done(nil)
            }
        }
    }

    /// Should the engine ever end by itself, it starts again. Giving up would take the
    /// tunnel down and send everything over the iPhone's own connection.
    private func startEngine() {
        guard let connection else { return }
        engine = try? TunnelEngine(
            Self.library, config: connection.details.engineConfig(interface: connection.link.index),
            receive: { [weak self] packets in
                let families = packets.map { ($0.first ?? 0) >> 4 == 6 ? AF_INET6 : AF_INET }
                self?.packetFlow.writePackets(packets, withProtocols: families.map { $0 as NSNumber })
            },
            failed: { [weak self] in self?.restartEngine() }
        )
    }

    private func restartEngine() {
        queue.asyncAfter(deadline: .now() + 1) { [self] in
            guard connection != nil else { return }
            engine?.stop()
            startEngine()
            if engine == nil { restartEngine() }
        }
    }

    private func readPackets() {
        packetFlow.readPackets { [self] packets, _ in
            queue.async { [self] in
                guard connection != nil else { return }
                engine?.send(packets)
                readPackets()
            }
        }
    }

    // MARK: Sharing this iPhone's connection

    /// The tunnel carries nothing here: no routes and no DNS, so this iPhone's own
    /// traffic goes its usual way. It is only what keeps the server running.
    private func share(
        _ login: Credentials?, _ limit: Int?, _ attempt: Int, _ done: @escaping @Sendable ((any Error)?) -> Void
    ) {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        let ipv4 = NEIPv4Settings(addresses: [TunnelEngine.address], subnetMasks: ["255.255.255.255"])
        ipv4.includedRoutes = []
        settings.ipv4Settings = ipv4
        setTunnelNetworkSettings(settings) { [self] error in
            queue.async { [self] in
                guard attempt == self.attempt else { return done(CancellationError()) }
                if let error { return done(error) }
                let session = ShareSession(ports: Array(usualPorts), login: login, limit: limit) { [signal] in signal.post() }
                do { try session.start() } catch { return done(error) }
                self.session = session
                done(nil)
            }
        }
    }
}
