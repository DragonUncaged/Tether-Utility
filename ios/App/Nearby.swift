import Network
import Observation
import TetherKit

/// Knows the router of the Wi-Fi, which on a phone's hotspot is that phone. It only
/// reads what iOS knows and sends nothing, so iOS does not ask about the local network.
@MainActor @Observable
final class Nearby {
    private(set) var router = Router.unknown

    /// Runs for as long as the app is open.
    func watch() async {
        for await path in NWPathMonitor(requiredInterfaceType: .wifi) {
            router = Link.router(of: path, Interface.current()).map(Router.at) ?? .none
        }
    }
}
