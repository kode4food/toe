import AppKit
import GhosttyKit

extension TerminalView {
    override func resetCursorRects() { addCursorRect(bounds, cursor: pointer) }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        trackingAreas.forEach(removeTrackingArea)
        addTrackingArea(
            NSTrackingArea(
                rect: .zero, options: [.mouseMoved, .activeInKeyWindow, .inVisibleRect],
                owner: self))
    }

    override func mouseDown(with event: NSEvent) { button(event, GHOSTTY_MOUSE_PRESS) }
    override func mouseUp(with event: NSEvent) { button(event, GHOSTTY_MOUSE_RELEASE) }
    override func rightMouseDown(with event: NSEvent) { button(event, GHOSTTY_MOUSE_PRESS) }
    override func rightMouseUp(with event: NSEvent) { button(event, GHOSTTY_MOUSE_RELEASE) }
    override func otherMouseDown(with event: NSEvent) { button(event, GHOSTTY_MOUSE_PRESS) }
    override func otherMouseUp(with event: NSEvent) { button(event, GHOSTTY_MOUSE_RELEASE) }

    override func mouseMoved(with event: NSEvent) { move(event) }
    override func mouseDragged(with event: NSEvent) { move(event) }
    override func rightMouseDragged(with event: NSEvent) { move(event) }
    override func otherMouseDragged(with event: NSEvent) { move(event) }

    override func scrollWheel(with event: NSEvent) {
        guard let surface else { return }
        // Bit 0 marks precise deltas; Ghostty doubles those for a natural speed
        let precise = event.hasPreciseScrollingDeltas
        let speed = precise ? 2.0 : 1.0
        ghostty_surface_mouse_scroll(
            surface, event.scrollingDeltaX * speed, event.scrollingDeltaY * speed,
            precise ? 1 : 0)
    }

    private func button(_ event: NSEvent, _ state: ghostty_input_mouse_state_e) {
        guard let surface else { return }
        move(event)
        _ = ghostty_surface_mouse_button(
            surface, state, mouseButton(event.buttonNumber), ghosttyMods(event.modifierFlags))
    }

    private func move(_ event: NSEvent) {
        guard let surface else { return }
        let at = convert(event.locationInWindow, from: nil)
        ghostty_surface_mouse_pos(
            surface, at.x, bounds.height - at.y, ghosttyMods(event.modifierFlags))
    }
}

func newPointer(_ shape: ghostty_action_mouse_shape_e) -> NSCursor {
    switch shape {
    case GHOSTTY_MOUSE_SHAPE_TEXT: .iBeam
    case GHOSTTY_MOUSE_SHAPE_VERTICAL_TEXT: .iBeamCursorForVerticalLayout
    case GHOSTTY_MOUSE_SHAPE_POINTER: .pointingHand
    case GHOSTTY_MOUSE_SHAPE_CROSSHAIR: .crosshair
    case GHOSTTY_MOUSE_SHAPE_GRAB: .openHand
    case GHOSTTY_MOUSE_SHAPE_GRABBING: .closedHand
    case GHOSTTY_MOUSE_SHAPE_NOT_ALLOWED, GHOSTTY_MOUSE_SHAPE_NO_DROP: .operationNotAllowed
    case GHOSTTY_MOUSE_SHAPE_COL_RESIZE, GHOSTTY_MOUSE_SHAPE_EW_RESIZE,
        GHOSTTY_MOUSE_SHAPE_E_RESIZE, GHOSTTY_MOUSE_SHAPE_W_RESIZE:
        .resizeLeftRight
    case GHOSTTY_MOUSE_SHAPE_ROW_RESIZE, GHOSTTY_MOUSE_SHAPE_NS_RESIZE,
        GHOSTTY_MOUSE_SHAPE_N_RESIZE, GHOSTTY_MOUSE_SHAPE_S_RESIZE:
        .resizeUpDown
    default: .arrow
    }
}

private func mouseButton(_ number: Int) -> ghostty_input_mouse_button_e {
    switch number {
    case 0: GHOSTTY_MOUSE_LEFT
    case 1: GHOSTTY_MOUSE_RIGHT
    case 2: GHOSTTY_MOUSE_MIDDLE
    default: GHOSTTY_MOUSE_UNKNOWN
    }
}
