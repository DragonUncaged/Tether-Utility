import Darwin
import Network

/// One of this device's network interfaces, as it is now.
public struct Interface: Equatable, Sendable {
    public var name: String
    public var index: UInt32
    public var subnets: [Subnet]

    public init(name: String, index: UInt32, subnets: [Subnet]) {
        self.name = name
        self.index = index
        self.subnets = subnets
    }

    /// Every interface that is up and has an address.
    public static func current() -> [Interface] {
        var list: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&list) == 0 else { return [] }
        defer { freeifaddrs(list) }
        var found: [Interface] = []
        for entry in sequence(first: list, next: { $0?.pointee.ifa_next }) {
            guard let item = entry?.pointee, item.ifa_flags & UInt32(IFF_UP) != 0,
                  let address = Self.endpoint(item.ifa_addr)?.address else { continue }
            let mask = Self.maskBits(item.ifa_netmask, bytes: address.bytes.count)
            let subnet = Subnet(address, prefix: mask)
            let name = String(cString: item.ifa_name)
            if let i = found.firstIndex(where: { $0.name == name }) {
                found[i].subnets.append(subnet)
            } else {
                found.append(Interface(name: name, index: if_nametoindex(name), subnets: [subnet]))
            }
        }
        return found
    }

    private static func endpoint(_ address: UnsafeMutablePointer<sockaddr>?) -> Endpoint? {
        guard let address else { return nil }
        var storage = sockaddr_storage()
        memcpy(&storage, address, min(Int(address.pointee.sa_len), MemoryLayout<sockaddr_storage>.size))
        return Endpoint(storage)
    }

    /// The kernel shortens netmasks and leaves their family out, so count bits.
    private static func maskBits(_ mask: UnsafeMutablePointer<sockaddr>?, bytes: Int) -> Int {
        guard let mask else { return bytes * 8 }
        let offset = bytes == 4 ? 4 : 8 // where the address starts in sockaddr_in and sockaddr_in6
        let raw = UnsafeRawPointer(mask).assumingMemoryBound(to: UInt8.self)
        let end = min(Int(mask.pointee.sa_len), offset + bytes)
        guard end > offset else { return 0 }
        return (offset..<end).reduce(0) { $0 + raw[$1].nonzeroBitCount }
    }
}

/// A network this device shares or has joined: the interface and its own address there.
public struct Link: Equatable, Sendable {
    public var interface: String
    public var index: UInt32
    public var subnet: Subnet
}

private let privateRanges = ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"].map { Subnet($0) }

extension Link {
    /// The address iPhones use on their own hotspot. Shown until the hotspot is up,
    /// which is only once somebody has joined it.
    public static let usualHotspotAddress = "172.20.10.1"

    /// The iPhone's Personal Hotspot, whatever it is shared over (Wi-Fi, USB,
    /// Bluetooth). iOS puts it on a "bridge" interface with a private address.
    /// Everything else, mobile data above all, never qualifies.
    public static func hotspot(_ interfaces: [Interface]) -> Link? {
        for i in interfaces where i.name.hasPrefix("bridge") {
            if let subnet = i.subnets.first(where: { s in privateRanges.contains { $0.contains(s.address) } }) {
                return Link(interface: i.name, index: i.index, subnet: subnet)
            }
        }
        return nil
    }

    /// Where a sharing phone would be: the router of the Wi-Fi this device has joined.
    /// On a phone's hotspot that is the phone itself. Nil without Wi-Fi.
    public static func router(of wifi: NWPath, _ interfaces: [Interface]) -> IPAddress? {
        router(among: wifi.gateways.compactMap { gateway in
            guard case let .hostPort(.ipv4(address), _) = gateway else { return nil }
            return IPAddress(bytes: Array(address.rawValue))
        }, interfaces)
    }

    static func router(among gateways: [IPAddress], _ interfaces: [Interface]) -> IPAddress? {
        gateways.first { $0.isIPv4 && toPhone($0, interfaces) != nil }
    }

    /// The Wi-Fi or cable network that `phone` is on. The tunnel may talk to the
    /// phone over this one only, so a login never leaves over mobile data.
    public static func toPhone(_ phone: IPAddress, _ interfaces: [Interface]) -> Link? {
        for i in interfaces where i.name.hasPrefix("en") {
            if let subnet = i.subnets.first(where: { $0.address != phone && $0.contains(phone) }) {
                return Link(interface: i.name, index: i.index, subnet: subnet)
            }
        }
        return nil
    }
}
