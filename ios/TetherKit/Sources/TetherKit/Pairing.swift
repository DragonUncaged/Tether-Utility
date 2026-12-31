import Foundation

/// What the QR code and "Copy pairing text" contain. The format is defined in
/// schemas/qr-payload.v1.json and shared with the Android app and the desktop
/// command; testdata/qr holds what those two write, for this side's tests to read.
public struct Pairing: Equatable, Sendable {
    public struct Wifi: Equatable, Sendable {
        public var ssid: String
        public var password: String
        /// "WPA", "WEP" or "nopass".
        public var security: String

        public init(ssid: String, password: String = "", security: String? = nil) {
            self.ssid = ssid
            self.password = password
            self.security = security ?? (password.isEmpty ? "nopass" : "WPA")
        }
    }

    public var name: String?
    public var wifi: Wifi?
    public var host: String
    public var port: Int
    /// Nil when the proxy needs no login.
    public var login: Credentials?
    /// How many devices the phone serves at the same time, if there is a limit.
    public var devices: Int?

    static let deviceLimits = 1...64

    public init(name: String? = nil, wifi: Wifi? = nil, host: String, port: Int, login: Credentials? = nil, devices: Int? = nil) {
        self.name = name
        self.wifi = wifi
        self.host = host
        self.port = port
        self.login = login
        self.devices = devices
    }
}

public enum PairingError: Error, Equatable {
    case tooLong
    case notPairingText
    case unknownVersion
    case invalid(String)
}

/// A text someone scanned, pasted or typed. Only the first kind is complete: the
/// other two come from other apps and do not say whether the proxy needs a login.
public enum PairingText: Equatable, Sendable {
    case pairing(Pairing)
    case address(host: String, port: Int)
    case wifi(Pairing.Wifi)

    /// The desktop refuses anything longer.
    public static let maxBytes = 1024

    public init(_ raw: String) throws {
        let text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard text.utf8.count <= Self.maxBytes else { throw PairingError.tooLong }
        if text.hasPrefix("{") {
            self = .pairing(try Pairing(json: text))
        } else if text.uppercased().hasPrefix("WIFI:") {
            self = .wifi(try Self.parseWifi(text.dropFirst(5)))
        } else {
            self = try Self.parseAddress(text)
        }
    }

    private static func parseAddress(_ text: String) throws -> PairingText {
        guard let colon = text.lastIndex(of: ":") else { throw PairingError.notPairingText }
        var host = String(text[..<colon])
        if host.hasPrefix("["), host.hasSuffix("]") {
            host = String(host.dropFirst().dropLast())
        } else if host.contains(":") {
            throw PairingError.notPairingText
        }
        let digits = text[text.index(after: colon)...]
        guard digits.allSatisfy({ $0.isASCII && $0.isNumber }), let port = Int(digits) else {
            throw PairingError.notPairingText
        }
        try Pairing.check(host: host, port: port)
        return .address(host: host, port: port)
    }

    /// WIFI:T:WPA;S:name;P:password;; where a backslash escapes ; : , and itself.
    private static func parseWifi(_ body: Substring) throws -> Pairing.Wifi {
        var fields: [String: String] = [:]
        var key: String?
        var current = ""
        var escaped = false
        for c in body {
            if escaped {
                current.append(c)
                escaped = false
            } else if c == "\\" {
                escaped = true
            } else if c == ":", key == nil {
                key = current.uppercased()
                current = ""
            } else if c == ";" {
                if let key { fields[key] = current }
                key = nil
                current = ""
            } else {
                current.append(c)
            }
        }
        // Newer phones write "SAE" for WPA3. Joining it works the same way.
        let security: String? = switch fields["T"]?.uppercased() {
        case "WEP": "WEP"
        case "NOPASS": "nopass"
        case nil, "": nil
        default: "WPA"
        }
        let wifi = Pairing.Wifi(ssid: fields["S"] ?? "", password: fields["P"] ?? "", security: security)
        try Pairing.check(wifi: wifi)
        return wifi
    }
}

extension Pairing {
    static let version = 1
    static let type = "tether-utility"

    /// Reads the JSON strictly: unknown fields and versions are refused.
    init(json: String) throws {
        guard let root = try? JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any] else {
            throw PairingError.notPairingText
        }
        let top = Fields(root)
        guard try top.int("v") == Self.version else { throw PairingError.unknownVersion }
        guard try top.string("t") == Self.type else { throw PairingError.notPairingText }
        try top.allow(["v", "t", "name", "wifi", "socks", "quota"])

        name = try top.optionalString("name")
        if let w = try top.object("wifi") {
            try w.allow(["s", "p", "sec"])
            wifi = Wifi(
                ssid: try w.string("s"),
                password: try w.optionalString("p") ?? "",
                security: try w.optionalString("sec") ?? "WPA"
            )
        }
        guard let socks = try top.object("socks") else { throw PairingError.invalid("socks") }
        try socks.allow(["h", "p", "auth"])
        host = try socks.string("h")
        port = try socks.int("p")
        // Only a missing login means "none". A null one is a mistake of the writer.
        guard !socks.isNull("auth") else { throw PairingError.invalid("auth") }
        if let auth = try socks.object("auth") {
            try auth.allow(["user", "pass"])
            login = Credentials(user: try auth.string("user"), pass: try auth.string("pass"))
        }
        if let quota = try top.object("quota") {
            try quota.allow(["devices"])
            devices = try quota.int("devices")
        }
        try check()
    }

    /// The text for the QR code. Fails rather than write what the others refuse.
    public func encoded() throws -> String {
        try check()
        var out = #"{"v":\#(Self.version),"t":\#(quote(Self.type))"#
        if let name { out += #","name":\#(quote(name))"# }
        if let wifi {
            out += #","wifi":{"s":\#(quote(wifi.ssid)),"p":\#(quote(wifi.password)),"sec":\#(quote(wifi.security))}"#
        }
        out += #","socks":{"h":\#(quote(host)),"p":\#(port)"#
        if let login { out += #","auth":{"user":\#(quote(login.user)),"pass":\#(quote(login.pass))}"# }
        out += "}"
        if let devices { out += #","quota":{"devices":\#(devices)}"# }
        out += "}"
        guard out.utf8.count <= PairingText.maxBytes else { throw PairingError.tooLong }
        return out
    }

    /// The rules of the schema that reading and writing share.
    private func check() throws {
        if let name, name.unicodeScalars.count > 64 { throw PairingError.invalid("name") }
        if let wifi { try Self.check(wifi: wifi) }
        try Self.check(host: host, port: port)
        if let devices, !Self.deviceLimits.contains(devices) { throw PairingError.invalid("quota") }
        guard let login else { return }
        guard (1...255).contains(login.user.utf8.count) else { throw PairingError.invalid("username") }
        guard (1...255).contains(login.pass.utf8.count) else { throw PairingError.invalid("password") }
    }

    static func check(wifi: Wifi) throws {
        guard (1...32).contains(wifi.ssid.utf8.count) else { throw PairingError.invalid("Wi-Fi name") }
        guard wifi.password.utf8.count <= 63 else { throw PairingError.invalid("Wi-Fi password") }
        guard ["WPA", "WEP", "nopass"].contains(wifi.security) else { throw PairingError.invalid("Wi-Fi security") }
    }

    static func check(host: String, port: Int) throws {
        guard (1...65535).contains(port) else { throw PairingError.invalid("port") }
        guard IPAddress(host) != nil || isHostname(host) else { throw PairingError.invalid("address") }
    }

    private static func isHostname(_ host: String) -> Bool {
        (1...253).contains(host.utf8.count) && host.split(separator: ".", omittingEmptySubsequences: false).allSatisfy {
            (1...63).contains($0.utf8.count) && $0.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-") }
        }
    }
}

/// Typed access to a decoded JSON object.
private struct Fields {
    private let values: [String: Any]
    private let nulls: Set<String>

    init(_ values: [String: Any]) {
        self.values = values.filter { !($0.value is NSNull) }
        nulls = Set(values.keys).subtracting(self.values.keys)
    }

    func isNull(_ key: String) -> Bool { nulls.contains(key) }

    func allow(_ names: Set<String>) throws {
        if let unknown = values.keys.first(where: { !names.contains($0) }) { throw PairingError.invalid(unknown) }
    }

    func optionalString(_ key: String) throws -> String? {
        guard let value = values[key] else { return nil }
        guard let text = value as? String else { throw PairingError.invalid(key) }
        return text
    }

    func string(_ key: String) throws -> String {
        guard let text = try optionalString(key) else { throw PairingError.invalid(key) }
        return text
    }

    func int(_ key: String) throws -> Int {
        // Foundation reads true and 1.0 as numbers too. The other two readers do not.
        guard let number = values[key] as? NSNumber, CFGetTypeID(number) == CFNumberGetTypeID(),
              !CFNumberIsFloatType(number)
        else { throw PairingError.invalid(key) }
        return number.intValue
    }

    func object(_ key: String) throws -> Fields? {
        guard let value = values[key] else { return nil }
        guard let object = value as? [String: Any] else { throw PairingError.invalid(key) }
        return Fields(object)
    }
}

/// A JSON string literal, which is also a valid double-quoted YAML scalar.
func quote(_ text: String) -> String {
    var out = "\""
    for scalar in text.unicodeScalars {
        switch scalar {
        case "\"": out += "\\\""
        case "\\": out += "\\\\"
        case _ where scalar.value < 0x20 || scalar.value == 0x7F:
            out += "\\u" + String(repeating: "0", count: scalar.value < 0x10 ? 3 : 2) + String(scalar.value, radix: 16)
        default: out.unicodeScalars.append(scalar)
        }
    }
    return out + "\""
}
