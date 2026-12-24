import AppKit
import GhosttyKit

private let fontSizeKey = "fontSize"

/// Owns the Ghostty app and opens a session window for each file or folder request
final class Host: NSObject, NSApplicationDelegate {
    private(set) var app: ghostty_app_t!
    private(set) var sessions: [Session] = []
    weak var settings: NSWindow?
    let defaults: UserDefaults
    // The folders last restored or saved. Until there are any, the saved ones are left alone
    var knownFolders: [[String]]?
    var confirm = confirmDiscard
    var notify = post
    private let toe: String
    private let remembersFolders: Bool
    private var cascade = NSPoint.zero
    private var askedToClose: [Session] = []
    // Set while macOS waits for the remaining sessions to exit
    private var quitting = false

    init(
        toe: String = bundledToe, defaults: UserDefaults = .standard,
        remembersFolders: Bool = startedByFinder()
    ) {
        self.toe = toe
        self.defaults = defaults
        self.remembersFolders = remembersFolders
    }

    // MARK: Launching

    // Files opened from Finder arrive before applicationDidFinishLaunching
    func applicationWillFinishLaunching(_ notification: Notification) {
        NSApp.mainMenu = newMainMenu()
        app = newGhosttyApp(host: self)
        guard app != nil else {
            NSLog("toe: could not start libghostty")
            exit(1)
        }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.activate()
        guard sessions.isEmpty else { return }
        let urls = CommandLine.arguments.dropFirst().map { URL(fileURLWithPath: $0) }
        if !urls.isEmpty {
            application(NSApp, open: urls)
        } else if remembersFolders {
            restoreFolders()
            // toe scans its root, so falling back to the home folder would make macOS ask for
            // access to Documents, Desktop and the rest
            if sessions.isEmpty { chooseFolder(nil) }
            if sessions.isEmpty { NSApp.terminate(nil) }
        } else {
            let cwd = FileManager.default.currentDirectoryPath
            openFolder(URL(fileURLWithPath: cwd, isDirectory: true))
        }
    }

    // MARK: Opening

    func application(_ application: NSApplication, open urls: [URL]) {
        let files = urls.filter { $0.isFileURL && !$0.hasDirectoryPath }
        if !files.isEmpty {
            files.forEach(NSDocumentController.shared.noteNewRecentDocumentURL)
            open(files)
        }
        for folder in urls where folder.isFileURL && folder.hasDirectoryPath {
            openFolder(folder)
        }
    }

    /// Opens a folder in its own window, or as a tab of another, unless it is already open
    func openFolder(_ url: URL, tabOf parent: NSWindow? = nil, shown: Bool = true) {
        // Saving this folder without the remembered ones would forget them
        if remembersFolders && knownFolders == nil { restoreFolders() }
        NSDocumentController.shared.noteNewRecentDocumentURL(url)
        let path = url.resolvingSymlinksInPath().path
        let isOpen = { (session: Session) in
            session.folder?.resolvingSymlinksInPath().path == path
        }
        if let session = sessions.first(where: isOpen) {
            session.show()
            return
        }
        // Session tells folders from files by the URL, which must therefore be marked as one
        open([URL(fileURLWithPath: url.path, isDirectory: true)], tabOf: parent, shown: shown)
        saveFolders()
    }

    /// Opens a window on one folder or on any number of files
    @discardableResult
    func open(_ urls: [URL], tabOf parent: NSWindow? = nil, shown: Bool = true) -> Session? {
        let session = Session(app: app, toe: toe, urls: urls, onClose: sessionClosed)
        session.background = background(of: session)
        session.onBackground = { [weak self] in self?.saveBackground($1, of: $0) }
        if let title = title(of: session) { session.window.title = title }
        session.onTitle = { [weak self] in self?.saveTitle($1, of: $0) }
        session.fontSize = fontSize
        session.onFontSize = { [weak self] in self?.fontSizeChanged($1, in: $0) }
        guard !shown || session.start() else { return nil }
        session.onClosing = { [weak self] in self?.sessionClosing($0) }
        session.onNotify = { [weak self] session, text in
            guard let self else { return }
            notify(newNotification(text, from: session.window), self)
        }
        session.onOpenFolder = { [weak self] session, folder in
            self?.openFolder(folder, tabOf: session.window)
        }
        place(session)
        sessions.append(session)
        parent?.addTabbedWindow(session.window, ordered: .above)
        if shown { session.show() }
        return session
    }

    var fontSize: Float? { defaults.object(forKey: fontSizeKey) as? Float }

    private func fontSizeChanged(_ size: Float?, in session: Session) {
        // The other sessions report the size they are given here as well
        guard size != fontSize else { return }
        defaults.set(size, forKey: fontSizeKey)
        for other in sessions where other !== session { other.fontSize = size }
    }

    // MARK: Quitting

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        let running = sessions.filter(\.isRunning)
        guard !running.isEmpty else { return .terminateNow }
        guard !quitting else {
            quitSessions()
            return .terminateLater
        }
        ask(running, button: String(localized: "Quit Anyway")) { confirmed in
            if confirmed {
                self.quitSessions()
            } else {
                NSApp.reply(toApplicationShouldTerminate: false)
            }
        }
        return .terminateLater
    }

    func applicationWillTerminate(_ notification: Notification) {
        for session in sessions { session.stop() }
    }

    /// Quits without asking, still letting each toe save its session
    func quit() {
        quitting = true
        terminate()
    }

    // Not through DispatchQueue.main: terminate waits there for sessions that close through it
    func terminate() {
        RunLoop.main.perform { NSApp.terminate(nil) }
    }

    private func place(_ session: Session) {
        let window = session.window
        if sessions.isEmpty { window.center() }
        cascade = window.cascadeTopLeft(from: sessions.isEmpty ? .zero : cascade)
        if let folder = session.folder {
            window.setFrameUsingName(folder.path)
            window.setFrameAutosaveName(folder.path)
        }
    }

    // A window's red button asks each of its tabs to close, one right after the other
    private func sessionClosing(_ session: Session) {
        askedToClose.append(session)
        guard askedToClose.count == 1 else { return }
        RunLoop.main.perform(inModes: [.common]) { self.closeSessions() }
    }

    private func closeSessions() {
        let closing = askedToClose
        askedToClose = []
        saveFolders()
        saveFrontFolders()
        ask(closing, button: String(localized: "Close Anyway")) { confirmed in
            if confirmed {
                for session in closing { session.quit() }
                return
            }
            for session in closing { session.closing = false }
            // Another window may have closed while the alert was up
            self.saveFolders()
        }
    }

    private func quitSessions() {
        quitting = true
        guard !sessions.isEmpty else {
            NSApp.reply(toApplicationShouldTerminate: true)
            return
        }
        // Tabs closed together were saved before the first of them closed
        if !sessions.allSatisfy(\.closing) {
            // Dragging a tab to another window neither opens nor closes a folder
            saveFolders()
            saveFrontFolders()
        }
        for session in sessions { session.quit() }
    }

    private func ask(
        _ asked: [Session], button: String, _ done: @escaping (_ confirmed: Bool) -> Void
    ) {
        var answers: [(session: Session, modified: [String]?)] = []
        for session in asked {
            session.sync { modified in
                answers.append((session, modified))
                guard answers.count == asked.count else { return }
                let running = answers.filter(\.session.isRunning).map(\.modified)
                let known = running.compactMap { $0 }
                let modified = known.count == running.count ? known.flatMap { $0 } : nil
                done(self.quitting || self.confirm(modified, button))
            }
        }
    }

    private func sessionClosed(_ session: Session) {
        sessions.removeAll { $0 === session }
        if sessions.isEmpty {
            // Closing the last window quits toe, so its folder still counts as open
            if quitting { NSApp.reply(toApplicationShouldTerminate: true) }
        } else if session.folder != nil && !quitting && !sessions.allSatisfy(\.closing) {
            // Tabs closed together with the last window count as open too
            saveFolders()
        }
    }
}

// Finder starts apps in "/" without arguments. A copy started from a shell, as toe-app --wait
// does, opens only what it was asked to
private func startedByFinder() -> Bool {
    CommandLine.arguments.count == 1 && FileManager.default.currentDirectoryPath == "/"
}
