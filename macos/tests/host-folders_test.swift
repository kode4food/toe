import AppKit
import Testing

@testable import ToeHost

extension Integration {
    @MainActor @Suite struct Folders {
        @Test func forgetsClosedOnes() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                let two = try fixture.newFolder("two")
                fixture.host.openFolder(one)
                fixture.host.openFolder(two)
                #expect(saved(fixture) == [[one.path], [two.path]])
                await fixture.close(fixture.host.sessions[0])
                #expect(saved(fixture) == [[two.path]])
            }
        }

        // Closing the last window quits the app
        @Test func keepsTheLastOne() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                fixture.host.openFolder(one)
                await fixture.close(fixture.host.sessions[0])
                #expect(saved(fixture) == [[one.path]])
            }
        }

        @Test func keepsTabsClosedTogether() async throws {
            try await TestHost.run { fixture in
                let paths = try openTabs(fixture)
                #expect(await closeAll(fixture, confirm: true) == 1)
                #expect(await eventually { fixture.host.sessions.isEmpty })
                #expect(saved(fixture) == [paths])
                #expect(fixture.defaults.stringArray(forKey: "frontFolders") == [paths[0]])
            }
        }

        @Test func cancelKeepsAllTabs() async throws {
            try await TestHost.run { fixture in
                let paths = try openTabs(fixture)
                #expect(await closeAll(fixture, confirm: false) == 1)
                try await Task.sleep(for: .seconds(1))
                #expect(fixture.host.sessions.map(\.folder?.path) == paths)
                #expect(!fixture.host.sessions.contains { !$0.isRunning })
                #expect(saved(fixture) == [paths])
                #expect(await closeAll(fixture, confirm: true) == 1)
                #expect(await eventually { fixture.host.sessions.isEmpty })
                #expect(saved(fixture) == [paths])
            }
        }

        @Test func quittingKeepsClosingTabs() async throws {
            try await TestHost.run { fixture in
                let paths = try openTabs(fixture)
                fixture.host.confirm = { _, _ in true }
                let sessions = fixture.host.sessions
                for session in sessions { session.closing = true }
                await fixture.close(sessions[0])
                #expect(fixture.host.applicationShouldTerminate(NSApp) == .terminateLater)
                #expect(await eventually { fixture.host.sessions.isEmpty })
                #expect(saved(fixture) == [paths])
            }
        }

        @Test func cancelledQuitKeepsAllTabs() async throws {
            try await TestHost.run { fixture in
                let paths = try openTabs(fixture)
                var asked = 0
                fixture.host.confirm = { _, _ in
                    asked += 1
                    return false
                }
                #expect(fixture.host.applicationShouldTerminate(NSApp) == .terminateLater)
                #expect(await eventually { asked == 1 })
                try await Task.sleep(for: .seconds(1))
                #expect(asked == 1)
                #expect(fixture.host.sessions.map(\.folder?.path) == paths)
                #expect(!fixture.host.sessions.contains { !$0.isRunning })
                #expect(saved(fixture) == [paths])
            }
        }

        @Test func keepsOtherWindows() async throws {
            try await TestHost.run { fixture in
                _ = try openTabs(fixture)
                let three = try fixture.newFolder("three")
                fixture.host.openFolder(three)
                _ = await closeAll(fixture, except: three.path, confirm: true)
                #expect(await eventually { fixture.host.sessions.count == 1 })
                #expect(await eventually { saved(fixture) == [[three.path]] })
            }
        }

        @Test func leavesOutFiles() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                fixture.host.open([try fixture.newFile("a.txt")])
                fixture.host.openFolder(one)
                #expect(saved(fixture) == [[one.path]])
            }
        }

        @Test func savesMovedTabs() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                let two = try fixture.newFolder("two")
                fixture.host.openFolder(one)
                fixture.host.openFolder(two)
                let windows = fixture.host.sessions.map(\.window)
                windows[0].addTabbedWindow(windows[1], ordered: .below)
                fixture.host.saveFolders()
                #expect(saved(fixture) == [[two.path, one.path]])
                windows[1].moveTabToNewWindow(nil)
                fixture.host.saveFolders()
                #expect(saved(fixture) == [[one.path], [two.path]])
            }
        }

        @Test func restoresTabs() async throws {
            try await TestHost.run { fixture in
                let paths = try ["one", "two", "three", "four"].map {
                    try fixture.newFolder($0).path
                }
                fixture.defaults.set([Array(paths[0...2]), [paths[3]]], forKey: "openFolders")
                fixture.defaults.set([paths[1], paths[3]], forKey: "frontFolders")
                fixture.host.restoreFolders()
                let windows = fixture.host.sessions.map(\.window)
                #expect(fixture.host.sessions.map(\.folder?.path) == paths)
                #expect(windows[0].tabbedWindows == Array(windows[0...2]))
                #expect(windows[3].tabbedWindows?.contains(windows[0]) != true)
                #expect(windows[0].tabGroup?.selectedWindow === windows[1])
                #expect(NSApp.orderedWindows.first === windows[1])
            }
        }

        @Test func startsTabsOnceShown() async throws {
            try await TestHost.run { fixture in
                let paths = try restoreTabs(fixture)
                let sessions = fixture.host.sessions
                try await Task.sleep(for: .seconds(1))
                #expect(sessions.map(\.isRunning) == [false, true, false])
                #expect(sessions[0].window.title.contains(paths[0]))
                sessions[0].window.makeKeyAndOrderFront(nil)
                #expect(await eventually { sessions[0].isRunning })
                #expect(await eventually { sessions[0].modified == [] })
                #expect(!sessions[2].isRunning)
            }
        }

        @Test func remembersTheTitle() async throws {
            try await TestHost.run { fixture in
                let folder = try fixture.newFolder("one")
                let config = scratch.appendingPathComponent("config/toe/config.toml")
                let manager = FileManager.default
                #expect(!manager.fileExists(atPath: config.path))
                try manager.createDirectory(
                    at: config.deletingLastPathComponent(), withIntermediateDirectories: true)
                try "[editor]\nwindow-title = \"My Project\"\n".write(
                    to: config, atomically: true, encoding: .utf8)
                defer { try? manager.removeItem(at: config) }

                fixture.host.openFolder(folder)
                let session = fixture.host.sessions[0]
                #expect(await eventually { fixture.host.title(of: session) == "My Project" })
                #expect(session.window.title == "My Project")
                session.quit()
                #expect(await eventually { fixture.host.sessions.isEmpty })
                // Longer than toe gets to answer
                try await Task.sleep(for: .seconds(4))
                fixture.host.openFolder(folder, shown: false)
                #expect(fixture.host.sessions[0].window.title == "My Project")
            }
        }

        @Test func closingKeepsTabsNotStarted() async throws {
            try await TestHost.run { fixture in
                let paths = try restoreTabs(fixture)
                #expect(await closeAll(fixture, confirm: true) == 1)
                #expect(await eventually { fixture.host.sessions.isEmpty })
                #expect(saved(fixture) == [paths])
                #expect(fixture.defaults.stringArray(forKey: "frontFolders") == [paths[1]])
            }
        }

        @Test func quittingKeepsTabsNotStarted() async throws {
            try await TestHost.run { fixture in
                let paths = try restoreTabs(fixture)
                fixture.host.confirm = { _, _ in true }
                #expect(fixture.host.applicationShouldTerminate(NSApp) == .terminateLater)
                #expect(await eventually { fixture.host.sessions.isEmpty })
                #expect(saved(fixture) == [paths])
                #expect(fixture.defaults.stringArray(forKey: "frontFolders") == [paths[1]])
            }
        }

        // Finder can start the app on a folder
        @Test func addsToSavedOnes() async throws {
            try await TestHost.run { fixture in
                let paths = try ["one", "two", "three"].map { try fixture.newFolder($0).path }
                fixture.defaults.set([[paths[0], paths[1]]], forKey: "openFolders")
                let folder = URL(fileURLWithPath: paths[2], isDirectory: true)
                fixture.host.application(NSApp, open: [folder])
                #expect(fixture.host.sessions.map(\.folder?.path) == paths)
                #expect(saved(fixture) == [[paths[0], paths[1]], [paths[2]]])
                #expect(NSApp.orderedWindows.first === fixture.host.sessions[2].window)
            }
        }

        @Test func filesLeaveSavedOnesAlone() async throws {
            try await TestHost.run { fixture in
                let paths = try ["one", "two"].map { try fixture.newFolder($0).path }
                fixture.defaults.set([paths], forKey: "openFolders")
                fixture.defaults.set([paths[0]], forKey: "frontFolders")
                fixture.host.application(NSApp, open: [try fixture.newFile("a.txt")])
                #expect(fixture.host.sessions.count == 1)
                // As quitting does
                fixture.host.saveFolders()
                fixture.host.saveFrontFolders()
                #expect(saved(fixture) == [paths])
                #expect(fixture.defaults.stringArray(forKey: "frontFolders") == [paths[0]])
            }
        }

        @Test func keepsMissingOnes() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                let two = try fixture.newFolder("two")
                let missing = fixture.folder.appendingPathComponent("unplugged")
                let folders = [[one.path, missing.path, two.path]]
                fixture.defaults.set(folders, forKey: "openFolders")
                fixture.host.restoreFolders()
                #expect(fixture.host.sessions.map(\.folder?.path) == [one.path, two.path])
                // As quitting does
                fixture.host.saveFolders()
                #expect(saved(fixture) == folders)
            }
        }

        @Test func keepsUnpluggedOnes() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                let two = try fixture.newFolder("two")
                let deleted = fixture.folder.appendingPathComponent("deleted").path
                let tab = "/Volumes/toe-test-unplugged/tab"
                let window = "/Volumes/toe-test-unplugged/window"
                fixture.defaults.set([[tab, one.path, deleted], [window]], forKey: "openFolders")
                fixture.host.restoreFolders()
                fixture.host.openFolder(two)
                #expect(saved(fixture) == [[one.path, tab], [two.path], [window]])
                await fixture.close(fixture.host.sessions[0])
                #expect(saved(fixture) == [[two.path], [tab], [window]])
            }
        }

        @Test func savesTheSelectedTab() async throws {
            try await TestHost.run { fixture in
                let one = try fixture.newFolder("one")
                fixture.host.openFolder(one)
                let window = fixture.host.sessions[0].window
                fixture.host.openFolder(try fixture.newFolder("two"), tabOf: window)
                window.makeKeyAndOrderFront(nil)
                fixture.host.saveFrontFolders()
                #expect(fixture.defaults.stringArray(forKey: "frontFolders") == [one.path])
            }
        }

        private func restoreTabs(_ fixture: TestHost) throws -> [String] {
            let paths = try ["one", "two", "three"].map { try fixture.newFolder($0).path }
            fixture.defaults.set([paths], forKey: "openFolders")
            fixture.defaults.set([paths[1]], forKey: "frontFolders")
            fixture.host.restoreFolders()
            return paths
        }

        private func openTabs(_ fixture: TestHost) throws -> [String] {
            let one = try fixture.newFolder("one")
            let two = try fixture.newFolder("two")
            fixture.host.openFolder(one)
            let window = fixture.host.sessions[0].window
            fixture.host.openFolder(two, tabOf: window)
            window.makeKeyAndOrderFront(nil)
            #expect(saved(fixture) == [[one.path, two.path]])
            return [one.path, two.path]
        }

        private func closeAll(
            _ fixture: TestHost, except: String? = nil, confirm: Bool
        ) async -> Int {
            var asked = 0
            fixture.host.confirm = { _, _ in
                asked += 1
                return confirm
            }
            for session in fixture.host.sessions where session.folder?.path != except {
                #expect(!session.windowShouldClose(session.window))
            }
            #expect(await eventually { asked > 0 })
            return asked
        }

        private func saved(_ fixture: TestHost) -> [[String]]? {
            fixture.defaults.array(forKey: "openFolders") as? [[String]]
        }
    }
}
