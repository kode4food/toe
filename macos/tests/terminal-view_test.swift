import AppKit
import Testing

@testable import ToeHost

private final class Opener: NSObject, NSApplicationDelegate {
    var opened: [URL] = []
    func application(_ application: NSApplication, open urls: [URL]) { opened += urls }
}

private final class Drag: NSObject, NSDraggingInfo {
    let draggingPasteboard = NSPasteboard.withUniqueName()
    let draggingDestinationWindow: NSWindow? = nil
    let draggingSourceOperationMask = NSDragOperation.copy
    let draggingLocation = NSPoint.zero
    let draggedImageLocation = NSPoint.zero
    let draggedImage: NSImage? = nil
    let draggingSource: Any? = nil
    let draggingSequenceNumber = 1
    let springLoadingHighlight = NSSpringLoadingHighlight.none
    var draggingFormation = NSDraggingFormation.none
    var animatesToDestination = false
    var numberOfValidItemsForDrop = 1

    init(_ items: [NSPasteboardWriting]) {
        draggingPasteboard.clearContents()
        draggingPasteboard.writeObjects(items)
    }

    deinit { draggingPasteboard.releaseGlobally() }

    func slideDraggedImage(to screenPoint: NSPoint) {}
    func resetSpringLoading() {}
    func enumerateDraggingItems(
        options: NSDraggingItemEnumerationOptions, for view: NSView?, classes: [AnyClass],
        searchOptions: [NSPasteboard.ReadingOptionKey: Any],
        using block: @escaping (NSDraggingItem, Int, UnsafeMutablePointer<ObjCBool>) -> Void
    ) {}
}

@MainActor @Suite struct DropTests {
    private let view = TerminalView(frame: .zero)

    @Test func opensFiles() {
        let urls = [URL(fileURLWithPath: "/etc/hosts"), URL(fileURLWithPath: "/etc/shells")]
        let opened = drop(urls.map { $0 as NSURL })
        #expect(opened.accepted)
        #expect(opened.urls.map(\.path) == urls.map(\.path))
    }

    @Test func refusesOtherContent() {
        let opened = drop(["text" as NSString])
        #expect(!opened.accepted)
        #expect(opened.urls.isEmpty)
    }

    private func drop(_ items: [NSPasteboardWriting]) -> (accepted: Bool, urls: [URL]) {
        let opener = Opener()
        let previous = NSApplication.shared.delegate
        NSApp.delegate = opener
        defer { NSApp.delegate = previous }
        let accepted = view.performDragOperation(Drag(items))
        return (accepted, opener.opened)
    }
}
