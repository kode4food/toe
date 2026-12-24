// swift-tools-version:6.0
// Needs make to have run first: it builds Ghostty, and the integration tests run its toe.app
import PackageDescription

let ghostty = Context.packageDirectory + "/.build/ghostty/zig-out/lib/libghostty-internal.a"

// The Command Line Tools' swift test cannot find these macros once a package sets its platforms
let macros = "/Library/Developer/CommandLineTools/usr/lib/swift/host/plugins/testing"

let package = Package(
    name: "toe-host",
    platforms: [.macOS(.v14)],
    products: [.executable(name: "toe-host", targets: ["ToeHost"])],
    targets: [
        .systemLibrary(name: "GhosttyKit", path: ".build/include"),
        .executableTarget(
            name: "ToeHost",
            dependencies: ["GhosttyKit"],
            path: "src",
            linkerSettings: [
                .unsafeFlags([ghostty]),
                .linkedLibrary("c++"),
                .linkedFramework("Carbon"),
            ]),
        .testTarget(
            name: "ToeHostTests",
            dependencies: ["ToeHost"],
            path: "tests",
            swiftSettings: [.unsafeFlags(["-plugin-path", macros])]),
    ],
    swiftLanguageModes: [.v5]
)
