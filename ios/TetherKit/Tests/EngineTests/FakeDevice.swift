import Darwin
import Foundation
import HevSocks5Tunnel
@testable import TetherKit

let hev = TunnelEngine.Library(
    run: { hev_socks5_tunnel_main_from_str($0, UInt32($0.count), $1) },
    quit: { hev_socks5_tunnel_quit() }
)

struct TimedOut: Error {}

/// Plays the iPhone's own network stack: makes IP packets by hand, gives them to the
/// real engine and takes the answers apart. Just enough TCP for a network that loses
/// nothing.
final class FakeDevice: @unchecked Sendable {
    struct Segment {
        var from: Endpoint
        var isTCP: Bool
        var toPort: UInt16
        var sequence: UInt32 = 0
        var flags: UInt8 = 0
        var payload: [UInt8]
    }

    private(set) var engine: TunnelEngine!
    private let condition = NSCondition()
    private var inbox: [UInt16: [Segment]] = [:]
    private var nextPort: UInt16 = 50_000
    private var hasFailed = false
    private let sending = NSLock()

    var failed: Bool { condition.withLock { hasFailed } }

    init(_ details: ConnectDetails, interface: UInt32 = if_nametoindex("lo0"), connections: Int = 256) throws {
        engine = try TunnelEngine(
            hev, config: details.engineConfig(interface: interface, connections: connections),
            receive: { [weak self] in self?.receive($0) },
            failed: { [weak self] in self?.condition.withLock { self?.hasFailed = true } }
        )
    }

    deinit { engine?.stop() }

    func newPort() -> UInt16 {
        condition.withLock {
            nextPort += 1
            return nextPort
        }
    }

    func next(_ port: UInt16, timeout: TimeInterval = 5) throws -> Segment {
        let deadline = Date(timeIntervalSinceNow: timeout)
        condition.lock()
        defer { condition.unlock() }
        while inbox[port]?.isEmpty ?? true { if !condition.wait(until: deadline) { throw TimedOut() } }
        return inbox[port]!.removeFirst()
    }

    private func receive(_ packets: [Data]) {
        condition.withLock {
            for packet in packets {
                let p = [UInt8](packet)
                let six = p[0] >> 4 == 6
                let head = six ? 40 : Int(p[0] & 15) * 4
                let from = IPAddress(bytes: Array(six ? p[8..<24] : p[12..<16]))!
                func short(_ i: Int) -> UInt16 { UInt16(p[head + i]) << 8 | UInt16(p[head + i + 1]) }
                let isTCP = p[six ? 6 : 9] == 6
                let start = head + (isTCP ? Int(p[head + 12] >> 4) * 4 : 8)
                let end = six ? p.count : Int(p[2]) << 8 | Int(p[3])
                var segment = Segment(
                    from: Endpoint(from, short(0)), isTCP: isTCP, toPort: short(2), payload: Array(p[start..<end])
                )
                if isTCP {
                    segment.sequence = UInt32(short(4)) << 16 | UInt32(short(6))
                    segment.flags = p[head + 13]
                }
                inbox[segment.toPort, default: []].append(segment)
            }
            condition.broadcast()
        }
    }

    private static func sum(_ bytes: [UInt8]) -> UInt16 {
        var total: UInt32 = 0
        for i in stride(from: 0, to: bytes.count, by: 2) {
            total += UInt32(bytes[i]) << 8 | (i + 1 < bytes.count ? UInt32(bytes[i + 1]) : 0)
        }
        while total > 0xFFFF { total = total & 0xFFFF + total >> 16 }
        return ~UInt16(total)
    }

    private static func pair(_ value: UInt16) -> [UInt8] { [UInt8(value >> 8), UInt8(value & 255)] }
    private static func quad(_ value: UInt32) -> [UInt8] { pair(UInt16(value >> 16)) + pair(UInt16(value & 0xFFFF)) }

    private func send(_ number: UInt8, _ body: [UInt8], checksumAt: Int, to: IPAddress) {
        let own = IPAddress(to.isIPv4 ? TunnelEngine.address : TunnelEngine.ipv6Address)!.bytes
        var body = body
        let sum = Self.sum(own + to.bytes + [0, number] + Self.pair(UInt16(body.count)) + body)
        body.replaceSubrange(checksumAt..<(checksumAt + 2), with: Self.pair(sum))
        var head: [UInt8]
        if to.isIPv4 {
            head = [0x45, 0] + Self.pair(UInt16(20 + body.count)) + [0, 0, 0x40, 0, 64, number, 0, 0] + own + to.bytes
            head.replaceSubrange(10..<12, with: Self.pair(Self.sum(head)))
        } else {
            head = [0x60, 0, 0, 0] + Self.pair(UInt16(body.count)) + [number, 64] + own + to.bytes
        }
        sending.withLock { engine.send([Data(head + body)]) }
    }

    func sendUDP(_ payload: [UInt8], from port: UInt16, to: Endpoint) {
        let head = Self.pair(port) + Self.pair(to.port) + Self.pair(UInt16(8 + payload.count)) + [0, 0]
        send(17, head + payload, checksumAt: 6, to: to.address)
    }

    func sendTCP(_ flags: UInt8, _ sequence: UInt32, _ ack: UInt32, _ payload: [UInt8] = [], from: UInt16, to: Endpoint) {
        let options: [UInt8] = flags & 2 != 0 ? [2, 4, 5, 0xB4] : [] // the largest segment: 1460
        let head = Self.pair(from) + Self.pair(to.port) + Self.quad(sequence) + Self.quad(ack)
            + [UInt8(20 + options.count) << 2, flags, 0xFF, 0xFF, 0, 0, 0, 0] + options
        send(6, head + payload, checksumAt: 16, to: to.address)
    }

    /// Asks the tunnel's DNS server and returns the whole answer.
    func ask(_ name: String, type: UInt8 = 1) throws -> [UInt8] {
        let port = newPort()
        let labels = name.split(separator: ".").flatMap { [UInt8($0.utf8.count)] + $0.utf8 }
        sendUDP(
            [0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0] + labels + [0, 0, type, 0, 1],
            from: port, to: Endpoint(IPAddress(TunnelEngine.dnsServer)!, 53)
        )
        return try next(port).payload
    }

    func lookUp(_ name: String) throws -> IPAddress { IPAddress(bytes: try ask(name).suffix(4))! }

    func connect(_ address: IPAddress, _ port: Int) throws -> Connection {
        try Connection(self, to: Endpoint(address, UInt16(port)))
    }

    final class Connection: @unchecked Sendable {
        private let device: FakeDevice
        private let to: Endpoint
        private let port: UInt16
        private var sent: UInt32 = 1000
        private var received: UInt32 = 0
        private var acknowledged = 0
        private(set) var ended = false

        fileprivate init(_ device: FakeDevice, to: Endpoint) throws {
            self.device = device
            self.to = to
            port = device.newPort()
            device.sendTCP(2, sent, 0, from: port, to: to)
            let answer = try device.next(port)
            guard answer.flags & 0x12 == 0x12 else { throw SocketError(ECONNREFUSED) }
            received = answer.sequence &+ 1
            sent &+= 1
            device.sendTCP(16, sent, received, from: port, to: to)
        }

        func send(_ bytes: [UInt8]) {
            for start in stride(from: 0, to: bytes.count, by: 1400) {
                let part = Array(bytes[start..<min(start + 1400, bytes.count)])
                device.sendTCP(24, sent, received, part, from: port, to: to)
                sent &+= UInt32(part.count)
            }
        }

        func finish() {
            device.sendTCP(17, sent, received, from: port, to: to)
            sent &+= 1
        }

        /// Reads `count` bytes, or fewer when the other side ends or resets.
        func read(_ count: Int, timeout: TimeInterval = 5) throws -> [UInt8] {
            var out: [UInt8] = []
            while out.count < count, !ended {
                let segment = try device.next(port, timeout: timeout)
                if segment.flags & 4 != 0 {
                    ended = true
                    break
                }
                // The network in between keeps the order, so anything else is a repeat.
                if segment.sequence == received {
                    out += segment.payload
                    received &+= UInt32(segment.payload.count)
                    if segment.flags & 1 != 0 {
                        received &+= 1
                        ended = true
                    }
                }
                if !segment.payload.isEmpty || ended { device.sendTCP(16, sent, received, from: port, to: to) }
            }
            return out
        }
    }
}
