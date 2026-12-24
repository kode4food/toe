import Foundation

/// The toe inside this app's bundle. realpath keeps the /private prefix that proc_pidpath reports
/// and Foundation drops
let bundledToe: String = {
    let host = Bundle.main.executableURL!
    let toe = host.deletingLastPathComponent().appendingPathComponent("toe")
    return String(cString: realpath(toe.path, nil))
}()

/// Returns the command that starts toe. Finder apps lack the user's PATH, so an interactive
/// login shell execs it
func toeCommand(_ toe: String, _ arguments: [String]) -> String {
    let line = ([toe] + arguments).map(quote).joined(separator: " ")
    let shell = ProcessInfo.processInfo.environment["SHELL"] ?? "/bin/zsh"
    return "\(quote(shell)) -lic \(quote("exec " + line))"
}

/// Finds toe under the terminal's process group leader. Ghostty runs commands under login(1),
/// and signalling that instead would hang up on toe
func toePID(_ toe: String, leader: pid_t) -> pid_t? {
    var children = [pid_t](repeating: 0, count: 64)
    let size = Int32(children.count * MemoryLayout<pid_t>.size)
    let count = max(0, Int(proc_listchildpids(leader, &children, size)))
    return ([leader] + children.prefix(count)).first { executablePath($0) == toe }
}

private func executablePath(_ pid: pid_t) -> String? {
    var path = [CChar](repeating: 0, count: Int(4 * MAXPATHLEN))
    return proc_pidpath(pid, &path, UInt32(path.count)) > 0 ? String(cString: path) : nil
}

private func quote(_ s: String) -> String {
    "'" + s.replacingOccurrences(of: "'", with: "'\\''") + "'"
}
