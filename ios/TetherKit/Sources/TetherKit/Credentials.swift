import Foundation

/// The proxy's username and password (RFC 1929).
public struct Credentials: Equatable, Codable, Sendable {
    public var user: String
    public var pass: String

    public init(user: String, pass: String) {
        self.user = user
        self.pass = pass
    }

    /// What somebody typed, without the spaces around it. Nil if one of the two is missing.
    public init?(typedUser: String, pass typedPass: String) {
        user = typedUser.trimmingCharacters(in: .whitespacesAndNewlines)
        pass = typedPass.trimmingCharacters(in: .whitespacesAndNewlines)
        if user.isEmpty || pass.isEmpty { return nil }
    }

    // People may have to type these, so no 0/O, 1/l/I. 16 characters out of 56 are 92 bits.
    private static let alphabet = Array("abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789")

    public static func generate() -> Credentials {
        var random = SystemRandomNumberGenerator() // cryptographically secure on Apple's systems
        func text(_ length: Int) -> String {
            String((0..<length).map { _ in alphabet.randomElement(using: &random)! })
        }
        return Credentials(user: "tu-" + text(5), pass: text(16))
    }

    /// Takes the same time wherever the first difference is.
    func matches(user: [UInt8], pass: [UInt8]) -> Bool {
        func same(_ a: [UInt8], _ b: [UInt8]) -> Bool {
            var difference = a.count ^ b.count
            for i in a.indices { difference |= Int(a[i] ^ (b.isEmpty ? 0 : b[i % b.count])) }
            return difference == 0
        }
        let userOK = same(user, Array(self.user.utf8))
        let passOK = same(pass, Array(self.pass.utf8))
        return userOK && passOK
    }
}
