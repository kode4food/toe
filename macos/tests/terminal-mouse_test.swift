import AppKit
import GhosttyKit
import Testing

@testable import ToeHost

@MainActor @Suite struct PointerTests {
    @Test func mapsShapes() {
        let pairs: [(ghostty_action_mouse_shape_e, NSCursor)] = [
            (GHOSTTY_MOUSE_SHAPE_TEXT, .iBeam),
            (GHOSTTY_MOUSE_SHAPE_POINTER, .pointingHand),
            (GHOSTTY_MOUSE_SHAPE_EW_RESIZE, .resizeLeftRight),
            (GHOSTTY_MOUSE_SHAPE_ROW_RESIZE, .resizeUpDown),
            (GHOSTTY_MOUSE_SHAPE_NO_DROP, .operationNotAllowed),
            (GHOSTTY_MOUSE_SHAPE_DEFAULT, .arrow),
        ]
        for (shape, cursor) in pairs { #expect(newPointer(shape) == cursor) }
    }
}
