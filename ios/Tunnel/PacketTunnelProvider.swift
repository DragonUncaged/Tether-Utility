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
    // All below belongs to the queue.
    private var connection: (details: ConnectDetails, link: Link)?
    private var engine: TunnelEngine?
    private var session: ShareSession?

    override func startTunnel(
        options: [String: NSObject]?, completionHandler: @escaping @Sendable ((any Error)?) -> Void
    ) {
        let saved = (protocolConfiguration as? NETunnelProviderProtocol)?.providerConfiguration
        let mode = (saved?[TunnelKeys.mode] as? String).flatMap(TunnelMode.init) ?? .connect
        let details = options?[TunnelKeys.details] as? Data
        let done: @Sendable ((any Error)?) -> Void = { error in
            LastFailure().value = error.flatMap(TunnelFailure.init)
            completionHandler(error)
        }
        queue.async { [self] in
            switch mode {
            case .connect: connect(details, done)
            case .share: share(done)
            }
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping @Sendable () -> Void) {
        queue.async { [self] in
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
                let traffic = engine?.traffic ?? .init()
                let failure = engine == nil ? TunnelFailure.engineFailed : nil
                // Waits for the phone, so not on the queue.
                DispatchQueue.global().async {
                    let problem = failure ?? connection.details.check(over: connection.link.index, timeout: 3)
                    let status = TunnelStatus.connected(traffic: traffic, problem: problem)
                    completionHandler?(try? JSONEncoder().encode(status))
                }
            } else {
                completionHandler?(nil)
            }
        }
    }

    // MARK: Connecting to a sharing phone

    private func connect(_ data: Data?, _ done: @escaping @Sendable ((any Error)?) -> Void) {
        guard let data, let details = try? JSONDecoder().decode(ConnectDetails.self, from: data) else {
            return done(TunnelFailure.missingDetails)
        }
        guard let phone = IPAddress(details.host), let link = Link.toPhone(phone, Interface.current()) else {
            return done(TunnelFailure.notOnPhonesNetwork)
        }
        // Before anything changes, so that a typing mistake does not cost the connection.
        if let failure = details.check(over: link.index) { return done(failure) }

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
    private func share(_ done: @escaping @Sendable ((any Error)?) -> Void) {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        let ipv4 = NEIPv4Settings(addresses: [TunnelEngine.address], subnetMasks: ["255.255.255.255"])
        ipv4.includedRoutes = []
        settings.ipv4Settings = ipv4
        setTunnelNetworkSettings(settings) { [self] error in
            queue.async { [self] in
                if let error { return done(error) }
                let session = ShareSession(port: 1080)
                session.start()
                self.session = session
                done(nil)
            }
        }
    }
}
