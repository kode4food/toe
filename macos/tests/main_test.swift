import AppKit
import Testing

@testable import ToeHost

// A second bundle id keeps the tests away from the folders the real app remembers
private let bundleID = "com.github.kode4food.toe.test"

extension Integration {
    /// Runs the whole app from start to quit
    @MainActor @Suite struct Launching {
        private let defaults = UserDefaults(suiteName: bundleID)!
        private let project = scratch.appendingPathComponent("project", isDirectory: true)

        init() throws {
            useScratchEnvironment()
            defaults.removePersistentDomain(forName: bundleID)
            try FileManager.default.createDirectory(at: project, withIntermediateDirectories: true)
        }

        @Test func savesOnQuitAndRestores() async throws {
            defer { defaults.removePersistentDomain(forName: bundleID) }
            // toe only saves sessions in trusted workspaces
            let data = scratch.appendingPathComponent("data/toe", isDirectory: true)
            try FileManager.default.createDirectory(at: data, withIntermediateDirectories: true)
            try "\(project.path)\n".write(
                to: data.appendingPathComponent("trusted_workspaces"), atomically: true,
                encoding: .utf8)
            let session = project.appendingPathComponent(".toe/session.json.gz")

            // Without arguments, as from Finder, toe only runs if the folders are restored
            let other = try newOther()
            defaults.set([[project.path, other.path]], forKey: "openFolders")
            defaults.set([project.path], forKey: "frontFolders")
            await quit(try await launch())
            #expect(FileManager.default.fileExists(atPath: session.path))
            #expect(openFolders == [[project.path, other.path]])
            // As tabs only one of them is in view
            #expect(frontFolders == [project.path])
        }

        // As toe-app --wait does
        @Test func argumentsLeaveTheFoldersAlone() async throws {
            defer { defaults.removePersistentDomain(forName: bundleID) }
            defaults.set([[project.path]], forKey: "openFolders")
            defaults.set([project.path], forKey: "frontFolders")
            await quit(try await launch(try newOther().path))
            #expect(openFolders == [[project.path]])
            #expect(frontFolders == [project.path])
        }

        private var openFolders: [[String]]? {
            defaults.array(forKey: "openFolders") as? [[String]]
        }

        private var frontFolders: [String]? { defaults.stringArray(forKey: "frontFolders") }

        private func newOther() throws -> URL {
            let other = scratch.appendingPathComponent("other", isDirectory: true)
            try FileManager.default.createDirectory(at: other, withIntermediateDirectories: true)
            return other
        }

        private func launch(_ arguments: String...) async throws -> Process {
            let app = try copyApp()
            let host = Process()
            host.executableURL = app.appendingPathComponent("Contents/MacOS/toe-host")
            host.arguments = arguments
            host.currentDirectoryURL = URL(fileURLWithPath: "/")
            host.standardError = FileHandle.nullDevice
            try host.run()
            let toe = app.appendingPathComponent("Contents/MacOS/toe").path
            #expect(await eventually { isRunning(toe) })
            // Lets toe finish starting before it is asked to quit
            try await Task.sleep(for: .seconds(2))
            return host
        }

        private func quit(_ host: Process) async {
            host.terminate()
            #expect(await eventually { !host.isRunning })
            if host.isRunning { kill(host.processIdentifier, SIGKILL) }
        }

        private func copyApp() throws -> URL {
            let app = scratch.appendingPathComponent("toe.app")
            if FileManager.default.fileExists(atPath: app.path) { return app }
            try FileManager.default.copyItem(at: builtApp, to: app)
            let plist = app.appendingPathComponent("Contents/Info.plist")
            let info = try NSMutableDictionary(contentsOf: plist, error: ())
            info["CFBundleIdentifier"] = bundleID
            try info.write(to: plist)
            let sign = try Process.run(
                URL(fileURLWithPath: "/usr/bin/codesign"),
                arguments: ["--force", "--sign", "-", app.path])
            sign.waitUntilExit()
            try #require(sign.terminationStatus == 0)
            return app
        }

        private func isRunning(_ path: String) -> Bool {
            var pids = [pid_t](repeating: 0, count: 8192)
            let size = Int32(pids.count * MemoryLayout<pid_t>.size)
            let count = max(0, Int(proc_listallpids(&pids, size)))
            return pids.prefix(count).contains { toePID(path, leader: $0) == $0 }
        }
    }
}
