import AppKit
import GhosttyKit

private let modifierPairs: [(NSEvent.ModifierFlags, ghostty_input_mods_e)] = [
    (.shift, GHOSTTY_MODS_SHIFT),
    (.control, GHOSTTY_MODS_CTRL),
    (.option, GHOSTTY_MODS_ALT),
    (.command, GHOSTTY_MODS_SUPER),
    (.capsLock, GHOSTTY_MODS_CAPS),
]

extension TerminalView {
    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        // AppKit swallows some control chords (C-/, C-Tab, C-Return) before keyDown
        guard event.type == .keyDown, window?.firstResponder === self,
            event.modifierFlags.contains(.control), !event.modifierFlags.contains(.command)
        else { return false }
        keyDown(with: event)
        return true
    }

    override func keyDown(with event: NSEvent) {
        guard let surface else { return }
        let flags = composingFlags(event, surface)
        let typed = retyped(event, flags)
        let action = event.isARepeat ? GHOSTTY_ACTION_REPEAT : GHOSTTY_ACTION_PRESS
        let wasMarked = !marked.isEmpty

        committed = []
        interpretKeyEvents([typed])
        let texts = committed ?? []
        committed = nil
        syncPreedit()

        if texts.isEmpty {
            send(
                action, event, flags: flags, text: plainText(typed),
                composing: wasMarked || !marked.isEmpty)
        }
        for text in texts {
            send(action, event, flags: flags, text: text)
        }
    }

    override func keyUp(with event: NSEvent) {
        send(GHOSTTY_ACTION_RELEASE, event, flags: event.modifierFlags)
    }

    override func flagsChanged(with event: NSEvent) {
        guard marked.isEmpty, let flag = modifierFlag(keyCode: event.keyCode) else { return }
        let down = event.modifierFlags.contains(flag)
        send(
            down ? GHOSTTY_ACTION_PRESS : GHOSTTY_ACTION_RELEASE, event,
            flags: event.modifierFlags)
    }

    private func send(
        _ action: ghostty_input_action_e, _ event: NSEvent, flags: NSEvent.ModifierFlags,
        text: String? = nil, composing: Bool = false
    ) {
        guard let surface else { return }
        var key = ghostty_input_key_s()
        key.action = action
        key.mods = ghosttyMods(event.modifierFlags)
        key.consumed_mods = ghosttyMods(flags.subtracting([.control, .command]))
        key.keycode = UInt32(event.keyCode)
        key.composing = composing
        if event.type == .keyDown || event.type == .keyUp {
            key.unshifted_codepoint =
                event.characters(byApplyingModifiers: [])?.unicodeScalars.first?.value ?? 0
        }
        // Ghostty encodes control characters itself from the key and modifiers
        guard let text, let first = text.unicodeScalars.first,
            first.value >= 0x20, first.value != 0x7F
        else {
            _ = ghostty_surface_key(surface, key)
            return
        }
        text.withCString {
            key.text = $0
            _ = ghostty_surface_key(surface, key)
        }
    }

    private func syncPreedit() {
        guard let surface else { return }
        marked.withCString { ghostty_surface_preedit(surface, $0, UInt(marked.utf8.count)) }
    }
}

extension TerminalView: NSTextInputClient {
    func insertText(_ string: Any, replacementRange: NSRange) {
        let text = plainString(string)
        marked = ""
        if committed != nil {
            committed?.append(text)
            return
        }
        // Arrives outside a key press from the emoji picker or dictation
        guard let surface else { return }
        syncPreedit()
        text.withCString { ghostty_surface_text(surface, $0, UInt(text.utf8.count)) }
    }

    func setMarkedText(_ string: Any, selectedRange: NSRange, replacementRange: NSRange) {
        marked = plainString(string)
        if committed == nil { syncPreedit() }
    }

    func unmarkText() {
        marked = ""
        if committed == nil { syncPreedit() }
    }

    func hasMarkedText() -> Bool { !marked.isEmpty }

    func markedRange() -> NSRange {
        marked.isEmpty
            ? NSRange(location: NSNotFound, length: 0)
            : NSRange(location: 0, length: marked.utf16.count)
    }

    // Places the input method's candidate window
    func firstRect(forCharacterRange range: NSRange, actualRange: NSRangePointer?) -> NSRect {
        guard let surface, let window else { return .zero }
        var x = 0.0
        var y = 0.0
        var width = 0.0
        var height = 0.0
        ghostty_surface_ime_point(surface, &x, &y, &width, &height)
        let rect = NSRect(x: x, y: bounds.height - y, width: width, height: height)
        return window.convertToScreen(convert(rect, to: nil))
    }

    // Unhandled editing selectors would otherwise beep; the key itself is still sent
    override func doCommand(by selector: Selector) {}

    // toe's text is not exposed to input methods
    func selectedRange() -> NSRange { NSRange(location: 0, length: 0) }
    func validAttributesForMarkedText() -> [NSAttributedString.Key] { [] }
    func characterIndex(for point: NSPoint) -> Int { 0 }
    func attributedSubstring(
        forProposedRange range: NSRange, actualRange: NSRangePointer?
    ) -> NSAttributedString? { nil }
}

func ghosttyMods(_ flags: NSEvent.ModifierFlags) -> ghostty_input_mods_e {
    var raw = GHOSTTY_MODS_NONE.rawValue
    for (flag, mod) in modifierPairs where flags.contains(flag) { raw |= mod.rawValue }
    return ghostty_input_mods_e(raw)
}

// Applies macos-option-as-alt: Option may be a modifier or may compose text
private func composingFlags(
    _ event: NSEvent, _ surface: ghostty_surface_t
) -> NSEvent.ModifierFlags {
    var flags = event.modifierFlags
    let kept = ghostty_surface_key_translation_mods(surface, ghosttyMods(flags))
    for (flag, mod) in modifierPairs where kept.rawValue & mod.rawValue == 0 {
        flags.remove(flag)
    }
    return flags
}

private func retyped(_ event: NSEvent, _ flags: NSEvent.ModifierFlags) -> NSEvent {
    // Input methods depend on receiving the original event object when nothing changed
    if flags == event.modifierFlags { return event }
    return NSEvent.keyEvent(
        with: event.type, location: event.locationInWindow, modifierFlags: flags,
        timestamp: event.timestamp, windowNumber: event.windowNumber, context: nil,
        characters: event.characters(byApplyingModifiers: flags) ?? "",
        charactersIgnoringModifiers: event.charactersIgnoringModifiers ?? "",
        isARepeat: event.isARepeat, keyCode: event.keyCode) ?? event
}

private func plainText(_ event: NSEvent) -> String? {
    guard let chars = event.characters, let first = chars.unicodeScalars.first else { return nil }
    if first.value < 0x20 {
        return event.characters(byApplyingModifiers: event.modifierFlags.subtracting(.control))
    }
    // AppKit reports function and arrow keys as private-use characters
    return (0xF700...0xF8FF).contains(first.value) ? nil : chars
}

private func plainString(_ string: Any) -> String {
    (string as? NSAttributedString)?.string ?? string as? String ?? ""
}

private func modifierFlag(keyCode: UInt16) -> NSEvent.ModifierFlags? {
    switch keyCode {
    case 0x39: .capsLock
    case 0x38, 0x3C: .shift
    case 0x3B, 0x3E: .control
    case 0x3A, 0x3D: .option
    case 0x37, 0x36: .command
    default: nil
    }
}
