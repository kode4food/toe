import Foundation
import Testing

@testable import ToeHost

@Suite struct ToeCommandTests {
    @Test func survivesTheShell() throws {
        let command = toeCommand("/usr/bin/printf", ["<%s>", "a b", "it's", "$HOME;*", "\"é\""])
        let shell = Process()
        let output = Pipe()
        shell.executableURL = URL(fileURLWithPath: "/bin/sh")
        shell.arguments = ["-c", command]
        shell.standardInput = FileHandle.nullDevice
        shell.standardOutput = output
        shell.standardError = FileHandle.nullDevice
        try shell.run()
        let text = String(
            decoding: output.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
        // The user's shell profile may print something first
        #expect(text.hasSuffix("<a b><it's><$HOME;*><\"é\">"))
    }
}

@Suite struct ToePIDTests {
    @Test func findsTheLeader() throws {
        let sleep = try start("/bin/sleep", "20")
        defer { sleep.terminate() }
        #expect(toePID("/bin/sleep", leader: sleep.processIdentifier) == sleep.processIdentifier)
    }

    @Test func findsAChild() async throws {
        // The second command keeps sh from replacing itself with sleep
        let shell = try start("/bin/sh", "-c", "/bin/sleep 20; true")
        defer { shell.terminate() }
        var child: pid_t?
        #expect(
            await eventually {
                child = toePID("/bin/sleep", leader: shell.processIdentifier)
                return child != nil
            })
        if let child {
            #expect(child != shell.processIdentifier)
            kill(child, SIGTERM)
        }
    }

    @Test func ignoresOtherPrograms() throws {
        let sleep = try start("/bin/sleep", "20")
        defer { sleep.terminate() }
        #expect(toePID("/bin/cat", leader: sleep.processIdentifier) == nil)
    }

    private func start(_ path: String, _ arguments: String...) throws -> Process {
        try Process.run(URL(fileURLWithPath: path), arguments: arguments)
    }
}
