import AppKit
import Testing

@testable import ToeHost

extension Integration {
    @MainActor @Suite struct Opening {
        @Test func opensAFolderOnce() async throws {
            try await TestHost.run { fixture in
                let folder = try fixture.newFolder("one")
                let link = fixture.folder.appendingPathComponent("link")
                try FileManager.default.createSymbolicLink(at: link, withDestinationURL: folder)
                fixture.host.openFolder(folder)
                fixture.host.openFolder(folder)
                fixture.host.openFolder(link)
                #expect(fixture.host.sessions.map(\.folder?.path) == [folder.path])
            }
        }

        @Test func closesWhileToeStarts() async throws {
            try await TestHost.run { fixture in
                var asked: [[String]?] = []
                fixture.host.confirm = { modified, _ in
                    asked.append(modified)
                    return true
                }
                fixture.host.openFolder(try fixture.newFolder("one"))
                let session = fixture.host.sessions[0]
                #expect(!session.windowShouldClose(session.window))
                #expect(await eventually { fixture.host.sessions.isEmpty })
                #expect(asked == [[]])
            }
        }

        @Test func opensFilesTogether() async throws {
            try await TestHost.run { fixture in
                let files = [try fixture.newFile("a.txt"), try fixture.newFile("b.txt")]
                let folder = try fixture.newFolder("one")
                fixture.host.application(NSApp, open: files + [folder])
                #expect(fixture.host.sessions.map(\.folder?.path) == [nil, folder.path])
            }
        }

        @Test func opensATab() async throws {
            try await TestHost.run { fixture in
                fixture.host.openFolder(try fixture.newFolder("one"))
                let parent = try #require(fixture.host.sessions.first?.window)
                fixture.host.openFolder(try fixture.newFolder("two"), tabOf: parent)
                #expect(parent.tabbedWindows?.count == 2)
            }
        }

        @Test func opensSettingsOnce() async throws {
            try await TestHost.run { fixture in
                fixture.host.openSettings(nil)
                fixture.host.openSettings(nil)
                #expect(fixture.host.sessions.count == 1)
            }
        }

        @Test func remembersFrames() async throws {
            try await TestHost.run { fixture in
                let folder = try fixture.newFolder("one")
                fixture.host.openFolder(folder)
                let session = try #require(fixture.host.sessions.first)
                // AppKit reopens windows on the display with keyboard focus
                let screen = try #require(NSScreen.main).visibleFrame
                let frame = NSRect(
                    x: screen.minX + 150, y: screen.minY + 150, width: 800, height: 500)
                session.window.setFrame(frame, display: true)
                await fixture.close(session)
                fixture.host.openFolder(folder)
                #expect(fixture.host.sessions.first?.window.frame == frame)
            }
        }
    }
}
