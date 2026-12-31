import SwiftUI

@main
struct TetherUtilityApp: App {
    @State private var tunnel = Tunnel()
    @State private var nearby = Nearby()
    @Environment(\.scenePhase) private var scenePhase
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
            .environment(nearby)
            .task { await tunnel.watch() }
            .task { await nearby.watch() }
            // The app hears nothing while it is away, and nobody tells it when the phone is out of reach.
            .onChange(of: scenePhase) { if scenePhase == .active { tunnel.look() } }
            .onChange(of: nearby.router) { tunnel.look() }
        }
    }
}
