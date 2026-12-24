import AppKit
import GhosttyKit
import Testing
import UserNotifications

@testable import ToeHost

private let escape: (String, UInt16) = ("\u{1b}", 53)
private let enter: (String, UInt16) = ("\r", 36)

extension Integration {
    /// Edits a file in a real toe, checking what ends up on disk
    @MainActor @Suite struct Editing {
        private let nowhere = NSRange(location: NSNotFound, length: 0)

        @Test func typesAndSaves() async throws {
            try await edit("") {
                $0.type("Hello")
            } expect: {
                $0 == "Hello"
            }
        }

        @Test func sendsControlKeys() async throws {
            try await edit("") { editor in
                editor.type("one two")
                editor.press("\u{7f}", 51, .control)
            } expect: {
                $0 == "one"
            }
        }

        @Test func pastes() async throws {
            try await edit("") { editor in
                editor.session.pasteboard = .withUniqueName()
                editor.session.pasteboard.clearContents()
                editor.session.pasteboard.setString("from the clipboard", forType: .string)
                editor.view.paste(nil)
            } expect: {
                $0 == "from the clipboard"
            }
        }

        @Test func copies() async throws {
            try await TestHost.run { fixture in
                let editor = try await Editor(fixture, "copy me")
                let pasteboard = NSPasteboard.withUniqueName()
                editor.session.pasteboard = pasteboard
                #expect(ghostty_surface_binding_action(editor.session.surface, "select_all", 10))
                editor.run(binding: "Copy")
                #expect(
                    await eventually {
                        pasteboard.string(forType: .string)?.contains("copy me") == true
                    })
            }
        }

        @Test func composesText() async throws {
            try await edit("") { editor in
                editor.view.setMarkedText(
                    "に", selectedRange: nowhere, replacementRange: nowhere)
                editor.view.insertText("日本", replacementRange: nowhere)
            } expect: {
                $0 == "日本"
            }
        }

        @Test func clicksMoveTheCursor() async throws {
            try await edit("first\nsecond\n") { editor in
                editor.press(escape)
                editor.click(row: 1)
                editor.type("iX")
            } expect: {
                $0.hasPrefix("first\n") && $0.contains("X")
            }
        }

        @Test func resizesText() async throws {
            try await TestHost.run { fixture in
                let editor = try await Editor(fixture, "")
                let before = editor.columns
                // One step can round to the same cell width
                for _ in 1...4 { editor.run(binding: "Bigger") }
                #expect(await eventually { editor.columns < before })
                editor.run(binding: "Actual Size")
                #expect(await eventually { editor.columns == before })
            }
        }

        @Test func reportsUnsavedChanges() async throws {
            try await TestHost.run { fixture in
                let editor = try await Editor(fixture, "")
                let path = fixture.folder.appendingPathComponent("a.txt").path
                #expect(await eventually { editor.session.modified == [] })
                editor.type("ione")
                #expect(await eventually { editor.session.modified == [path] })
                #expect(editor.session.window.isDocumentEdited)
                editor.press(escape)
                editor.type(":w")
                editor.press(enter)
                #expect(await eventually { editor.session.modified == [] })
                #expect(!editor.session.window.isDocumentEdited)
                #expect(!editor.session.windowShouldClose(editor.session.window))
                #expect(await eventually { fixture.host.sessions.isEmpty })
            }
        }

        @Test func waitsForPendingKeys() async throws {
            try await TestHost.run { fixture in
                let editor = try await Editor(fixture, "")
                let session = editor.session
                #expect(await eventually { session.modified == [] })
                let leader = pid_t(ghostty_surface_foreground_pid(session.surface))
                let path = builtApp.appendingPathComponent("Contents/MacOS/toe").path
                let toe = try #require(toePID(String(cString: realpath(path, nil)), leader: leader))
                var asked: [[String]?] = []
                fixture.host.confirm = { modified, _ in
                    asked.append(modified)
                    return false
                }

                kill(toe, SIGSTOP)
                editor.type("ione")
                #expect(!session.windowShouldClose(session.window))
                try await Task.sleep(for: .milliseconds(300))
                #expect(session.modified == [] && asked.isEmpty)
                kill(toe, SIGCONT)
                let file = fixture.folder.appendingPathComponent("a.txt").path
                #expect(await eventually { asked == [[file]] })

                kill(toe, SIGSTOP)
                #expect(!session.windowShouldClose(session.window))
                #expect(await eventually { asked == [[file], nil] })
                kill(toe, SIGCONT)
                #expect(session.isRunning)
            }
        }

        @Test func opensAFolderFromToe() async throws {
            try await TestHost.run { fixture in
                let editor = try await Editor(fixture, "")
                let folder = try fixture.newFolder("one")
                editor.type(":open-folder-in-new-tab \(folder.path)")
                editor.press(enter)
                #expect(await eventually { fixture.host.sessions.count == 2 })
                #expect(fixture.host.sessions.last?.folder?.path == folder.path)
                #expect(editor.session.window.tabbedWindows?.count == 2)
            }
        }

        @Test func notifiesFromATabNotInView() async throws {
            try await TestHost.run { fixture in
                var notified: [UNNotificationContent] = []
                fixture.host.notify = { content, _ in notified.append(content) }
                let editor = try await Editor(fixture, "")
                let window = editor.session.window
                fixture.host.openFolder(try fixture.newFolder("one"), tabOf: window)
                window.makeKeyAndOrderFront(nil)
                editor.type(":terminal")
                editor.press(enter)
                editor.type("sleep 2; printf '\\e]9;done\\a'")
                editor.press(enter)
                fixture.host.sessions[1].window.makeKeyAndOrderFront(nil)
                // Which AppKit skips while the tests are not the active app
                editor.session.windowDidResignKey(Notification(name: .init("test")))
                #expect(await eventually { notified.map(\.body) == ["done"] })
                #expect(notified.first?.title == window.title)
            }
        }

        // Starts in insert mode; changes and the final save are sent as key presses
        private func edit(
            _ text: String, _ change: (Editor) -> Void, expect: (String) -> Bool
        ) async throws {
            try await TestHost.run { fixture in
                let editor = try await Editor(fixture, text)
                editor.type("i")
                change(editor)
                editor.press(escape)
                editor.type(":w")
                editor.press(enter)
                let saved = await eventually { expect(editor.saved) }
                #expect(saved, "\(editor.saved.debugDescription)")
            }
        }
    }
}

@MainActor private struct Editor {
    let session: Session
    let view: TerminalView
    private let file: URL

    init(_ fixture: TestHost, _ text: String) async throws {
        file = try fixture.newFile("a.txt", text)
        let session = try #require(fixture.host.open([file]))
        self.session = session
        view = try #require(session.window.contentView as? TerminalView)
        // toe names its folder in the title once it is running
        let folder = fixture.folder.lastPathComponent
        try #require(await eventually { session.window.title.contains(folder) })
    }

    var saved: String {
        let text = (try? String(contentsOf: file, encoding: .utf8)) ?? ""
        return text.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var columns: UInt16 { ghostty_surface_size(session.surface).columns }

    // The key codes matter only for keys without text, so letters share one
    func type(_ text: String) {
        for character in text {
            press(String(character), 0, character.isUppercase ? .shift : [])
        }
    }

    func press(_ key: (String, UInt16)) { press(key.0, key.1) }

    func press(_ key: String, _ code: UInt16, _ flags: NSEvent.ModifierFlags = []) {
        for type in [NSEvent.EventType.keyDown, .keyUp] {
            let event = NSEvent.keyEvent(
                with: type, location: .zero, modifierFlags: flags, timestamp: 0,
                windowNumber: session.window.windowNumber, context: nil, characters: key,
                charactersIgnoringModifiers: key, isARepeat: false, keyCode: code)!
            // As AppKit does: key equivalents are offered to the view first
            if type == .keyDown && view.performKeyEquivalent(with: event) { continue }
            session.window.sendEvent(event)
        }
    }

    func click(row: Int) {
        let cell = Double(ghostty_surface_size(session.surface).cell_height_px)
        let height = cell / session.window.backingScaleFactor
        let point = NSPoint(x: 200, y: view.bounds.height - height * (Double(row) + 0.5))
        let event = { (type: NSEvent.EventType) in
            NSEvent.mouseEvent(
                with: type, location: point, modifierFlags: [], timestamp: 0,
                windowNumber: session.window.windowNumber, context: nil, eventNumber: 0,
                clickCount: 1, pressure: 1)!
        }
        // Not through the window, which ignores the first click while the app is inactive
        view.mouseDown(with: event(.leftMouseDown))
        view.mouseUp(with: event(.leftMouseUp))
    }

    func run(binding title: String) {
        let items = newMainMenu().items.flatMap { $0.submenu?.items ?? [] }
        view.performBinding(items.first { $0.title == title }!)
    }
}
