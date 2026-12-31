import Foundation
import Testing
@testable import TetherKit

struct ConnectScreenTests {
    private let router = IPAddress("192.168.43.1")!
    private let target = ConnectDetails(host: "192.168.43.1")

    private func screen(
        _ phase: TunnelPhase = .off, mode: TunnelMode = .connect, status: TunnelStatus? = nil, joining: Bool = false,
        router: Router = .none, waiting: ConnectDetails? = nil, target: ConnectDetails? = nil, failure: TunnelFailure? = nil
    ) -> ConnectScreen {
        ConnectScreen(
            phase: phase, mode: mode, status: status, joining: joining, router: router,
            waiting: waiting, target: target, failure: failure
        )
    }

    private func connected(_ problem: TunnelFailure? = nil) -> TunnelStatus {
        .connected(ConnectionStatus(host: "192.168.43.1", port: 1080, problem: problem))
    }

    @Test func asksForTheHotspotOnlyWithoutWifi() {
        #expect(screen(router: .unknown) == .looking)
        #expect(screen(router: .none) == .joinHotspot)
        #expect(screen(router: .at(router)) == .ready(router))
    }

    @Test func saysWhenAnAddressIsNotOnThisWifi() {
        let waiting = ConnectDetails(host: "192.168.44.1", port: 1080)
        #expect(screen(router: .at(router), waiting: waiting) == .elsewhere("192.168.44.1"))
        #expect(screen(router: .none, waiting: waiting) == .joinHotspot) // there is no Wi-Fi to be on
        #expect(screen(joining: true, router: .at(router), waiting: waiting) == .busy(.joining))
        #expect(screen(router: .at(router), waiting: nil) == .ready(router), "Back leads here")
    }

    @Test(arguments: [
        "phone.local:1080", "192.168.43:1080", "[fe80::1]:1080",
        #"{"v":1,"t":"tether-utility","socks":{"h":"phone.local","p":1080}}"#,
        #"{"v":1,"t":"tether-utility","wifi":{"s":"Phone","p":"password"},"socks":{"h":"phone.local","p":1080}}"#,
    ])
    func saysWhenItNeedsAnAddressAndGotSomethingElse(_ text: String) throws {
        let host = switch try PairingText(text) {
        case let .address(host, _): host
        case let .pairing(pairing): pairing.host
        case .wifi: ""
        }
        for router in [.none, .at(router)] as [Router] {
            #expect(screen(router: router, waiting: ConnectDetails(host: host, port: 1080)) == .unusableAddress(host))
        }
    }

    @Test func asksForALoginOnlyWhenThePhoneDoes() {
        for failure in TunnelFailure.allCases {
            let shown = screen(router: .at(router), target: target, failure: failure)
            switch failure {
            case .loginWanted: #expect(shown == .login(target, refused: false))
            case .loginRefused: #expect(shown == .login(target, refused: true))
            default: #expect(shown == .ready(router))
            }
        }
        // Without a target there would be nothing to log in to.
        #expect(screen(router: .at(router), failure: .loginWanted) == .ready(router))
    }

    @Test func saysWhatTheTunnelDoes() {
        #expect(screen(joining: true, router: .at(router)) == .busy(.joining))
        #expect(screen(.starting, joining: true) == .busy(.connecting))
        #expect(screen(.on) == .connected)
        #expect(screen(.on, status: connected()) == .connected)
        #expect(screen(.on, status: connected(.phoneUnreachable)) == .offline(.phoneUnreachable))
        #expect(screen(.stopping, status: connected()) == .busy(.disconnecting))
    }

    @Test func standsAsideWhileThisPhoneShares() {
        for phase in [.starting, .on, .stopping] as [TunnelPhase] {
            #expect(screen(phase, mode: .share, router: .at(router)) == .sharing)
        }
        #expect(screen(.off, mode: .share, router: .at(router)) == .ready(router))
    }
}

struct TunnelCourseTests {
    private func run(_ phases: [TunnelPhase], begin: Bool = true, stopAfter: Int? = nil) -> [TunnelCourse.End] {
        var course = TunnelCourse()
        if begin { course.begin() }
        return phases.enumerated().compactMap { i, phase in
            if i == stopAfter { course.stop() }
            return course.follow(phase)
        }
    }

    @Test func tellsAFailedStartFromAnEnd() {
        // iOS may or may not say that it is taking a failed start down.
        #expect(run([.starting, .off]) == [.failed])
        #expect(run([.starting, .stopping, .off]) == [.failed])
        #expect(run([.off]) == [.failed], "iOS did not even try")
        #expect(run([.starting, .on, .stopping, .off]) == [.over])
        #expect(run([.starting, .on, .off, .off]) == [.over], "only once")
        #expect(run([.starting, .stopping, .off], stopAfter: 1) == [.over], "the user has cancelled it")
        #expect(run([.starting, .on, .stopping, .off, .starting, .off]) == [.over, .failed])
    }

    @Test func takesUpWhatIsUnderWayWhenTheAppOpens() {
        #expect(run([.off], begin: false).isEmpty)
        #expect(run([.on, .stopping, .off], begin: false) == [.over])
        #expect(run([.stopping, .off], begin: false) == [.over])
        #expect(run([.starting, .stopping, .off], begin: false) == [.failed])
    }

    @Test func looksOftenOnlyWhileThePhoneIsMissing() {
        let host = "192.168.43.1"
        #expect(ConnectionStatus(host: host, port: 1080, problem: nil).askAgainAfter == .seconds(60))
        #expect(ConnectionStatus(host: host, port: 1080, problem: .phoneUnreachable).askAgainAfter == .seconds(5))
        #expect(SocksLimits().deviceLinger > 60, "or a device with nothing to load comes and goes")
    }

    @Test func signalsReachWhoeverListens() async throws {
        try await blocking {
            let (signal, other) = (StatusSignal(name: "test.\(UUID())"), StatusSignal(name: "test.\(UUID())"))
            let count = Counter()
            var listener = signal.listen { count.add() }
            #expect(listener != nil)
            other.post()
            signal.post()
            #expect(eventually { count.value == 1 })
            listener = nil
            signal.post()
            usleep(200_000)
            #expect(count.value == 1)
        }
    }
}

struct ShareScreenTests {
    private let login = Credentials(user: "user", pass: "pass")

    private func sharing(_ phase: ShareStatus.Phase = .sharing, login: Credentials? = nil, devices: Int = 0, limit: Int? = nil) -> TunnelStatus {
        var stats = ShareStats()
        stats.devices = devices
        return .sharing(ShareStatus(phase: phase, host: "172.20.10.1", port: 1080, login: login, limit: limit, stats: stats))
    }

    private func screen(_ phase: TunnelPhase, _ status: TunnelStatus? = nil, mode: TunnelMode = .share) -> ShareScreen {
        ShareScreen(phase: phase, mode: mode, status: status)
    }

    @Test func followsTheTunnel() {
        #expect(screen(.off) == .start)
        #expect(screen(.starting) == .starting)
        #expect(screen(.on) == .starting) // until the extension has said how it is doing
        #expect(screen(.stopping, sharing()) == .stopping)
        #expect(screen(.on, sharing(.portsTaken)) == .portsTaken)
    }

    @Test func givesTheLoginOnlyWhenOneIsNeeded() {
        #expect(screen(.on, sharing()) == .instructions(login: nil, waiting: false))
        #expect(screen(.on, sharing(login: login)) == .instructions(login: login, waiting: false))
        #expect(screen(.on, sharing(.waitingForHotspot)) == .instructions(login: nil, waiting: true))
    }

    @Test func aComputerThatUsesThePhoneReplacesTheInstructionsUntilItIsGone() {
        #expect(screen(.on, sharing(devices: 2)) == .connected(devices: 2, limit: nil))
        #expect(screen(.on, sharing(devices: 2, limit: 5)) == .connected(devices: 2, limit: 5))
        #expect(screen(.on, sharing(devices: 0)) == .instructions(login: nil, waiting: false))
    }

    @Test func standsAsideWhileThisPhoneIsConnected() {
        for phase in [.starting, .on, .stopping] as [TunnelPhase] {
            #expect(screen(phase, mode: .connect) == .connecting)
        }
        #expect(screen(.off, mode: .connect) == .start)
    }

    @Test func showsTheCommandsOfTheREADME() throws {
        let lines = String(decoding: try fixture("README.md"), as: UTF8.self)
            .split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }
        #expect(lines.contains(DesktopCommand.macLinux))
        #expect(lines.contains(DesktopCommand.windows))
    }
}

struct ReachTests {
    private let interface = if_nametoindex("lo0")

    private func phone(login: Credentials? = nil) throws -> SocksServer {
        let server = SocksServer(credentials: login, targets: .internetOnly { [] })
        try server.start(address: loopback, port: 0)
        return server
    }

    /// Looks on a port where nobody listens, on one that is no proxy, and on `port`.
    private func reach(_ port: Int, _ login: Credentials? = nil) -> Result<ConnectDetails, TunnelFailure> {
        let other = TestServer { s in
            _ = try s.read(3)
            s.send(Array("HTTP/1.1 400 Bad Request".utf8))
        }
        return withExtendedLifetime(other) {
            ConnectDetails(host: "127.0.0.1", login: login).reach(over: interface, timeout: 5, ports: [1, other.port, port])
        }
    }

    @Test func findsThePortWithNothingTyped() async throws {
        try await blocking {
            let (login, wrong) = (Credentials(user: "u", pass: "p"), Credentials(user: "u", pass: "x"))
            let open = try phone()
            defer { open.stop() }
            let found = ConnectDetails(host: "127.0.0.1", port: open.port)
            #expect(reach(open.port) == .success(found))
            #expect(reach(open.port, login) == .failure(.loginNotWanted), "the phone has dropped its login since")

            let closed = try phone(login: login)
            defer { closed.stop() }
            #expect(reach(closed.port) == .failure(.loginWanted))
            #expect(reach(closed.port, wrong) == .failure(.loginRefused))
            #expect(reach(closed.port, login) == .success(.init(host: "127.0.0.1", port: closed.port, login: login)))
        }
    }

    @Test func saysWhatItFoundInstead() async throws {
        try await blocking {
            let gone = try phone()
            let port = gone.port
            gone.stop()
            #expect(reach(port) == .failure(.notAProxy))
            // macOS says nothing at all on a port that is taken but not listened on.
            let silent = TestSocket(fd: socket(AF_INET, SOCK_STREAM, 0))
            _ = Endpoint(loopback, 0).withSockaddr { bind(silent.fd, $0, $1) }
            let nobody = ConnectDetails(host: "127.0.0.1").reach(over: interface, timeout: 1, ports: [port, silent.port])
            #expect(nobody == .failure(.phoneUnreachable))
        }
    }

    @Test func takesAGivenPortOnly() async throws {
        try await blocking {
            let (server, gone) = (try phone(), try phone())
            defer { server.stop() }
            let other = ConnectDetails(host: "127.0.0.1", port: gone.port)
            gone.stop()
            #expect(other.reach(over: interface, timeout: 5, ports: [server.port]) == .failure(.phoneUnreachable))
        }
    }
}
