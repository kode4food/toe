import Foundation
import GhosttyKit

/// Returns toe's configuration directory; matches ConfigDir in internal/loader/paths.go
func configDirectory(
    _ environment: [String: String] = ProcessInfo.processInfo.environment
) -> URL {
    let base = environment["XDG_CONFIG_HOME"] ?? ""
    let parent = base.isEmpty ? NSHomeDirectory() + "/.config" : base
    return URL(fileURLWithPath: parent, isDirectory: true).appendingPathComponent("toe")
}

/// Loads toe's own terminal settings
func newTerminalConfig(background: Int? = nil) -> ghostty_config_t? {
    let config = ghostty_config_new()
    // The arguments from initGhostty, which the user's settings may add shortcuts to
    ghostty_config_load_cli_args(config)
    let own = configDirectory().appendingPathComponent("ghostty").path
    if FileManager.default.fileExists(atPath: own) {
        ghostty_config_load_file(config, own)
    }
    ghostty_config_load_recursive_files(config)
    if let background {
        // Ghostty takes settings only from files
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try? String(format: "background = %06x\n", background).write(
            to: file, atomically: true, encoding: .utf8)
        ghostty_config_load_file(config, file.path)
        try? FileManager.default.removeItem(at: file)
    }
    ghostty_config_finalize(config)
    return config
}
