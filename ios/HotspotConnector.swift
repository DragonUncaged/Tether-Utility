// HotspotConnector.swift — join the sharing phone's Personal Hotspot on iOS.
//
// iOS has no public "create a hotspot" API, so the iPhone can only be a
// CONNECTING device. It joins via NEHotspotConfigurationManager, which needs
// the "Hotspot Configuration" entitlement (see Runner.entitlements).
//
// Important limit found in the plan §5.7: on iOS the hotspot join only works
// while the app is in the foreground; the vendor's own guidance says to keep
// the screen on while the tunnel is up. There is no background equivalent.
//
// TODO(agent):
//   - NEHotspotConfigurationManager.applyConfiguration may return
//     NEHotspotConfigurationError.alreadyAssociated (ignore) or
//     .systemConfiguration (user must join manually in Settings).
//   - isDirect == true joins without leaving the app; iOS 13+.
//   - read the current SSID afterwards with NEHotspotNetwork.fetchCurrent
//     (needs the Access WiFi Information entitlement).

import Foundation
import NetworkExtension

final class HotspotConnector {

    enum JoinError: Error {
        case denied, pending, unknown(String)
    }

    /// Join the hotspot described on the QR. Completion runs on the main queue.
    static func join(ssid: String, passphrase: String?, completion: @escaping (Result<Void, JoinError>) -> Void) {
        let cfg: NEHotspotConfiguration
        if let pass = passphrase, !pass.isEmpty {
            cfg = NEHotspotConfiguration(ssid: ssid, passphrase: pass, isWEP: false)
        } else {
            cfg = NEHotspotConfiguration(ssid: ssid)
        }
        cfg.joinOnce = false // keep the network joined (true = one session only)

        NEHotspotConfigurationManager.shared.apply(cfg) { error in
            DispatchQueue.main.async {
                if let error = error as NSError? {
                    switch error.code {
                    case NEHotspotConfigurationError.alreadyAssociated.rawValue:
                        completion(.success(())) // already on it — fine
                    case NEHotspotConfigurationError.userDenied.rawValue:
                        completion(.failure(.denied))
                    case NEHotspotConfigurationError.pending.rawValue:
                        completion(.failure(.pending))
                    default:
                        completion(.failure(.unknown(error.localizedDescription)))
                    }
                } else {
                    completion(.success(()))
                }
            }
        }
    }

    /// Forget the hotspot (call when the tunnel stops).
    static func leave(ssid: String) {
        NEHotspotConfigurationManager.shared.removeConfiguration(forSSID: ssid)
    }

    /// Current SSID (best effort; needs Access WiFi Information entitlement).
    static func currentSSID() async -> String? {
        // return try? await NEHotspotNetwork.fetchCurrent()?.ssid
        return nil // TODO(agent): NEHotspotNetwork.fetchCurrent() (iOS 14+)
    }
}
