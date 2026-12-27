import Foundation
import IOKit

/// Reads the CPU core temperatures from Apple's system controller, the way macmon and Stats do.
/// The simpler IOHID "tdie" sensors stay near 45° even while the cores are at 65°.
final class SMC {
    /// The kernel's `SMCKeyData_t`, field by field. It must stay 80 bytes.
    private struct Message {
        var key: UInt32 = 0
        var version: (UInt32, UInt16) = (0, 0)
        var limits: (UInt32, UInt32, UInt32, UInt32) = (0, 0, 0, 0)
        var size: UInt32 = 0
        var type: UInt32 = 0
        var attributes: (UInt8, UInt8, UInt8, UInt8) = (0, 0, 0, 0)
        var result: UInt8 = 0
        var status: UInt8 = 0
        var command: UInt8 = 0
        var index: UInt32 = 0
        var bytes: (UInt64, UInt64, UInt64, UInt64) = (0, 0, 0, 0)
    }

    private var connection: io_connect_t = 0
    private var coreSensors: [Message] = []

    init?() {
        let service = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("AppleSMC"))
        defer { IOObjectRelease(service) }
        guard MemoryLayout<Message>.size == 80, IOServiceOpen(service, mach_task_self_, 0, &connection) == 0,
              let count = send(Message(key: Self.code("#KEY"), size: 4, command: 5)) else { return nil }

        // Names differ per chip, but "Tp" and "Te" are always the performance and efficiency cores.
        let total = withUnsafeBytes(of: count.bytes) { UInt32(bigEndian: $0.load(as: UInt32.self)) }
        for index in 0..<total {
            guard let key = send(Message(command: 8, index: index))?.key,
                  key >> 16 == Self.code("Tp") || key >> 16 == Self.code("Te"),
                  let info = send(Message(key: key, command: 9)), info.type == Self.code("flt ") else { continue }
            coreSensors.append(Message(key: key, size: info.size, command: 5))
        }
    }

    /// Average over the cores that are awake; sleeping ones report about 0.
    func cpuTemperature() -> Double? {
        let values = coreSensors.compactMap(send)
            .map { withUnsafeBytes(of: $0.bytes) { Double($0.load(as: Float.self)) } }
            .filter { (15...130).contains($0) }
        return values.isEmpty ? nil : values.reduce(0, +) / Double(values.count)
    }

    private func send(_ message: Message) -> Message? {
        var input = message, output = Message()
        var size = MemoryLayout<Message>.stride
        guard IOConnectCallStructMethod(connection, 2, &input, size, &output, &size) == 0, output.result == 0 else { return nil }
        return output
    }

    private static func code(_ name: String) -> UInt32 {
        name.utf8.reduce(0) { $0 << 8 | UInt32($1) }
    }
}
