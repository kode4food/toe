import AppKit

// A host started from Ghostty would otherwise load that app's resources instead of its own
unsetenv("GHOSTTY_RESOURCES_DIR")
guard initGhostty() else { exit(1) }

let host = Host()
NSApplication.shared.delegate = host
NSApp.setActivationPolicy(.regular)
// AppKit would otherwise also report command line paths as files opened from Finder
UserDefaults.standard.register(defaults: ["NSTreatUnknownArgumentsAsOpen": "NO"])

// An empty handler rather than SIG_IGN, which every toe would inherit
signal(SIGTERM) { _ in }
let terminated = DispatchSource.makeSignalSource(signal: SIGTERM, queue: .main)
terminated.setEventHandler { host.quit() }
terminated.resume()

NSApp.run()
