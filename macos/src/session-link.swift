import Foundation

private let syncTimeout = 3.0
private let readSize = 4096

/// A private socket on which one toe reports its state, as a line of JSON for each change
final class SessionLink {
    let path: String
    /// Files and scratch buffers with unsaved changes, or nil while toe is not connected
    private(set) var modified: [String]?
    var onOpenFolder: (URL) -> Void = { _ in }
    private let onChange: () -> Void
    private var source: DispatchSourceRead?
    private var received = Data()
    private var connection: Int32?
    private var syncs = 0
    private var waiting: [Int: ([String]?) -> Void] = [:]

    init?(onChange: @escaping () -> Void) {
        self.onChange = onChange
        // The user's own temporary folder, which other users cannot open
        path = NSTemporaryDirectory() + "toe-" + UUID().uuidString
        guard let listener = listen(at: path) else { return nil }
        watch(listener) { [weak self] in self?.accept(listener) }
    }

    deinit { close() }

    /// Passes on what is unsaved once toe has handled all keys typed so far, or nil if it does not
    /// answer in time
    func sync(_ done: @escaping ([String]?) -> Void) {
        syncs += 1
        let id = syncs
        waiting[id] = done
        guard request(id) else {
            finish(id, nil)
            return
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + syncTimeout) { [weak self] in
            self?.finish(id, nil)
        }
    }

    private func accept(_ listener: Int32) {
        let connection = Darwin.accept(listener, nil, nil)
        guard connection >= 0 else { return }
        source?.cancel()
        unlink(path)
        self.connection = connection
        // Writing to a toe that has just exited would otherwise end the app
        var on: Int32 = 1
        setsockopt(
            connection, SOL_SOCKET, SO_NOSIGPIPE, &on, socklen_t(MemoryLayout<Int32>.size))
        watch(connection) { [weak self] in self?.receive(connection) }
        for id in waiting.keys.sorted() where !request(id) { finish(id, nil) }
    }

    /// Sends a sync request, or leaves it for accept while toe is still starting
    private func request(_ id: Int) -> Bool {
        guard let connection else { return source != nil }
        let line = "{\"sync\":\(id)}\n"
        return write(connection, line, line.utf8.count) > 0
    }

    private func receive(_ connection: Int32) {
        var buffer = [UInt8](repeating: 0, count: readSize)
        let count = read(connection, &buffer, buffer.count)
        guard count > 0 else {
            close()
            update(nil)
            return
        }
        received.append(contentsOf: buffer.prefix(count))
        while let end = received.firstIndex(of: UInt8(ascii: "\n")) {
            let line = received[..<end]
            received = Data(received[(end + 1)...])
            let state = try? JSONDecoder().decode(State.self, from: line)
            update(state?.modified)
            // toe may skip to the latest of several requests
            for id in waiting.keys.sorted() where id <= state?.synced ?? 0 { finish(id, modified) }
            for path in state?.open ?? [] {
                onOpenFolder(URL(fileURLWithPath: path, isDirectory: true))
            }
        }
    }

    private func update(_ modified: [String]?) {
        self.modified = modified
        onChange()
    }

    private func finish(_ id: Int, _ modified: [String]?) {
        guard let done = waiting.removeValue(forKey: id) else { return }
        // An alert shown from the main queue would hold up everything else on it
        RunLoop.main.perform(inModes: [.common]) { done(modified) }
    }

    private func close() {
        connection = nil
        source?.cancel()
        source = nil
        unlink(path)
        for id in waiting.keys { finish(id, nil) }
    }

    private func watch(_ socket: Int32, _ handler: @escaping () -> Void) {
        let source = DispatchSource.makeReadSource(fileDescriptor: socket, queue: .main)
        source.setEventHandler(handler: handler)
        source.setCancelHandler { Darwin.close(socket) }
        source.activate()
        self.source = source
    }
}

private struct State: Decodable {
    let modified: [String]
    let synced: Int?
    let open: [String]?
}

private func listen(at path: String) -> Int32? {
    var address = sockaddr_un()
    address.sun_family = sa_family_t(AF_UNIX)
    let fits = withUnsafeMutableBytes(of: &address.sun_path) { buffer in
        guard path.utf8.count < buffer.count else { return false }
        buffer.copyBytes(from: path.utf8)
        return true
    }
    guard fits else { return nil }
    let listener = socket(AF_UNIX, SOCK_STREAM, 0)
    guard listener >= 0 else { return nil }
    _ = fcntl(listener, F_SETFD, FD_CLOEXEC)
    let bound = withUnsafePointer(to: &address) {
        $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
            bind(listener, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
        }
    }
    guard bound == 0, Darwin.listen(listener, 1) == 0 else {
        Darwin.close(listener)
        return nil
    }
    return listener
}
