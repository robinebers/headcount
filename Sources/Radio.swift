import Foundation

/// One UDP socket that sends to, and hears, everyone on the port.
@MainActor
final class Radio {
    var onReceive: (Data, String) -> Void = { _, _ in }

    private static let port: UInt16 = 7979
    private let socket = Darwin.socket(AF_INET, SOCK_DGRAM, 0)
    private var source: DispatchSourceRead?

    init() {
        var yes: Int32 = 1
        setsockopt(socket, SOL_SOCKET, SO_BROADCAST, &yes, socklen_t(MemoryLayout<Int32>.size))
        _ = fcntl(socket, F_SETFL, O_NONBLOCK)
        Self.withAddress("0.0.0.0") { _ = bind(socket, $0, $1) }

        let source = DispatchSource.makeReadSource(fileDescriptor: socket, queue: .main)
        source.setEventHandler { [weak self] in MainActor.assumeIsolated { self?.receive() } }
        source.resume()
        self.source = source
    }

    func send(_ data: Data, to ips: [String]) {
        for ip in ips {
            Self.withAddress(ip) { address, size in
                _ = data.withUnsafeBytes { sendto(socket, $0.baseAddress, $0.count, 0, address, size) }
            }
        }
    }

    private func receive() {
        var buffer = [UInt8](repeating: 0, count: 2048)
        var from = sockaddr_in()
        var size = socklen_t(MemoryLayout<sockaddr_in>.size)
        let count = withUnsafeMutablePointer(to: &from) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { recvfrom(socket, &buffer, buffer.count, 0, $0, &size) }
        }
        if count > 0 { onReceive(Data(buffer[..<count]), String(cString: inet_ntoa(from.sin_addr))) }
    }

    /// One for each network this Mac is on. Tailscale has none.
    static func broadcastAddresses() -> [String] {
        var list: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&list) == 0 else { return [] }
        defer { freeifaddrs(list) }
        return sequence(first: list, next: { $0?.pointee.ifa_next }).compactMap { item in
            guard let item = item?.pointee, item.ifa_flags & UInt32(IFF_BROADCAST) != 0, item.ifa_addr?.pointee.sa_family == UInt8(AF_INET),
                  let address = item.ifa_dstaddr else { return nil }
            return address.withMemoryRebound(to: sockaddr_in.self, capacity: 1) { String(cString: inet_ntoa($0.pointee.sin_addr)) }
        }
    }

    private static func withAddress(_ ip: String, _ body: (UnsafePointer<sockaddr>, socklen_t) -> Void) {
        var address = sockaddr_in()
        address.sin_family = sa_family_t(AF_INET)
        address.sin_port = port.bigEndian
        address.sin_addr.s_addr = inet_addr(ip)
        let size = socklen_t(MemoryLayout<sockaddr_in>.size)
        withUnsafePointer(to: &address) { $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { body($0, size) } }
    }
}
