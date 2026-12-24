import AppKit
import GhosttyKit

/// Hosts one Ghostty surface; input handling follows Ghostty's SurfaceView_AppKit.swift
final class TerminalView: NSView {
    var surface: ghostty_surface_t?
    var pointer = NSCursor.iBeam {
        didSet { window?.invalidateCursorRects(for: self) }
    }
    // Text that an input method is still composing
    var marked = ""
    // Non-nil only while keyDown is running the input method
    var committed: [String]?

    override init(frame: NSRect) {
        super.init(frame: frame)
        registerForDraggedTypes([.fileURL])
    }

    required init?(coder: NSCoder) { fatalError("not used from a nib") }

    override var acceptsFirstResponder: Bool { true }

    // MARK: Size and appearance

    override func setFrameSize(_ size: NSSize) {
        super.setFrameSize(size)
        syncSize()
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        syncSize()
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        syncColorScheme()
    }

    func syncSize() {
        guard let surface, let window else { return }
        let scale = window.backingScaleFactor
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        layer?.contentsScale = scale
        CATransaction.commit()
        let px = convertToBacking(bounds.size)
        ghostty_surface_set_content_scale(surface, scale, scale)
        ghostty_surface_set_size(surface, UInt32(px.width), UInt32(px.height))
    }

    func syncColorScheme() {
        guard let surface else { return }
        let dark = effectiveAppearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
        ghostty_surface_set_color_scheme(
            surface, dark ? GHOSTTY_COLOR_SCHEME_DARK : GHOSTTY_COLOR_SCHEME_LIGHT)
    }

    // MARK: Menu commands

    @objc func paste(_ sender: Any?) { perform(binding: "paste_from_clipboard") }

    /// Runs the Ghostty binding action that the menu item carries
    @objc func performBinding(_ sender: NSMenuItem) {
        if let action = sender.representedObject as? String { perform(binding: action) }
    }

    private func perform(binding action: String) {
        guard let surface else { return }
        _ = ghostty_surface_binding_action(surface, action, UInt(action.utf8.count))
    }

    // MARK: Drag and drop

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation { .copy }

    // A running toe cannot be told to open a file, so drops open the way Finder's do
    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        let urls =
            sender.draggingPasteboard.readObjects(
                forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]) as? [URL]
        guard let urls, !urls.isEmpty else { return false }
        NSApp.delegate?.application?(NSApp, open: urls)
        return true
    }
}
