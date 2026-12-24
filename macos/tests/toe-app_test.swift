import Foundation
import Testing

@testable import ToeHost

@Suite struct ToeAppTests {
    @Test func createsMissingFiles() throws {
        let folder = try newFolder()
        let old = folder.appendingPathComponent("old.txt")
        let new = folder.appendingPathComponent("a new.txt")
        try "kept".write(to: old, atomically: true, encoding: .utf8)
        #expect(try run([old.path, new.path]) == 0)
        #expect(try String(contentsOf: old, encoding: .utf8) == "kept")
        #expect(try String(contentsOf: new, encoding: .utf8) == "")
    }

    @Test func reportsMissingFolders() throws {
        #expect(try run([newFolder().path + "/missing/a.txt"]) != 0)
    }

    private func newFolder() throws -> URL {
        let folder = scratch.appendingPathComponent(UUID().uuidString, isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        return folder
    }

    // Puts a do-nothing open on the PATH, as the real one would start the app
    private func run(_ arguments: [String]) throws -> Int32 {
        let bin = try newFolder()
        try FileManager.default.createSymbolicLink(
            atPath: bin.appendingPathComponent("open").path, withDestinationPath: "/usr/bin/true")
        let script = Process()
        script.executableURL = package.appendingPathComponent("resources/toe-app")
        script.arguments = arguments
        script.environment = ["PATH": bin.path + ":/usr/bin:/bin"]
        script.standardError = FileHandle.nullDevice
        try script.run()
        script.waitUntilExit()
        return script.terminationStatus
    }
}
