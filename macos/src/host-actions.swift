import AppKit

/// The commands behind the menu items
extension Host {
    @objc func showAbout(_ sender: Any?) {
        NSApp.orderFrontStandardAboutPanel(options: [
            .applicationName: "Thom's Own Editor (toe)",
            .credits: newCredits(),
            .init(rawValue: "Copyright"): "",
        ])
    }

    @objc func openSettings(_ sender: Any?) {
        if let settings, settings.isVisible {
            settings.makeKeyAndOrderFront(nil)
            return
        }
        let directory = configDirectory()
        try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        settings = open([directory.appendingPathComponent("config.toml")])?.window
    }

    @objc func chooseFolder(_ sender: Any?) {
        if let url = pickFolder() { openFolder(url) }
    }

    // AppKit also sends this from the tab bar's + button
    @objc func newWindowForTab(_ sender: Any?) {
        let parent = sessions.first { $0.window.isMainWindow }?.window
        if let url = pickFolder() { openFolder(url, tabOf: parent) }
    }

    @objc func chooseFiles(_ sender: Any?) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = true
        if panel.runModal() == .OK { application(NSApp, open: panel.urls) }
    }

    @objc func openRecent(_ sender: NSMenuItem) {
        if let url = sender.representedObject as? URL { application(NSApp, open: [url]) }
    }
}

private func newCredits() -> NSAttributedString {
    let copyright = Bundle.main.object(forInfoDictionaryKey: "NSHumanReadableCopyright")
    let url = "https://github.com/kode4food/toe"
    let text = """
        A modal terminal editor
        for systems programming

        \(copyright as? String ?? "")
        MIT License

        \(url)
        """
    let style = NSMutableParagraphStyle()
    style.alignment = .center
    let credits = NSMutableAttributedString(
        string: text,
        attributes: [
            .font: NSFont.systemFont(ofSize: NSFont.smallSystemFontSize),
            .foregroundColor: NSColor.labelColor,
            .paragraphStyle: style,
        ])
    credits.addAttribute(.link, value: url, range: (text as NSString).range(of: url))
    return credits
}

private func pickFolder() -> URL? {
    let panel = NSOpenPanel()
    panel.canChooseFiles = false
    panel.canChooseDirectories = true
    panel.canCreateDirectories = true
    return panel.runModal() == .OK ? panel.url : nil
}
