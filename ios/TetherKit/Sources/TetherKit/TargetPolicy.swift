import Foundation

/// Decides which addresses a connected computer may reach through the phone.
///
/// The public internet only. The phone itself, everything on its local networks
/// and every private range are refused, so the proxy is no way into the phone's
/// own services, a home network or a company VPN. The Android app has the same
/// rules in TargetPolicy.kt.
public struct TargetPolicy: Sendable {
    let allows: @Sendable (IPAddress) -> Bool

    init(allows: @escaping @Sendable (IPAddress) -> Bool) { self.allows = allows }

    /// `localNetworks` is asked every time, because networks come and go.
    public static func internetOnly(localNetworks: @escaping @Sendable () -> [Subnet]) -> TargetPolicy {
        TargetPolicy { isPublic($0, localNetworks) }
    }

    private static func isPublic(_ target: IPAddress, _ localNetworks: () -> [Subnet]) -> Bool {
        if blocked.contains(where: { $0.contains(target) }) { return false }
        // These carry an IPv4 address inside. What counts is where that leads.
        if nat64.contains(target) { return isPublic(IPAddress(bytes: Array(target.bytes[12...]))!, localNetworks) }
        if sixToFour.contains(target) { return isPublic(IPAddress(bytes: Array(target.bytes[2..<6]))!, localNetworks) }
        // A VPN may claim the whole internet as one network. That is not "local".
        return !localNetworks().contains { $0.prefix >= (target.isIPv4 ? 8 : 48) && $0.contains(target) }
    }

    private static let blocked = [
        "0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
        "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4",
        "::/96", "64:ff9b:1::/48", "fc00::/7", "fe80::/10", "fec0::/10", "ff00::/8",
    ].map { Subnet($0) }
    private static let nat64 = Subnet("64:ff9b::/96")
    private static let sixToFour = Subnet("2002::/16")
}

/// The networks this device is part of, for `TargetPolicy.internetOnly`. Remembered for
/// 2 seconds, as in the Android app.
final class LocalNetworks: @unchecked Sendable {
    private let keep: TimeInterval
    private let list: @Sendable () -> [Subnet]
    private let lock = NSLock()
    private var known: (at: TimeInterval, subnets: [Subnet])? // guarded by lock

    init(keep: TimeInterval = 2, list: @escaping @Sendable () -> [Subnet]) {
        self.keep = keep
        self.list = list
    }

    var subnets: [Subnet] {
        lock.withLock {
            let now = monotonicTime()
            if let known, now - known.at < keep { return known.subnets }
            let subnets = list()
            known = subnets.isEmpty ? nil : (now, subnets)
            return subnets
        }
    }
}
