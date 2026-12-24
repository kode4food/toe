import AppKit
import Testing

@testable import ToeHost

@MainActor @Suite struct MenuTests {
    // The menus register with NSApp, which this creates
    init() { _ = NSApplication.shared }

    // Without the app's bundle nothing is translated, so titles are the translation keys
    @Test(arguments: ["de", "fr", "it"])
    func translatesEverything(language: String) throws {
        let file = package.appendingPathComponent("resources/\(language).lproj/Localizable.strings")
        let translations = try #require(NSDictionary(contentsOf: file) as? [String: String])
        let alert = newDiscardAlert(nil, button: "")
        var used = Set(items(of: newMainMenu()).map(\.title))
        used.formUnion([alert.messageText, alert.informativeText, alert.buttons[0].title])
        used.formUnion(["Close Anyway", "Quit Anyway"])
        used.remove("")
        #expect(Set(translations.keys) == used)
        #expect(!translations.values.contains(""))
    }

    @Test func shortcutsAreDistinct() {
        let shortcuts = items(of: newMainMenu()).filter { !$0.keyEquivalent.isEmpty }
            .map { "\($0.keyEquivalentModifierMask.rawValue) \($0.keyEquivalent)" }
        #expect(Set(shortcuts).count == shortcuts.count)
    }

    // Includes what Open Recent holds once opened, but not the windows AppKit lists
    private func items(of menu: NSMenu) -> [NSMenuItem] {
        menu.delegate?.menuNeedsUpdate?(menu)
        return menu.items.flatMap { [$0] + ($0.submenu.map(items) ?? []) }
            .filter { !($0.target is NSWindow) && !($0.representedObject is URL) }
    }
}
