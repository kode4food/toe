import AppKit

/// Lists the recent files and folders, filling itself each time it opens
private final class RecentMenu: NSMenu, NSMenuDelegate {
    func menuNeedsUpdate(_ menu: NSMenu) {
        removeAllItems()
        let documents = NSDocumentController.shared
        for url in documents.recentDocumentURLs {
            let item = addItem(
                withTitle: url.lastPathComponent, action: #selector(Host.openRecent),
                keyEquivalent: "")
            item.representedObject = url
            item.toolTip = url.path
            item.image = NSWorkspace.shared.icon(forFile: url.path)
            item.image?.size = NSSize(width: 16, height: 16)
        }
        if numberOfItems > 0 { addItem(.separator()) }
        add("Clear Menu", #selector(NSDocumentController.clearRecentDocuments)).target = documents
    }
}

func newMainMenu() -> NSMenu {
    let window = newWindowMenu()
    // AppKit lists the open windows here
    NSApp.windowsMenu = window
    let bar = NSMenu()
    for menu in [newAppMenu(), newFileMenu(), newEditMenu(), newViewMenu(), window] {
        bar.addItem(withTitle: menu.title, action: nil, keyEquivalent: "").submenu = menu
    }
    return bar
}

private func newAppMenu() -> NSMenu {
    let menu = NSMenu()
    menu.add("About toe", #selector(Host.showAbout))
    menu.addItem(.separator())
    menu.add("Settings…", #selector(Host.openSettings), ",")
    menu.addItem(.separator())
    menu.add("Hide toe", #selector(NSApplication.hide), "h")
    menu.add(
        "Hide Others", #selector(NSApplication.hideOtherApplications), "h", [.command, .option])
    menu.add("Show All", #selector(NSApplication.unhideAllApplications))
    menu.addItem(.separator())
    menu.add("Quit toe", #selector(NSApplication.terminate), "q")
    return menu
}

private func newFileMenu() -> NSMenu {
    let recent = RecentMenu()
    recent.delegate = recent
    let menu = NSMenu(title: String(localized: "File"))
    menu.add("Open Folder…", #selector(Host.chooseFolder), "o")
    menu.add("Open Folder in New Tab…", #selector(Host.newWindowForTab), "t")
    menu.add("Open File…", #selector(Host.chooseFiles), "o", [.command, .shift])
    menu.add("Open Recent", nil).submenu = recent
    menu.addItem(.separator())
    menu.add("Close", #selector(NSWindow.performClose), "w")
    // Replaces AppKit's own item, which closes windows one by one and so forgets their folders
    menu.add("Close All", #selector(NSApplication.terminate), "w", [.command, .option])
        .isAlternate = true
    return menu
}

private func newEditMenu() -> NSMenu {
    let menu = NSMenu(title: String(localized: "Edit"))
    menu.add("Copy", #selector(TerminalView.performBinding), "c").representedObject =
        "copy_to_clipboard"
    menu.add("Paste", #selector(TerminalView.paste), "v")
    return menu
}

private func newViewMenu() -> NSMenu {
    let binding = #selector(TerminalView.performBinding)
    let menu = NSMenu(title: String(localized: "View"))
    menu.add("Bigger", binding, "+").representedObject = "increase_font_size:1"
    menu.add("Smaller", binding, "-").representedObject = "decrease_font_size:1"
    menu.add("Actual Size", binding, "0").representedObject = "reset_font_size"
    menu.addItem(.separator())
    menu.add("Enter Full Screen", #selector(NSWindow.toggleFullScreen), "f", [.command, .control])
    return menu
}

private func newWindowMenu() -> NSMenu {
    let menu = NSMenu(title: String(localized: "Window"))
    menu.add("Minimize", #selector(NSWindow.performMiniaturize), "m")
    menu.add("Zoom", #selector(NSWindow.performZoom))
    menu.addItem(.separator())
    // Shift-Command-[ and Shift-Command-], as C-Tab belongs to toe
    menu.add("Show Previous Tab", #selector(NSWindow.selectPreviousTab), "{")
    menu.add("Show Next Tab", #selector(NSWindow.selectNextTab), "}")
    menu.addItem(.separator())
    menu.add("Bring All to Front", #selector(NSApplication.arrangeInFront))
    return menu
}

extension NSMenu {
    @discardableResult
    fileprivate func add(
        _ title: String.LocalizationValue, _ action: Selector?, _ key: String = "",
        _ modifiers: NSEvent.ModifierFlags = .command
    ) -> NSMenuItem {
        let item = addItem(
            withTitle: String(localized: title), action: action, keyEquivalent: key)
        item.keyEquivalentModifierMask = modifiers
        return item
    }
}
