import AppKit
import UserNotifications

extension Host: UNUserNotificationCenterDelegate {
    // macOS hides an active app's notifications by default, but another tab may be in view
    func userNotificationCenter(
        _ center: UNUserNotificationCenter, willPresent notification: UNNotification,
        withCompletionHandler done: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        done([.banner, .sound])
    }

    func userNotificationCenter(
        _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
        withCompletionHandler done: @escaping () -> Void
    ) {
        let content = response.notification.request.content
        DispatchQueue.main.async {
            self.showTab(for: content)
            done()
        }
    }

    /// Selects the tab a notification came from, if it is still open
    func showTab(for content: UNNotificationContent) {
        sessions.first { String($0.window.windowNumber) == content.targetContentIdentifier }?
            .window.makeKeyAndOrderFront(nil)
    }
}

/// Shows a notification. The first one makes macOS ask the user whether to allow them
func post(
    _ content: UNNotificationContent, answeredBy delegate: UNUserNotificationCenterDelegate
) {
    let center = UNUserNotificationCenter.current()
    center.delegate = delegate
    center.requestAuthorization(options: [.alert, .sound]) { allowed, _ in
        guard allowed else { return }
        center.add(
            UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil))
    }
}

func newNotification(_ text: String, from window: NSWindow) -> UNNotificationContent {
    let content = UNMutableNotificationContent()
    content.title = window.title
    content.body = text
    content.sound = .default
    content.targetContentIdentifier = String(window.windowNumber)
    return content
}
