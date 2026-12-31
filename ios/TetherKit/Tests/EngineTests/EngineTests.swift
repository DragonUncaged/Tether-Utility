import Darwin
import Foundation
import Testing
@testable import TetherKit

/// Runs desktop/e2e/testphone, the project's stand-in for a sharing phone.
private final class TestPhone {
    static let program = ProcessInfo.processInfo.environment["TETHER_TESTPHONE"] ?? ""
    private let process = Process()
    let details: ConnectDetails

    /// Its login, if it wants one, is always the same.
    init(port: Int, wantsLogin: Bool = false) throws {
        let login = Credentials(user: "test-user", pass: "test-pass")
        details = ConnectDetails(host: "127.0.0.1", port: port, login: wantsLogin ? login : nil)
        process.executableURL = URL(fileURLWithPath: Self.program)
        process.arguments = ["-listen", "127.0.0.1:\(port)"] + (wantsLogin ? ["-login"] : [])
        process.standardOutput = FileHandle.nullDevice
        try process.run()
        for _ in 0..<100 where details.check(over: if_nametoindex("lo0")) != nil { usleep(50_000) }
    }

    func stop() {
        process.terminate()
        process.waitUntilExit()
    }

    deinit { if process.isRunning { stop() } }

    static func freePort() -> Int {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        defer { close(fd) }
        _ = Endpoint(IPAddress("127.0.0.1")!, 0).withSockaddr { bind(fd, $0, $1) }
        return Int(localEndpoint(fd)!.port)
    }
}

/// Echo servers on this computer that the "phone" reaches as "localhost".
private final class Echo {
    private let process = Process()
    private let input = Pipe()
    let port: Int

    /// The Swift server's own tests have these in Swift. Here a process of its own
    /// keeps the engine's descriptors apart from the test's.
    init() throws {
        process.executableURL = URL(fileURLWithPath: "/usr/bin/python3")
        process.arguments = ["-I", "-c", """
        import socket, sys, threading
        def tcp(c):
            with c:
                while d := c.recv(65536): c.sendall(d)
        while True: # until a port is free for both
            s = socket.create_server(("127.0.0.1", 0), backlog=512); port = s.getsockname()[1]
            u = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
            try: u.bind(("127.0.0.1", port)); break
            except OSError: s.close()
        def udp():
            while True:
                d, a = u.recvfrom(65536); u.sendto(d, a)
        def quit(): sys.stdin.read(); import os; os._exit(0)
        threading.Thread(target=quit, daemon=True).start()
        threading.Thread(target=udp, daemon=True).start()
        print(port, flush=True)
        while True: threading.Thread(target=tcp, args=(s.accept()[0],), daemon=True).start()
        """]
        process.standardInput = input
        let output = Pipe()
        process.standardOutput = output
        try process.run()
        let line = String(decoding: output.fileHandleForReading.availableData, as: UTF8.self)
        port = try #require(Int(line.trimmingCharacters(in: .newlines)))
    }

    deinit { process.terminate() }
}

/// Finds every name on this computer.
private let here: @Sendable (String) -> [IPAddress] = { _ in [IPAddress("127.0.0.1")!] }

/// Refuses every target and remembers which were asked for.
private final class Asked: @unchecked Sendable {
    private let lock = NSLock()
    private var seen: Set<IPAddress> = []
    var all: Set<IPAddress> { lock.withLock { seen } }

    func add(_ address: IPAddress) -> Bool {
        lock.withLock { _ = seen.insert(address) }
        return false
    }
}

private func openDescriptors() -> Int { (0..<1024).filter { fcntl($0, F_GETFD) >= 0 }.count }

private func memoryInUse() -> Double {
    var info = task_vm_info_data_t()
    var count = mach_msg_type_number_t(MemoryLayout<task_vm_info_data_t>.size / MemoryLayout<natural_t>.size)
    _ = withUnsafeMutablePointer(to: &info) {
        $0.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
            task_info(mach_task_self_, task_flavor_t(TASK_VM_INFO), $0, &count)
        }
    }
    return Double(info.phys_footprint) / 1_048_576
}

/// The real engine between hand-made packets and a proxy. It has global state, so
/// one test runs at a time.
@Suite(.serialized)
struct EngineTests {
    @Test func answersDNSItselfWithPlaceholders() throws {
        let phone = try TestPhone(port: TestPhone.freePort())
        let device = try FakeDevice(phone.details)
        let placeholders = Subnet("198.19.0.0/16")
        let (a, b) = (try device.lookUp("one.test"), try device.lookUp("two.test"))
        #expect(placeholders.contains(a) && placeholders.contains(b) && a != b)
        #expect(try device.lookUp("ONE.test") == a)
        // No IPv6 addresses and no HTTPS records, so apps go straight to IPv4.
        for type: UInt8 in [28, 65] { #expect(try device.ask("one.test", type: type)[6...7] == [0, 0]) }
    }

    @Test(arguments: [false, true])
    func carriesTCPByNameAndByAddress(_ wantsLogin: Bool) throws {
        let phone = try TestPhone(port: TestPhone.freePort(), wantsLogin: wantsLogin)
        let echo = try Echo()
        let device = try FakeDevice(phone.details)
        for address in [try device.lookUp("localhost"), IPAddress("127.0.0.1")!] {
            let c = try device.connect(address, echo.port)
            c.send(Array("hello".utf8))
            #expect(try c.read(5) == Array("hello".utf8))
            c.finish()
            #expect(try c.read(1).isEmpty)
        }
        #expect(device.engine.traffic.bytesUp > 0 && device.engine.traffic.bytesDown > 0)
        #expect(!device.failed)
    }

    @Test(arguments: [false, true])
    func carriesUDPAndAnswersFromTheAddressThatWasAsked(_ wantsLogin: Bool) throws {
        let phone = try TestPhone(port: TestPhone.freePort(), wantsLogin: wantsLogin)
        let echo = try Echo()
        let device = try FakeDevice(phone.details)
        let (port, target) = (device.newPort(), Endpoint(try device.lookUp("localhost"), UInt16(echo.port)))
        for size in [1, 1200, 1400] {
            let message = [UInt8](repeating: 7, count: size)
            device.sendUDP(message, from: port, to: target)
            let answer = try device.next(port)
            #expect(answer.payload == message)
            #expect(answer.from == target)
        }
    }

    @Test func carriesALotOfDataIntact() throws {
        let phone = try TestPhone(port: TestPhone.freePort())
        let echo = try Echo()
        let device = try FakeDevice(phone.details)
        let c = try device.connect(try device.lookUp("localhost"), echo.port)
        let data = (0..<2_000_000).map { UInt8(truncatingIfNeeded: $0 &* 31 >> 3) }
        var back: [UInt8] = []
        for start in stride(from: 0, to: data.count, by: 50_000) {
            c.send(Array(data[start..<start + 50_000]))
            back += try c.read(50_000)
        }
        #expect(back == data)
    }

    @Test func passesOnAddressesOfBothKindsUnchanged() throws {
        let asked = Asked()
        let login = Credentials(user: "user", pass: "pass")
        let server = SocksServer(credentials: login, targets: TargetPolicy { asked.add($0) })
        try server.start(address: IPAddress("127.0.0.1")!, port: 0)
        defer { server.stop() }
        let device = try FakeDevice(ConnectDetails(host: "127.0.0.1", port: server.port, login: login))
        for text in ["203.0.113.7", "2001:db8::7"] {
            let c = try device.connect(IPAddress(text)!, 80)
            #expect(try c.read(1).isEmpty)
            #expect(c.ended)
        }
        for text in ["203.0.113.8", "2001:db8::8"] {
            device.sendUDP([1], from: device.newPort(), to: Endpoint(IPAddress(text)!, 443))
        }
        for _ in 0..<100 where asked.all.count < 4 { usleep(20_000) }
        #expect(asked.all == Set(["203.0.113.7", "2001:db8::7", "203.0.113.8", "2001:db8::8"].map { IPAddress($0)! }))
    }

    @Test func nothingFallsBackWhenThePhoneDisappears() throws {
        let port = TestPhone.freePort()
        let phone = try TestPhone(port: port)
        let echo = try Echo()
        let device = try FakeDevice(phone.details)
        let before = try device.connect(try device.lookUp("localhost"), echo.port)
        before.send([1])
        #expect(try before.read(1) == [1])

        phone.stop()
        #expect(try before.read(1).isEmpty)
        let during = try device.connect(try device.lookUp("localhost"), echo.port)
        during.send([2])
        #expect(try during.read(1).isEmpty)
        #expect(during.ended)
        #expect(!device.failed, "the tunnel itself must stay up")

        let again = try TestPhone(port: port)
        let after = try device.connect(try device.lookUp("localhost"), echo.port)
        after.send([3])
        #expect(try after.read(1) == [3])
        again.stop()
    }

    @Test func reachesThePhoneOverTheGivenInterfaceOnly() throws {
        let phone = try TestPhone(port: TestPhone.freePort())
        let echo = try Echo()
        let other = try #require(Interface.current().first { $0.name != "lo0" })
        let device = try FakeDevice(phone.details, interface: other.index)
        let c = try device.connect(try device.lookUp("localhost"), echo.port)
        c.send([1])
        #expect(try c.read(1, timeout: 15).isEmpty)
        #expect(c.ended)
    }

    @Test func passesOnLoginsWithOddCharacters() throws {
        // Not with testphone: its login is always the same.
        let login = Credentials(user: "ü: '\"\\ #{}", pass: "%TAG é\t🧪 \u{85}-")
        let server = SocksServer(credentials: login, targets: TargetPolicy { _ in true }, resolver: here)
        try server.start(address: IPAddress("127.0.0.1")!, port: 0)
        defer { server.stop() }
        let echo = try Echo()
        let device = try FakeDevice(ConnectDetails(host: "127.0.0.1", port: server.port, login: login))
        let c = try device.connect(try device.lookUp("echo.test"), echo.port)
        c.send([1])
        #expect(try c.read(1) == [1])
    }

    @Test(arguments: [nil, Credentials(user: "user", pass: "pass")])
    func worksWithTheSharingServerOfThisApp(_ login: Credentials?) throws {
        let server = SocksServer(
            credentials: login, targets: TargetPolicy { _ in true }, resolver: here
        )
        try server.start(address: IPAddress("127.0.0.1")!, port: 0)
        defer { server.stop() }
        let echo = try Echo()
        let device = try FakeDevice(ConnectDetails(host: "127.0.0.1", port: server.port, login: login))
        let address = try device.lookUp("localhost")
        let c = try device.connect(address, echo.port)
        c.send([1, 2])
        #expect(try c.read(2) == [1, 2])
        let port = device.newPort()
        device.sendUDP([9], from: port, to: Endpoint(address, UInt16(echo.port)))
        #expect(try device.next(port).payload == [9])
        #expect(server.stats.devices == 1)
    }

    @Test func startsAndStopsAgainAndAgain() throws {
        let phone = try TestPhone(port: TestPhone.freePort())
        _ = try FakeDevice(phone.details).lookUp("warm.up")
        let before = openDescriptors()
        for _ in 0..<20 {
            let device = try FakeDevice(phone.details)
            #expect(try Subnet("198.19.0.0/16").contains(device.lookUp("again.test")))
            #expect(!device.failed)
        }
        usleep(200_000)
        #expect(openDescriptors() <= before)
        // Stopping before the engine has got anywhere must not hang.
        let start = monotonicTime()
        for _ in 0..<20 { try FakeDevice(phone.details).engine.stop() }
        #expect(monotonicTime() - start < 5)
    }

    @Test func startsAgainAfterEndingByItself() throws {
        let phone = try TestPhone(port: TestPhone.freePort())
        let ended = DispatchSemaphore(value: 0)
        let broken = try TunnelEngine(hev, config: "nonsense", receive: { _ in }, failed: { ended.signal() })
        #expect(ended.wait(timeout: .now() + 5) == .success)
        broken.stop()
        #expect(try !FakeDevice(phone.details).lookUp("again.test").bytes.isEmpty)
    }

    @Test func staysWellBelowTheMemoryOfAnExtension() throws {
        let phone = try TestPhone(port: TestPhone.freePort())
        let echo = try Echo()
        let before = memoryInUse()
        let device = try FakeDevice(phone.details)
        let address = try device.lookUp("localhost")
        let block = [UInt8](repeating: 1, count: 30_000)
        var open: [FakeDevice.Connection] = []
        // More than the limit, so the oldest have to go.
        for _ in 0..<300 {
            let c = try device.connect(address, echo.port)
            c.send(block)
            #expect(try c.read(block.count) == block)
            open.append(c)
        }
        // And answers nobody picks up, which the engine has to keep.
        for c in open.suffix(200) { c.send(block); c.send(block) }
        usleep(500_000)
        let used = memoryInUse() - before
        print("memory for 256 connections: \(Int(used)) MB, including the test's own copies")
        #expect(used < 40)
        #expect(!device.failed)
    }
}
