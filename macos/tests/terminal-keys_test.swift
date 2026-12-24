import AppKit
import GhosttyKit
import Testing

@testable import ToeHost

@Suite struct GhosttyModsTests {
    @Test func mapsEachModifier() {
        let pairs: [(NSEvent.ModifierFlags, ghostty_input_mods_e)] = [
            ([], GHOSTTY_MODS_NONE),
            (.shift, GHOSTTY_MODS_SHIFT),
            (.control, GHOSTTY_MODS_CTRL),
            (.option, GHOSTTY_MODS_ALT),
            (.command, GHOSTTY_MODS_SUPER),
            (.capsLock, GHOSTTY_MODS_CAPS),
        ]
        for (flags, mods) in pairs { #expect(ghosttyMods(flags) == mods) }
    }

    @Test func combinesModifiers() {
        let both = GHOSTTY_MODS_SHIFT.rawValue | GHOSTTY_MODS_CTRL.rawValue
        #expect(ghosttyMods([.shift, .control]).rawValue == both)
    }
}

@MainActor @Suite struct InputMethodTests {
    private let view = TerminalView(frame: .zero)
    private let nowhere = NSRange(location: NSNotFound, length: 0)

    @Test func tracksComposition() {
        #expect(view.markedRange() == nowhere)
        view.setMarkedText("に", selectedRange: nowhere, replacementRange: nowhere)
        #expect(view.hasMarkedText())
        #expect(view.markedRange() == NSRange(location: 0, length: 1))
        view.unmarkText()
        #expect(!view.hasMarkedText())
    }

    @Test func acceptsStyledText() {
        let styled = NSAttributedString(string: "にほ")
        view.setMarkedText(styled, selectedRange: nowhere, replacementRange: nowhere)
        #expect(view.marked == "にほ")
    }

    @Test func commitsDuringAKeyPress() {
        view.committed = []
        view.setMarkedText("に", selectedRange: nowhere, replacementRange: nowhere)
        view.insertText("日", replacementRange: nowhere)
        #expect(view.committed == ["日"])
        #expect(!view.hasMarkedText())
    }
}
