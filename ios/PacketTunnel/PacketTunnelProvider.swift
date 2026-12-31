// PacketTunnelProvider.swift — the iOS connect-mode network extension.
//
// An iOS app cannot open a TUN directly; it must ship a Packet Tunnel
// Provider extension. The extension sets the tunnel's IP/DNS/routes and then
// hands packets to an engine. The engine for this project is hev-socks5-tunnel
// (C, builds an xcframework — see /heiher/hev-socks5-tunnel build-apple.sh).
//
// Status: SKELETON. The tunnel network settings are real; packet processing is
// TODO(agent) and requires the xcframework + a bridging header.
//
// TODO(agent):
//   1. Add hev-socks5-tunnel.xcframework to the extension target, call
//      hev_socks5_tunnel_main_from_str(config, len, tun_fd) on a background
//      queue and hev_socks5_tunnel_quit() in stopTunnel.
//   2. Read socks host/port from NETunnelProviderProtocol.providerConfiguration
//      (set by the app when it starts the tunnel).
//   3. Relay the per-app message channel (handleAppMessage) for stats.

import Foundation
import NetworkExtension
import Network

final class PacketTunnelProvider: NEPacketTunnelProvider {

    private let queue = DispatchQueue(label: "com.dragonuncaged.tetherutility.tunnel")
    private var engineStarted = false

    // MARK: - Lifecycle

    override func startTunnel(options: [String: NSObject]?,
                              completionHandler: @escaping (Error?) -> Void) {
        guard let proto = protocolConfiguration as? NETunnelProviderProtocol,
              let cfg = proto.providerConfiguration else {
            completionHandler(TunnelError("no provider configuration"))
            return
        }
        let host = (cfg["socksHost"] as? String) ?? ""
        let port = (cfg["socksPort"] as? Int) ?? 1080
        guard !host.isEmpty else {
            completionHandler(TunnelError("socksHost missing"))
            return
        }

        let settings = buildSettings(host: host, port: port)
        setTunnelNetworkSettings(settings) { [weak self] error in
            if let error = error {
                completionHandler(error)
                return
            }
            guard let self = self else { return }
            self.startEngine(host: host, port: port)
            completionHandler(nil)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason,
                             completionHandler: @escaping () -> Void) {
        queue.async {
            self.stopEngine()
            completionHandler()
        }
    }

    // App -> extension message channel (e.g. "stats").
    override func handleAppMessage(_ messageData: Data,
                                   completionHandler: ((Data?) -> Void)?) {
        if let text = String(data: messageData, encoding: .utf8), text == "stats" {
            let json = "{\"up\":0,\"down\":0}" // TODO(agent): real counters
            completionHandler?(json.data(using: .utf8))
            return
        }
        completionHandler?(nil)
    }

    // MARK: - Settings

    private func buildSettings(host: String, port: Int) -> NEPacketTunnelNetworkSettings {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: host)

        let ipv4 = NEIPv4Settings(addresses: ["10.0.0.1"], subnetMasks: ["255.255.255.255"])
        ipv4.includedRoutes = [NEIPv4Route.default()]
        // The sharing phone is reachable on the local Wi-Fi: keep it out of the
        // tunnel (mirrors the desktop "PHONE_IP/32 -> direct" rule).
        ipv4.excludedRoutes = [NEIPv4Route(destinationAddress: host, subnetMask: "255.255.255.255")]
        settings.ipv4Settings = ipv4

        settings.dnsSettings = NEDNSSettings(servers: ["1.1.1.1"])
        settings.dnsSettings?.matchDomains = [""] // all domains -> tunnel DNS

        settings.mtu = 1500
        return settings
    }

    // MARK: - Engine (TODO)

    private func startEngine(host: String, port: Int) {
        // TODO(agent): write the hev-socks5-tunnel YAML:
        //   tunnel: { mtu: 1500, ipv4: 10.0.0.1, dns-hijack: ['1.1.1.1:53'] }
        //   socks5: { port: <port>, address: <host>, udp: 'udp' }
        // then call hev_socks5_tunnel_main_from_str(..., packetFlow) (a C call
        // that blocks: run it on self.queue).
        queue.async { self.engineStarted = true }
        NSLog("Tether Utility tunnel: settings applied, engine TODO (host=%@ port=%d)", host, port)
    }

    private func stopEngine() {
        // TODO(agent): hev_socks5_tunnel_quit(); engineStarted = false
        engineStarted = false
    }

    private struct TunnelError: LocalizedError {
        let message: String
        init(_ m: String) { message = m }
        var errorDescription: String? { message }
    }
}
