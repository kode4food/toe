import AppKit
import Testing

@testable import ToeHost

@MainActor @Suite struct DiscardAlert {
    @Test func namesTheFiles() {
        _ = NSApplication.shared
        let home = NSHomeDirectory()
        let alert = newDiscardAlert(["\(home)/a.go", "[scratch]"], button: "")
        #expect(alert.informativeText == "~/a.go\n[scratch]")
        let many = newDiscardAlert((1...11).map { "/\($0)" }, button: "")
        #expect(many.informativeText.hasSuffix("/10\n…"))
    }
}
