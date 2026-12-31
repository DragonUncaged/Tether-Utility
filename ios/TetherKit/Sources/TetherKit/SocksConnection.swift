import Darwin
import Foundation

/// One client of a `SocksServer`, from the greeting to the last byte. Lives on the
/// server's loop.
final class SocksConnection: @unchecked Sendable {
    private enum Stage { case handshake, resolving, connecting, relaying, associated, leaving, ended }

    let peer: IPAddress
    private unowned let server: SocksServer
    private var client: EventLoop.Watch!
    private var target: EventLoop.Watch?
    private var udp: UdpRelay?

    private var stage = Stage.handshake { didSet { server.check(at: due) } }
    private var handshake: Handshake
    private var loggedIn = false
    /// When the current stage has taken too long. Relaying has `lastActive` instead.
    private var deadline: TimeInterval { didSet { server.check(at: due) } }
    private var lastActive: TimeInterval

    private var candidates: ArraySlice<IPAddress> = []
    private var port: UInt16 = 0
    private var connectBy: TimeInterval = 0
    private var failure = Socks.Reply.generalFailure

    private var up = Direction()
    private var down = Direction()

    /// One direction of a relay. `waiting` is what the receiver had no room for;
    /// until it is gone nothing more is read, so it never exceeds one read.
    private struct Direction {
        var waiting: ArraySlice<UInt8> = []
        var ended = false // the sender is done, and the receiver has been told
    }

    private static let readSize = 16 * 1024

    var isHandshaking: Bool { !loggedIn && stage == .handshake }

    init(server: SocksServer, client fd: Int32, peer: IPAddress) {
        self.server = server
        self.peer = peer
        handshake = Handshake(credentials: server.credentials)
        lastActive = monotonicTime()
        deadline = lastActive + server.limits.handshakeTimeout
        client = server.events.watch(fd) { [unowned self] in clientReady() }
        server.events.update(client, read: true, write: false)
    }

    /// When the next timeout is, if nothing happens until then.
    var due: TimeInterval {
        switch stage {
        case .handshake, .leaving, .resolving, .connecting: deadline
        case .relaying: lastActive + server.limits.idleTimeout
        case .associated: max(lastActive, udp?.lastActive ?? 0) + server.limits.udpIdleTimeout
        case .ended: .infinity
        }
    }

    /// Enforces the timeouts.
    func check(_ now: TimeInterval) {
        guard now >= due else { return }
        switch stage {
        case .handshake, .leaving, .relaying, .associated: close()
        case .resolving: refuse(.hostUnreachable)
        case .connecting:
            failure = .hostUnreachable
            connectNext()
        case .ended: break
        }
    }

    private func close() {
        guard stage != .ended else { return }
        stage = .ended
        server.events.close(client)
        if let target { server.events.close(target) }
        udp?.close()
        server.ended(self, loggedIn: loggedIn)
    }

    private func clientReady() {
        switch stage {
        case .handshake: readHandshake()
        case .relaying: pump()
        case .associated, .leaving:
            // The association lasts as long as this connection. Nothing is said on it.
            switch read(client) {
            case .bytes, .later: break
            case .end, .failed: close()
            }
        case .resolving, .connecting, .ended: break
        }
    }

    // MARK: Handshake

    private func readHandshake() {
        switch read(client) {
        case let .bytes(count): handshake.feed(server.scratch[..<count])
        case .later: return
        case .end, .failed: return close()
        }
        while stage == .handshake, let step = handshake.next() {
            switch step {
            case let .reply(bytes): send(bytes)
            case let .loggedIn(bytes):
                loggedIn = true
                server.deviceOpened(peer)
                send(bytes)
            case let .refuse(bytes): leave(bytes)
            case let .request(request):
                if server.deviceRequested(peer) { handle(request) } else { refuse(.notAllowed) }
            }
        }
    }

    /// Replies are tiny and nothing else is under way, so they always fit. If one
    /// does not, the client is not reading and there is no point in going on.
    private func send(_ bytes: [UInt8]) {
        if stage != .ended, Darwin.send(client.fd, bytes, bytes.count, 0) != bytes.count { close() }
    }

    /// Says `bytes` and hangs up, but only once the client has read them: closing
    /// with unread data around would throw the answer away.
    private func leave(_ bytes: [UInt8]) {
        if !bytes.isEmpty { send(bytes) }
        guard stage != .ended else { return }
        stage = .leaving
        deadline = monotonicTime() + 1
        shutdown(client.fd, SHUT_WR)
        server.events.update(client, read: true, write: false)
    }

    private func refuse(_ code: Socks.Reply) { leave(Socks.reply(code)) }

    private func handle(_ request: Handshake.Request) {
        switch request.command {
        case Socks.connect:
            port = request.port
            stage = .resolving
            deadline = monotonicTime() + 30
            server.events.update(client, read: false, write: false)
            let name: String
            switch request.target {
            case let .address(address):
                guard server.targets.allows(address) else { return refuse(.notAllowed) }
                guard address.isIPv4 else { return connect(to: [address]) }
                name = address.description
            case let .name(text):
                guard !text.isEmpty, !text.utf8.contains(0) else { return refuse(.hostUnreachable) }
                name = text
            }
            server.addresses(of: name) { [weak self] in self?.connect(to: $0) }
        case Socks.udpAssociate: associate(clientPort: request.port)
        default: refuse(.commandNotSupported)
        }
    }

    // MARK: CONNECT

    private func connect(to addresses: [IPAddress]?) {
        guard stage == .resolving else { return }
        guard let addresses else { return refuse(.hostUnreachable) }
        guard !addresses.isEmpty else { return refuse(.notAllowed) }
        candidates = addresses[...]
        connectBy = monotonicTime() + server.limits.connectTimeout
        stage = .connecting
        connectNext()
    }

    private func connectNext() {
        if let target { server.events.close(target) }
        target = nil
        while !candidates.isEmpty {
            // An address that never answers must leave time for the others.
            let left = (connectBy - monotonicTime()) / Double(candidates.count)
            let address = candidates.removeFirst()
            guard left > 0 else { break }
            do {
                let fd = try makeSocket(address.isIPv4 ? AF_INET : AF_INET6, SOCK_STREAM)
                let watch = server.events.watch(fd) { [unowned self] in targetReady() }
                if Endpoint(address, port).withSockaddr({ Darwin.connect(fd, $0, $1) }) != 0, errno != EINPROGRESS {
                    failure = Self.reply(for: errno)
                    server.events.close(watch)
                    continue
                }
                target = watch
                deadline = monotonicTime() + left
                server.events.update(watch, read: false, write: true)
                return
            } catch {
                failure = .generalFailure
            }
        }
        refuse(failure)
    }

    private func targetReady() {
        guard stage == .connecting, let target else { return pump() }
        var code: Int32 = 0
        var length = socklen_t(MemoryLayout<Int32>.size)
        getsockopt(target.fd, SOL_SOCKET, SO_ERROR, &code, &length)
        guard code == 0 else {
            failure = Self.reply(for: code)
            return connectNext()
        }
        send(Socks.reply(.succeeded, localEndpoint(target.fd)))
        guard stage != .ended else { return }
        stage = .relaying
        lastActive = monotonicTime()
        up.waiting = handshake.buffer[...]
        pump()
    }

    private static func reply(for code: Int32) -> Socks.Reply {
        switch code {
        case ECONNREFUSED: .refused
        case ENETUNREACH, ENETDOWN, EADDRNOTAVAIL: .networkUnreachable
        case EHOSTUNREACH, EHOSTDOWN, ETIMEDOUT: .hostUnreachable
        default: .generalFailure
        }
    }

    // MARK: Relaying

    private func pump() {
        guard stage == .relaying, let target else { return }
        guard move(&up, from: client, to: target),
              move(&down, from: target, to: client),
              !(up.ended && down.ended)
        else { return close() }
        server.events.update(client, read: up.waiting.isEmpty && !up.ended, write: !down.waiting.isEmpty)
        server.events.update(target, read: down.waiting.isEmpty && !down.ended, write: !up.waiting.isEmpty)
    }

    /// Moves what it can in one direction. At the end of the data it closes only the
    /// sending half of `to`, so the other direction can finish. False on any error,
    /// which ends both.
    private func move(_ direction: inout Direction, from: EventLoop.Watch, to: EventLoop.Watch) -> Bool {
        for _ in 0..<4 { // then let the other connections have a turn
            if !direction.waiting.isEmpty {
                let sent = direction.waiting.withUnsafeBytes { Darwin.send(to.fd, $0.baseAddress, $0.count, 0) }
                guard sent >= 0 else { return errno == EWOULDBLOCK || errno == EINTR }
                direction.waiting = direction.waiting.dropFirst(sent)
                lastActive = monotonicTime()
                if !direction.waiting.isEmpty { return true }
                direction.waiting = [] // give the memory back
            }
            if direction.ended { return true }
            switch read(from) {
            case let .bytes(count): direction.waiting = Array(server.scratch[..<count])[...]
            case .end:
                direction.ended = true
                shutdown(to.fd, SHUT_WR)
            case .later: return true
            case .failed: return false
            }
        }
        return true
    }

    private enum Read { case bytes(Int), end, later, failed }

    private func read(_ watch: EventLoop.Watch) -> Read {
        let count = recv(watch.fd, &server.scratch, Self.readSize, 0)
        if count > 0 { return .bytes(count) }
        if count == 0 { return .end }
        return errno == EWOULDBLOCK || errno == EINTR ? .later : .failed
    }

    // MARK: UDP ASSOCIATE

    private func associate(clientPort: UInt16) {
        do {
            let relay = try UdpRelay(server: server, client: peer, clientPort: clientPort)
            udp = relay
            stage = .associated
            lastActive = monotonicTime()
            send(Socks.reply(.succeeded, Endpoint(server.address, relay.port)))
        } catch {
            refuse(.generalFailure)
        }
    }
}
