import Foundation

/// "Require a password", and the login for it, as in the Android app's LoginSetting.kt.
/// While it is off the login is only remembered.
public struct LoginSetting: Codable, Equatable, Sendable {
    public private(set) var required = false
    public var user = ""
    public var pass = ""

    /// SOCKS allows 255, but then the pairing text could get too long.
    static let maxBytes = 63

    public init() {}

    /// Takes what `saved` returns: JSON, or nil when nothing was ever saved.
    public init(saved: () throws -> Data?) {
        do {
            if let data = try saved() { self = try JSONDecoder().decode(LoginSetting.self, from: data) }
        } catch {
            // Whoever wanted a password must not lose it without noticing.
            require(true)
        }
    }

    /// Switches the setting. The first time on, it comes with a login that nobody can guess.
    public mutating func require(_ on: Bool) {
        required = on
        guard on, Self.trimmed(user).isEmpty, Self.trimmed(pass).isEmpty else { return }
        let made = Credentials.generate()
        (user, pass) = (made.user, made.pass)
    }

    public var isUsable: Bool { !required || (Self.fits(user) && Self.fits(pass)) }

    /// What the proxy asks for: nothing when the setting is off. Only if `isUsable`.
    public var credentials: Credentials? {
        precondition(isUsable)
        // The desktop command drops spaces around what is typed there.
        return required ? Credentials(user: Self.trimmed(user), pass: Self.trimmed(pass)) : nil
    }

    private static func trimmed(_ text: String) -> String { text.trimmingCharacters(in: .whitespacesAndNewlines) }

    private static func fits(_ text: String) -> Bool {
        (1...maxBytes).contains(trimmed(text).utf8.count)
            && !text.unicodeScalars.contains { $0.properties.generalCategory == .control }
    }
}
