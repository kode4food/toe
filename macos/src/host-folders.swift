import AppKit

// The folders of each window, in tab order
private let openFoldersKey = "openFolders"
// The folders in view, front to back, which also tells the selected tabs
private let frontFoldersKey = "frontFolders"
// The background color toe last had in each folder
private let backgroundsKey = "backgrounds"
// The title toe last had in each folder
private let titlesKey = "titles"

/// Remembers the open folders between launches
extension Host {
    func restoreFolders() {
        knownFolders = []
        let saved = defaults.array(forKey: openFoldersKey) as? [[String]] ?? []
        let front = defaults.stringArray(forKey: frontFoldersKey) ?? []
        for tabs in saved {
            var opened: [Session] = []
            // toe would open a missing folder as a new file
            for path in tabs where isFolder(path) {
                openFolder(
                    URL(fileURLWithPath: path, isDirectory: true), tabOf: opened.last?.window,
                    shown: false)
                if let session = sessions.last { opened.append(session) }
            }
            let selected = opened.first { front.contains($0.folder?.path ?? "") }
            (selected ?? opened.last)?.show()
        }
        // Keeps the missing ones for the next launch, as their drive may only be unplugged
        defaults.set(saved, forKey: openFoldersKey)
        for path in front.reversed() {
            sessions.first { $0.folder?.path == path }?.window.makeKeyAndOrderFront(nil)
        }
    }

    /// Saves the open folders if they or their tabs have changed since the last time
    func saveFolders() {
        let folders = foldersByWindow()
        guard knownFolders != nil, folders != knownFolders else { return }
        knownFolders = folders
        defaults.set(addingUnplugged(to: folders), forKey: openFoldersKey)
    }

    func saveFrontFolders() {
        guard knownFolders != nil else { return }
        // AppKit lists the tabs behind the selected ones as well
        let inView = NSApp.orderedWindows.filter { window in
            window.tabGroup.map { $0.selectedWindow === window } ?? true
        }
        defaults.set(inView.compactMap(folderPath), forKey: frontFoldersKey)
    }

    func background(of session: Session) -> Int? {
        saved(backgroundsKey, of: session) as? Int
    }

    func saveBackground(_ background: Int, of session: Session) {
        save(background, backgroundsKey, of: session)
    }

    func title(of session: Session) -> String? {
        saved(titlesKey, of: session) as? String
    }

    func saveTitle(_ title: String, of session: Session) {
        save(title, titlesKey, of: session)
    }

    private func saved(_ key: String, of session: Session) -> Any? {
        guard let folder = session.folder else { return nil }
        return defaults.dictionary(forKey: key)?[folder.path]
    }

    private func save(_ value: Any, _ key: String, of session: Session) {
        guard let folder = session.folder else { return }
        var saved = defaults.dictionary(forKey: key) ?? [:]
        saved[folder.path] = value
        defaults.set(saved, forKey: key)
    }

    private func foldersByWindow() -> [[String]] {
        var seen: Set<NSWindow> = []
        return sessions.compactMap { session in
            let tabs = session.window.tabbedWindows ?? [session.window]
            guard seen.isDisjoint(with: tabs) else { return nil }
            seen.formUnion(tabs)
            let paths = tabs.compactMap(folderPath)
            return paths.isEmpty ? nil : paths
        }
    }

    /// Adds the saved folders whose drive is missing, next to their old tabs if any are still open
    private func addingUnplugged(to folders: [[String]]) -> [[String]] {
        var result = folders
        let open = Set(folders.joined())
        for tabs in defaults.array(forKey: openFoldersKey) as? [[String]] ?? [] {
            let unplugged = tabs.filter { isUnplugged($0) && !open.contains($0) }
            guard !unplugged.isEmpty else { continue }
            if let index = result.firstIndex(where: { !Set($0).isDisjoint(with: tabs) }) {
                result[index] += unplugged
            } else {
                result.append(unplugged)
            }
        }
        return result
    }

    private func folderPath(_ window: NSWindow) -> String? {
        sessions.first { $0.window === window }?.folder?.path
    }
}

private func isFolder(_ path: String) -> Bool {
    var isDirectory: ObjCBool = false
    return FileManager.default.fileExists(atPath: path, isDirectory: &isDirectory)
        && isDirectory.boolValue
}

// A folder missing from a drive that is there was deleted or moved, so it can be forgotten
private func isUnplugged(_ path: String) -> Bool {
    let parts = path.split(separator: "/")
    return parts.count > 1 && parts[0] == "Volumes" && !isFolder("/Volumes/\(parts[1])")
}
