import AppKit
import Testing

@testable import ToeHost

extension Integration {
    @MainActor @Suite struct Notifying {
        @Test func leadsBackToItsTab() async throws {
            try await TestHost.run { fixture in
                fixture.host.openFolder(try fixture.newFolder("one"))
                let window = fixture.host.sessions[0].window
                fixture.host.openFolder(try fixture.newFolder("two"), tabOf: window)
                let other = fixture.host.sessions[1]
                #expect(window.tabGroup?.selectedWindow === other.window)

                fixture.host.showTab(for: newNotification("done", from: window))
                #expect(window.tabGroup?.selectedWindow === window)

                let stale = newNotification("done", from: other.window)
                await fixture.close(other)
                fixture.host.showTab(for: stale)
                #expect(fixture.host.sessions.map(\.window) == [window])
            }
        }
    }
}
