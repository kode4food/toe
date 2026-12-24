import Foundation
import GhosttyKit
import Testing

@testable import ToeHost

@Suite struct ConfigDirectoryTests {
    @Test func followsXDG() {
        #expect(configDirectory(["XDG_CONFIG_HOME": "/x"]).path == "/x/toe")
    }

    @Test(arguments: [[:], ["XDG_CONFIG_HOME": ""]])
    func defaultsToHome(environment: [String: String]) {
        #expect(configDirectory(environment).path == NSHomeDirectory() + "/.config/toe")
    }
}

// On the main actor so that no window opens while the settings file is there
@MainActor @Suite struct TerminalConfigTests {
    @Test(arguments: ["next_tab", "previous_tab", "esc:b", "esc:f", "text:\\x01"])
    func leavesKeysToToe(action: String) throws {
        #expect(try modifiers(of: action) == GHOSTTY_MODS_NONE)
    }

    @Test func keepsTheUsersShortcuts() throws {
        try useGhostty()
        let directory = configDirectory()
        let file = directory.appendingPathComponent("ghostty")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try "keybind = ctrl+j=next_tab\n".write(to: file, atomically: true, encoding: .utf8)
        defer { try? FileManager.default.removeItem(at: file) }
        #expect(try modifiers(of: "next_tab") == GHOSTTY_MODS_CTRL)
    }

    @Test func ignoresGhosttysOwnSettings() throws {
        try useGhostty()
        let directory = scratch.appendingPathComponent("config/ghostty")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        try "keybind = ctrl+j=next_tab\n".write(
            to: directory.appendingPathComponent("config"), atomically: true, encoding: .utf8)
        #expect(try modifiers(of: "next_tab") == GHOSTTY_MODS_NONE)
    }

    @Test func replacesTheBackground() throws {
        try useGhostty()
        let config = try #require(newTerminalConfig(background: 0x123456))
        defer { ghostty_config_free(config) }
        var color = ghostty_config_color_s()
        #expect(ghostty_config_get(config, &color, "background", 10))
        #expect([color.r, color.g, color.b] == [0x12, 0x34, 0x56])
    }

    // An action without a shortcut has no modifiers, unlike each of Ghostty's own above
    private func modifiers(of action: String) throws -> ghostty_input_mods_e {
        try useGhostty()
        let config = try #require(newTerminalConfig())
        defer { ghostty_config_free(config) }
        return ghostty_config_trigger(config, action, UInt(action.utf8.count)).mods
    }
}
