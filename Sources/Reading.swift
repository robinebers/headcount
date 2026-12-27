import Foundation

/// What one Mac shares with the others.
struct Reading: Codable {
    var cpu: Double // 0...1
    var temperature: Double? // °C
    var memoryUsed, memoryTotal: Int64
    var memoryIsTight: Bool
    var diskFree, diskTotal: Int64

    enum Level { case normal, high, critical }

    var temperatureLevel: Level { Self.level(temperature ?? 0, high: 90, critical: 100) }
    var cpuLevel: Level { Self.level(cpu, high: 0.7, critical: 0.9) }
    /// A nearly full memory is normal on a Mac, so only what macOS itself reports counts.
    var memoryLevel: Level { memoryIsTight ? .critical : .normal }
    var diskLevel: Level { diskFree < 50_000_000_000 ? .critical : diskFree < 100_000_000_000 ? .high : .normal }

    var highCount: Int { [temperatureLevel, cpuLevel, memoryLevel, diskLevel].count { $0 != .normal } }

    private static func level(_ value: Double, high: Double, critical: Double) -> Level {
        value >= critical ? .critical : value >= high ? .high : .normal
    }
}

@MainActor
final class Sensors {
    private let smc = SMC()
    private var lastTicks = Sensors.cpuTicks()
    private var disk: (free: Int64, total: Int64, readAt: ContinuousClock.Instant)?

    func read() -> Reading {
        let ticks = Self.cpuTicks()
        let busy = ticks.busy &- lastTicks.busy, total = ticks.total &- lastTicks.total
        lastTicks = ticks

        // By far the slowest reading, and it changes slowly.
        if disk.map({ $0.readAt.duration(to: .now) > .seconds(60) }) ?? true { disk = Self.readDisk() }
        return Reading(
            cpu: total > 0 ? Double(busy) / Double(total) : 0,
            temperature: smc?.cpuTemperature(),
            memoryUsed: Self.memoryUsed(),
            memoryTotal: Int64(ProcessInfo.processInfo.physicalMemory),
            memoryIsTight: Self.memoryIsTight(),
            diskFree: disk?.free ?? 0,
            diskTotal: disk?.total ?? 0
        )
    }

    /// Same free space as Finder: includes what macOS clears by itself when needed.
    private static func readDisk() -> (Int64, Int64, ContinuousClock.Instant)? {
        guard let values = try? URL(filePath: "/").resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey, .volumeTotalCapacityKey]),
              let free = values.volumeAvailableCapacityForImportantUsage, let total = values.volumeTotalCapacity else { return nil }
        return (free, Int64(total), .now)
    }

    /// Ticks since startup. They are 32-bit and wrap around, so only differences mean anything.
    private static func cpuTicks() -> (busy: UInt32, total: UInt32) {
        var info = host_cpu_load_info()
        var count = mach_msg_type_number_t(MemoryLayout<host_cpu_load_info>.size / MemoryLayout<integer_t>.size)
        _ = withUnsafeMutablePointer(to: &info) {
            $0.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
                host_statistics(host, HOST_CPU_LOAD_INFO, $0, &count)
            }
        }
        let (user, system, idle, nice) = info.cpu_ticks
        let busy = user &+ system &+ nice
        return (busy, busy &+ idle)
    }

    /// "Memory Used" in Activity Monitor: apps, wired and compressed.
    private static func memoryUsed() -> Int64 {
        var info = vm_statistics64()
        var count = mach_msg_type_number_t(MemoryLayout<vm_statistics64>.size / MemoryLayout<integer_t>.size)
        _ = withUnsafeMutablePointer(to: &info) {
            $0.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
                host_statistics64(host, HOST_VM_INFO64, $0, &count)
            }
        }
        let apps = Int64(info.internal_page_count) - Int64(info.purgeable_count)
        return (apps + Int64(info.wire_count) + Int64(info.compressor_page_count)) * Int64(getpagesize())
    }

    /// Yellow or red memory pressure in Activity Monitor.
    private static func memoryIsTight() -> Bool {
        var level: Int32 = 1
        var size = MemoryLayout<Int32>.size
        sysctlbyname("kern.memorystatus_vm_pressure_level", &level, &size, nil, 0)
        return level > 1
    }

    private static let host = mach_host_self()
}
