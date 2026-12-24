import AppKit
import GhosttyKit

/// Prepares libghostty for the whole process. Its own shortcuts are cleared, as they would keep
/// keys such as Alt-Left and C-Tab from toe
func initGhostty() -> Bool {
    // Ghostty holds on to its arguments, so these are never freed
    let arguments = ["toe", "--keybind=clear"].map { (s: String) in strdup(s) }
    let argv = UnsafeMutableBufferPointer<UnsafeMutablePointer<CChar>?>.allocate(
        capacity: arguments.count)
    _ = argv.initialize(from: arguments)
    return ghostty_init(UInt(argv.count), argv.baseAddress) == GHOSTTY_SUCCESS
}

/// Starts libghostty, which reports back to the host and to the session that owns each surface
func newGhosttyApp(host: Host) -> ghostty_app_t? {
    var runtime = ghostty_runtime_config_s()
    runtime.userdata = Unmanaged.passUnretained(host).toOpaque()
    runtime.wakeup_cb = wakeup
    runtime.action_cb = perform
    runtime.read_clipboard_cb = { userdata, _, state, _, _, _ in
        paste(into: owner(userdata, Session.self), state)
    }
    // Clipboard access that needs approval is refused, as there is no approval dialog
    runtime.confirm_read_clipboard_cb = { userdata, _, state, _ in
        ghostty_surface_deny_clipboard_request(owner(userdata, Session.self).surface, state)
    }
    runtime.write_clipboard_cb = { userdata, _, contents, count, needsApproval in
        if let contents, !needsApproval {
            let items = UnsafeBufferPointer(start: contents, count: count)
            copy(items, to: owner(userdata, Session.self).pasteboard)
        }
    }
    runtime.close_surface_cb = { userdata, _ in
        let session = owner(userdata, Session.self)
        DispatchQueue.main.async { session.window.performClose(nil) }
    }

    let config = newTerminalConfig()
    defer { ghostty_config_free(config) }
    return ghostty_app_new(&runtime, config)
}

// Called from Ghostty's threads
private func wakeup(_ userdata: UnsafeMutableRawPointer?) {
    DispatchQueue.main.async { ghostty_app_tick(owner(userdata, Host.self).app) }
}

private func perform(
    _ app: ghostty_app_t?, _ target: ghostty_target_s, _ action: ghostty_action_s
) -> Bool {
    if action.tag == GHOSTTY_ACTION_QUIT {
        owner(ghostty_app_userdata(app), Host.self).terminate()
        return true
    }
    guard target.tag == GHOSTTY_TARGET_SURFACE,
        let userdata = ghostty_surface_userdata(target.target.surface)
    else { return false }
    return owner(userdata, Session.self).perform(action)
}

private func copy(
    _ contents: UnsafeBufferPointer<ghostty_clipboard_content_s>, to pasteboard: NSPasteboard
) {
    for item in contents where String(cString: item.mime) == "text/plain" {
        let data = Data(bytes: item.data, count: item.len)
        pasteboard.clearContents()
        pasteboard.setData(data, forType: .string)
    }
}

private func paste(
    into session: Session, _ state: UnsafeMutableRawPointer?
) -> ghostty_clipboard_read_result_e {
    guard let text = session.pasteboard.string(forType: .string) else {
        return GHOSTTY_CLIPBOARD_READ_UNAVAILABLE
    }
    "text/plain".withCString { mime in
        text.withCString { data in
            var item = ghostty_clipboard_content_s(mime: mime, data: data, len: text.utf8.count)
            withUnsafePointer(to: &item) { contents in
                var result = ghostty_clipboard_complete_s()
                result.contents = contents
                result.contents_len = 1
                ghostty_surface_complete_clipboard_request(session.surface, &result, state)
            }
        }
    }
    return GHOSTTY_CLIPBOARD_READ_STARTED
}

// Ghostty hands back the object that registered with it as an untyped pointer
private func owner<T: AnyObject>(_ userdata: UnsafeMutableRawPointer?, _: T.Type) -> T {
    Unmanaged<T>.fromOpaque(userdata!).takeUnretainedValue()
}
