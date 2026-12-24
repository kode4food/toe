import AppKit
import GhosttyKit
import Testing

@testable import ToeHost

/// The tests that open windows and run the toe that make built. They share one screen and one
/// Ghostty, so they take turns; `swift test --skip Integration` leaves them out
@MainActor @Suite(.serialized) struct Integration {}

let package = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
    .deletingLastPathComponent()

let builtApp = package.appendingPathComponent(".build/toe.app")

/// A folder for everything the tests write, deleted when they finish
let scratch: URL = {
    let name = "toe-host-tests-\(getpid())"
    let folder = FileManager.default.temporaryDirectory.appendingPathComponent(name)
    try! FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    atexit { try? FileManager.default.removeItem(at: scratch) }
    // toe compares paths as written, so tests use the ones without symbolic links
    return URL(fileURLWithPath: String(cString: realpath(folder.path, nil)), isDirectory: true)
}()

// Keeps toe and Ghostty away from the user's own settings, history and trusted folders
private let environment: Void = {
    setenv("XDG_CONFIG_HOME", scratch.appendingPathComponent("config").path, 1)
    setenv("XDG_DATA_HOME", scratch.appendingPathComponent("data").path, 1)
    setenv("XDG_CACHE_HOME", scratch.appendingPathComponent("cache").path, 1)
    let resources = builtApp.appendingPathComponent("Contents/Resources/ghostty")
    setenv("GHOSTTY_RESOURCES_DIR", resources.path, 1)
}()

private let ghosttyStarted = initGhostty()

func useScratchEnvironment() { _ = environment }

func useGhostty() throws {
    useScratchEnvironment()
    try #require(ghosttyStarted)
}

/// Waits for something that another process or a later event brings about
@MainActor
func eventually(_ condition: () -> Bool) async -> Bool {
    let deadline = Date(timeIntervalSinceNow: 15)
    while Date() < deadline {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(50))
    }
    return condition()
}

/// A host with settings and a folder of its own
@MainActor final class TestHost {
    // Foundation has a Host as well
    let host: ToeHost.Host
    let defaults: UserDefaults
    let folder: URL
    private let name = UUID().uuidString

    private init() throws {
        try useGhostty()
        let toe = builtApp.appendingPathComponent("Contents/MacOS/toe").path
        try #require(FileManager.default.isExecutableFile(atPath: toe), "run make first")
        _ = NSApplication.shared
        defaults = UserDefaults(suiteName: name)!
        folder = scratch.appendingPathComponent(name, isDirectory: true)
        host = ToeHost.Host(
            toe: String(cString: realpath(toe, nil)), defaults: defaults, remembersFolders: true)
        host.applicationWillFinishLaunching(Notification(name: .init("test")))
    }

    /// Runs a test against a new host, then closes whatever it left open
    static func run(_ test: (TestHost) async throws -> Void) async throws {
        let fixture = try TestHost()
        var failure: Error?
        do { try await test(fixture) } catch { failure = error }
        await fixture.close()
        if let failure { throw failure }
    }

    func newFolder(_ name: String) throws -> URL {
        let url = folder.appendingPathComponent(name, isDirectory: true)
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
        return url
    }

    func newFile(_ name: String, _ text: String = "") throws -> URL {
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let url = folder.appendingPathComponent(name)
        try text.write(to: url, atomically: true, encoding: .utf8)
        return url
    }

    /// Closes a window without waiting for toe to save, which the Launching test covers
    func close(_ session: Session) async {
        session.window.close()
        #expect(await eventually { !host.sessions.contains { $0 === session } })
    }

    private func close() async {
        let folders = host.sessions.compactMap(\.folder)
        for session in host.sessions { await close(session) }
        for folder in folders { NSWindow.removeFrame(usingName: folder.path) }
        NSDocumentController.shared.clearRecentDocuments(nil)
        defaults.removePersistentDomain(forName: name)
        ghostty_app_free(host.app)
    }
}
