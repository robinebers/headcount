import CryptoKit
import Foundation
import Observation

/// What every Mac sends to all others every few seconds.
struct Hello: Codable {
    let id: String
    let name: String
    let reading: Reading
}

struct Mac {
    let name: String
    let reading: Reading
    let ip: String
    let heardAt: ContinuousClock.Instant

    /// Three missed hellos in a row.
    var isLive: Bool { heardAt.duration(to: .now) < .seconds(16) }
}

/// Reads this Mac, says hello to the others and remembers the ones it hears.
@MainActor @Observable
final class Monitor {
    let name = Host.current().localizedName ?? "This Mac"
    private(set) var reading: Reading
    /// The other Macs, by id.
    private(set) var others: [String: Mac] = [:]

    /// High readings of all Macs together. Outdated ones don't count.
    var highCount: Int {
        reading.highCount + others.values.filter(\.isLive).reduce(0) { $0 + $1.reading.highCount }
    }

    private let id = hardwareID()
    private let sensors = Sensors()
    private let radio = Radio()
    private var tailscaleMacs: [String] = []

    init() {
        reading = sensors.read()
        radio.onReceive = { [weak self] data, ip in self?.hear(data, from: ip) }
        Task {
            while true {
                tailscaleMacs = await Tailscale.macs()
                try? await Task.sleep(for: .seconds(60))
            }
        }
        Task {
            while true {
                try? await Task.sleep(for: .seconds(5))
                reading = sensors.read()
                others = others.filter { $0.value.heardAt.duration(to: .now) < .seconds(86400) }
                if let hello = try? JSONEncoder().encode(Hello(id: id, name: name, reading: reading)) {
                    radio.send(hello, to: Radio.broadcastAddresses() + tailscaleMacs)
                }
            }
        }
    }

    private func hear(_ data: Data, from ip: String) {
        guard let hello = try? JSONDecoder().decode(Hello.self, from: data), hello.id != id else { return }
        others[hello.id] = Mac(name: hello.name, reading: hello.reading, ip: ip, heardAt: .now)
    }

    /// Stays the same across restarts, so that a Mac is never listed twice. Hashed, to keep the real one private.
    private static func hardwareID() -> String {
        var id = (0..<16).map { _ in UInt8.random(in: 0...255) } // Stays random if macOS does not answer.
        var wait = timespec(tv_sec: 1, tv_nsec: 0)
        gethostuuid(&id, &wait)
        return Data(SHA256.hash(data: id)).base64EncodedString()
    }
}
