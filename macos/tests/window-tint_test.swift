import AppKit
import GhosttyKit
import Testing

@testable import ToeHost

@Suite struct WindowTint {
    @Test func readsTerminalColors() {
        let change = ghostty_action_color_change_s(
            kind: GHOSTTY_ACTION_COLOR_KIND_BACKGROUND, r: 255, g: 0, b: 51)
        #expect(newColor(rgb(change)) == NSColor(srgbRed: 1, green: 0, blue: 0.2, alpha: 1))
    }

    @Test func tellsDarkFromLight() {
        #expect(isDark(NSColor(srgbRed: 0.12, green: 0.12, blue: 0.18, alpha: 1)))
        #expect(!isDark(NSColor(srgbRed: 0.94, green: 0.95, blue: 0.96, alpha: 1)))
    }
}

extension Integration {
    @MainActor @Suite struct Tinting {
        @Test func followsTheThemeOfEachFolder() async throws {
            try await TestHost.run { fixture in
                let config = configDirectory().appendingPathComponent("config.toml")
                try FileManager.default.createDirectory(
                    at: config.deletingLastPathComponent(), withIntermediateDirectories: true)
                defer { try? FileManager.default.removeItem(at: config) }

                let dark = try await open(fixture, "dark", theme: "mocha", config)
                let light = try await open(fixture, "light", theme: "latte", config)
                #expect(dark.appearance?.name == .darkAqua)
                #expect(light.appearance?.name == .aqua)
                #expect(dark.backgroundColor != light.backgroundColor)

                // Every tab title must suit the bar it is drawn on
                for session in fixture.host.sessions {
                    let frame = try #require(session.window.contentView?.superview)
                    session.window.makeKeyAndOrderFront(nil)
                    // AppKit redraws the tab just left only after a moment
                    try await Task.sleep(for: .milliseconds(500))
                    #expect(await eventually { staleViews(in: frame).isEmpty })
                }
            }
        }

        @Test func remembersTheBackground() async throws {
            try await TestHost.run { fixture in
                let folder = try fixture.newFolder("one")
                fixture.host.openFolder(folder)
                let session = fixture.host.sessions[0]
                #expect(await eventually { fixture.host.background(of: session) != nil })
                let saved = try #require(fixture.host.background(of: session))
                #expect(session.window.backgroundColor == newColor(saved))

                session.quit()
                #expect(await eventually { fixture.host.sessions.isEmpty })
                // Longer than toe gets to answer
                try await Task.sleep(for: .seconds(4))
                #expect(fixture.host.background(of: session) == saved)

                fixture.host.openFolder(folder, shown: false)
                #expect(fixture.host.sessions[0].window.backgroundColor == newColor(saved))
            }
        }

        @Test func marksTheSelectedTab() async throws {
            try await TestHost.run { fixture in
                for name in ["one", "two", "three"] {
                    let parent = fixture.host.sessions.last?.window
                    fixture.host.openFolder(try fixture.newFolder(name), tabOf: parent)
                }
                let windows = fixture.host.sessions.map(\.window)
                @MainActor func marked(_ window: NSWindow) async -> Bool {
                    await eventually {
                        let tabs = window.tabbedWindows ?? []
                        return tabs.filter { $0.tab.attributedTitle != nil } == [window]
                            && window.tab.attributedTitle?.string == window.title
                    }
                }
                windows[1].makeKeyAndOrderFront(nil)
                #expect(await marked(windows[1]))
                // As dragging the tab out and back in does
                windows[1].moveTabToNewWindow(nil)
                #expect(windows[0].tabGroup?.selectedWindow === windows[0])
                #expect(await marked(windows[0]))
                windows[0].addTabbedWindow(windows[1], ordered: .above)
                #expect(windows[0].tabGroup?.selectedWindow === windows[0])
                #expect(await marked(windows[0]))
            }
        }

        @Test func showsBusyTabs() async throws {
            try await TestHost.run { fixture in
                fixture.host.openFolder(try fixture.newFolder("one"))
                let session = fixture.host.sessions[0]
                fixture.host.openFolder(try fixture.newFolder("two"), tabOf: session.window)
                let isSpinning = { session.window.tab.accessoryView is NSProgressIndicator }
                for (state, spins) in [
                    (GHOSTTY_PROGRESS_STATE_INDETERMINATE, true),
                    (GHOSTTY_PROGRESS_STATE_REMOVE, false),
                ] {
                    var action = ghostty_action_s()
                    action.tag = GHOSTTY_ACTION_PROGRESS_REPORT
                    action.action.progress_report = .init(state: state, progress: -1)
                    #expect(session.perform(action))
                    #expect(isSpinning() == spins)
                }
            }
        }

        private func open(
            _ fixture: TestHost, _ name: String, theme: String, _ config: URL
        ) async throws -> NSWindow {
            try "theme = \"\(theme)\"\n".write(to: config, atomically: true, encoding: .utf8)
            let parent = fixture.host.sessions.last?.window
            fixture.host.openFolder(try fixture.newFolder(name), tabOf: parent)
            let window = try #require(fixture.host.sessions.last?.window)
            #expect(await eventually { window.titlebarAppearsTransparent })
            return window
        }
    }
}
