import SwiftUI

@main
struct TetherUtilityApp: App {
    @State private var tunnel = Tunnel()
    @AppStorage("tab") private var tab = "connect"

    var body: some Scene {
        WindowGroup {
            TabView(selection: $tab) {
                ConnectView()
                    .tabItem { Label("Connect", systemImage: "iphone.and.arrow.forward") }
                    .tag("connect")
                ShareView()
                    .tabItem { Label("Share", systemImage: "personalhotspot") }
                    .tag("share")
            }
            .environment(tunnel)
            .task { await tunnel.watch() }
        }
    }
}
