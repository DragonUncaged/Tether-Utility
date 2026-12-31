// swift-tools-version: 6.0
import Foundation
import PackageDescription

// Everything about the iPhone app that needs no iPhone: the pairing format, the
// sharing server, and the code that runs the tunnel engine. It also builds for
// macOS, which is where its tests run.
let package = Package(
    name: "TetherKit",
    platforms: [.iOS(.v17), .macOS(.v14)],
    products: [
        .library(name: "TetherKit", targets: ["TetherKit"]),
        // Apart, so that the extension with its little memory does not load CoreImage.
        .library(name: "PairingImage", targets: ["PairingImage"]),
    ],
    targets: [
        .target(name: "TetherKit"),
        .target(name: "PairingImage", dependencies: ["TetherKit"]),
        .testTarget(name: "TetherKitTests", dependencies: ["TetherKit", "PairingImage"]),
    ]
)

// The tests with the real engine need it built first; scripts/test.sh does that.
if let engine = ProcessInfo.processInfo.environment["TETHER_ENGINE"] {
    package.targets.append(.testTarget(
        name: "EngineTests",
        dependencies: ["TetherKit"],
        // One argument, not two: SwiftPM copies those that start with "-I" and no others.
        swiftSettings: [.unsafeFlags(["-I\(Context.packageDirectory)/../engine/include"])],
        linkerSettings: [.unsafeFlags(["-L", engine, "-lhev-socks5-tunnel"])]
    ))
}
