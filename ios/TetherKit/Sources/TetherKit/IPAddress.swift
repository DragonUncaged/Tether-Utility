import Darwin

/// An IPv4 or IPv6 address. IPv4 inside IPv6 (::ffff:1.2.3.4) becomes plain IPv4,
/// so no rule can be avoided by writing an address differently.
public struct IPAddress: Hashable, Sendable, CustomStringConvertible {
    /// 4 or 16 bytes in network order.
    public let bytes: [UInt8]

    public var isIPv4: Bool { bytes.count == 4 }

    public init?(bytes: [UInt8]) {
        switch bytes.count {
        case 4: self.bytes = bytes
        case 16:
            let mapped = bytes[..<10].allSatisfy { $0 == 0 } && bytes[10] == 0xFF && bytes[11] == 0xFF
            self.bytes = mapped ? Array(bytes[12...]) : bytes
        default: return nil
        }
    }

    /// Only for literals; never looks up a name.
    public init?(_ text: String) {
        var v4 = in_addr()
        var v6 = in6_addr()
        if inet_pton(AF_INET, text, &v4) == 1 {
            self.init(bytes: withUnsafeBytes(of: v4) { Array($0) })
        } else if inet_pton(AF_INET6, text, &v6) == 1 {
            self.init(bytes: withUnsafeBytes(of: v6) { Array($0) })
        } else {
            return nil
        }
    }

    public var description: String {
        var text = [CChar](repeating: 0, count: Int(INET6_ADDRSTRLEN))
        inet_ntop(isIPv4 ? AF_INET : AF_INET6, bytes, &text, socklen_t(text.count))
        return String(decoding: text.prefix { $0 != 0 }.map { UInt8(bitPattern: $0) }, as: UTF8.self)
    }
}

/// An address together with the size of the network it is in.
public struct Subnet: Hashable, Sendable {
    public let address: IPAddress
    public let prefix: Int

    public init(_ address: IPAddress, prefix: Int) {
        self.address = address
        self.prefix = prefix
    }

    /// Parses "10.0.0.0/8".
    init(_ text: String) {
        let parts = text.split(separator: "/")
        self.init(IPAddress(String(parts[0]))!, prefix: Int(parts[1])!)
    }

    public func contains(_ other: IPAddress) -> Bool {
        guard address.bytes.count == other.bytes.count else { return false }
        for i in address.bytes.indices {
            let bits = min(max(prefix - i * 8, 0), 8)
            let mask = UInt8(truncatingIfNeeded: 0xFF << (8 - bits))
            if (address.bytes[i] ^ other.bytes[i]) & mask != 0 { return false }
        }
        return true
    }
}

/// An address and a port, in the forms the socket calls and SOCKS5 want.
struct Endpoint: Hashable {
    var address: IPAddress
    var port: UInt16

    init(_ address: IPAddress, _ port: UInt16) {
        self.address = address
        self.port = port
    }

    init?(_ storage: sockaddr_storage) {
        var storage = storage
        let family = Int32(storage.ss_family)
        let parsed: (IPAddress?, UInt16)? = withUnsafePointer(to: &storage) { p in
            switch family {
            case AF_INET:
                p.withMemoryRebound(to: sockaddr_in.self, capacity: 1) {
                    (IPAddress(bytes: withUnsafeBytes(of: $0.pointee.sin_addr) { Array($0) }), $0.pointee.sin_port)
                }
            case AF_INET6:
                p.withMemoryRebound(to: sockaddr_in6.self, capacity: 1) {
                    (IPAddress(bytes: withUnsafeBytes(of: $0.pointee.sin6_addr) { Array($0) }), $0.pointee.sin6_port)
                }
            default: nil
            }
        }
        guard let parsed, let address = parsed.0 else { return nil }
        self.init(address, UInt16(bigEndian: parsed.1))
    }

    /// Calls `body` with a socket address. `mapped` writes IPv4 for a socket that
    /// speaks both versions.
    func withSockaddr<T>(mapped: Bool = false, _ body: (UnsafePointer<sockaddr>, socklen_t) -> T) -> T {
        if address.isIPv4, !mapped {
            var sin = sockaddr_in()
            sin.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
            sin.sin_family = sa_family_t(AF_INET)
            sin.sin_port = port.bigEndian
            withUnsafeMutableBytes(of: &sin.sin_addr) { $0.copyBytes(from: address.bytes) }
            return withUnsafePointer(to: &sin) {
                $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { body($0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
            }
        }
        var sin6 = sockaddr_in6()
        sin6.sin6_len = UInt8(MemoryLayout<sockaddr_in6>.size)
        sin6.sin6_family = sa_family_t(AF_INET6)
        sin6.sin6_port = port.bigEndian
        let bytes = address.isIPv4 ? [UInt8](repeating: 0, count: 10) + [0xFF, 0xFF] + address.bytes : address.bytes
        withUnsafeMutableBytes(of: &sin6.sin6_addr) { $0.copyBytes(from: bytes) }
        return withUnsafePointer(to: &sin6) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { body($0, socklen_t(MemoryLayout<sockaddr_in6>.size)) }
        }
    }

    /// ATYP, address and port as they appear in SOCKS5 replies and UDP headers.
    var socks: [UInt8] {
        [address.isIPv4 ? 1 : 4] + address.bytes + [UInt8(port >> 8), UInt8(port & 0xFF)]
    }
}
