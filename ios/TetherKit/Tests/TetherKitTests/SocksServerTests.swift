import Darwin
import Foundation
import Testing
@testable import TetherKit

/// Literal addresses stay what they are; names come from the list.
private func resolver(_ names: [String: [IPAddress]] = [:]) -> Resolver {
    { name in
        if let address = IPAddress(name) { return [address] }
        guard let found = names[name] else { throw SocketError(ENOENT) }
        return found
    }
}

private func limits(_ change: (inout SocksLimits) -> Void) -> SocksLimits {
    var limits = SocksLimits()
    change(&limits)
    return limits
}

/// A running server that stops when the test lets go of it.
private final class Running: @unchecked Sendable {
    let server: SocksServer
    var stats: ShareStats { server.stats }

    init(
        _ limits: SocksLimits = SocksLimits(), login: Credentials? = Credentials(user: "user", pass: "pass"),
        names: [String: [IPAddress]] = [:],
        allows: @escaping @Sendable (IPAddress) -> Bool = { _ in true },
        peers: @escaping @Sendable (IPAddress) -> Bool = { _ in true }
    ) throws {
        server = SocksServer(
            credentials: login, targets: TargetPolicy(allows: allows),
            peers: peers, resolver: resolver(names), limits: limits
        )
        try server.start(address: loopback, port: 0)
    }

    deinit { server.stop() }

    func connect() throws -> TestSocket { try .connect(server.port) }

    /// Logged in, and connected to `port` on this computer.
    func connect(to port: Int) throws -> TestSocket {
        let c = try connect()
        #expect(try c.login() == 0)
        #expect(try c.ask(1, loopback, port).code == 0)
        return c
    }
}

// The cases are those of the Android app's Socks5ServerTest, plus what is different here.
struct SocksServerTests {
    // MARK: Logging in

    @Test(arguments: [[5, 1, 0], [5, 2, 0, 1], [5, 0]] as [[UInt8]])
    func refusesClientsThatOfferNoPassword(_ greeting: [UInt8]) async throws {
        try await blocking {
            let s = try Running()
            let c = try s.connect()
            c.send(greeting)
            #expect(try c.read(2) == [5, 0xFF])
            #expect(try c.isClosed())
            #expect(s.stats.devices == 0)
        }
    }

    @Test func needsNoLoginWithoutOne() async throws {
        try await blocking {
            let echo = TestServer.echo()
            let s = try Running(login: nil)
            for greeting in [[5, 1, 0], [5, 3, 1, 2, 0]] as [[UInt8]] {
                let c = try s.connect()
                c.send(greeting)
                #expect(try c.read(2) == [5, 0])
                #expect(try c.ask(1, loopback, echo.port).code == 0)
                #expect(s.stats.devices == 1)
                c.send([1, 2])
                #expect(try c.read(2) == [1, 2])
            }
            let udp = UDPEcho()
            let c = try s.connect()
            c.send([5, 1, 0])
            _ = try c.read(2)
            let relay = try c.ask(3, loopback, 0)
            let message: [UInt8] = [0, 0, 0] + Endpoint(loopback, UInt16(udp.port)).socks + [9]
            #expect(TestSocket.udp().exchange(message, with: relay.port) == message)
        }
    }

    @Test(arguments: [[5, 1, 2], [5, 2, 1, 2], [5, 0]] as [[UInt8]])
    func takesNoLoginWithoutOne(_ greeting: [UInt8]) async throws {
        try await blocking {
            let s = try Running(login: nil)
            let c = try s.connect()
            c.send(greeting)
            #expect(try c.read(2) == [5, 0xFF])
            #expect(try c.isClosed())
        }
    }

    /// Whoever says nothing is a stranger, also where no login is needed.
    @Test func capsStrangersWithoutALoginToo() async throws {
        try await blocking {
            let s = try Running(limits { $0.handshakes = 1; $0.handshakeTimeout = 0.4 }, login: nil)
            let silent = try s.connect()
            #expect(eventually { s.stats.connections == 1 })
            #expect(try s.connect().isClosed())
            #expect(try silent.isClosed())
            let greetedOnly = try s.connect()
            greetedOnly.send([5, 1, 0])
            #expect(try greetedOnly.read(2) == [5, 0])
            #expect(try greetedOnly.isClosed())
        }
    }

    @Test(arguments: [("user", "wrong"), ("wrong", "pass"), ("user", ""), ("user", "passx"), ("", "")])
    func refusesAWrongPasswordAndCloses(_ user: String, _ pass: String) async throws {
        try await blocking {
            let s = try Running()
            let c = try s.connect()
            #expect(try c.login(user, pass) == 1)
            #expect(try c.isClosed())
            #expect(s.stats.devices == 0)
        }
    }

    @Test(arguments: [Array("GET / HTTP/1.1\r\n\r\n".utf8), [4, 1, 0, 80, 1, 2, 3, 4, 0], [5, 1, 2, 9]])
    func closesOnNonsense(_ bytes: [UInt8]) async throws {
        try await blocking {
            let c = try Running().connectKeeping()
            c.socket.send(bytes)
            #expect(try c.socket.readAll().count <= 2)
        }
    }

    @Test func survivesRandomBytesAndAnyWayOfCuttingThem() throws {
        var random = SystemRandomNumberGenerator()
        let login = Credentials(user: "user", pass: "pass")
        for _ in 0..<20_000 {
            var handshake = Handshake(credentials: login)
            handshake.feed((0..<Int.random(in: 0...40)).map { _ in UInt8.random(in: 0...5, using: &random) })
            while let step = handshake.next() { if case .loggedIn = step { Issue.record("got in") } }
        }
        // The same conversation gives the same steps, byte by byte or in one go.
        let name = "example.org"
        // In pieces, because one long sum takes the compiler too long.
        let parts: [[UInt8]] = [
            [5, 2, 0, 2], [1, 4], Array("user".utf8), [4], Array("pass".utf8),
            [5, 1, 0, 3, UInt8(name.count)], Array(name.utf8), [1, 187], Array("rest".utf8),
        ]
        let all = Array(parts.joined())
        func steps(_ pieces: [ArraySlice<UInt8>]) -> ([Handshake.Step], [UInt8]) {
            var handshake = Handshake(credentials: login)
            var steps: [Handshake.Step] = []
            for piece in pieces {
                handshake.feed(piece)
                while let step = handshake.next() { steps.append(step) }
            }
            return (steps, handshake.buffer)
        }
        let whole = steps([all[...]])
        #expect(whole.0 == [.reply([5, 2]), .loggedIn([1, 0]), .request(.init(command: 1, target: .name(name), port: 443))])
        #expect(whole.1 == Array("rest".utf8))
        #expect(steps(all.indices.map { all[$0...$0] }) == whole)
    }

    // MARK: CONNECT

    @Test func connectsToAddressesAndNames() async throws {
        try await blocking {
            let (echo, six) = (TestServer.echo(), TestServer.echo(loopback6))
            let s = try Running(names: ["echo.test": [loopback]])
            for byName in [false, true] {
                let c = try s.connect()
                #expect(try c.login() == 0)
                #expect(try (byName ? c.ask(name: "echo.test", echo.port) : c.ask(1, loopback, echo.port).code) == 0)
                c.send(Array("ping".utf8))
                #expect(try c.read(4) == Array("ping".utf8))
            }
            let c = try s.connect()
            _ = try c.login()
            #expect(try c.ask(1, loopback6, six.port).code == 0)
            c.send([6])
            #expect(try c.read(1) == [6])
            let missing = try s.connect()
            _ = try missing.login()
            #expect(try missing.ask(name: "missing.test", 80) == Socks.Reply.hostUnreachable.rawValue)
        }
    }

    @Test func passesOnDataSentTogetherWithTheRequest() async throws {
        try await blocking {
            let echo = TestServer.echo()
            let c = try Running().connectKeeping()
            c.socket.send([5, 1, 2, 1, 4] + "user".utf8 + [4] + "pass".utf8
                + [5, 1, 0] + Endpoint(loopback, UInt16(echo.port)).socks + "early".utf8)
            #expect(try c.socket.read(4) == [5, 2, 1, 0])
            #expect(try c.socket.read(10)[1] == 0)
            #expect(try c.socket.read(5) == Array("early".utf8))
        }
    }

    @Test func passesOnHalfClosedConnections() async throws {
        try await blocking {
            // Answers only after it has seen the end of the question.
            let target = TestServer { s in s.send(try s.readAll().reversed()) }
            let s = try Running()
            let c = try s.connect(to: target.port)
            c.send([1, 2, 3])
            c.finishSending()
            #expect(try c.readAll() == [3, 2, 1])
        }
    }

    @Test func reportsRefusedConnectionsAndUnknownRequests() async throws {
        try await blocking {
            let s = try Running()
            let free = TestSocket.udp() // a port number nobody listens on for TCP
            func answer(_ ask: (TestSocket) throws -> UInt8) throws -> UInt8 {
                let c = try s.connect()
                _ = try c.login()
                return try ask(c)
            }
            #expect(try answer { try $0.ask(1, loopback, free.port).code } == Socks.Reply.refused.rawValue)
            #expect(try answer { try $0.ask(2, loopback, 80).code } == Socks.Reply.commandNotSupported.rawValue)
            #expect(try answer { $0.send([5, 1, 0, 9, 0, 0]); return try $0.read(10)[1] }
                == Socks.Reply.addressNotSupported.rawValue)
        }
    }

    @Test func asksThePolicyAboutEveryAddressANameLeadsTo() async throws {
        try await blocking {
            let touched = DispatchSemaphore(value: 0)
            let target = TestServer { _ in touched.signal() }
            let s = try Running(names: ["rebind.test": [loopback]], allows: { $0 != loopback })
            for byName in [false, true] {
                let c = try s.connect()
                _ = try c.login()
                let code = try byName ? c.ask(name: "rebind.test", target.port) : c.ask(1, loopback, target.port).code
                #expect(code == Socks.Reply.notAllowed.rawValue)
            }
            #expect(touched.wait(timeout: .now() + 0.2) == .timedOut)
        }
    }

    @Test func aDeadAddressLeavesTimeForTheNextOne() async throws {
        try await blocking {
            let echo = TestServer.echo()
            let dead = IPAddress("192.0.2.1")! // reserved for documentation
            let s = try Running(limits { $0.connectTimeout = 2 }, names: ["two.test": [dead, loopback]])
            let c = try s.connect()
            _ = try c.login()
            #expect(try c.ask(name: "two.test", echo.port) == 0)
        }
    }

    /// The server takes a few reads per turn. The end of the data must get through
    /// whichever of them it falls on.
    @Test func passesOnTheEndOfTheDataAtAnyPoint() async throws {
        let s = try Running()
        let echo = TestServer.echo()
        try await withThrowingTaskGroup(of: Bool.self) { group in
            for reads in 0..<10 {
                group.addTask {
                    try await blocking {
                        let c = try s.connect()
                        _ = try c.login()
                        // In one go, so it all waits while the server connects.
                        let data = [UInt8](repeating: 5, count: reads * 16 * 1024)
                        c.send([5, 1, 0] + Endpoint(loopback, UInt16(echo.port)).socks + data)
                        c.finishSending()
                        c.timeout = 5
                        return try c.readAll().count == 10 + data.count
                    }
                }
            }
            for try await complete in group { #expect(complete) }
        }
    }

    @Test func carriesALotOfDataIntactOnManyConnections() async throws {
        let s = try Running()
        let echo = TestServer.echo()
        let data = (0..<200_000).map { UInt8(truncatingIfNeeded: $0 &* 31 >> 3) }
        try await withThrowingTaskGroup(of: Bool.self) { group in
            for _ in 0..<40 {
                group.addTask {
                    try await blocking {
                        let c = try s.connect(to: echo.port)
                        c.timeout = 30
                        Thread.detachNewThread { c.send(data); c.finishSending() }
                        return try c.readAll() == data
                    }
                }
            }
            for try await intact in group { #expect(intact) }
        }
        #expect(eventually { s.stats.connections == 0 })
        #expect(s.stats.devices == 1)
    }

    // MARK: Limits

    @Test func givesASlowHandshakeOneDeadline() async throws {
        try await blocking {
            let s = try Running(limits { $0.handshakeTimeout = 0.4 })
            let c = try s.connect()
            let start = monotonicTime()
            Thread.detachNewThread {
                c.send([5, 200])
                for _ in 0..<30 { usleep(100_000); c.send([0]) }
            }
            #expect(try c.isClosed())
            #expect((0.3...3).contains(monotonicTime() - start))
        }
    }

    @Test func closesIdleConnectionsButNotOnesBusyInOneDirection() async throws {
        try await blocking {
            let quiet = TestServer { s in _ = try s.read(1) }
            let chatty = TestServer { s in for _ in 0..<12 { s.send([120]); usleep(100_000) } }
            let s = try Running(limits { $0.idleTimeout = 0.4 })
            let (idle, busy) = (try s.connect(to: quiet.port), try s.connect(to: chatty.port))
            #expect(try busy.read(12).count == 12)
            #expect(try idle.isClosed())
        }
    }

    @Test func capsConnectionsAndStrangersSeparately() async throws {
        try await blocking {
            let hold = TestServer { s in _ = try s.read(1) }
            let s = try Running(limits { $0.connections = 3; $0.handshakes = 2 })
            let first = try s.connect(to: hold.port)
            let strangers = [try s.connect(), try s.connect()]
            #expect(eventually { s.stats.connections == 3 })
            #expect(try s.connect().isClosed())
            first.close()
            #expect(eventually { s.stats.connections == 2 })
            #expect(try s.connect().isClosed(), "two strangers are the limit")
            _ = strangers
        }
    }

    #if os(macOS) && compiler(>=6.2)
    /// In a process of its own, because the limit is for the whole process.
    @Test func hasRoomForItsConnectionsWhereTheSystemAllowsFewFiles() async {
        await #expect(processExitsWith: .success) {
            var limit = rlimit()
            getrlimit(RLIMIT_NOFILE, &limit)
            limit.rlim_cur = 256
            try #require(setrlimit(RLIMIT_NOFILE, &limit) == 0)
            let s = try Running()
            let echo = TestServer.echo()
            let all = try (0..<200).map { _ in try s.connect(to: echo.port) }
            for c in all {
                c.send([1, 2, 3])
                try #require(try c.read(3) == [1, 2, 3])
            }
        }
    }
    #endif

    @Test func turnsAwayDevicesFromOtherNetworks() async throws {
        try await blocking {
            let s = try Running(peers: { _ in false })
            #expect(try s.connect().isClosed())
        }
    }

    @Test func countsDevicesNotConnections() {
        var d = Devices()
        let (a, b) = (IPAddress("172.20.10.2")!, IPAddress("172.20.10.3")!)
        d.opened(a, now: 0); d.opened(a, now: 0); d.opened(b, now: 0)
        #expect(d.count(now: 0, linger: 100) == 0) // nobody has asked for anything yet
        for device in [a, b] { _ = d.requested(device, now: 0, linger: 100) }
        #expect(d.count(now: 0, linger: 100) == 2)
        d.closed(a, now: 0); d.closed(b, now: 0)
        #expect(d.count(now: 101, linger: 100) == 1) // a still has a connection
        d.closed(a, now: 101)
        #expect(d.count(now: 150, linger: 100) == 1) // and lingers after its last one
        #expect(d.count(now: 300, linger: 100) == 0)
    }

    @Test func saysWhenTheNumberOfDevicesChangesAndWhenToLookAgain() {
        var d = Devices()
        let a = IPAddress("172.20.10.2")!
        func look(_ now: TimeInterval, _ changed: Bool, until: TimeInterval = .infinity, _ line: Int = #line) {
            let answer = d.changed(now: now, linger: 100)
            #expect(answer == changed && d.until == until, "line \(line)")
        }
        look(0, false)
        d.opened(a, now: 0)
        look(0, false)
        _ = d.requested(a, now: 0, linger: 100)
        look(0, true)
        d.opened(a, now: 1) // a second connection is no second device
        look(1, false)
        d.closed(a, now: 5); d.closed(a, now: 7)
        look(7, false, until: 107)
        look(106, false, until: 107)
        look(107, true)
    }

    @Test func letsInNoMoreDevicesThanTheLimit() {
        var d = Devices()
        let all = (2...4).map { IPAddress("172.20.10.\($0)")! }
        func asks(_ i: Int, _ now: TimeInterval) -> Bool {
            d.opened(all[i], now: now)
            defer { d.closed(all[i], now: now) }
            return d.requested(all[i], now: now, linger: 100, limit: 2)
        }
        #expect(asks(0, 0) && asks(1, 50))
        #expect(!asks(2, 60) && !asks(2, 99))
        #expect(d.count(now: 99, linger: 100) == 2, "one that is refused does not count")
        #expect(asks(0, 99), "one that is in stays in")
        #expect(asks(2, 151), "the second one has left, so there is room")
        #expect(!asks(1, 152))
    }

    @Test func tellsADeviceTooManyThatItIsNotAllowed() async throws {
        try await blocking {
            let echo = TestServer.echo()
            let s = try Running(limits { $0.devices = 0 })
            for command in [1, 3] as [UInt8] {
                let c = try s.connect()
                #expect(try c.login() == 0)
                #expect(try c.ask(command, loopback, echo.port).code == 2)
                #expect(try c.isClosed())
            }
            #expect(s.stats.devices == 0)
            let details = ConnectDetails(host: "127.0.0.1", port: s.server.port, login: Credentials(user: "user", pass: "pass"))
            #expect(details.check(over: if_nametoindex("lo0")) == .deviceLimit)
        }
    }

    @Test func tellsWhenADeviceComesAndGoesAndSleepsInBetween() async throws {
        try await blocking {
            let (echo, count) = (TestServer.echo(), Counter())
            var limits = SocksLimits()
            (limits.handshakeTimeout, limits.deviceLinger) = (0.4, 0.4)
            let server = SocksServer(credentials: nil, targets: TargetPolicy { _ in true }, limits: limits)
            server.devicesChanged = { count.add() }
            try server.start(address: loopback, port: 0)
            defer { server.stop() }
            /// How long the server sleeps now if nobody says anything.
            func rest() -> TimeInterval? {
                let (answer, done) = (Box<TimeInterval?>(0), DispatchSemaphore(value: 0))
                server.events.post { answer.value = server.tick(); done.signal() }
                done.wait()
                return answer.value
            }
            #expect(rest() == nil)
            let c = try TestSocket.connect(server.port)
            c.send([5, 1, 0])
            _ = try c.read(2)
            #expect(count.value == 0)
            _ = try c.ask(1, loopback, echo.port)
            #expect(eventually { count.value == 1 })
            // For its 300 seconds, or after a slow lookup for the 10 it had to connect: that
            // deadline stays, and wakes the server once for nothing.
            #expect(eventually { (rest() ?? 0) > 5 }, "an open connection does not keep the server awake")
            c.send([1])
            #expect(try c.read(1) == [1])
            c.close()
            #expect(eventually { server.stats.connections == 0 })
            #expect((rest() ?? 0) <= 0.4, "nil when the device is forgotten already")
            #expect(eventually { count.value == 2 })
            #expect(server.stats.devices == 0 && rest() == nil)
        }
    }

    @Test func aDeviceThatOnlyLooksForThePhoneDoesNotCountAndOneThatChecksOnItStays() async throws {
        try await blocking {
            let echo = TestServer.echo()
            let s = try Running(limits { $0.deviceLinger = 0.4 }, login: nil)
            func greet() throws {
                let c = try s.connect()
                c.send([5, 1, 0])
                #expect(try c.read(2) == [5, 0])
                c.close()
            }
            try greet()
            #expect(eventually { s.stats.connections == 0 })
            #expect(s.stats.devices == 0)

            let used = try s.connect()
            used.send([5, 1, 0])
            _ = try used.read(2)
            _ = try used.ask(1, loopback, echo.port)
            #expect(s.stats.devices == 1)
            used.close()
            // A connected device says hello now and then, also when nothing is loaded.
            for _ in 0..<8 {
                usleep(100_000)
                try greet()
                #expect(s.stats.devices == 1)
            }
            #expect(eventually { s.stats.devices == 0 })
        }
    }

    // MARK: UDP

    @Test func relaysUDPForTheClientThatAskedAndNobodyElse() async throws {
        try await blocking {
            let echo = UDPEcho()
            let s = try Running(names: ["echo": [loopback]])
            let c = try s.connect()
            _ = try c.login()
            let relay = try c.ask(3, IPAddress("0.0.0.0")!, 0)
            #expect(relay.code == 0)
            let mine = TestSocket.udp()
            let header: [UInt8] = [0, 0, 0] + Endpoint(loopback, UInt16(echo.port)).socks
            func say(_ text: String) -> [UInt8] { header + text.utf8 }

            #expect(mine.exchange(say("hi"), with: relay.port) == say("hi"))
            let named = [0, 0, 0, 3, 4] + "echo".utf8 + [UInt8(echo.port >> 8), UInt8(echo.port & 255)]
            #expect(mine.exchange(named + "yo".utf8, with: relay.port) == say("yo"))

            #expect(TestSocket.udp().exchange(say("no"), with: relay.port, wait: 0.3) == nil, "another socket")
            var fragment = say("no")
            fragment[2] = 1
            #expect(mine.exchange(fragment, with: relay.port, wait: 0.3) == nil, "a fragment")
            for length in 0..<header.count { _ = mine.exchange(Array(header[..<length]), with: relay.port, wait: 0.005) }
            #expect(mine.exchange(say("ok"), with: relay.port) == say("ok"))

            c.close()
            #expect(eventually { mine.exchange(say("x"), with: relay.port, wait: 0.1) == nil })
        }
    }

    @Test func relaysUDPOverIPv6() async throws {
        try await blocking {
            let echo = UDPEcho(loopback6)
            let s = try Running()
            let c = try s.connect()
            _ = try c.login()
            let relay = try c.ask(3, loopback, 0)
            let message: [UInt8] = [0, 0, 0] + Endpoint(loopback6, UInt16(echo.port)).socks + [66]
            #expect(TestSocket.udp().exchange(message, with: relay.port) == message)
        }
    }

    @Test func appliesThePolicyToUDP() async throws {
        try await blocking {
            let echo = UDPEcho()
            let s = try Running(names: ["echo": [loopback]], allows: { _ in false })
            let c = try s.connect()
            _ = try c.login()
            let relay = try c.ask(3, loopback, 0)
            #expect(relay.code == 0)
            let port = [UInt8(echo.port >> 8), UInt8(echo.port & 255)]
            let client = TestSocket.udp()
            #expect(client.exchange([0, 0, 0, 1, 127, 0, 0, 1] + port + [1], with: relay.port, wait: 0.3) == nil)
            #expect(client.exchange([0, 0, 0, 3, 4] + "echo".utf8 + port + [1], with: relay.port, wait: 0.3) == nil)
        }
    }

    /// An address can become a local one when the phone changes networks.
    @Test func asksThePolicyAboutEveryDatagramToAName() async throws {
        final class Switch: @unchecked Sendable {
            private let lock = NSLock()
            private var value = true
            var on: Bool {
                get { lock.withLock { value } }
                set { lock.withLock { value = newValue } }
            }
        }
        try await blocking {
            let (echo, allowed) = (UDPEcho(), Switch())
            let s = try Running(names: ["echo": [loopback]], allows: { _ in allowed.on })
            let c = try s.connect()
            _ = try c.login()
            let relay = try c.ask(3, loopback, 0)
            let port = [UInt8(echo.port >> 8), UInt8(echo.port & 255)]
            let message: [UInt8] = [0, 0, 0, 3, 4] + "echo".utf8 + port + [1]
            let client = TestSocket.udp()
            #expect(client.exchange(message, with: relay.port) != nil)
            allowed.on = false
            for _ in 1...2 { #expect(client.exchange(message, with: relay.port, wait: 0.3) == nil) }
            allowed.on = true
            #expect(client.exchange(message, with: relay.port) != nil)
        }
    }

    @Test func closesAnIdleUDPAssociation() async throws {
        try await blocking {
            let s = try Running(limits { $0.udpIdleTimeout = 0.3 })
            let c = try s.connect()
            _ = try c.login()
            _ = try c.ask(3, loopback, 0)
            #expect(try c.isClosed())
        }
    }

    // MARK: Starting and stopping

    @Test func stopClosesEverythingAtOnce() async throws {
        try await blocking {
            let hold = TestServer { s in _ = try s.read(1) }
            let s = try Running()
            let (waiting, active) = (try s.connect(), try s.connect(to: hold.port))
            let port = s.server.port
            let start = monotonicTime()
            s.server.stop()
            #expect(monotonicTime() - start < 1.5)
            #expect(try waiting.isClosed())
            #expect(try active.isClosed())
            #expect(!s.server.isRunning)
            #expect(s.stats.connections == 0)
            #expect(throws: SocketError.self) { try TestSocket.connect(port) }
        }
    }

    @Test func startsOnceAndNotAfterStop() throws {
        let policy = TargetPolicy { _ in true }
        let stopped = SocksServer(credentials: .generate(), targets: policy)
        stopped.stop()
        #expect(throws: SocketError.self) { try stopped.start(address: loopback, port: 0) }
        let s = try Running()
        #expect(throws: SocketError.self) { try s.server.start(address: loopback, port: 0) }
        let other = SocksServer(credentials: .generate(), targets: policy)
        let taken = #expect(throws: SocketError.self) {
            try other.start(address: loopback, port: UInt16(s.server.port))
        }
        #expect(taken?.code == EADDRINUSE)
    }

    @Test func listensOnlyOnTheInterfaceItWasGiven() async throws {
        try await blocking {
            let policy = TargetPolicy { _ in true }
            let other = try #require(Interface.current().first { $0.name != "lo0" })
            for (index, reachable) in [(if_nametoindex("lo0"), true), (other.index, false)] {
                let server = SocksServer(credentials: .generate(), targets: policy)
                try server.start(address: loopback, port: 0, interface: index)
                defer { server.stop() }
                let probe = TestSocket(fd: socket(AF_INET, SOCK_STREAM, 0))
                prepare(probe.fd) // do not wait for an answer that never comes
                _ = Endpoint(loopback, UInt16(server.port)).withSockaddr { connect(probe.fd, $0, $1) }
                var item = pollfd(fd: probe.fd, events: Int16(POLLOUT), revents: 0)
                let connected = poll(&item, 1, 500) == 1 && item.revents & Int16(POLLHUP | POLLERR) == 0
                #expect(connected == reachable)
            }
        }
    }
}

private struct Kept { let running: Running, socket: TestSocket }

extension Running {
    fileprivate func connectKeeping() throws -> Kept { Kept(running: self, socket: try connect()) }
}

struct ShareSessionTests {
    private final class Hotspot: @unchecked Sendable {
        private let lock = NSLock()
        private var value: Link?
        var link: Link? {
            get { lock.withLock { value } }
            set { lock.withLock { value = newValue } }
        }
    }

    // This computer's loopback interface plays the hotspot.
    private let link = Link(interface: "lo0", index: if_nametoindex("lo0"), subnet: Subnet("127.0.0.1/8"))

    private let changes = Counter()

    private func session(_ port: Int..., on hotspot: Hotspot, _ login: Credentials? = nil, limit: Int? = nil) -> ShareSession {
        ShareSession(ports: port, login: login, limit: limit, hotspot: { hotspot.link }, changed: { [changes] in changes.add() }) { login, _ in
            SocksServer(credentials: login, targets: TargetPolicy { _ in true }, resolver: resolver())
        }
    }

    @Test(arguments: [nil, Credentials(user: "anna", pass: "secret")])
    func followsTheHotspotAndKeepsItsLogin(_ login: Credentials?) async throws {
        try await blocking { [self] in
            let (port, hotspot, echo) = (TestSocket.udp().port, Hotspot(), TestServer.echo())
            let session = session(port, on: hotspot, login, limit: 3)
            try session.start()
            defer { session.stop() }
            #expect(session.status.login == login && session.status.limit == 3)
            #expect(session.status.phase == .waitingForHotspot)
            #expect(session.status.host == "172.20.10.1")
            #expect(throws: SocketError.self) { try TestSocket.connect(port) }

            for _ in 1...2 {
                hotspot.link = link
                session.lookNow()
                #expect(session.status.phase == .sharing)
                let before = changes.value
                session.lookNow() // some other network has changed
                #expect(changes.value == before)
                #expect(session.status.host == "127.0.0.1")
                let c = try TestSocket.connect(port)
                if let login {
                    #expect(try c.login(login.user, login.pass) == 0)
                } else {
                    c.send([5, 1, 0])
                    #expect(try c.read(2) == [5, 0])
                }
                #expect(try c.ask(1, loopback, echo.port).code == 0)
                c.send([1, 2, 3])
                #expect(try c.read(3) == [1, 2, 3])
                #expect(eventually { changes.value == before + 1 }, "a device came")
                #expect(session.status.stats.devices == 1)
                hotspot.link = nil
                session.lookNow()
                #expect(try c.isClosed())
                #expect(session.status.phase == .waitingForHotspot)
                #expect(changes.value == before + 2)
            }
        }
    }

    @Test func saysWhenThePortIsTakenAndTriesAgain() async throws {
        try await blocking { [self] in
            var other: TestServer? = TestServer { _ in }
            let hotspot = Hotspot()
            hotspot.link = link
            let session = session(other!.port, on: hotspot)
            try session.start(retryAfter: 0.05)
            defer { session.stop() }
            #expect(session.status.phase == .portsTaken)
            other = nil
            #expect(eventually { session.status.phase == .sharing })
            #expect(changes.value == 2, "tries that change nothing are not told")
        }
    }

    @Test func takesTheNextPortWhenOneIsTaken() async throws {
        try await blocking { [self] in
            let (other, free, hotspot) = (TestServer { _ in }, TestSocket.udp().port, Hotspot())
            hotspot.link = link
            let session = session(other.port, free, on: hotspot)
            try session.start()
            defer { session.stop() }
            #expect(session.status.phase == .sharing && session.status.port == free)
            _ = try TestSocket.connect(free)
        }
    }

    /// The Wi-Fi an iPhone has joined, even another iPhone's hotspot, is somebody else's.
    @Test(arguments: ["192.168.1.5/24", "192.168.43.7/24", "172.20.10.3/28"])
    func neverSharesOverAWifiThatWasJoined(_ address: String) async throws {
        try await blocking { [changes] in
            let loopback = if_nametoindex("lo0")
            let joined = [
                Interface(name: "pdp_ip0", index: 2, subnets: [Subnet("10.64.1.2/32")]),
                Interface(name: "en0", index: loopback, subnets: [Subnet(address)]),
            ]
            let all = Box(joined)
            let session = ShareSession(
                ports: [TestSocket.udp().port], login: nil, hotspot: { Link.hotspot(all.value) }, changed: { changes.add() }
            ) { login, link in
                #expect(link.interface == "bridge100")
                return SocksServer(credentials: login, targets: TargetPolicy { _ in true })
            }
            try session.start()
            defer { session.stop() }
            #expect(session.status.phase == .waitingForHotspot && changes.value == 0)
            all.value = joined + [Interface(name: "bridge100", index: loopback, subnets: [Subnet("127.0.0.1/8"), Subnet("172.20.10.1/28")])]
            #expect(Link.hotspot(all.value)?.subnet == Subnet("172.20.10.1/28"), "both at the same time")
            all.value = joined
            session.lookNow()
            #expect(session.status.phase == .waitingForHotspot)
        }
    }

    @Test func listensOnlyToMessagesAboutAddresses() async throws {
        try await blocking {
            var pair: [Int32] = [-1, -1]
            #expect(socketpair(AF_UNIX, SOCK_DGRAM, 0, &pair) == 0)
            pair.forEach(prepare)
            let (count, end) = (Counter(), TestSocket(fd: pair[1]))
            let queue = DispatchQueue(label: "events")
            let events = NetworkEvents(pair[0], on: queue) { count.add() }
            func say(_ type: Int32) { end.send([4, 0, 5, UInt8(type)]) }
            #if os(macOS)
            let (routes, addresses) = ([RTM_ADD, RTM_DELETE], [RTM_NEWADDR, RTM_DELADDR, RTM_IFINFO])
            #else // the same, but only the Mac's SDK has the names
            let (routes, addresses): ([Int32], [Int32]) = ([1, 2], [12, 13, 14])
            #endif
            routes.forEach(say)
            usleep(100_000)
            #expect(count.value == 0)
            for (i, type) in addresses.enumerated() {
                say(type)
                #expect(eventually { count.value == i + 1 })
            }
            withExtendedLifetime(events) {}
        }
    }

    #if os(macOS)
    /// Makes a real network like the one of an iPhone's hotspot, so it needs a computer
    /// where nobody minds and sudo asks for no password. GitHub's are like that.
    @Test(.enabled(if: ProcessInfo.processInfo.environment["TETHER_CHANGE_NETWORK"] == "1"))
    func seesARealHotspotComeAndGo() async throws {
        try await blocking { [changes] in
            func ifconfig(_ arguments: String...) throws {
                let process = Process()
                process.executableURL = URL(filePath: "/usr/bin/sudo")
                process.arguments = ["-n", "/sbin/ifconfig", "bridge77"] + arguments
                try process.run()
                process.waitUntilExit()
                try #require(process.terminationStatus == 0)
            }
            let session = ShareSession(ports: [TestSocket.udp().port], login: nil, limit: nil) { changes.add() }
            try session.start()
            defer { session.stop() }
            #expect(session.status.phase == .waitingForHotspot)
            for _ in 1...2 {
                try ifconfig("create")
                do {
                    try ifconfig("inet", "172.20.10.1/28", "up")
                    #expect(eventually { session.status.phase == .sharing })
                    #expect(session.status.host == "172.20.10.1")
                } catch {
                    try? ifconfig("destroy")
                    throw error
                }
                try ifconfig("destroy")
                #expect(eventually { session.status.phase == .waitingForHotspot })
            }
            #expect(changes.value == 4)
        }
    }
    #endif
}

struct ConnectDetailsTests {
    private func details(_ port: Int, _ pass: String = "pass") -> ConnectDetails {
        ConnectDetails(host: "127.0.0.1", port: port, login: Credentials(user: "user", pass: pass))
    }

    @Test func tellsApartWhatCanGoWrong() async throws {
        try await blocking {
            let lo = if_nametoindex("lo0")
            let s = try Running()
            #expect(details(s.server.port).check(over: lo) == nil)
            #expect(details(s.server.port, "wrong").check(over: lo) == .loginRefused)
            #expect(details(TestSocket.udp().port).check(over: lo) == .phoneUnreachable)
            let web = TestServer { $0.send(Array("HTTP/1.1 400 Bad Request\r\n\r\n".utf8)) }
            #expect(details(web.port).check(over: lo) == .notAProxy)
            let silent = TestServer { s in _ = try s.read(100) }
            let start = monotonicTime()
            #expect(details(silent.port).check(over: lo, timeout: 0.5) == .notAProxy)
            #expect(monotonicTime() - start < 2)
        }
    }

    @Test func offersOnlyWhatItHas() async throws {
        try await blocking {
            let lo = if_nametoindex("lo0")
            let (open, closed) = (try Running(login: nil), try Running())
            #expect(ConnectDetails(host: "127.0.0.1", port: open.server.port).check(over: lo) == nil)
            #expect(ConnectDetails(host: "127.0.0.1", port: closed.server.port).check(over: lo) == .loginWanted)
            #expect(details(open.server.port).check(over: lo) == .loginNotWanted)
            // Offers one method, and is not talked into another one.
            for (login, greeting, other) in [(nil, [5, 1, 0], 2), (Credentials(user: "u", pass: "p"), [5, 1, 2], 0)]
                as [(Credentials?, [UInt8], UInt8)] {
                let phone = TestServer { (s: TestSocket) throws in
                    #expect(try s.read(3) == greeting)
                    s.send([5, other])
                    #expect(try s.readAll().isEmpty)
                }
                let details = ConnectDetails(host: "127.0.0.1", port: phone.port, login: login)
                #expect(details.check(over: lo) == .notAProxy)
            }
        }
    }

    @Test func neverUsesAnotherInterface() async throws {
        try await blocking {
            let s = try Running()
            let other = try #require(Interface.current().first { $0.name != "lo0" })
            #expect(details(s.server.port).check(over: other.index, timeout: 0.5) == .phoneUnreachable)
        }
    }
}
