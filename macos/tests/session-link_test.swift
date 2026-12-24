import Foundation
import Testing

@testable import ToeHost

@MainActor @Suite struct SessionLinkTests {
    @Test func readsStates() async throws {
        let link = try #require(SessionLink {})
        #expect(link.modified == nil)
        let toe = try connect(to: link.path)
        send(toe, "{\"modified\":[\"/a\"]}\n{\"modified\":[]}\n")
        #expect(await eventually { link.modified == [] })
        send(toe, "{\"modified\":[\"/a\",")
        send(toe, "\"/b\"]}\n")
        #expect(await eventually { link.modified == ["/a", "/b"] })
        close(toe)
        #expect(await eventually { link.modified == nil })
    }

    @Test func passesOnFoldersToOpen() async throws {
        let link = try #require(SessionLink {})
        var opened: [String] = []
        link.onOpenFolder = { opened.append($0.path) }
        let toe = try connect(to: link.path)
        defer { close(toe) }
        send(toe, "{\"modified\":[],\"open\":[\"/a\",\"/b\"]}\n{\"modified\":[]}\n")
        #expect(await eventually { opened == ["/a", "/b"] })
        #expect(link.modified == [])
    }

    @Test func admitsOneToe() async throws {
        let link = try #require(SessionLink {})
        let toe = try connect(to: link.path)
        defer { close(toe) }
        #expect(await eventually { !FileManager.default.fileExists(atPath: link.path) })
    }

    @Test func distrustsWhatItCannotRead() async throws {
        let link = try #require(SessionLink {})
        let toe = try connect(to: link.path)
        defer { close(toe) }
        send(toe, "{\"modified\":[]}\n")
        #expect(await eventually { link.modified == [] })
        send(toe, "nonsense\n")
        #expect(await eventually { link.modified == nil })
    }

    @Test func waitsForTheAnswer() async throws {
        let link = try #require(SessionLink {})
        let toe = try connect(to: link.path)
        send(toe, "{\"modified\":[]}\n")
        #expect(await eventually { link.modified == [] })
        var answers: [[String]?] = []
        link.sync { answers.append($0) }
        var request = [UInt8](repeating: 0, count: 64)
        let count = read(toe, &request, request.count)
        #expect(String(decoding: request.prefix(count), as: UTF8.self) == "{\"sync\":1}\n")
        send(toe, "{\"modified\":[\"/a\"]}\n")
        #expect(await eventually { link.modified == ["/a"] })
        #expect(answers.isEmpty)
        send(toe, "{\"modified\":[\"/a\",\"/b\"],\"synced\":1}\n")
        #expect(await eventually { answers == [["/a", "/b"]] })

        link.sync { answers.append($0) }
        close(toe)
        #expect(await eventually { answers.count == 2 })
        link.sync { answers.append($0) }
        #expect(await eventually { answers.count == 3 })
        #expect(answers.suffix(2) == [nil, nil])
    }

    @Test func waitsForToeToStart() async throws {
        let link = try #require(SessionLink {})
        var answers: [[String]?] = []
        link.sync { answers.append($0) }
        link.sync { answers.append($0) }
        let toe = try connect(to: link.path)
        defer { close(toe) }
        send(toe, "{\"modified\":[\"/a\"]}\n")
        #expect(await eventually { link.modified == ["/a"] })
        #expect(answers.isEmpty)
        var request = [UInt8](repeating: 0, count: 64)
        let count = read(toe, &request, request.count)
        let requests = String(decoding: request.prefix(count), as: UTF8.self)
        #expect(requests == "{\"sync\":1}\n{\"sync\":2}\n")
        send(toe, "{\"modified\":[],\"synced\":2}\n")
        #expect(await eventually { answers == [[], []] })
    }

    private func connect(to path: String) throws -> Int32 {
        let toe = socket(AF_UNIX, SOCK_STREAM, 0)
        var address = sockaddr_un()
        address.sun_family = sa_family_t(AF_UNIX)
        withUnsafeMutableBytes(of: &address.sun_path) { $0.copyBytes(from: path.utf8) }
        let result = withUnsafePointer(to: &address) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                Darwin.connect(toe, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        try #require(result == 0)
        return toe
    }

    private func send(_ toe: Int32, _ text: String) {
        #expect(write(toe, text, text.utf8.count) == text.utf8.count)
    }
}
