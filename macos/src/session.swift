import AppKit
import GhosttyKit

// How long toe gets to save its session before the window closes regardless
private let quitTimeout = 3.0
private let socketVariable = "TOE_HOST_SOCKET"
private let titleSuffix = " · toe"

/// One window running its own toe process
final class Session: NSObject {
    let window: NSWindow
    /// Set when the window was opened on a folder, whose session file only one toe should own
    let folder: URL?
    var pasteboard = NSPasteboard.general
    /// Set from the moment the window is asked to close until it has, or until the user cancels
    var closing = false
    /// The color to show until toe sets its own
    var background: Int? {
        didSet {
            if let background { tint(window, newColor(background)) }
        }
    }
    var fontSize: Float? {
        didSet { applyFontSize() }
    }
    /// Whether toe's language servers are at work
    private(set) var busy = false
    /// Decides whether the window closes, once all of its tabs have been asked to
    var onClosing: (Session) -> Void = { _ in }
    var onNotify: (Session, String) -> Void = { _, _ in }
    var onBackground: (Session, Int) -> Void = { _, _ in }
    var onTitle: (Session, String) -> Void = { _, _ in }
    var onFontSize: (Session, Float?) -> Void = { _, _ in }
    var onOpenFolder: (Session, URL) -> Void = { _, _ in }
    private let toe: String
    private let urls: [URL]
    private let view = TerminalView(frame: NSRect(x: 0, y: 0, width: 1100, height: 750))
    private let app: ghostty_app_t
    private let onClose: (Session) -> Void
    private var tabObserver: NSKeyValueObservation?
    private var link: SessionLink?
    private var started = false
    private var configuredFontSize: Float = 0

    /// Prepares a window for one folder or any number of files. toe starts once it is shown
    init(app: ghostty_app_t, toe: String, urls: [URL], onClose: @escaping (Session) -> Void) {
        let first = urls[0]
        self.app = app
        self.toe = toe
        self.urls = urls
        self.folder = first.hasDirectoryPath ? first : nil
        self.onClose = onClose
        window = NSWindow(
            contentRect: view.frame,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered, defer: false)
        super.init()
        window.title = folder.map { ($0.path as NSString).abbreviatingWithTildeInPath } ?? "toe"
        window.tabbingIdentifier = "toe"
        window.isReleasedWhenClosed = false
        window.delegate = self
        window.contentView = view
        window.makeFirstResponder(view)
        // Dragging a tab out selects another one without giving its window the focus
        tabObserver = window.observe(\.tabGroup?.selectedWindow) { [weak self] window, _ in
            // The group is still changing here
            DispatchQueue.main.async {
                markTabs(window)
                refreshTabTitles(window)
                if window.isVisible && window.tabGroup?.selectedWindow === window { self?.start() }
            }
        }
    }

    var surface: ghostty_surface_t? { view.surface }

    var isRunning: Bool {
        guard let surface else { return false }
        return !ghostty_surface_process_exited(surface)
    }

    var shownFontSize: Float {
        guard let surface else { return 0 }
        return ghostty_surface_inherited_config(surface, GHOSTTY_SURFACE_CONTEXT_TAB).font_size
    }

    /// Files and scratch buffers with unsaved changes, or nil if toe has not told
    var modified: [String]? { link?.modified }

    /// Passes on what is unsaved once toe has caught up, or nil if it does not tell
    func sync(_ done: @escaping ([String]?) -> Void) {
        guard let link else {
            RunLoop.main.perform(inModes: [.common]) { done(nil) }
            return
        }
        link.sync(done)
    }

    /// Starts toe unless it already has been, reporting whether that worked
    @discardableResult
    func start() -> Bool {
        guard !started else { return true }
        link = SessionLink { [weak self] in
            guard let self else { return }
            window.isDocumentEdited = !(modified ?? []).isEmpty
        }
        link?.onOpenFolder = { [weak self] folder in
            guard let self else { return }
            onOpenFolder(self, folder)
        }
        // Workspace trust compares paths as written, so toe gets them unresolved
        let root = folder ?? urls[0].deletingLastPathComponent()
        view.surface = newSurface(
            command: toeCommand(toe, urls.map(\.path)), directory: root.path)
        guard surface != nil else {
            NSLog("toe: could not create a terminal surface")
            link = nil
            return false
        }
        if let background {
            let config = newTerminalConfig(background: background)
            ghostty_surface_update_config(surface, config)
            ghostty_config_free(config)
        }
        // A new configuration resets the size, so this comes after it
        configuredFontSize = shownFontSize
        applyFontSize()
        started = true
        view.syncSize()
        view.syncColorScheme()
        syncDisplay()
        if window.isKeyWindow { focus(true) }
        return true
    }

    func show() {
        start()
        window.makeKeyAndOrderFront(nil)
        view.syncSize()
    }

    /// Asks toe to exit so that it saves its session; the window closes once it has
    func quit() {
        guard surface != nil || !started else { return }
        guard let surface, isRunning else {
            window.close()
            return
        }
        if let pid = toePID(toe, leader: pid_t(ghostty_surface_foreground_pid(surface))) {
            kill(pid, SIGTERM)
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + quitTimeout) {
            if self.surface != nil { self.window.close() }
        }
    }

    /// Drops the terminal, hanging up on toe if it is still running
    func stop() {
        guard let surface else { return }
        view.surface = nil
        ghostty_surface_free(surface)
        // Quitting the app deallocates nothing, which would leave the socket's file behind
        link = nil
    }

    /// Carries out a request from the terminal, reporting whether it is supported
    func perform(_ action: ghostty_action_s) -> Bool {
        switch action.tag {
        case GHOSTTY_ACTION_SET_TITLE:
            var title = String(cString: action.action.set_title.title)
            if title.hasSuffix(titleSuffix) { title.removeLast(titleSuffix.count) }
            window.title = title
            markTabs(window)
            // toe resets the title as it exits as well
            sync { [weak self] modified in
                guard let self, modified != nil else { return }
                onTitle(self, title)
            }
        case GHOSTTY_ACTION_SHOW_CHILD_EXITED where action.action.child_exited.exit_code == 0:
            // Closing frees the surface, which must not happen inside its own callback
            DispatchQueue.main.async { self.window.close() }
        case GHOSTTY_ACTION_MOUSE_SHAPE:
            view.pointer = newPointer(action.action.mouse_shape)
        case GHOSTTY_ACTION_MOUSE_VISIBILITY:
            NSCursor.setHiddenUntilMouseMoves(
                action.action.mouse_visibility == GHOSTTY_MOUSE_HIDDEN)
        case GHOSTTY_ACTION_COLOR_CHANGE
        where action.action.color_change.kind == GHOSTTY_ACTION_COLOR_KIND_BACKGROUND:
            let background = rgb(action.action.color_change)
            tint(window, newColor(background))
            // toe resets the color as it exits, when it no longer answers
            sync { [weak self] modified in
                guard let self, modified != nil else { return }
                onBackground(self, background)
            }
        case GHOSTTY_ACTION_CELL_SIZE:
            guard started else { break }
            let size = shownFontSize
            onFontSize(self, size == configuredFontSize ? nil : size)
        case GHOSTTY_ACTION_PROGRESS_REPORT:
            busy = action.action.progress_report.state != GHOSTTY_PROGRESS_STATE_REMOVE
            markTabs(window)
        case GHOSTTY_ACTION_DESKTOP_NOTIFICATION:
            onNotify(self, String(cString: action.action.desktop_notification.body))
        default:
            return false
        }
        return true
    }

    private func applyFontSize() {
        view.perform(binding: fontSize.map { "set_font_size:\($0)" } ?? "reset_font_size")
    }

    private func newSurface(command: String, directory: String) -> ghostty_surface_t? {
        var options = ghostty_surface_config_new()
        options.platform_tag = GHOSTTY_PLATFORM_MACOS
        options.platform.macos.nsview = Unmanaged.passUnretained(view).toOpaque()
        options.userdata = Unmanaged.passUnretained(self).toOpaque()
        options.scale_factor = window.backingScaleFactor
        let directory = strdup(directory)
        let command = strdup(command)
        let name = strdup(socketVariable)
        let path = strdup(link?.path ?? "")
        defer { for string in [directory, command, name, path] { free(string) } }
        options.working_directory = UnsafePointer(directory)
        options.command = UnsafePointer(command)
        var variable = ghostty_env_var_s(key: name, value: path)
        return withUnsafeMutablePointer(to: &variable) { variable in
            options.env_vars = variable
            options.env_var_count = 1
            return ghostty_surface_new(app, &options)
        }
    }
}

extension Session: NSWindowDelegate {
    func windowShouldClose(_ sender: NSWindow) -> Bool {
        guard isRunning || !started else { return true }
        guard !closing else { return false }
        closing = true
        onClosing(self)
        return false
    }

    func windowWillClose(_ notification: Notification) {
        stop()
        // The window is still using its delegate here
        DispatchQueue.main.async { self.onClose(self) }
    }

    func windowDidBecomeKey(_ notification: Notification) { focus(true) }
    func windowDidResignKey(_ notification: Notification) { focus(false) }

    func windowDidChangeScreen(_ notification: Notification) { syncDisplay() }

    private func syncDisplay() {
        let key = NSDeviceDescriptionKey("NSScreenNumber")
        guard let surface, let id = window.screen?.deviceDescription[key] as? NSNumber else {
            return
        }
        ghostty_surface_set_display_id(surface, id.uint32Value)
    }

    func windowDidChangeOcclusionState(_ notification: Notification) {
        guard let surface else { return }
        ghostty_surface_set_occlusion(surface, window.occlusionState.contains(.visible))
    }

    private func focus(_ focused: Bool) {
        guard let surface else { return }
        ghostty_app_set_focus(app, focused)
        ghostty_surface_set_focus(surface, focused)
    }
}
