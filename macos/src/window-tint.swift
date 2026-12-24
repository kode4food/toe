import AppKit
import GhosttyKit

private let dotSize = 10.0
private let tabRedrawDelay = 0.2

/// Paints the title and tab bars to match toe's theme
func tint(_ window: NSWindow, _ color: NSColor) {
    window.titlebarAppearsTransparent = true
    window.backgroundColor = color
    window.appearance = NSAppearance(named: isDark(color) ? .darkAqua : .aqua)
    markTabs(window)
}

/// Makes the selected tab stand out, and gives the others a dot in the color of their theme. A
/// spinner takes the dot's place while toe is busy
func markTabs(_ window: NSWindow) {
    for tab in window.tabbedWindows ?? [] {
        let isSelected = tab.tabGroup?.selectedWindow === tab
        let isBusy = (tab.delegate as? Session)?.busy == true
        tab.tab.attributedTitle = isSelected ? newSelectedTitle(tab.title) : nil
        tab.tab.accessoryView =
            isBusy ? newSpinner() : newDot(isSelected ? .controlAccentColor : tab.backgroundColor)
    }
}

/// Corrects the tab just left once AppKit has redrawn it. It keeps the light or dark look of its
/// own window, which can make its title unreadable on this one's tab bar
func refreshTabTitles(_ window: NSWindow) {
    // shortcut: AppKit does not report the redraw, so raise the delay if titles stay unreadable
    DispatchQueue.main.asyncAfter(deadline: .now() + tabRedrawDelay) {
        guard let frame = window.contentView?.superview else { return }
        for view in staleViews(in: frame) {
            view.superview?.viewDidChangeEffectiveAppearance()
        }
    }
}

/// Finds the outermost views whose light or dark look differs from their surroundings
func staleViews(in view: NSView) -> [NSView] {
    view.subviews.flatMap {
        $0.effectiveAppearance.name == view.effectiveAppearance.name ? staleViews(in: $0) : [$0]
    }
}

func rgb(_ change: ghostty_action_color_change_s) -> Int {
    Int(change.r) << 16 | Int(change.g) << 8 | Int(change.b)
}

func newColor(_ rgb: Int) -> NSColor {
    NSColor(
        srgbRed: CGFloat(rgb >> 16 & 0xff) / 255, green: CGFloat(rgb >> 8 & 0xff) / 255,
        blue: CGFloat(rgb & 0xff) / 255, alpha: 1)
}

func isDark(_ color: NSColor) -> Bool {
    let luma =
        0.299 * color.redComponent + 0.587 * color.greenComponent + 0.114 * color.blueComponent
    return luma < 0.5
}

private func newSelectedTitle(_ title: String) -> NSAttributedString {
    NSAttributedString(
        string: title,
        attributes: [
            .font: NSFont.boldSystemFont(ofSize: NSFont.smallSystemFontSize),
            .foregroundColor: NSColor.labelColor,
        ])
}

private func newSpinner() -> NSView {
    let spinner = NSProgressIndicator()
    spinner.style = .spinning
    spinner.controlSize = .mini
    spinner.startAnimation(nil)
    return spinner
}

private func newDot(_ color: NSColor) -> NSView {
    let dot = NSView()
    dot.wantsLayer = true
    dot.layer?.backgroundColor = color.cgColor
    dot.layer?.cornerRadius = dotSize / 2
    // A tab with the selected one's theme has a dot in the color of the bar around it
    dot.layer?.borderColor = NSColor.gray.cgColor
    dot.layer?.borderWidth = 1
    dot.widthAnchor.constraint(equalToConstant: dotSize).isActive = true
    dot.heightAnchor.constraint(equalToConstant: dotSize).isActive = true
    return dot
}
