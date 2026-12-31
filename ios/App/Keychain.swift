import Foundation
import Security

/// Small things this app remembers in this iPhone's keychain. They are readable only
/// while it is unlocked, and are in no backup that another device could use.
enum Keychain {
    /// Nil when nothing has been saved under `name`.
    static func read(_ name: String) throws -> Data? {
        var found: CFTypeRef?
        let status = SecItemCopyMatching(item(name).merging([kSecReturnData: true]) { $1 } as CFDictionary, &found)
        // The second is for an app that nobody signed, as in the simulator. It cannot have saved anything.
        if status == errSecItemNotFound || status == errSecMissingEntitlement { return nil }
        guard status == errSecSuccess, let data = found as? Data else { throw Failure(status: status) }
        return data
    }

    /// Returns false, and keeps what was there, when it cannot be saved.
    static func save(_ value: some Encodable, as name: String) -> Bool {
        guard let data = try? JSONEncoder().encode(value) else { return false }
        let content: [CFString: Any] = [
            kSecValueData: data, kSecAttrAccessible: kSecAttrAccessibleWhenUnlockedThisDeviceOnly,
        ]
        let status = SecItemUpdate(item(name) as CFDictionary, content as CFDictionary)
        guard status == errSecItemNotFound else { return status == errSecSuccess }
        return SecItemAdd(item(name).merging(content) { $1 } as CFDictionary, nil) == errSecSuccess
    }

    private static func item(_ name: String) -> [CFString: Any] {
        [kSecClass: kSecClassGenericPassword, kSecAttrService: name, kSecAttrAccount: "own"]
    }

    private struct Failure: Error { var status: OSStatus }
}
