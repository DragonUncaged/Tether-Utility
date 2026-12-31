import CoreImage
import Foundation
import PairingImage
import Testing
@testable import TetherKit

private let repository = URL(fileURLWithPath: #filePath)
    .appendingPathComponent("../../../../..").standardizedFileURL

func fixture(_ path: String) throws -> Data {
    try Data(contentsOf: repository.appendingPathComponent(path))
}

/// The same values as in the Android app's and the desktop command's tests.
private let sample = Pairing(
    name: #"Zoë's "phone" <&> 📱"#,
    wifi: .init(ssid: #"Share\1234;"x""#, password: #"p/w:<&>'"\"#),
    host: "192.168.43.1", port: 1080,
    login: Credentials(user: "tu-example", pass: #"Ex4mple/+"\<&>"#)
)

/// The same without a login.
private let open: Pairing = {
    var pairing = sample
    pairing.login = nil
    return pairing
}()

struct PairingTests {
    @Test(arguments: [
        ("from-phone.json", sample), ("from-phone-no-login.json", open),
        ("from-desktop.json", sample), ("from-desktop-no-login.json", open),
    ])
    func readsWhatTheOthersWrite(_ file: String, _ pairing: Pairing) throws {
        let text = String(decoding: try fixture("testdata/qr/\(file)"), as: UTF8.self)
        #expect(try PairingText(text) == .pairing(pairing))
    }

    @Test(arguments: [("from-phone.json", sample), ("from-phone-no-login.json", open)])
    func writesExactlyWhatTheAndroidAppWrites(_ file: String, _ pairing: Pairing) throws {
        let text = String(decoding: try fixture("testdata/qr/\(file)"), as: UTF8.self)
        #expect(try pairing.encoded() == text.trimmingCharacters(in: .newlines))
    }

    @Test(arguments: [sample, open])
    func makesAQRCodeThatReadsBackTheSame(_ pairing: Pairing) throws {
        let code = try #require(pairing.qrCode())
        // As a camera would see it: larger, on white.
        let image = CIImage(cgImage: code).samplingNearest().transformed(by: .init(scaleX: 8, y: 8))
        let paper = CIImage(color: .white).cropped(to: image.extent.insetBy(dx: -40, dy: -40))
        let detector = CIDetector(ofType: CIDetectorTypeQRCode, context: nil)
        let found = detector?.features(in: image.composited(over: paper)).first as? CIQRCodeFeature
        #expect(found?.messageString == (try pairing.encoded()))
    }

    @Test func readsTheExampleInTheSchema() throws {
        let schema = try JSONSerialization.jsonObject(with: fixture("schemas/qr-payload.v1.json")) as? [String: Any]
        let examples = try #require(schema?["examples"] as? [Any])
        #expect(!examples.isEmpty)
        for example in examples {
            let text = String(decoding: try JSONSerialization.data(withJSONObject: example), as: UTF8.self)
            guard case .pairing = try PairingText(text) else { Issue.record("read as something else"); return }
        }
    }

    @Test func carriesTheDeviceLimit() throws {
        var pairing = open
        pairing.devices = 5
        let text = try pairing.encoded()
        #expect(text.hasSuffix(#""p":1080},"quota":{"devices":5}}"#), "as the Android app writes it")
        #expect(try PairingText(text) == .pairing(pairing))
    }

    @Test func refusesWhatTheOthersRefuse() throws {
        struct Case: Decodable { var name: String, text: String }
        let cases = try JSONDecoder().decode([Case].self, from: fixture("testdata/qr/invalid.json"))
        #expect(cases.count >= 25)
        #expect(cases.contains { $0.name == "null auth" })
        for c in cases {
            #expect(throws: PairingError.self, "\(c.name)") { try PairingText(c.text) }
        }
    }

    @Test(arguments: [
        #"{"v":true,"t":"tether-utility","socks":{"h":"10.0.0.1","p":1080,"auth":{"user":"u","pass":"p"}}}"#,
        #"{"v":1.0,"t":"tether-utility","socks":{"h":"10.0.0.1","p":1080,"auth":{"user":"u","pass":"p"}}}"#,
        #"{"v":1,"t":"tether-utility","socks":{"h":"10.0.0.1","p":"1080","auth":{"user":"u","pass":"p"}}}"#,
        #"{"v":1,"t":"tether-utility","socks":{"h":"10.0.0.1","p":1080,"auth":{"user":"u","pass":"p","x":1}}}"#,
        "10.0.0.1:+80", "10.0.0.1:٣", "::1:80", String(repeating: "a", count: 1024) + ":1080",
    ])
    func refusesNearMisses(_ text: String) {
        #expect(throws: PairingError.self) { try PairingText(text) }
    }

    @Test func readsTextsFromOtherApps() throws {
        #expect(try PairingText(" 192.168.43.1:1080\n") == .address(host: "192.168.43.1", port: 1080))
        #expect(try PairingText("[fd00::1]:1080") == .address(host: "fd00::1", port: 1080))
        #expect(try PairingText(#"WIFI:T:WPA;S:Share_1234;P:example\;pass;H:false;;"#)
            == .wifi(.init(ssid: "Share_1234", password: "example;pass", security: "WPA")))
        #expect(try PairingText("WIFI:S:Open;;") == .wifi(.init(ssid: "Open", password: "", security: "nopass")))
        #expect(try PairingText("WIFI:T:SAE;S:New;P:secret123;;")
            == .wifi(.init(ssid: "New", password: "secret123", security: "WPA")))
    }

    @Test func doesNotWriteWhatItWouldRefuse() {
        let changes: [(inout Pairing) -> Void] = [
            { $0.login?.pass = "" }, { $0.login?.user = "" }, { $0.login?.user = String(repeating: "x", count: 256) }, { $0.port = 0 },
            { $0.host = "bad host" }, { $0.wifi?.ssid = "" }, { $0.wifi?.password = String(repeating: "x", count: 64) },
            { $0.name = String(repeating: "x", count: 65) }, { $0.devices = 0 }, { $0.devices = 65 },
        ]
        for change in changes {
            var pairing = sample
            change(&pairing)
            #expect(throws: PairingError.self) { try pairing.encoded() }
        }
    }

    @Test func survivesOddCharacters() throws {
        var pairing = sample
        pairing.login?.pass = "a\u{0}\u{1}\n\t\u{7f}\u{85}\u{2028}é🧪"
        #expect(try PairingText(try pairing.encoded()) == .pairing(pairing))
    }
}
