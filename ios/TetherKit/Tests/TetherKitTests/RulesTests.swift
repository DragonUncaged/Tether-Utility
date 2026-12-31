import Foundation
import Testing
@testable import TetherKit

struct TargetPolicyTests {
    private let policy = TargetPolicy.internetOnly {
        ["203.0.113.10/24", "2001:db8:1::5/64", "10.0.0.1/0", "2001:db8::1/16"].map { Subnet($0) }
    }

    // The two lists are the same as in the Android app's TargetPolicyTest.
    @Test(arguments: [
        "1.1.1.1", "93.184.215.14", "172.32.0.1", "100.128.0.1", "2606:4700::1111",
        "64:ff9b::101:101", "2002:101:101::1",
    ])
    func letsThePublicInternetThrough(_ address: String) throws {
        #expect(policy.allows(try #require(IPAddress(address))))
    }

    @Test(arguments: [
        "0.0.0.0", "0.1.2.3", "127.0.0.1", "127.9.9.9", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.43.1",
        "169.254.169.254", "100.64.0.1", "192.0.0.4", "198.18.0.1", "224.0.0.1", "255.255.255.255",
        "::", "::1", "fe80::1", "fc00::1", "fd12:3456::1", "ff02::1",
        "::ffff:127.0.0.1", "::ffff:192.168.1.1", "::7f00:1", "64:ff9b::7f00:1", "64:ff9b::c0a8:101",
        "64:ff9b:1::1", "2002:7f00:1::1", "2002:c0a8:101::1", "172.20.10.1", TunnelEngine.dnsServer,
    ])
    func refusesThePhoneAndEverythingPrivate(_ address: String) throws {
        #expect(!policy.allows(try #require(IPAddress(address))))
    }

    @Test func refusesPublicAddressesOnOwnNetworks() throws {
        func allows(_ text: String) -> Bool { policy.allows(IPAddress(text)!) }
        #expect(!allows("203.0.113.200"))
        #expect(allows("203.0.114.1"))
        #expect(!allows("2001:db8:1::99"))
        #expect(allows("2001:db8:2::99")) // the /16 is a VPN, not a local network
    }

    @Test func subnetsCompareTheRightBits() {
        #expect(Subnet("10.0.0.0/25").contains(IPAddress("10.0.0.127")!))
        #expect(!Subnet("10.0.0.0/25").contains(IPAddress("10.0.0.128")!))
        #expect(!Subnet("0.0.0.0/0").contains(IPAddress("::1")!))
        #expect(Subnet("10.0.0.1/32").contains(IPAddress("10.0.0.1")!))
    }
}

struct InterfaceTests {
    private func interface(_ name: String, _ index: UInt32, _ subnets: String...) -> Interface {
        Interface(name: name, index: index, subnets: subnets.map { Subnet($0) })
    }

    @Test func findsThePersonalHotspotAndNothingElse() {
        let others = [
            interface("lo0", 1, "127.0.0.1/8"), interface("pdp_ip0", 2, "10.64.1.2/32"),
            interface("en0", 3, "192.168.1.5/24"), interface("utun3", 4, "198.18.0.1/32"),
            interface("bridge101", 5, "8.8.4.4/24"),
        ]
        #expect(Link.hotspot(others) == nil)
        let hotspot = interface("bridge100", 9, "fe80::1/64", "172.20.10.1/28")
        #expect(Link.hotspot(others + [hotspot])
            == Link(interface: "bridge100", index: 9, subnet: Subnet("172.20.10.1/28")))
    }

    @Test func reachesThePhoneOverItsOwnNetworkOnly() {
        let phone = IPAddress("192.168.43.1")!
        let cellular = interface("pdp_ip0", 2, "192.168.43.9/24")
        #expect(Link.toPhone(phone, [cellular, interface("en0", 3, "192.168.1.5/24")]) == nil)
        #expect(Link.toPhone(phone, [cellular, interface("en0", 3, "192.168.43.7/24")])?.index == 3)
        #expect(Link.toPhone(phone, [interface("en0", 3, "192.168.43.1/24")]) == nil) // that is this device
    }

    @Test func readsThisComputersInterfaces() {
        let loopback = Interface.current().first { $0.name == "lo0" }
        #expect(loopback?.subnets.contains(Subnet("127.0.0.1/8")) == true)
        #expect(loopback?.subnets.contains(Subnet("::1/128")) == true)
    }
}

struct CredentialsTests {
    @Test func areNewEveryTimeAndMatchOnlyThemselves() {
        let (a, b) = (Credentials.generate(), Credentials.generate())
        #expect(a.user != b.user && a.pass != b.pass)
        #expect(a.user.count == 8 && a.pass.count == 16)
        func match(_ user: String, _ pass: String) -> Bool { a.matches(user: Array(user.utf8), pass: Array(pass.utf8)) }
        #expect(match(a.user, a.pass))
        #expect(!match(a.user, b.pass))
        #expect(!match(b.user, a.pass))
        #expect(!match("", ""))
        #expect(!match(a.user, a.pass + a.pass))
        #expect(!match(a.user, String(a.pass.dropLast())))
    }
}

struct FailureTests {
    @Test func survivesTheTripToTheApp() {
        for failure in TunnelFailure.allCases {
            let error = NSError(domain: TunnelFailure.errorDomain, code: failure.rawValue)
            #expect(TunnelFailure(error) == failure)
            #expect(TunnelFailure(failure as any Error) == failure)
        }
        #expect(TunnelFailure(NSError(domain: "other", code: 1)) == nil)
    }

    @Test func engineConfigurationEscapesEverything() throws {
        let login = Credentials(user: "u'\"\n: x", pass: "päß#1")
        let details = ConnectDetails(host: "192.168.43.1", port: 1080, login: login)
        let text = try details.engineConfig(interface: 7)
        #expect(text.contains(#"username: "u\U00000027\U00000022\U0000000a\U0000003a\U00000020x""#))
        #expect(text.contains(#"password: "p\U000000e4\U000000df\U000000231""#))
        #expect(text.contains("mark: 7"))
        #expect(throws: TunnelFailure.loginRefused) {
            try ConnectDetails(host: "10.0.0.1", port: 1, login: .init(user: "a", pass: "b\0c")).engineConfig(interface: 1)
        }
        #expect(throws: TunnelFailure.phoneUnreachable) {
            try ConnectDetails(host: "a\nb", port: 1, login: login).engineConfig(interface: 1)
        }
    }
}
