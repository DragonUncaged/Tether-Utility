import Darwin
import Foundation

/// Runs hev-socks5-tunnel, the C program that turns the IP packets of a tunnel into
/// connections through a SOCKS5 proxy.
///
/// The engine wants a file descriptor to read packets from. iOS has no supported
/// way to get the tunnel's own, only `readPackets` and `writePackets`. So the engine
/// gets one end of a socket pair, and this class passes packets along at the other.
public final class TunnelEngine: @unchecked Sendable {
    /// The engine's C functions. The package itself does not contain the engine.
    public struct Library: Sendable {
        var run: @Sendable (_ config: [UInt8], _ fd: Int32) -> Int32
        var quit: @Sendable () -> Void

        public init(
            run: @escaping @Sendable (_ config: [UInt8], _ fd: Int32) -> Int32,
            quit: @escaping @Sendable () -> Void
        ) {
            self.run = run
            self.quit = quit
        }
    }

    public struct Traffic: Equatable, Codable, Sendable {
        public var bytesUp: Int64 = 0
        public var bytesDown: Int64 = 0

        public init() {}
    }

    /// The tunnel's addresses. 198.18.0.0/15 is set aside for tests and never on
    /// the internet, and sharing phones refuse it, should a packet for it get there.
    public static let address = "198.18.0.1"
    public static let dnsServer = "198.18.0.2"
    public static let ipv6Address = "fdfe:dcba:9876::1"
    public static let mtu = 1500

    private let library: Library
    private let fd: Int32 // our end
    private let engineFD: Int32
    private let ended = DispatchSemaphore(value: 0)
    private let source: any DispatchSourceRead
    private let lock = NSLock()
    private var counters = Traffic() // guarded by lock
    private var stopping = false // guarded by lock
    private var over = false // guarded by lock

    public var traffic: Traffic { lock.withLock { counters } }

    /// `receive` gets the packets for this device, on a queue of its own.
    /// `failed` is called when the engine ends without having been told to.
    public init(
        _ library: Library, config: String,
        receive: @escaping @Sendable ([Data]) -> Void,
        failed: @escaping @Sendable () -> Void
    ) throws {
        var pair: [Int32] = [-1, -1]
        guard socketpair(AF_UNIX, SOCK_DGRAM, 0, &pair) == 0 else { throw SocketError(errno) }
        self.library = library
        (fd, engineFD) = (pair[0], pair[1])
        for end in pair {
            prepare(end)
            // Room for a burst of packets. The defaults hold two.
            setOption(end, SOL_SOCKET, SO_SNDBUF, 256 * 1024)
            setOption(end, SOL_SOCKET, SO_RCVBUF, 1024 * 1024)
        }
        source = DispatchSource.makeReadSource(fileDescriptor: fd, queue: DispatchQueue(label: "tunnel.receive"))
        source.setEventHandler { [weak self] in self?.pass(to: receive) }
        source.setCancelHandler { [fd] in close(fd) }
        source.activate()

        let thread = Thread { [self, engineFD] in
            _ = library.run(Array(config.utf8), engineFD)
            close(engineFD)
            ended.signal()
            let expected = lock.withLock { () -> Bool in
                over = true
                return stopping
            }
            if !expected { failed() }
        }
        thread.name = "engine"
        thread.stackSize = 512 * 1024
        thread.start()
    }

    /// Takes packets from this device. Call from one thread at a time.
    public func send(_ packets: [Data]) {
        var bytes: Int64 = 0
        for packet in packets where !packet.isEmpty {
            // Each packet has its address family in front, as on a utun interface.
            var family = UInt32(packet[packet.startIndex] >> 4 == 6 ? AF_INET6 : AF_INET).bigEndian
            let sent = packet.withUnsafeBytes { body in
                withUnsafeMutableBytes(of: &family) { head in
                    write(head, UnsafeMutableRawBufferPointer(mutating: body))
                }
            }
            if sent { bytes += Int64(packet.count) }
        }
        lock.withLock { counters.bytesUp += bytes }
    }

    private func write(_ head: UnsafeMutableRawBufferPointer, _ body: UnsafeMutableRawBufferPointer) -> Bool {
        var parts = [
            iovec(iov_base: head.baseAddress, iov_len: head.count),
            iovec(iov_base: body.baseAddress, iov_len: body.count),
        ]
        for _ in 0..<40 {
            if writev(fd, &parts, 2) >= 0 { return true }
            guard errno == ENOBUFS || errno == EAGAIN || errno == EINTR else { return false }
            usleep(250) // the engine is behind; making the sender wait beats losing packets
        }
        return false
    }

    private func pass(to receive: ([Data]) -> Void) {
        var packets: [Data] = []
        var bytes: Int64 = 0
        while packets.count < 64 {
            var packet = Data(count: Self.mtu + 4)
            let count = packet.withUnsafeMutableBytes { recv(fd, $0.baseAddress, $0.count, 0) }
            guard count > 4 else { break }
            packets.append(packet[4..<count])
            bytes += Int64(count - 4)
        }
        guard !packets.isEmpty else { return }
        lock.withLock { counters.bytesDown += bytes }
        receive(packets)
    }

    /// Ends the engine and waits for it. Its open connections are cut.
    public func stop() {
        let (first, running) = lock.withLock { () -> (Bool, Bool) in
            defer { stopping = true }
            return (!stopping, !over)
        }
        guard first else { return }
        // Without an engine to stop, this would stop the next one as soon as it starts.
        if running { library.quit() }
        _ = ended.wait(timeout: .now() + 5)
        source.cancel()
    }
}

extension ConnectDetails {
    /// The engine's configuration, for a phone reached over the interface with the
    /// index `interface`. It can hold a password: do not write it anywhere.
    ///
    /// Names are not looked up here. The engine answers every DNS question with a
    /// made-up address and gives the phone the name when something connects there.
    public func engineConfig(interface: UInt32, connections: Int = 256) throws -> String {
        guard let address = IPAddress(host), address.isIPv4 else { throw TunnelFailure.phoneUnreachable }
        var auth = "" // without these lines the engine offers "no login" and nothing else
        if let login {
            guard !login.user.utf8.contains(0), !login.pass.utf8.contains(0) else { throw TunnelFailure.loginRefused }
            auth = "\n  username: \(Self.yaml(login.user))\n  password: \(Self.yaml(login.pass))"
        }
        return """
        tunnel:
          mtu: \(TunnelEngine.mtu)
        socks5:
          address: '\(address)'
          port: \(port)\(auth)
          udp: 'udp'
          udp-address: '\(address)'
          mark: \(interface)
        mapdns:
          address: \(TunnelEngine.dnsServer)
          port: 53
          network: 198.19.0.0
          netmask: 255.255.0.0
          cache-size: 8192
        misc:
          task-stack-size: 20480
          tcp-buffer-size: 16384
          udp-copy-buffer-nums: 8
          udp-recv-buffer-size: 131072
          max-session-count: \(connections)
          limit-nofile: 4096

        """
    }

    /// Everything but plain letters and digits is escaped, so no character can mean
    /// anything to the YAML reader.
    private static func yaml(_ text: String) -> String {
        "\"" + text.unicodeScalars.map { c in
            c.isASCII && (c.properties.isAlphabetic || c.properties.numericType != nil)
                ? String(c)
                : "\\U" + String(repeating: "0", count: 8 - String(c.value, radix: 16).count) + String(c.value, radix: 16)
        }.joined() + "\""
    }
}
