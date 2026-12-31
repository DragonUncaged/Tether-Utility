import Darwin
import Foundation

/// One UDP association (RFC 1928, section 7): a socket towards the client on the
/// sharing address, and another one towards the internet.
///
/// Only the client that opened the association may send, and only hosts it has sent
/// something to may answer.
final class UdpRelay: @unchecked Sendable {
    let port: UInt16
    private(set) var lastActive = monotonicTime()

    private unowned let server: SocksServer
    private let client: IPAddress
    /// The port the client announced, or 0 when it did not know yet.
    private var clientPort: UInt16
    private var inside: EventLoop.Watch!
    private var outside: EventLoop.Watch!
    private var closed = false

    private enum Lookup {
        case found(IPAddress)
        /// Datagrams that wait for the answer.
        case running([(port: UInt16, data: [UInt8])])
    }

    private var lookups = Recent<String, Lookup>(limit: 64)
    /// Who may answer, and under which address the client knows them. The two differ
    /// where the mobile network turns IPv4 addresses into IPv6 ones.
    private var contacted = Recent<Endpoint, Endpoint>(limit: 1024)

    init(server: SocksServer, client: IPAddress, clientPort: UInt16) throws {
        self.server = server
        self.client = client
        self.clientPort = clientPort
        let insideFD = try makeSocket(server.address.isIPv4 ? AF_INET : AF_INET6, SOCK_DGRAM)
        guard Endpoint(server.address, 0).withSockaddr({ bind(insideFD, $0, $1) }) == 0,
              let bound = localEndpoint(insideFD)
        else {
            defer { Darwin.close(insideFD) }
            throw SocketError(errno)
        }
        port = bound.port
        let outsideFD: Int32
        do {
            outsideFD = try makeSocket(AF_INET6, SOCK_DGRAM)
        } catch {
            Darwin.close(insideFD)
            throw error
        }
        setOption(outsideFD, IPPROTO_IPV6, IPV6_V6ONLY, 0) // one socket for both versions
        inside = server.events.watch(insideFD) { [unowned self] in fromClient() }
        outside = server.events.watch(outsideFD) { [unowned self] in fromInternet() }
        server.events.update(inside, read: true, write: false)
        server.events.update(outside, read: true, write: false)
    }

    func close() {
        guard !closed else { return }
        closed = true
        server.events.close(inside)
        server.events.close(outside)
    }

    private func fromClient() {
        receive(inside) { from, data in
            guard from.address == client else { return }
            if clientPort == 0 { clientPort = from.port }
            // RSV RSV FRAG ATYP. Fragments are optional in the RFC and nobody sends them.
            guard from.port == clientPort, data.count >= 4, data[data.startIndex + 2] == 0,
                  case let .found(target, port, length) = Socks.target(data.dropFirst(3)), port != 0
            else { return }
            let payload = Array(data.dropFirst(3 + length))
            switch target {
            case let .address(address):
                guard server.targets.allows(address) else { return }
                if address.isIPv4 {
                    send(payload, name: address.description, port: port, known: address)
                } else {
                    send(payload, to: address, port: port, known: nil)
                }
            case let .name(name):
                guard !name.isEmpty, !name.utf8.contains(0) else { return }
                send(payload, name: name, port: port, known: nil)
            }
        }
    }

    private func send(_ payload: [UInt8], name: String, port: UInt16, known: IPAddress?) {
        switch lookups[name] {
        case let .found(address):
            // The policy is asked for every datagram, because an address can become a
            // local one when the phone changes networks.
            guard server.targets.allows(address) else {
                lookups[name] = nil // so that the next one looks it up again
                return
            }
            send(payload, to: address, port: port, known: known)
        case var .running(waiting):
            if waiting.count < 16 { waiting.append((port, payload)) }
            lookups[name] = .running(waiting)
        case nil:
            lookups[name] = .running([(port, payload)])
            server.addresses(of: name) { [weak self] addresses in
                guard let self, !closed, case let .running(waiting)? = lookups[name] else { return }
                // A name that failed may work next time.
                lookups[name] = addresses?.first.map(Lookup.found)
                guard let address = addresses?.first else { return }
                for item in waiting { send(item.data, to: address, port: item.port, known: known) }
            }
        }
    }

    private func send(_ payload: [UInt8], to address: IPAddress, port: UInt16, known: IPAddress?) {
        let target = Endpoint(address, port)
        contacted[target] = Endpoint(known ?? address, port)
        let sent = target.withSockaddr(mapped: true) { sendto(outside.fd, payload, payload.count, 0, $0, $1) }
        guard sent == payload.count else { return }
        lastActive = monotonicTime()
        server.count { $0.bytesUp += Int64(sent) }
    }

    private func fromInternet() {
        receive(outside) { from, data in
            guard clientPort != 0, let known = contacted[from] else { return }
            let packet = [0, 0, 0] + known.socks + data
            let sent = Endpoint(client, clientPort).withSockaddr { sendto(inside.fd, packet, packet.count, 0, $0, $1) }
            guard sent == packet.count else { return }
            lastActive = monotonicTime()
            server.count { $0.bytesDown += Int64(data.count) }
        }
    }

    private func receive(_ watch: EventLoop.Watch, _ handle: (Endpoint, ArraySlice<UInt8>) -> Void) {
        for _ in 0..<64 where !closed { // then let the others have a turn
            var storage = sockaddr_storage()
            var length = socklen_t(MemoryLayout<sockaddr_storage>.size)
            let count = withUnsafeMutablePointer(to: &storage) {
                $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    recvfrom(watch.fd, &server.scratch, server.scratch.count, 0, $0, &length)
                }
            }
            guard count >= 0 else {
                // Errors here are about an earlier datagram, for example one refused.
                if errno == EWOULDBLOCK { return } else { continue }
            }
            if let from = Endpoint(storage) { handle(from, server.scratch[..<count]) }
        }
    }
}

/// A dictionary that forgets the oldest entry when it is full.
struct Recent<Key: Hashable, Value> {
    private var values: [Key: Value] = [:]
    private var order: [Key] = []
    private let limit: Int

    init(limit: Int) { self.limit = limit }

    subscript(key: Key) -> Value? {
        get { values[key] }
        set {
            if let newValue {
                if values.updateValue(newValue, forKey: key) == nil {
                    order.append(key)
                    if order.count > limit { values[order.removeFirst()] = nil }
                }
            } else if values.removeValue(forKey: key) != nil {
                order.removeAll { $0 == key }
            }
        }
    }
}
