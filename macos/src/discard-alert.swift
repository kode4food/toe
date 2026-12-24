import AppKit

private let maxListedFiles = 10

/// Asks before discarding unsaved changes, or when toe has not told whether there are any
func confirmDiscard(_ modified: [String]?, button: String) -> Bool {
    guard modified != [] else { return true }
    return newDiscardAlert(modified, button: button).runModal() == .alertSecondButtonReturn
}

func newDiscardAlert(_ modified: [String]?, button: String) -> NSAlert {
    let alert = NSAlert()
    let warning = String(localized: "Unsaved changes will be discarded.")
    if let modified {
        var lines = modified.prefix(maxListedFiles).map {
            ($0 as NSString).abbreviatingWithTildeInPath
        }
        if modified.count > maxListedFiles { lines.append("…") }
        alert.messageText = warning
        alert.informativeText = lines.joined(separator: "\n")
    } else {
        alert.messageText = String(localized: "toe is still running")
        alert.informativeText = warning
    }
    alert.addButton(withTitle: String(localized: "Cancel"))
    alert.addButton(withTitle: button).hasDestructiveAction = true
    return alert
}
