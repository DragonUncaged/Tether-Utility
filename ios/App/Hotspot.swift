import NetworkExtension
import TetherKit

/// Joins the Wi-Fi of the sharing phone.
enum Hotspot {
    /// Asks iOS to join, which asks the user. With `phone`, returns once this iPhone has
    /// an address on the network that the phone is on, or throws the reason why not.
    static func join(_ wifi: Pairing.Wifi, phone: String? = nil) async throws {
        let configuration = wifi.security == "nopass"
            ? NEHotspotConfiguration(ssid: wifi.ssid)
            : NEHotspotConfiguration(ssid: wifi.ssid, passphrase: wifi.password, isWEP: wifi.security == "WEP")
        do {
            try await NEHotspotConfigurationManager.shared.apply(configuration)
        } catch let error as NSError where error.domain == NEHotspotConfigurationErrorDomain {
            switch NEHotspotConfigurationError(rawValue: error.code) {
            case .alreadyAssociated: break // exactly what we want
            case .userDenied: throw JoinError.declined
            case .invalidSSID, .invalidWPAPassphrase, .invalidWEPPassphrase: throw JoinError.wrongPassword
            default: throw JoinError.failed
            }
        }
        guard let phone else { return }
        // iOS reports success before it has joined, and also when it could not.
        for _ in 0..<40 {
            if isOnNetwork(of: phone) { return }
            try await Task.sleep(for: .milliseconds(500))
        }
        throw JoinError.failed
    }

    static func isOnNetwork(of phone: String) -> Bool {
        IPAddress(phone).flatMap { Link.toPhone($0, Interface.current()) } != nil
    }

    /// Leaves the networks this app has joined, and only those.
    static func leave() async {
        let manager = NEHotspotConfigurationManager.shared
        for ssid in await manager.configuredSSIDs() { manager.removeConfiguration(forSSID: ssid) }
    }

    enum JoinError: LocalizedError {
        case declined, wrongPassword, failed

        var errorDescription: String? {
            switch self {
            case .declined:
                String(localized: "This iPhone has to be on the sharing phone's Wi-Fi. Try again and choose Join.")
            case .wrongPassword:
                String(localized: "The Wi-Fi name or password cannot be right. A password has 8 to 63 characters.")
            case .failed:
                String(localized: "This iPhone could not join the sharing phone's Wi-Fi. Check its name and password, and that the phone is near and still sharing.")
            }
        }
    }
}
