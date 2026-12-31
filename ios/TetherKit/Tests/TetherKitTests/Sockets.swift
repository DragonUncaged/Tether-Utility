import Darwin
import Foundation
import Testing
@testable import TetherKit

let loopback = IPAddress("127.0.0.1")!
let loopback6 = IPAddress("::1")!

/// A plain blocking socket for the tests, with a limit on every wait.
final class TestSocket: @unchecked Sendable {
    let fd: Int32
    private var open = true

    init(fd: Int32, timeout: TimeInterval = 10) {
        self.fd = fd
        self.timeout = timeout
        setOption(fd, SOL_SOCKET, SO_NOSIGPIPE, 1)
        _ = fcntl(fd, F_SETFL, fcntl(fd, F_GETFL) & ~O_NONBLOCK)
    }

    deinit { close() }

    var timeout: TimeInterval {
        didSet { applyTimeout() }
    }

    private func applyTimeout() {
        var time = timeval(tv_sec: Int(timeout), tv_usec: Int32((timeout - timeout.rounded(.down)) * 1e6))
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &time, socklen_t(MemoryLayout<timeval>.size))
    }

    static func connect(_ port: Int, _ address: IPAddress = loopback) throws -> TestSocket {
        let s = TestSocket(fd: socket(address.isIPv4 ? AF_INET : AF_INET6, SOCK_STREAM, 0))
        s.applyTimeout()
        guard Endpoint(address, UInt16(port)).withSockaddr({ Darwin.connect(s.fd, $0, $1) }) == 0 else {
            throw SocketError(errno)
        }
        return s
    }

    static func udp(_ address: IPAddress = loopback) -> TestSocket {
        let s = TestSocket(fd: socket(address.isIPv4 ? AF_INET : AF_INET6, SOCK_DGRAM, 0))
        s.applyTimeout()
        _ = Endpoint(address, 0).withSockaddr { bind(s.fd, $0, $1) }
        return s
    }

    var port: Int { Int(localEndpoint(fd)!.port) }

    func close() {
        if open { Darwin.close(fd) }
        open = false
    }

    func finishSending() { shutdown(fd, SHUT_WR) }

    func send(_ bytes: [UInt8]) {
        var rest = bytes[...]
        while !rest.isEmpty {
            let sent = rest.withUnsafeBytes { Darwin.send(fd, $0.baseAddress, $0.count, 0) }
            guard sent > 0 else { return }
            rest = rest.dropFirst(sent)
        }
    }

    /// Reads up to `count` bytes. Shorter when the other side closes.
    func read(_ count: Int) throws -> [UInt8] {
        var out: [UInt8] = []
        var part = [UInt8](repeating: 0, count: 64 * 1024)
        while out.count < count {
            let n = recv(fd, &part, min(part.count, count - out.count), 0)
            if n < 0 { throw SocketError(errno) }
            if n == 0 { break }
            out += part[..<n]
        }
        return out
    }

    func readAll() throws -> [UInt8] { try read(.max) }

    /// True when the other side has closed the connection; throws after `timeout`.
    func isClosed() throws -> Bool {
        do { return try read(1).isEmpty } catch let error as SocketError where error.code != EAGAIN { return true }
    }

    func exchange(_ message: [UInt8], with port: Int, wait: TimeInterval = 5) -> [UInt8]? {
        timeout = wait
        _ = Endpoint(loopback, UInt16(port)).withSockaddr { sendto(fd, message, message.count, 0, $0, $1) }
        var buffer = [UInt8](repeating: 0, count: 4000)
        let n = recv(fd, &buffer, buffer.count, 0)
        return n < 0 ? nil : Array(buffer[..<n])
    }

    // SOCKS5

    func login(_ user: String = "user", _ pass: String = "pass") throws -> UInt8 {
        send([5, 1, 2])
        #expect(try read(2) == [5, 2])
        send([1, UInt8(user.utf8.count)] + user.utf8 + [UInt8(pass.utf8.count)] + pass.utf8)
        return try #require(try read(2).last)
    }

    /// Sends a request and returns the reply code and the bound port.
    func ask(_ command: UInt8, _ address: IPAddress, _ port: Int) throws -> (code: UInt8, port: Int) {
        send([5, command, 0] + Endpoint(address, UInt16(port)).socks)
        return try reply()
    }

    func ask(name: String, _ port: Int) throws -> UInt8 {
        send([5, 1, 0, 3, UInt8(name.utf8.count)] + name.utf8 + [UInt8(port >> 8), UInt8(port & 255)])
        return try reply().code
    }

    private func reply() throws -> (code: UInt8, port: Int) {
        let head = try read(4)
        guard head.count == 4 else { throw SocketError(ECONNRESET) }
        #expect(head[0] == 5)
        let rest = try read(head[3] == 1 ? 6 : 18).suffix(2)
        return (head[1], Int(rest.first!) << 8 | Int(rest.last!))
    }
}

/// A TCP server that hands every connection to `handle`, each on its own thread.
final class TestServer: Sendable {
    let port: Int
    private let ended = Counter()

    init(_ address: IPAddress = loopback, _ handle: @escaping @Sendable (TestSocket) throws -> Void) {
        let fd = socket(address.isIPv4 ? AF_INET : AF_INET6, SOCK_STREAM, 0)
        _ = Endpoint(address, 0).withSockaddr { bind(fd, $0, $1) }
        listen(fd, 100)
        prepare(fd)
        port = Int(localEndpoint(fd)!.port)
        // Only this thread closes the socket. Closed in deinit, its number could belong to
        // another test's server by the time this thread accepts again.
        Thread.detachNewThread { [ended] in
            defer { close(fd) }
            while ended.value == 0 {
                var item = pollfd(fd: fd, events: Int16(POLLIN), revents: 0)
                poll(&item, 1, 20)
                let client = accept(fd, nil, nil)
                guard client >= 0 else { continue }
                Thread.detachNewThread {
                    let socket = TestSocket(fd: client)
                    try? handle(socket)
                    socket.close()
                }
            }
        }
    }

    deinit { ended.add() }

    static func echo(_ address: IPAddress = loopback) -> TestServer {
        TestServer(address) { s in
            while true {
                var part = [UInt8](repeating: 0, count: 16 * 1024)
                let n = recv(s.fd, &part, part.count, 0)
                guard n > 0 else { break }
                s.send(Array(part[..<n]))
            }
            s.finishSending()
        }
    }
}

/// Sends every datagram back.
final class UDPEcho: Sendable {
    let port: Int
    private let fd: Int32

    init(_ address: IPAddress = loopback) {
        let fd = socket(address.isIPv4 ? AF_INET : AF_INET6, SOCK_DGRAM, 0)
        _ = Endpoint(address, 0).withSockaddr { bind(fd, $0, $1) }
        self.fd = fd
        port = Int(localEndpoint(fd)!.port)
        Thread.detachNewThread {
            var buffer = [UInt8](repeating: 0, count: 4000)
            while true {
                var from = sockaddr_storage()
                var length = socklen_t(MemoryLayout<sockaddr_storage>.size)
                let n = withUnsafeMutablePointer(to: &from) {
                    $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { recvfrom(fd, &buffer, buffer.count, 0, $0, &length) }
                }
                guard n >= 0, let to = Endpoint(from) else { return }
                _ = to.withSockaddr { sendto(fd, buffer, n, 0, $0, $1) }
            }
        }
    }

    deinit { close(fd) }
}

func eventually(_ condition: () throws -> Bool) rethrows -> Bool {
    for _ in 0..<100 {
        if try condition() { return true }
        usleep(50_000)
    }
    return false
}

/// Runs blocking work on a thread of its own, so waits do not hold up other tests.
func blocking<T: Sendable>(_ work: @escaping @Sendable () throws -> T) async throws -> T {
    try await withCheckedThrowingContinuation { done in
        Thread.detachNewThread { done.resume(with: Result(catching: work)) }
    }
}

/// Counts from any thread.
final class Counter: @unchecked Sendable {
    private let lock = NSLock()
    private var count = 0
    var value: Int { lock.withLock { count } }
    func add() { lock.withLock { count += 1 } }
}

/// Carries a value out of a closure that has ended before it is read.
final class Box<Value>: @unchecked Sendable {
    var value: Value
    init(_ value: Value) { self.value = value }
}
